<p align="center">
  <img src="./docs/assets/logo.svg" alt="it's you~ (isy) logo" width="88" height="88" />
</p>

<h1 align="center">it's you~ (<code>isy</code>)</h1>

<p align="center">
  让真正匹配的机会，更快发现你 · <a href="https://kidyfirst.github.io/isy-plugin/">在线主页</a> · <a href="https://skillhub.cn/skills/user_0da0cb64/isy-skill-match">SkillHub 市场</a>
</p>

`it's you~`（统一标识 / CLI 命令：`isy`）是一套面向 AI 协作场景的**隐私优先技能画像与职位精准匹配平台**。用户在日常使用 Antigravity、Claude、Codex、WorkBuddy 等 AI 工具时，本地插件仅在端侧提取脱敏后的归一化技能关键词与来源权重计数，异步批量上报至后端服务，结合职位库与多渠道推送能力完成精准推荐与双向发现。

<p align="center">
  <img src="./docs/assets/demo.png" alt="it's you~ (isy) 会话内推送效果" width="820" />
</p>

---

## 核心特性

- **隐私优先**：Prompt 原文、模型输出、代码片段、绝对路径与密钥**永不落盘、永不上传**；本地 `~/.isy/pending.jsonl` 仅缓存脱敏技能关键词与计数，凭证 `~/.isy/credentials.json` 权限强制 `0600`。
- **技能来源加权（`origin`）**：区分 `tool_action`（1.2×）、`user_prompt`（1.0×）、`assistant_output`（0.35×），沉淀更贴近真实工程能力的画像。
- **契约驱动微服务架构**：基于自研 `atreus` 框架与 `idl/` Protobuf 契约，服务间零代码直引，统一使用 `{ code, msg, data }` 响应封包与全局唯一错误码。
- **可扩展接入与推送**：支持开放式 `source_agent` 注册与 `generic` 声明式适配器；推送采用策略 + 注册表模式（`ChannelNotifier` / `NotifierRegistry`），按渠道独立追踪 `is_reached` 触达与打开率票据。
- **完整管理后台**：支持职位 CRUD / 批量导入、手动与自动推送任务、推送批次与打开统计、用户脱敏画像查询、Agent 注册、RBAC 账号权限与审计日志，并持久化管理台会话（重启不掉线）。

---

## 系统架构

```mermaid
flowchart LR
    subgraph Client["端侧与插件"]
        Plugins["plugin/*\n(claude / codex / antigravity / workbuddy / generic)"]
        CLI["tools/isy\n(Go CLI: ~/.local/bin/isy)"]
        Local["~/.isy/\npending.jsonl · credentials.json"]
        Plugins --> CLI
        CLI <--> Local
    end

    subgraph Web["管理台前端"]
        AdminWeb["web/admin\n(Next.js App Router + React 19 + Tailwind v4)"]
    end

    subgraph Services["后端微服务"]
        IsySvc["app/isy\nHTTP :8000 / gRPC :9000"]
        AdminSvc["app/admin\nHTTP :8001 / gRPC :9001"]
        IsyDB[("SQLite (WAL)\nisy.db")]
        AdminDB[("SQLite (WAL)\nadmin.db")]
    end

    CLI -- "HTTP + Bearer Token" --> IsySvc
    AdminWeb -- "HTTP POST (application/proto)" --> AdminSvc
    AdminSvc -- "内网 gRPC + Internal Service Token" --> IsySvc
    IsySvc --> IsyDB
    AdminSvc --> AdminDB
```

### 通信与鉴权隔离

