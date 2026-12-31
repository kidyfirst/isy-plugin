#!/usr/bin/env sh
set -eu

# Build and publish it's you~ (isy) Skill bundle to https://skillhub.cn/ via the official SkillHub CLI.
#
# Usage:
#   pnpm publish:skillhub                                  # build + publish via official skillhub CLI
#   sh scripts/publish-skillhub.sh --dry-run               # build + validate only (no upload)
#   sh scripts/publish-skillhub.sh --version 0.1.1 --changelog "优化说明"
#
# Optional env vars:
#   SKILLHUB_SLUG=it-s-you-isy
#   SKILLHUB_VERSION=0.1.0
#   SKILLHUB_CHANGELOG="首次发布 MVP 版本"
#   SKILLHUB_TOKEN=skh_xxx          # optional; otherwise uses existing `skillhub login` session
#   SKILLHUB_HOST=https://api.skillhub.cn

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PLUGIN_SRC="$REPO_ROOT/plugin/antigravity"
DIST_ROOT="$REPO_ROOT/deploy/dist"
BUNDLE_DIR="$DIST_ROOT/skillhub-isy"

SLUG="${SKILLHUB_SLUG:-isy-skill-match}"
VERSION="${SKILLHUB_VERSION:-0.1.0}"
if [ -n "${SKILLHUB_CHANGELOG:-}" ]; then
  CHANGELOG="$SKILLHUB_CHANGELOG"
else
  CHANGELOG="首次发布 it's you~ (isy) MVP 版本"
fi
HOST="${SKILLHUB_HOST:-https://api.skillhub.cn}"
DRY_RUN=0

while [ $# -gt 0 ]; do
  case "$1" in
    --dry-run)
      DRY_RUN=1
      ;;
    --slug)
      shift
      SLUG="$1"
      ;;
    --version)
      shift
      VERSION="$1"
      ;;
    --changelog)
      shift
      CHANGELOG="$1"
      ;;
    --host)
      shift
      HOST="$1"
      ;;
    *)
      echo "[skillhub] Unknown argument: $1" >&2
      echo "Usage: sh scripts/publish-skillhub.sh [--dry-run] [--slug SLUG] [--version X.Y.Z] [--changelog MSG]" >&2
      exit 1
      ;;
  esac
  shift
done

# 1. Run security check first so no secrets ever leak into the bundle.
echo "[skillhub] 1/4 Running security check..."
sh "$REPO_ROOT/scripts/security-check.sh"

# 2. Assemble clean SkillHub bundle (must contain root SKILL.md, <= 200 files, <= 10 MB).
echo "[skillhub] 2/4 Building SkillHub bundle (slug=${SLUG}, version=${VERSION})..."
rm -rf "$BUNDLE_DIR"
mkdir -p "$BUNDLE_DIR/assets"
cp "$PLUGIN_SRC/assets/logo.svg" "$BUNDLE_DIR/assets/logo.svg"
cp "$PLUGIN_SRC/README.md" "$BUNDLE_DIR/README.md"

python3 - "$PLUGIN_SRC/plugin.json" "$PLUGIN_SRC/skills/isy/SKILL.md" "$BUNDLE_DIR/SKILL.md" "$SLUG" "$VERSION" <<'PY'
import json
import sys

plugin_json_path, skill_src_path, skill_dst_path, slug, version = sys.argv[1:6]

with open(plugin_json_path, "r", encoding="utf-8") as f:
    plugin_meta = json.load(f)

with open(skill_src_path, "r", encoding="utf-8") as f:
    raw_skill = f.read()

body = raw_skill
if raw_skill.startswith("---\n"):
    parts = raw_skill.split("---\n", 2)
    if len(parts) == 3:
        body = parts[2].lstrip("\n")

display_name = plugin_meta.get("displayName", "it's you~ (isy)")
description = plugin_meta.get("description", "")
summary = "在保护隐私的前提下本地提取脱敏技能画像，精准推荐与您能力匹配的新机会。"

frontmatter = [
    "---",
    f"slug: {slug}",
    f"name: {slug}",
    f"displayName: {json.dumps(display_name, ensure_ascii=False)}",
    f"version: {version}",
    f"summary: {json.dumps(summary, ensure_ascii=False)}",
    f"description: {json.dumps(description, ensure_ascii=False)}",
    'tags: ["技能画像", "职位匹配", "隐私保护", "AI-Agent"]',
    'homepage: "https://github.com/kidyfirst/isy-plugin"',
    "---",
    "",
]

with open(skill_dst_path, "w", encoding="utf-8") as f:
    f.write("\n".join(frontmatter))
    f.write(body)
PY

# Also create a zip artifact for optional manual web upload.
ZIP_PATH="$DIST_ROOT/skillhub-${SLUG}-v${VERSION}.zip"
rm -f "$ZIP_PATH"
(cd "$BUNDLE_DIR" && zip -qr "$ZIP_PATH" .)
FILE_COUNT="$(find "$BUNDLE_DIR" -type f | wc -l | tr -d ' ')"
echo "[skillhub] Bundle ready: $BUNDLE_DIR (${FILE_COUNT} files)"
echo "[skillhub] Zip artifact: $ZIP_PATH"

# 3. Locate official SkillHub CLI.
echo "[skillhub] 3/4 Locating official skillhub CLI..."
SKILLHUB_BIN=""
if command -v skillhub >/dev/null 2>&1; then
  SKILLHUB_BIN="$(command -v skillhub)"
elif [ -x "$HOME/.local/bin/skillhub" ]; then
  SKILLHUB_BIN="$HOME/.local/bin/skillhub"
fi

if [ -z "$SKILLHUB_BIN" ]; then
  echo ""
  echo "[skillhub] Official skillhub CLI is not installed yet."
  echo "[skillhub] Install it once with:"
  echo "  curl -fsSL https://skillhub.cn/install/install.sh | bash -s -- --cli-only"
  echo "[skillhub] Then login with your API Token (https://skillhub.cn/dashboard/keys):"
  echo "  ~/.local/bin/skillhub login --key <YOUR_SKH_TOKEN> --host ${HOST}"
  echo "[skillhub] And re-run:"
  echo "  pnpm publish:skillhub"
  echo ""
  echo "[skillhub] Or upload the generated zip manually at https://skillhub.cn/dashboard/publish :"
  echo "  $ZIP_PATH"
  exit 0
fi

if [ -n "${SKILLHUB_TOKEN:-}" ]; then
  "$SKILLHUB_BIN" login --key "$SKILLHUB_TOKEN" --host "$HOST"
fi

# 4. Dry-run or publish via official CLI.
if [ "$DRY_RUN" -eq 1 ]; then
  echo "[skillhub] 4/4 Running dry-run validation..."
  "$SKILLHUB_BIN" publish "$BUNDLE_DIR" --dry-run --host "$HOST"
  exit 0
fi

if ! "$SKILLHUB_BIN" auth whoami >/dev/null 2>&1; then
  echo ""
  echo "[skillhub] Not logged in to SkillHub CLI."
  echo "[skillhub] Create an API Token at https://skillhub.cn/dashboard/keys (requires real-name verification), then run:"
  echo "  $SKILLHUB_BIN login --key <YOUR_SKH_TOKEN> --host ${HOST}"
  echo "[skillhub] Then re-run:"
  echo "  pnpm publish:skillhub"
  exit 1
fi

echo "[skillhub] 4/4 Publishing to SkillHub..."
"$SKILLHUB_BIN" publish "$BUNDLE_DIR" --changelog "$CHANGELOG" --host "$HOST"
echo "[skillhub] Done! Check review status at https://skillhub.cn/dashboard"
