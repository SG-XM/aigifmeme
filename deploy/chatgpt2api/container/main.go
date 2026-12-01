package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const defaultPrefix = "state"

func logMsg(msg string) {
	fmt.Fprintln(os.Stderr, msg)
}

func main() {
	os.Exit(run())
}

func withEnvOverride(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			if !replaced {
				out = append(out, prefix+value)
				replaced = true
			}
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, prefix+value)
	}
	return out
}

// stateModeLocal keeps state on the local /app/data volume (VPS / plain Docker).
// The default mode restores from and snapshots to the Worker R2 bridge (Cloudflare Containers).
func stateModeLocal() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("STATE_MODE")), "local")
}

// vaultSecret picks the key for the encrypted credential staging vault.
func vaultSecret(local bool) string {
	if v := strings.TrimSpace(os.Getenv("CREDENTIAL_VAULT_SECRET")); v != "" {
		return v
	}
	if local {
		return ""
	}
	return strings.TrimSpace(os.Getenv("STATE_BRIDGE_SECRET"))
}

func run() int {
	local := stateModeLocal()
	secret := strings.TrimSpace(os.Getenv("STATE_BRIDGE_SECRET"))
	authKey := strings.TrimSpace(os.Getenv("CHATGPT2API_AUTH_KEY"))
	vaultKey := vaultSecret(local)
	if len(authKey) < 32 || len(vaultKey) < 32 || (!local && len(secret) < 32) {
		if local {
			logMsg("missing CHATGPT2API_AUTH_KEY or CREDENTIAL_VAULT_SECRET (STATE_MODE=local)")
		} else {
			logMsg("missing STATE_BRIDGE_SECRET or CHATGPT2API_AUTH_KEY")
		}
		return 2
	}
	var store ObjectStore
	if !local {
		bridgeURL := strings.TrimSpace(os.Getenv("STATE_BRIDGE_URL"))
		if bridgeURL == "" {
			bridgeURL = "http://state-bridge.internal"
		}
		client, err := NewBridgeClient(bridgeURL, secret, nil)
		if err != nil {
			logMsg(fmt.Sprintf("invalid state bridge client: %v", err))
			return 2
		}
		store = client
	}
	appDir := strings.TrimSpace(os.Getenv("CHATGPT2API_APP_DIR"))
	if appDir == "" {
		appDir = "/app"
	}
	baseURL := strings.TrimSpace(os.Getenv("CHATGPT2API_BASE_URL"))
	intervalSec := 15
	if raw := strings.TrimSpace(os.Getenv("STATE_SYNC_INTERVAL_SECONDS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			intervalSec = parsed
		}
	}

	externalPort := strings.TrimSpace(os.Getenv("PORT"))
	if externalPort == "" {
		externalPort = "80"
	}
	upstreamPort := "18080"
	if externalPort == "18080" {
		upstreamPort = "18081"
	}

	tracker := &DBTracker{}
	if local {
		logMsg("STATE_MODE=local: using the local data volume, R2 sync disabled")
	} else if err := PrepareState(appDir, store, defaultPrefix, baseURL, tracker, logMsg); err != nil {
		logMsg(fmt.Sprintf("state restore failed; not starting: %v", err))
		return 3
	}

	vault, err := NewCredentialVault(filepath.Join(appDir, "data"), vaultKey)
	if err != nil {
		logMsg(fmt.Sprintf("failed to initialize credential vault: %v", err))
		return 2
	}

	wrapper, err := NewWrapperServer("http://127.0.0.1:"+upstreamPort, authKey, appDir, vault, nil, nil, logMsg)
	if err != nil {
		logMsg(fmt.Sprintf("failed to initialize wrapper server: %v", err))
		return 2
	}

	ln, err := net.Listen("tcp", ":"+externalPort)
	if err != nil {
		logMsg(fmt.Sprintf("failed to listen on port %s: %v", externalPort, err))
		return 4
	}
	httpServer := &http.Server{
		Handler:           wrapper,
		ReadHeaderTimeout: 30 * time.Second,
	}
	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logMsg(fmt.Sprintf("wrapper http server error: %v", err))
		}
	}()

	binPath := filepath.Join(appDir, "chatgpt2api")
	cmd := exec.Command(binPath)
	cmd.Dir = appDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = withEnvOverride(os.Environ(), "PORT", upstreamPort)
	if err := cmd.Start(); err != nil {
		logMsg(fmt.Sprintf("failed to start chatgpt2api: %v", err))
		_ = httpServer.Close()
		return 4
	}

	var syncMu sync.Mutex
	flush := func(forceDB bool) bool {
		if local {
			return true
		}
		syncMu.Lock()
		defer syncMu.Unlock()
		if _, err := SyncUp(appDir, store, defaultPrefix, tracker, forceDB, logMsg); err != nil {
			logMsg(fmt.Sprintf("state flush failed; last successful snapshot kept: %v", err))
			return false
		}
		return true
	}

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	doneCh := make(chan error, 1)
	go func() {
		doneCh <- cmd.Wait()
	}()

	ticker := time.NewTicker(time.Duration(intervalSec) * time.Second)
	defer ticker.Stop()
	tick := ticker.C
	if local {
		ticker.Stop()
		tick = nil
	}

	for {
		select {
		case err := <-doneCh:
			shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = httpServer.Shutdown(shutCtx)
			cancel()
			ok := flush(true)
			if !ok {
				return 1
			}
			if err != nil {
				if exitErr, ok := err.(*exec.ExitError); ok {
					return exitErr.ExitCode()
				}
				return 1
			}
			return 0
		case <-tick:
			flush(false)
		case sig := <-sigCh:
			logMsg(fmt.Sprintf("received signal %v; stopping chatgpt2api", sig))
			shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = httpServer.Shutdown(shutCtx)
			cancel()
			if cmd.Process != nil {
				_ = cmd.Process.Signal(syscall.SIGTERM)
			}
			select {
			case <-doneCh:
			case <-time.After(8 * time.Second):
				logMsg("chatgpt2api did not exit in 8s; killing")
				if cmd.Process != nil {
					_ = cmd.Process.Kill()
				}
				<-doneCh
			}
			if !flush(true) {
				return 1
			}
			return 0
		}
	}
}