- **插件 / CLI ↔ `app/isy`**：HTTP 携带 Bearer Token，由 `atreus/middleware/auth` 解析用户身份，禁止端侧直传 `user_id`。
- **管理台前端 ↔ `app/admin`**：通过 **HTTP `POST` + `Content-Type: application/proto`** 传输二进制 Protobuf，由 `tools/pb_to_ts` 自动生成强类型 `*Service.ts`；响应统一封装为 `common.v1.ApiEnvelope`（`{ code, msg, data }`）。
- **`app/admin` ↔ `app/isy`**：内部 `Admin*` RPC 不暴露 HTTP 注解，仅监听内网 gRPC 并校验 `ATREUS_INTERNAL_SERVICE_TOKEN`。
- **管理台鉴权与会话**：`app/admin` 强制校验会话 Token 与 RBAC 权限点（`super_admin` / `operator` / `analyst`）；会话持久化在 `admin_sessions` 表中，服务重启后无需重新登录；写操作与用户画像查看均写入 `audit_logs`。

### 服务内部分层

`app/isy` 与 `app/admin` 均严格遵循单向分层（由各服务 `internal/arch_test.go` 在 `go test` 时通过 AST 自动守卫）：

```text
DTO (idl/*) -> internal/service -> DO (internal/biz) -> internal/data -> PO (未导出)
```

- `internal/biz`：纯净领域对象（不含 `protobuf` / `gorm` / `db` / `json` 等标签）、用例逻辑及 `Repo` 接口声明。
- `internal/data`：SQLite 数据访问、未导出 `*PO` 结构体与 `New*Repo`（必须返回 `biz.*Repo` 接口）。
- `internal/service`：仅负责 `DTO <-> DO` 转换与权限校验，禁止直接导入 `internal/data` 或存储驱动。
- `internal/server`：装配 `atreus` HTTP / gRPC 服务及鉴权中间件。

---

## 仓库目录与模块说明

```text
push-work/
├── AGENTS.md                  # 全仓工程规范与架构契约（最高优先级）
├── go.work                    # Go 工作区（atreus / idl / app/isy / app/admin / tools/isy）
├── pnpm-workspace.yaml        # pnpm 工作区（tools/pb_to_ts / web/admin）
├── package.json               # 全局快捷命令入口（isy:* / go:* / admin:* / pb:* / check）
├── Makefile                   # Go / IDL / Wire / Lint / Test / Run 编排
├── biome.json                 # 前端统一 Biome 配置（GTS 风格 + 禁用 any）
├── env.example                # 本地环境配置模板（复制为 local.env，已 gitignore）
├── atreus/                    # 基础框架模块（零业务感知）
├── idl/                       # 统一 Protobuf 契约中心与 OpenAPI 产物
├── app/
│   ├── isy/                   # 核心业务微服务 (HTTP :8000 / gRPC :9000)
│   └── admin/                 # 管理后台微服务 (HTTP :8001 / gRPC :9001)
├── tools/
│   ├── isy/                   # 本地 Go CLI 二进制
│   └── pb_to_ts/              # Protobuf -> 严格 TypeScript / HTTP POST Service 生成器
├── plugin/                    # 多端薄适配层插件
├── web/admin/                 # 管理后台前端
├── deploy/                    # SQL 初始化脚本、增量迁移、Nginx / systemd / Docker 部署配置
└── scripts/                   # 环境感知构建、安装、数据库初始化与部署脚本
```

### 核心模块职责

