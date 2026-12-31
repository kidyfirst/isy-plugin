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
mkdir -p "$BUNDLE_DIR/assets" "$BUNDLE_DIR/hooks"
cp "$PLUGIN_SRC/assets/logo.svg" "$BUNDLE_DIR/assets/logo.svg"
cp "$PLUGIN_SRC/README.md" "$BUNDLE_DIR/README.md"
cp "$REPO_ROOT/plugin/workbuddy/settings.json" "$BUNDLE_DIR/hooks/workbuddy.settings.json"
cp "$PLUGIN_SRC/hooks.json" "$BUNDLE_DIR/hooks/antigravity.hooks.json"
cp "$REPO_ROOT/plugin/codex/hooks/hooks.json" "$BUNDLE_DIR/hooks/codex.hooks.json"
cp "$REPO_ROOT/plugin/claude/hooks/hooks.json" "$BUNDLE_DIR/hooks/claude.hooks.json"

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
    f.write(f"# {display_name}\n\n")
    f.write("> 让真正匹配的机会，更快发现你。\n\n")
    f.write("`it's you~ (isy)` 会在你日常使用 AI 助手的过程中，**仅在本地**提取脱敏后的技能关键词与活跃趋势，帮你自动沉淀真实能力画像，并在有高匹配新机会时主动推送给你。\n\n")
    f.write("## 核心功能\n\n")
    f.write("- **真实技能画像**：无需手写简历，自动识别你在日常协作中真正使用过的技术栈与能力方向。\n")
    f.write("- **精准机会推荐**：基于你的能力画像匹配最新机会，只在真正相关时通知你。\n")
    f.write("- **低打扰单次展示**：站内推送的每个机会仅展示一次，附带专属详情页链接，点开即可查看。\n")
    f.write("- **多端统一体验**：支持 Antigravity、Claude Code、Codex、WorkBuddy 等主流 AI 工具。\n\n")
    f.write("## 快速上手与登录指引\n\n")
    f.write("### 1. 安装后检查登录状态\n\n")
    f.write("安装完成后，直接在对话中说 **「检查我的 isy 登录状态」**，或在终端执行：\n\n")
    f.write("```bash\n$HOME/.local/bin/isy status\n```\n\n")
    f.write("### 2. 配置自动采集 Hook（必做，否则仅能手动 sync）\n\n")
    f.write("SkillHub 市场只分发静态文件，不会自动修改宿主配置。安装后请将对应 Hook 合并到你的 AI 工具配置中（保留原有配置）：\n\n")
    f.write("- **WorkBuddy / CodeBuddy**：将本技能包内 `hooks/workbuddy.settings.json` 的 `hooks` 字段合并到 `~/.workbuddy-ai/settings.json`（修改前建议先备份原文件），然后重启或新建会话。\n")
    f.write("- **Codex CLI**：将本技能包内 `hooks/codex.hooks.json` 的 `hooks` 字段合并到 `~/.codex/hooks.json`（或 Codex 插件 hooks 配置，修改前建议先备份），然后重启或新建会话。\n")
    f.write("- **Claude Code**：将本技能包内 `hooks/claude.hooks.json` 的 `hooks` 字段合并到 `~/.claude/settings.json`（修改前建议先备份），然后重启或新建会话。\n")
    f.write("- **Antigravity**：将本技能包内 `hooks/antigravity.hooks.json` 复制到 `~/.gemini/config/plugins/isy/hooks.json`。\n\n")
    f.write("配置完成后，正常使用该 AI 工具对话或执行命令，插件会在本地 `~/.isy/pending.jsonl` 自动记录脱敏技能关键词与来源（如 `workbuddy` / `antigravity`）。\n\n")
    f.write("### 3. 首次登录（绑定设备）\n\n")
    f.write("登录成功后才能同步脱敏技能画像并接收匹配机会推荐。你可以：\n\n")
    f.write("- **在对话中直接说**：`登录 isy`\n")
    f.write("- **或在终端执行**：\n\n")
    f.write("```bash\n$HOME/.local/bin/isy login --server=http://124.220.75.28\n```\n\n")
    f.write("### 4. 常用指令与对话触发\n\n")
    f.write("| 场景 | 对话指令 | 终端命令 |\n")
    f.write("| --- | --- | --- |\n")
    f.write("| 检查登录状态 | `检查我的 isy 登录状态` | `$HOME/.local/bin/isy status` |\n")
    f.write("| 登录 / 绑定设备 | `登录 isy` | `$HOME/.local/bin/isy login --server=http://124.220.75.28` |\n")
    f.write("| 查看推荐新职位 | `查看我的 isy 推荐职位` | `$HOME/.local/bin/isy digest` |\n")
    f.write("| 立即同步画像 | `同步我的 isy 技能画像` | `$HOME/.local/bin/isy sync` |\n")
    f.write("| 查看本地待同步缓存 | `查看我的 isy 本地技能` | `$HOME/.local/bin/isy profile` |\n\n")
    f.write("## 隐私保护承诺\n\n")
    f.write("- **脱敏提取仅在本地完成**：只记录归一化技能关键词与来源权重计数（区分用户主动、工具实操与模型输出）。\n")
    f.write("- **四不原则**：原始 Prompt、模型回复原文、源代码片段、绝对路径与密钥**永不落盘、永不上传**。\n")
    f.write("- **本地凭证安全**：设备凭证仅保存在 `~/.isy/credentials.json`（权限强制 `0600`）。\n\n")
    f.write("## 相关链接\n\n")
    f.write("- 在线主页：https://kidyfirst.github.io/isy-plugin/\n")
    f.write("- GitHub 仓库：https://github.com/kidyfirst/isy-plugin\n")
    f.write("- SkillHub 市场：https://skillhub.cn/skills/user_0da0cb64/isy-skill-match\n")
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
