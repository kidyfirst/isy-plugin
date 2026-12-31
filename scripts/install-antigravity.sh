#!/usr/bin/env sh
set -eu

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PLUGIN_SRC="$REPO_ROOT/plugin/antigravity"
BIN_DIR="$HOME/.local/bin"
AGY_PLUGINS_DIR="$HOME/.gemini/config/plugins"

MODE="dev"
PROD_URL="${ISY_PROD_SERVER_URL:-http://124.220.75.28}"

while [ $# -gt 0 ]; do
  case "$1" in
    --prod)
      MODE="prod"
      ;;
    --dev|--local)
      MODE="dev"
      ;;
    --server)
      shift
      PROD_URL="$1"
      ;;
    *)
      echo "[isy] Unknown argument: $1" >&2
      echo "Usage: sh scripts/install-antigravity.sh [--dev | --prod] [--server URL]" >&2
      exit 1
      ;;
  esac
  shift
done

if [ "$MODE" = "prod" ]; then
  BIN_NAME="isy"
  ISY_HOME_DIR="$HOME/.isy"
  PLUGIN_TARGET="$AGY_PLUGINS_DIR/isy"

  sh "$REPO_ROOT/scripts/build-isy.sh" \
    --install \
    --name "$BIN_NAME" \
    --home "$ISY_HOME_DIR" \
    --env prod \
    --server "$PROD_URL"

  mkdir -p "$AGY_PLUGINS_DIR"
  ln -sfn "$PLUGIN_SRC" "$PLUGIN_TARGET"
  echo "[isy] Linked PROD plugin: $PLUGIN_TARGET -> $PLUGIN_SRC"
elif [ "$MODE" = "dev" ]; then
  BIN_NAME="isy-dev"
  ISY_HOME_DIR="$HOME/.isy-dev"
  PLUGIN_TARGET="$AGY_PLUGINS_DIR/isy-dev"

  sh "$REPO_ROOT/scripts/build-isy.sh" \
    --install \
    --name "$BIN_NAME" \
    --home "$ISY_HOME_DIR" \
    --env local

  # Build an isolated dev plugin directory from the single plugin source so prod (`isy`)
  # and dev (`isy-dev`) never share names, skills, credentials, pending queues, or hooks.
  rm -rf "$PLUGIN_TARGET"
  mkdir -p "$PLUGIN_TARGET/assets" "$PLUGIN_TARGET/skills"
  cp -R "$PLUGIN_SRC/assets/." "$PLUGIN_TARGET/assets/"

  python3 - "$PLUGIN_SRC" "$PLUGIN_TARGET" "isy-dev" "$BIN_NAME" "\$HOME/.isy-dev" "[DEV 本地开发]" <<'PY'
import json
import os
import re
import shutil
import sys

src_root, dst_root, plugin_name, bin_name, home_expr, env_tag = sys.argv[1:7]
cli_src = "$HOME/.local/bin/isy "
cli_dst = f"ISY_HOME={home_expr} $HOME/.local/bin/{bin_name} "

def rewrite_cli(text: str) -> str:
    return re.sub(
        r"\$HOME/\.local/bin/isy(?![A-Za-z0-9_-])",
        f"ISY_HOME={home_expr} $HOME/.local/bin/{bin_name}",
        text,
    )

def rewrite_word(text: str) -> str:
    # Replace standalone `isy` tokens without touching URLs, paths, or already-suffixed names.
    return re.sub(r"(?<![A-Za-z0-9_./:-])isy(?![A-Za-z0-9_-])", plugin_name, text)

# 1. Transform plugin.json
with open(os.path.join(src_root, "plugin.json"), "r", encoding="utf-8") as f:
    plugin_data = json.load(f)
plugin_data["name"] = plugin_name
display_name = plugin_data.get("displayName", "isy")
new_display = rewrite_word(display_name)
plugin_data["displayName"] = new_display if new_display != display_name else f"[DEV] {display_name}"
desc = plugin_data.get("description", "")
plugin_data["description"] = desc if desc.startswith(env_tag) else f"{env_tag} {desc}"
if isinstance(plugin_data.get("suggestedPrompts"), list):
    plugin_data["suggestedPrompts"] = [rewrite_word(p) for p in plugin_data["suggestedPrompts"]]
with open(os.path.join(dst_root, "plugin.json"), "w", encoding="utf-8") as f:
    json.dump(plugin_data, f, ensure_ascii=False, indent=2)
    f.write("\n")

# 2. Transform hooks.json structurally
def rewrite_json_values(obj):
    if isinstance(obj, str):
        return rewrite_cli(obj)
    if isinstance(obj, list):
        return [rewrite_json_values(x) for x in obj]
    if isinstance(obj, dict):
        return {k: rewrite_json_values(v) for k, v in obj.items()}
    return obj

with open(os.path.join(src_root, "hooks.json"), "r", encoding="utf-8") as f:
    hooks_data = json.load(f)
new_hooks = {}
for k, v in hooks_data.items():
    new_key = plugin_name if k == "isy" else k
    new_hooks[new_key] = rewrite_json_values(v)
with open(os.path.join(dst_root, "hooks.json"), "w", encoding="utf-8") as f:
    json.dump(new_hooks, f, ensure_ascii=False, indent=2)
    f.write("\n")