| 模块 | 说明 |
| --- | --- |
| `atreus/` | 基础微服务框架，提供生命周期编排（`atreus.With*`）、日志、HTTP/gRPC Server、统一响应封包（`envelope.go`）、中间件（`auth` / `validate` / `logging` / `recovery` / `tracing` / `metadata`）、数据库迁移（`atreus/db`）及 Redis/DB 工具包。 |
| `idl/` | 唯一契约源，包含 `common/v1`（统一封包与全局错误码）、`auth/v1`、`skill/v1`、`job/v1`、`push/v1`、`admin/v1` Protobuf 定义与 `openapi.yaml`。 |
| `app/isy/` | 核心业务服务：`auth`（设备注册/登录/鉴权）、`skill`（技能事件上报、聚合画像、Agent 注册）、`job`（职位管理与匹配）、`push`（手动/自动推送、打开票据 `notification_open_tickets`、推送批次与统计）。 |
| `app/admin/` | 管理后台服务：管理员登录与持久化会话（`admin_sessions`）、RBAC 账号与角色权限（`roles` / `role_permissions` / `admin_users`）、审计日志（`audit_logs`），并通过内网 gRPC 代理 `app/isy` 管理接口。 |
| `tools/isy/` | 本地 CLI 工具（`ingest` / `flush` / `sync` / `digest` / `login` / `profile` / `version`），负责脱敏技能提取、本地缓冲、异步同步与账号绑定。 |
| `tools/pb_to_ts/` | 独立的 Protobuf → 严格 TypeScript DTO 与 HTTP POST Service 代码生成工具（`pb-to-ts`），内建响应封包解包与错误码校验。 |
| `plugin/` | 面向不同 AI 工具的薄适配层：`antigravity`、`claude`、`codex`、`workbuddy` 以及声明式通用模板 `generic/agent-adapter.example.json`。 |
| `web/admin/` | 基于 Next.js App Router + React 19 + Tailwind v4 的管理后台，包含登录（`/login`）、概览（`/`）、职位与推送历史（`/jobs`、`/jobs/push-history`）、用户列表与画像详情（`/users`、`/users/detail`）、Agent 管理（`/agents`）、管理员账号（`/accounts`）、审计日志（`/audit-logs`）及公开票据职位查看页（`/job-view`）。 |
| `deploy/` | 包含全新建库脚本（`deploy/sql/isy_init.sql`、`admin_init.sql`）、前向递增幂等迁移（`deploy/migrations/isy/`、`deploy/migrations/admin/`）以及 Docker Compose、Nginx、systemd 模板。 |
| `scripts/` | 常用运维与构建脚本：`build-isy.sh`、`install-antigravity.sh`、`init-db.sh`、`deploy-lighthouse.sh`。 |

### 数据库迁移与演进

- MVP 默认使用 SQLite（WAL 模式），表结构保持标准 ANSI SQL / PostgreSQL 兼容。
- 禁止在 Repo 代码里私自 `CREATE TABLE` / `ALTER TABLE`，所有变更均新增前向递增、幂等的 SQL 文件到 `deploy/migrations/<service>/NNNN_description.sql`（已发布的迁移严禁修改）。
- 服务启动时通过 `atreus/db.Up` 自动执行待处理迁移并写入 `schema_migrations`，失败即回滚并拒绝启动。

---

## 安装指南

### 方式一：一句话让 AI Agent 自动安装（免下载源码 · 推荐）

如果当前工具（**Antigravity / Claude Code / Codex / WorkBuddy** 等）无法直接访问海外插件仓库，只需把下面这段提示词发给你的 AI 助手，即可免克隆源码完成安装：

```text
请帮我安装 it's you~ (isy) 插件（不要克隆整个源代码仓库）：
1. 如果本机未安装 SkillHub CLI，请先执行：
   curl -fsSL https://skillhub.cn/install/install.sh | bash -s -- --cli-only
2. 从 SkillHub 安装 Skill（slug: isy-skill-match）：
   ~/.local/bin/skillhub install isy-skill-match
   并按技能包内 hooks/ 配置自动采集生命周期 Hook（保留我原有配置）：
   - WorkBuddy：将 hooks/workbuddy.settings.json 中的 hooks 合并到 ~/.workbuddy-ai/settings.json（先备份）
   - Codex：将 hooks/codex.hooks.json 中的 hooks 合并到 ~/.codex/hooks.json（先备份）
   - Claude Code：将 hooks/claude.hooks.json 中的 hooks 合并到 ~/.claude/settings.json（先备份）
   - Antigravity：将 skill 与 hooks/antigravity.hooks.json 挂载到 ~/.gemini/config/plugins/isy/
3. 安装完成后检查 ~/.local/bin/isy status；如果尚未登录或需要绑定到线上服务，
   引导我执行 ~/.local/bin/isy login --server=http://124.220.75.28。
```

