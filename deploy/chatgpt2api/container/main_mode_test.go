package main

import "testing"

func TestVaultSecretLocalModeNeedsOwnKey(t *testing.T) {
	t.Setenv("STATE_BRIDGE_SECRET", "bridge-secret-bridge-secret-bridge-secret")
	t.Setenv("CREDENTIAL_VAULT_SECRET", "")
	if got := vaultSecret(true); got != "" {
		t.Fatalf("local mode must not fall back to the bridge secret, got %q", got)
	}
	if got := vaultSecret(false); got != "bridge-secret-bridge-secret-bridge-secret" {
		t.Fatalf("bridge mode keeps the bridge secret, got %q", got)
	}
	t.Setenv("CREDENTIAL_VAULT_SECRET", "vault-secret-vault-secret-vault-secret-1")
	if got := vaultSecret(true); got != "vault-secret-vault-secret-vault-secret-1" {
		t.Fatalf("explicit vault secret wins, got %q", got)
	}
}

func TestStateModeLocal(t *testing.T) {
	t.Setenv("STATE_MODE", " Local ")
	if !stateModeLocal() {
		t.Fatal("expected local mode")
	}
	t.Setenv("STATE_MODE", "")
	if stateModeLocal() {
		t.Fatal("default must stay on the R2 bridge")
	}
}
