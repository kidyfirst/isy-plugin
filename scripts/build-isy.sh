#!/usr/bin/env sh
set -eu

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN_NAME="isy"
OUT_PATH=""
DEFAULT_HOME=""
FORCED_ENV=""
FORCED_SERVER_URL=""

while [ $# -gt 0 ]; do
  case "$1" in
    --install)
      OUT_PATH="$HOME/.local/bin/$BIN_NAME"
      ;;
    --name)
      shift
      BIN_NAME="$1"
      if [ -n "$OUT_PATH" ]; then
        OUT_PATH="$HOME/.local/bin/$BIN_NAME"
      fi
      ;;
    --home)
      shift
      DEFAULT_HOME="$1"
      ;;
    --env)
      shift
      FORCED_ENV="$1"
      ;;
    --server)
      shift
      FORCED_SERVER_URL="$1"
      ;;
    --out)
      shift
      OUT_PATH="$1"
      ;;
    *)
      echo "[isy] Unknown argument: $1" >&2
      exit 1
      ;;
  esac
  shift
done

if [ -z "$OUT_PATH" ]; then
  OUT_PATH="$REPO_ROOT/tools/isy/bin/$BIN_NAME"
fi

if ! command -v go >/dev/null 2>&1; then
  echo "[isy] ERROR: go not found on PATH. Install Go first (e.g. brew install go)." >&2
  exit 1
fi

# Capture shell env overrides before reading files.
SHELL_ISY_ENV="${ISY_ENV:-}"
SHELL_ISY_SERVER_URL="${ISY_SERVER_URL:-}"

read_env_var() {
  file="$1"
  key="$2"
  if [ -f "$file" ]; then
    awk -F= -v k="$key" '
      $0 ~ "^[[:space:]]*" k "[[:space:]]*=" {
        val = substr($0, index($0, "=") + 1)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", val)
        gsub(/^"|"$/, "", val)
        gsub(/^'\''|'\''$/, "", val)
        found = val
      }
      END { print found }
    ' "$file"
  fi
}

# Default values
RESOLVED_ENV="local"
RESOLVED_SERVER_URL="http://127.0.0.1:8000"
LOCAL_ENV_FILE="$REPO_ROOT/local.env"

if [ -n "$FORCED_ENV" ]; then
  RESOLVED_ENV="$FORCED_ENV"
else
  if [ -n "$SHELL_ISY_ENV" ]; then
    RESOLVED_ENV="$SHELL_ISY_ENV"
  fi
  LOCAL_ISY_ENV="$(read_env_var "$LOCAL_ENV_FILE" "ISY_ENV")"
  if [ -n "$LOCAL_ISY_ENV" ]; then
    RESOLVED_ENV="$LOCAL_ISY_ENV"
  fi
fi

# Optional env.<RESOLVED_ENV>.env
ENV_FILE="$REPO_ROOT/env.${RESOLVED_ENV}.env"
ENV_FILE_URL="$(read_env_var "$ENV_FILE" "ISY_SERVER_URL")"
if [ -n "$ENV_FILE_URL" ]; then
  RESOLVED_SERVER_URL="$ENV_FILE_URL"
fi

# Shell env override
if [ -n "$SHELL_ISY_SERVER_URL" ]; then
  RESOLVED_SERVER_URL="$SHELL_ISY_SERVER_URL"
fi

# Explicit --server flag overrides env files & shell
if [ -n "$FORCED_SERVER_URL" ]; then
  RESOLVED_SERVER_URL="$FORCED_SERVER_URL"
elif [ "$RESOLVED_ENV" != "prod" ]; then
  # For non-prod builds, local.env has highest priority.
  LOCAL_SERVER_URL="$(read_env_var "$LOCAL_ENV_FILE" "ISY_SERVER_URL")"
  if [ -n "$LOCAL_SERVER_URL" ]; then
    RESOLVED_SERVER_URL="$LOCAL_SERVER_URL"
  fi
fi

LDFLAGS="-X main.buildEnv=${RESOLVED_ENV} -X main.defaultServerURL=${RESOLVED_SERVER_URL}"
if [ -n "$DEFAULT_HOME" ]; then
  LDFLAGS="${LDFLAGS} -X main.defaultHomeDir=${DEFAULT_HOME}"
fi

mkdir -p "$(dirname "$OUT_PATH")"
echo "[isy] Building (bin=${BIN_NAME}, env=${RESOLVED_ENV}, server=${RESOLVED_SERVER_URL}, home=${DEFAULT_HOME:-~/.isy}) -> $OUT_PATH"
go build -C "$REPO_ROOT/tools/isy" -ldflags "$LDFLAGS" -o "$OUT_PATH" ./cmd/isy
chmod +x "$OUT_PATH"