# 3. Transform skills/ (rename base skill dir `isy` -> `plugin_name`, rewrite frontmatter & commands)
src_skills = os.path.join(src_root, "skills")
dst_skills = os.path.join(dst_root, "skills")
if os.path.isdir(src_skills):
    for entry in sorted(os.listdir(src_skills)):
        src_entry = os.path.join(src_skills, entry)
        dst_entry_name = plugin_name if entry == "isy" else f"{entry}-dev"
        dst_entry = os.path.join(dst_skills, dst_entry_name)
        if os.path.isdir(src_entry):
            shutil.copytree(src_entry, dst_entry)
            for root, _, files in os.walk(dst_entry):
                for fname in files:
                    if not fname.endswith(".md"):
                        continue
                    fpath = os.path.join(root, fname)
                    with open(fpath, "r", encoding="utf-8") as f:
                        content = f.read()
                    # Rewrite YAML frontmatter if present
                    if content.startswith("---\n"):
                        parts = content.split("---\n", 2)
                        if len(parts) == 3:
                            fm, body = parts[1], parts[2]
                            fm = re.sub(
                                r"^name:\s*isy\s*$",
                                f"name: {plugin_name}",
                                fm,
                                flags=re.MULTILINE,
                            )
                            fm = re.sub(
                                r"^name:\s*([a-z0-9][a-z0-9_-]*)\s*$",
                                lambda m: m.group(0) if m.group(1) == plugin_name or m.group(1).endswith("-dev") else f"name: {m.group(1)}-dev",
                                fm,
                                flags=re.MULTILINE,
                            )
                            def rewrite_desc(m):
                                val = m.group(1).strip()
                                if (val.startswith('"') and val.endswith('"')) or (val.startswith("'") and val.endswith("'")):
                                    val = val[1:-1]
                                if not val.startswith(env_tag):
                                    val = f"{env_tag} {val}"
                                return f"description: {json.dumps(val, ensure_ascii=False)}"
                            fm = re.sub(
                                r"^description:\s*(.+)$",
                                rewrite_desc,
                                fm,
                                flags=re.MULTILINE,
                            )
                            body = rewrite_cli(body)
                            body = re.sub(r"^(#+ .*)$", lambda m: rewrite_word(m.group(1)), body, flags=re.MULTILINE)
                            content = f"---\n{fm}---\n{body}"
                    else:
                        content = rewrite_cli(content)
                        content = re.sub(r"^(#+ .*)$", lambda m: rewrite_word(m.group(1)), content, flags=re.MULTILINE)
                    with open(fpath, "w", encoding="utf-8") as f:
                        f.write(content)
        else:
            shutil.copy2(src_entry, dst_entry)

# 4. Transform README.md
readme_src = os.path.join(src_root, "README.md")
if os.path.isfile(readme_src):
    with open(readme_src, "r", encoding="utf-8") as f:
        readme = f.read()
    readme = rewrite_cli(readme)
    readme = rewrite_word(readme)
    with open(os.path.join(dst_root, "README.md"), "w", encoding="utf-8") as f:
        f.write(readme)
PY

  echo "[isy-dev] Installed isolated DEV plugin at: $PLUGIN_TARGET"
  echo "[isy-dev] CLI: $BIN_DIR/$BIN_NAME | State dir: $ISY_HOME_DIR"
else
  # Backward-compatible default: build & link single `isy` using local.env.
  BIN_NAME="isy"
  ISY_HOME_DIR="$HOME/.isy"
  PLUGIN_TARGET="$AGY_PLUGINS_DIR/isy"
  sh "$REPO_ROOT/scripts/build-isy.sh" --install
  mkdir -p "$AGY_PLUGINS_DIR"
  ln -sfn "$PLUGIN_SRC" "$PLUGIN_TARGET"
  echo "[isy] Linked Antigravity plugin: $PLUGIN_TARGET -> $PLUGIN_SRC"
fi

# Check login state (and warn if existing credentials point to a different server URL).
if [ ! -f "${ISY_HOME_DIR}/credentials.json" ]; then
  echo ""
  echo "[${BIN_NAME}] 尚未登录（凭证目录：${ISY_HOME_DIR}）。"
  if [ -t 0 ]; then
    printf "[%s] 是否立即自动注册设备并登录？[Y/n] " "${BIN_NAME}"
    read -r answer || answer="n"
    case "$answer" in
      ""|y|Y|yes|YES)
        "${BIN_DIR}/${BIN_NAME}" login || echo "[${BIN_NAME}] 登录暂未成功（请确认后端服务已启动后重试：${BIN_NAME} login）"
        ;;
      *)
        echo "[${BIN_NAME}] 可稍后执行：${BIN_NAME} login"
        ;;
    esac
  else
    echo "[${BIN_NAME}] 请执行以下命令完成首次登录：${BIN_DIR}/${BIN_NAME} login"
  fi
elif [ "$MODE" = "prod" ]; then
  CURRENT_CRED_URL="$(python3 -c '
import json, sys
try:
    with open(sys.argv[1], "r", encoding="utf-8") as f:
        print(json.load(f).get("server_url", "").rstrip("/"))
except Exception:
    print("")
' "${ISY_HOME_DIR}/credentials.json")"
  TARGET_URL="${PROD_URL%/}"
  if [ -n "${CURRENT_CRED_URL}" ] && [ "${CURRENT_CRED_URL}" != "${TARGET_URL}" ]; then
    echo ""
    echo "[${BIN_NAME}] ⚠️  检测到现有凭证指向 ${CURRENT_CRED_URL}，与 prod 目标地址 ${TARGET_URL} 不一致！"
    echo "[${BIN_NAME}] 请执行以下命令重新登录到生产环境："
    echo "      ${BIN_DIR}/${BIN_NAME} login --server=${TARGET_URL}"
  fi
fi

echo "[${BIN_NAME}] Done! Reopen/refresh Antigravity session to pick up changes."
