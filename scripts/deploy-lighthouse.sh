#!/usr/bin/env sh
set -eu

# Artifact-only deployment (NO source code uploaded to server):
#   1. Cross-compiles Go services (isy-server, admin-server) for Linux locally
#   2. Builds web/admin static bundle locally (web/admin/out/)
#   3. Uploads ONLY binaries + static web bundle + SQL init scripts + configs
#
# Usage:
#   SERVER=ubuntu@124.220.75.28 pnpm deploy:lighthouse
# Optional env vars:
#   TARGET_ARCH=amd64 (or arm64)
#   PUBLIC_URL=http://124.220.75.28
#   REMOTE_DIR=/home/ubuntu/push-work

if [ -z "${SERVER:-}" ]; then
  echo "[deploy] ERROR: Please set SERVER=ubuntu@124.220.75.28" >&2
  exit 1
fi

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST_DIR="$REPO_ROOT/deploy/dist"
REMOTE_DIR="${REMOTE_DIR:-/home/ubuntu/push-work}"
TARGET_ARCH="${TARGET_ARCH:-amd64}"
PUBLIC_URL="${PUBLIC_URL:-http://124.220.75.28}"

rm -rf "$DIST_DIR"
mkdir -p "$DIST_DIR/bin" "$DIST_DIR/sql" "$DIST_DIR/migrations/isy" "$DIST_DIR/migrations/admin" "$DIST_DIR/configs/isy" "$DIST_DIR/configs/admin" "$DIST_DIR/web" "$DIST_DIR/nginx" "$DIST_DIR/systemd"

echo "[deploy] 1/4 Cross-compiling Go binaries (linux/${TARGET_ARCH})..."
(cd "$REPO_ROOT/app/isy" && CGO_ENABLED=0 GOOS=linux GOARCH="$TARGET_ARCH" go build -ldflags="-s -w" -o "$DIST_DIR/bin/isy-server" ./cmd/isy)
(cd "$REPO_ROOT/app/admin" && CGO_ENABLED=0 GOOS=linux GOARCH="$TARGET_ARCH" go build -ldflags="-s -w" -o "$DIST_DIR/bin/admin-server" ./cmd/admin)

echo "[deploy] 2/4 Building web/admin static bundle (${PUBLIC_URL})..."
pnpm --dir "$REPO_ROOT/tools/pb_to_ts" build
NEXT_EXPORT=1 NEXT_PUBLIC_ADMIN_API_URL="$PUBLIC_URL" pnpm --dir "$REPO_ROOT/web/admin" run build
cp -R "$REPO_ROOT/web/admin/out/." "$DIST_DIR/web/"

echo "[deploy] 3/4 Copying SQL init scripts, versioned migrations, and runtime configs..."
cp "$REPO_ROOT/deploy/sql/isy_init.sql" "$DIST_DIR/sql/"
cp "$REPO_ROOT/deploy/sql/admin_init.sql" "$DIST_DIR/sql/"
cp "$REPO_ROOT/deploy/migrations/isy/"*.sql "$DIST_DIR/migrations/isy/"
cp "$REPO_ROOT/deploy/migrations/admin/"*.sql "$DIST_DIR/migrations/admin/"
cp "$REPO_ROOT/app/isy/configs/config.local.yaml" "$DIST_DIR/configs/isy/config.yaml"
cp "$REPO_ROOT/app/admin/configs/config.local.yaml" "$DIST_DIR/configs/admin/config.yaml"
cp "$REPO_ROOT/deploy/nginx/default.conf" "$DIST_DIR/nginx/default.conf"
cp "$REPO_ROOT/deploy/nginx/docker.conf" "$DIST_DIR/nginx/docker.conf"
cp "$REPO_ROOT/deploy/docker-compose.yml" "$DIST_DIR/docker-compose.yml"
cp "$REPO_ROOT/deploy/systemd/isy-server.service" "$DIST_DIR/systemd/"
cp "$REPO_ROOT/deploy/systemd/admin-server.service" "$DIST_DIR/systemd/"

echo "[deploy] 4/4 Uploading artifacts ONLY (zero source code) to ${SERVER}:${REMOTE_DIR} ..."
rsync -avz --delete \
  --rsync-path="mkdir -p '${REMOTE_DIR}/data/isy' '${REMOTE_DIR}/data/admin' && rsync" \
  -e "ssh -o ServerAliveInterval=15 -o ServerAliveCountMax=3" \
  --exclude 'data' \
  --exclude '.env.prod' \
  "$DIST_DIR/" "${SERVER}:${REMOTE_DIR}/"

echo "[deploy] Uploaded! Artifact contents on server:"
echo "  - ${REMOTE_DIR}/bin/isy-server"
echo "  - ${REMOTE_DIR}/bin/admin-server"
echo "  - ${REMOTE_DIR}/web/ (static HTML/JS/CSS)"
echo "  - ${REMOTE_DIR}/sql/ (init SQL)"
echo "  - ${REMOTE_DIR}/nginx/default.conf"
