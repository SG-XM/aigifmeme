#!/bin/sh
# Build the wrapper image for the VPS (plain Docker, STATE_MODE=local) without a Docker daemon.
# Output: a docker-loadable tarball. Load it on the VPS with:
#   gzip -dc chatgpt2api-vps.tar.gz | ssh token-king-vps docker load
set -eu
cd "$(dirname "$0")/.."

# Upstream basketikun/chatgpt2api v2.1.0, git d26fcb98ea0f15b73ef19ac753bacf0344ce33b2
# index sha256:d6298b22eedff811b0791ec024d899490eb9a96bf24a26ed8c285c681a7b920a
BASE_IMAGE="ghcr.io/basketikun/chatgpt2api@sha256:36739d6769eb7b228e1e18555f20c83b399df7abf1c826f0e715692be44efb7e"
SHORT="$(git rev-parse --short HEAD)"
TAG="${TAG:-chatgpt2api:2.1.0-pool-${SHORT}}"
OUT="${OUT:-/tmp/chatgpt2api-vps-${SHORT}.tar}"

(cd ops/oci-push && go run . --base "${BASE_IMAGE}" --target "${TAG}" --root "../.." --out-tar "${OUT}")
echo "tarball: ${OUT}"
