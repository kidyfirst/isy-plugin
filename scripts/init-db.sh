#!/usr/bin/env sh
set -eu

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ENV_NAME="${ISY_ENV:-local}"
ADMIN_CONF="$REPO_ROOT/app/admin/configs/config.${ENV_NAME}.yaml"

read_yaml_value() {
  file="$1"
  key="$2"
  if [ -f "$file" ]; then
    awk -v k="$key" '
      $0 ~ "^[[:space:]]*" k ":[[:space:]]*" {
        val = substr($0, index($0, ":") + 1)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", val)
        gsub(/^"|"$/, "", val)
        gsub(/^'\''|'\''$/, "", val)
        found = val
      }
      END { print found }
    ' "$file"
  fi
}

ISY_DB_PATH="${ISY_DB_PATH:-$REPO_ROOT/app/isy/data/isy.db}"
ADMIN_DB_PATH="${ADMIN_DB_PATH:-$REPO_ROOT/app/admin/data/admin.db}"

ADMIN_USER="${ATREUS_BOOTSTRAP_ADMIN_USER:-$(read_yaml_value "$ADMIN_CONF" "admin_user")}"
ADMIN_PASS="${ATREUS_BOOTSTRAP_ADMIN_PASSWORD:-$(read_yaml_value "$ADMIN_CONF" "admin_password")}"

if ! command -v sqlite3 >/dev/null 2>&1; then
  echo "[db:init] ERROR: sqlite3 not found on PATH." >&2
  exit 1
fi

mkdir -p "$(dirname "$ISY_DB_PATH")" "$(dirname "$ADMIN_DB_PATH")"

echo "[db:init] Initializing isy SQLite WAL database -> $ISY_DB_PATH"
sqlite3 "$ISY_DB_PATH" "PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;"
sqlite3 "$ISY_DB_PATH" < "$REPO_ROOT/deploy/sql/isy_init.sql"

echo "[db:init] Initializing admin SQLite WAL database -> $ADMIN_DB_PATH"
sqlite3 "$ADMIN_DB_PATH" "PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;"
sqlite3 "$ADMIN_DB_PATH" < "$REPO_ROOT/deploy/sql/admin_init.sql"

if [ -n "$ADMIN_USER" ] && [ -n "$ADMIN_PASS" ]; then
  PASS_HASH="$(printf '%s' "$ADMIN_PASS" | shasum -a 256 | awk '{print $1}')"
  echo "[db:init] Seeding bootstrap super_admin account: $ADMIN_USER"
  sqlite3 "$ADMIN_DB_PATH" "INSERT OR REPLACE INTO admin_users (admin_id, username, display_name, password_hash, role_code, enabled) VALUES ('adm_bootstrap', '$ADMIN_USER', 'Bootstrap Admin', '$PASS_HASH', 'super_admin', 1);"
else
  echo "[db:init] NOTE: Set bootstrap.admin_user & bootstrap.admin_password in app/admin/configs/config.${ENV_NAME}.yaml (or env vars) to seed super_admin."
fi

echo "[db:init] Done!"
