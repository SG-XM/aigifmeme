# chatgpt2api on the token-king VPS

Since 2026-11-30 `api.aigifmeme.com` runs on the token-king VPS (`/opt/chatgpt2api`, own compose project and
network, `127.0.0.1:18080`, Caddy site block for `api.aigifmeme.com` only). The VPS also runs live Token King
(`/opt/sub2api`): never touch it, never `docker image prune` / `system prune`.

## Image

`ops/build-vps-image.sh` layers this repo's Go wrapper (`container/`) on the upstream v2.1.0 linux/amd64 image,
the same way as the Cloudflare build, but writes a docker tarball instead of pushing. The wrapper keeps the
owner's account-pool additions: bulk `email----password----2FA` import, AES-GCM staging vault, OAuth+TOTP login
and enrollment through upstream `/api/accounts`.

On the VPS the wrapper runs with `STATE_MODE=local`: no R2 bridge restore or snapshots; state stays in
`/opt/chatgpt2api/data`. `CREDENTIAL_VAULT_SECRET` (32+ chars, in `/opt/chatgpt2api/.env`) keys the staging vault.

## Deploy

1. `ops/build-vps-image.sh` (on the box).
2. `gzip -c /tmp/chatgpt2api-vps-<sha>.tar | ssh token-king-vps 'gzip -dc | docker load'`.
3. Back up `data/chatgpt2api.db` with `sqlite3 .backup` and `docker-compose.yml` into `/root/chatgpt2api-backups/`.
4. Change only the `image:` line in `/opt/chatgpt2api/docker-compose.yml`, then `docker compose up -d` there.
5. Rollback: put the previous `image:` line back and `docker compose up -d`.
