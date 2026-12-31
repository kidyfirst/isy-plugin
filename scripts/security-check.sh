#!/usr/bin/env sh
set -eu

# Pre-push / pre-commit security check script for it's you~ (isy).
# Scans staged files (--staged) or all git-tracked/non-ignored files for sensitive
# production secrets, private keys, credentials, and forbidden files.
#
# Usage:
#   sh scripts/security-check.sh            # scan all tracked / candidate files
#   sh scripts/security-check.sh --staged   # scan git staged files only

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$REPO_ROOT"

MODE="all"
if [ "${1:-}" = "--staged" ]; then
  MODE="staged"
fi

if [ "$MODE" = "staged" ]; then
  FILES="$(git diff --cached --name-only --diff-filter=ACM)"
else
  if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    FILES="$(git ls-files --cached --others --exclude-standard)"
  else
    FILES="$(find . -type f \
      -not -path './.git/*' \
      -not -path '*/node_modules/*' \
      -not -path '*/.next/*' \
      -not -path './deploy/dist/*' \
      -not -path '*/dist/*' \
      -not -path '*/bin/*' \
      -not -path '*/tmp/*' \
      | sed 's|^\./||' | sort)"
  fi
fi

if [ -z "$FILES" ]; then
  echo "[security-check] No files to scan."
  exit 0
fi

python3 - "$MODE" <<'PY'
import os
import re
import sys

mode = sys.argv[1]
raw_files = os.popen(
    "git diff --cached --name-only --diff-filter=ACM"
    if mode == "staged"
    else (
        "git ls-files --cached --others --exclude-standard"
        if os.system("git rev-parse --is-inside-work-tree >/dev/null 2>&1") == 0
        else "find . -type f -not -path './.git/*' -not -path '*/node_modules/*' -not -path '*/.next/*' -not -path './deploy/dist/*' -not -path '*/dist/*' -not -path '*/bin/*' -not -path '*/tmp/*' | sed 's|^\\./||' | sort"
    )
).read().splitlines()

files = [f.strip() for f in raw_files if f.strip()]

FORBIDDEN_PATH_PATTERNS = [
    (re.compile(r"(^|/)local\.env$"), "forbidden local env file"),
    (re.compile(r"\.local\.env$"), "forbidden local env file"),
    (re.compile(r"(^|/)\.env\.prod$"), "forbidden production env file"),
    (re.compile(r"(^|/)\.env\.local$"), "forbidden local env file"),
    (re.compile(r"(^|/)credentials\.json$"), "forbidden credentials file"),
    (re.compile(r"\.(pem|key|p12|pfx)$", re.IGNORECASE), "forbidden private key/cert file"),
    (re.compile(r"(^|/)id_(rsa|ed25519|ecdsa|dsa)$"), "forbidden SSH private key"),
    (re.compile(r"\.db(-wal|-shm)?$"), "forbidden SQLite database file"),
    (re.compile(r"^deploy/dist/"), "forbidden deploy artifact directory"),
]

SKIP_CONTENT_EXTS = {
    ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".woff", ".woff2",
    ".ttf", ".zip", ".tar", ".gz", ".bin", ".exe", ".so", ".dylib",
    ".pb.go",
}

SKIP_CONTENT_PATHS = {
    "scripts/security-check.sh",
    "pnpm-lock.yaml",
    "go.sum",
}

# Known safe placeholder substrings allowed in example/dev configs.
SAFE_VALUE_MARKERS = (
    "${",
    "$(",
    "replace-with-",
    "your-",
    "example",
    "changeme",
    "placeholder",
    "dev-local-internal-token",
    "请替换为",
    "TODO",
)

SECRET_CONTENT_PATTERNS = [
    (re.compile(r"-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----"), "private key block"),
    (re.compile(r"\bAKIA[0-9A-Z]{16}\b"), "AWS access key ID"),
    (re.compile(r"\bAKID[0-9A-Za-z]{20,}\b"), "Tencent Cloud SecretId"),
    (re.compile(r"\bLTAI[0-9A-Za-z]{16,}\b"), "Alibaba Cloud AccessKey"),
    (re.compile(r"\bgh[pousr]_[A-Za-z0-9]{30,}\b"), "GitHub token"),
    (re.compile(r"\bsk-[A-Za-z0-9_-]{24,}\b"), "API secret key (sk-...)"),
    (re.compile(r"\bxox[baprs]-[A-Za-z0-9-]{16,}\b"), "Slack token"),
]

ASSIGNMENT_PATTERN = re.compile(
    r"""(?i)\b(ATREUS_INTERNAL_SERVICE_TOKEN|ATREUS_ADMIN_JWT_SECRET|ATREUS_BOOTSTRAP_ADMIN_PASSWORD|DB_PASSWORD|admin_password|jwt_secret|internal_service_token)\b\s*[:=]\s*["']?([^\s"'#]+)["']?"""
)

DSN_PATTERN = re.compile(
    r"""(?i)(postgres(?:ql)?|mysql|redis)://[^:\s/]+:([^@\s/]+)@"""
)

def is_safe_value(val: str) -> bool:
    low = val.lower()
    if low in ("", "null", "none", "true", "false"):
        return True
    return any(marker.lower() in low for marker in SAFE_VALUE_MARKERS)

findings = []

for path in files:
    for rx, label in FORBIDDEN_PATH_PATTERNS:
        if rx.search(path):
            findings.append(f"[FILE] {path}: {label}")
            break

    if path in SKIP_CONTENT_PATHS or path.endswith(".pb.go"):
        continue
    _, ext = os.path.splitext(path)
    if ext.lower() in SKIP_CONTENT_EXTS:
        continue
    if not os.path.isfile(path):
        continue
    try:
        with open(path, "r", encoding="utf-8") as f:
            lines = f.read().splitlines()
    except (UnicodeDecodeError, OSError):
        continue

    for lineno, line in enumerate(lines, start=1):
        stripped = line.strip()
        if stripped.startswith("#") or stripped.startswith("//"):
            continue
        for rx, label in SECRET_CONTENT_PATTERNS:
            if rx.search(line):
                findings.append(f"[CONTENT] {path}:{lineno}: {label}")
        for m in ASSIGNMENT_PATTERN.finditer(line):
            key, val = m.group(1), m.group(2)
            # Allow references to env-var defaults like ${VAR:-dev-local-internal-token}
            if is_safe_value(val):
                continue
            # Ignore TypeScript/Go identifiers & type annotations
            if val.endswith(",") or val.endswith(";") or val.startswith("os.") or val.startswith("process."):
                continue
            # Ignore obvious local-only test files
            if path.endswith("_test.go") or path.endswith(".test.ts"):
                continue
            # Ignore local config.local.yaml if clearly dev-only, or flag it for review
            findings.append(f"[SECRET] {path}:{lineno}: hardcoded {key} value detected (use env var)")
        for m in DSN_PATTERN.finditer(line):
            pw = m.group(2)
            if not is_safe_value(pw):
                findings.append(f"[SECRET] {path}:{lineno}: hardcoded database password in DSN")

if findings:
    print(f"[security-check] FAILED: found {len(findings)} potential secret(s):", file=sys.stderr)
    for item in findings:
        print(f"  - {item}", file=sys.stderr)
    print("[security-check] Please remove or move secrets to gitignored env files before pushing.", file=sys.stderr)
    sys.exit(1)

print(f"[security-check] PASSED: scanned {len(files)} file(s), no sensitive production info found.")
PY