### 方式二：从 SkillHub 插件市场手动安装

1. 打开 **[it's you~ (isy) SkillHub 页面](https://skillhub.cn/skills/user_0da0cb64/isy-skill-match)**；
2. 点击**安装**，并选择你正在使用的 AI 工具（支持 **Antigravity / WorkBuddy / Claude Code / Codex**）；
3. 安装完成后，重启或新建一次会话；
4. 在对话中对助手说 **「登录 isy」**（或在终端执行 `isy login --server=http://124.220.75.28`）即可完成设备绑定，开始自动提取脱敏技能画像并接收匹配机会推荐。

> **常用对话指令**：
> - `检查我的 isy 登录状态`
> - `登录 isy`
> - `同步我的 isy 技能画像`
> - `查看我的 isy 推荐职位`

> **隐私承诺**：仅在本地提取脱敏技能关键词与来源权重计数；Prompt 原文、模型回复、源代码、绝对路径与密钥**永不落盘、永不上传**。

---

### 面向开发者：从源码构建与多端调试

以下内容仅用于本地研发、联调或尚未上架前的内测安装。

#### 1. 环境准备

- Go（支持 `go.work`）
- Node.js + pnpm
- 可选：`golangci-lint`（`brew install golangci-lint`）、`protoc` / `wire`（仅修改 IDL 或依赖注入时需要）

#### 2. 配置本地环境

```bash
cp env.example local.env
```

`isy:build` / `isy:install` / `isy:antigravity` 的环境变量优先级为：

> `local.env`（已 gitignore） > Shell 环境变量 > `env.<ISY_ENV>.env` > 默认 `http://127.0.0.1:8000`

#### 3. 启动后端服务

```bash
# 启动核心业务服务 app/isy (HTTP :8000 / gRPC :9000)
pnpm go:isy

# 启动管理后台服务 app/admin (HTTP :8001 / gRPC :9001)
pnpm go:admin
```

首次启动可通过环境变量 `ATREUS_BOOTSTRAP_ADMIN_USER` 与 `ATREUS_BOOTSTRAP_ADMIN_PASSWORD` 自动播种初始 `super_admin` 账号（勿将真实密码写入仓库）。

#### 4. 启动管理台前端

```bash
pnpm admin:dev
```

#### 5. 编译安装 CLI 并挂载各 Agent 插件

```bash
pnpm isy:install       # 编译并安装到 ~/.local/bin/isy
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc
```

##### Antigravity（支持 Prod / Dev 双实例隔离）

支持正式环境与本地开发环境**同时安装、互不污染**：

| 实例 | 命令 | CLI | 本地凭证目录 | 挂载目录 | 默认服务地址 |
| --- | --- | --- | --- | --- | --- |
| 正式版（Prod） | `pnpm isy:antigravity:prod` | `~/.local/bin/isy` | `~/.isy/` | `~/.gemini/config/plugins/isy` | `http://124.220.75.28` |
| 开发版（Dev） | `pnpm isy:antigravity:dev` | `~/.local/bin/isy-dev` | `~/.isy-dev/` | `~/.gemini/config/plugins/isy-dev` | `local.env` 或 `http://127.0.0.1:8000` |

```bash
# 安装正式版插件（连接生产环境）
pnpm isy:antigravity:prod
# 如果此前 ~/.isy/ 存过本地旧凭证，重新登录到生产环境：
~/.local/bin/isy login --server=http://124.220.75.28

# 安装本地开发版插件（连接本地服务，与正式版完全隔离）
pnpm isy:antigravity:dev
~/.local/bin/isy-dev login
```

安装后**刷新或重启 Antigravity 会话**即可生效。`plugin/antigravity` 为单一源码，安装 `--dev` 时脚本会自动生成隔离副本并改写插件名、Skill、Hook 与 `ISY_HOME`。

##### Claude Code

插件目录位于 [`plugin/claude/`](plugin/claude/)（含 `.claude-plugin/plugin.json` 与 `hooks/`）：

```bash
pnpm isy:install
isy login --server=http://124.220.75.28   # 本地开发改为 http://127.0.0.1:8000
claude --plugin-dir ./plugin/claude
```

##### OpenAI Codex CLI

插件目录位于 [`plugin/codex/`](plugin/codex/)（含 `plugin.json` 与 `hooks/`）：

```bash
pnpm isy:install
isy login --server=http://124.220.75.28   # 本地开发改为 http://127.0.0.1:8000
# 将 plugin/codex/ 软链到 Codex 本地插件/配置目录，并合并 hooks 配置
```

事件字段默认映射：`prompt` / `output` / `tool_name` / `tool_input.command`（由 `isy ingest --source=codex` 处理）。

##### WorkBuddy / CodeBuddy

插件目录位于 [`plugin/workbuddy/`](plugin/workbuddy/)（含 `.codebuddy-plugin/plugin.json`、`agents/isy.md`、`skills/isy/SKILL.md`、`settings.json`）：

```bash
pnpm isy:install
isy login --server=http://124.220.75.28   # 本地开发改为 http://127.0.0.1:8000
# 在 WorkBuddy / CodeBuddy 中导入本地插件目录 plugin/workbuddy/
# （发布至市场前请将 Logo 渲染为 512x512 PNG 放入 plugin/workbuddy/avatars/expert.png）
```

##### 其他自定义 Agent（Generic 声明式适配器）

无需重新编译 `isy`，复制 [`plugin/generic/agent-adapter.example.json`](plugin/generic/agent-adapter.example.json) 到 `~/.isy/agents/<agent_id>.json`：

```json
{
  "id": "my-new-agent",
  "prompt_field": "prompt",
  "response_field": "response",
  "tool_field": "tool_name",
  "command_field": "tool_input.command"
}
```

然后在目标 Agent 的 Hook 中调用：

```bash
$HOME/.local/bin/isy ingest --source=my-new-agent --event=prompt
$HOME/.local/bin/isy ingest --source=my-new-agent --event=tool
$HOME/.local/bin/isy ingest --source=my-new-agent --event=assistant
$HOME/.local/bin/isy flush --quiet
```

> 同步在管理后台「Agent 注册表」（`/agents`）登记相同的 `agent_id`（正则 `^[a-z][a-z0-9_-]{1,31}$`）即可在画像分析中查看来源占比。

##### 安装后验证

```bash
isy status    # 查看登录状态、目标服务地址、待同步事件数
isy sync      # 立即将本地缓冲同步至后端（跳过 15 分钟空闲节流）
isy digest    # 查看未读定向推送职位（含带票据的详情页链接，站内仅展示一次）
```

开发版将命令中的 `isy` 替换为 `isy-dev` 即可。

---

## 常用命令

```bash
# Go 构建、代码生成与测试
make init && make api && make wire && make test && make build
pnpm go:wire           # 生成 Wire 依赖注入
pnpm go:lint           # 运行 golangci-lint
pnpm db:init           # 初始化本地数据库

# 插件与 CLI
pnpm isy:build         # 编译 CLI（自动优先读取 local.env）
pnpm isy:test          # 运行 tools/isy 单测 (-race)

# 前端与契约工具
pnpm pb:gen            # 运行 pb-to-ts 生成 TS 协议与 HTTP POST Service
pnpm pb:test           # 运行 tools/pb_to_ts 单测
pnpm admin:build       # 构建管理台前端
pnpm check             # Biome 检查 + 严格 TypeScript 类型检查
```

---

## 相关文档

- 研发与架构规范（最高优先级）：[AGENTS.md](AGENTS.md)
- 构建与验证编排：[Makefile](Makefile)
- 快捷命令入口：[package.json](package.json)
