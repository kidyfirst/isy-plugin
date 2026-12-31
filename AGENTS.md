# it's you~ (`isy`) 工程规范与架构契约

> 本文件是 `push-work` 全仓库最高优先级的研发与 AI Coding Agent 规范，所有新增、修改与重构均须严格遵守。

---

## 1. 命名与仓库拓扑

- **展示名**：`it's you~` ｜ **统一标识 / CLI 命令**：`isy` ｜ **本地配置目录**：`~/.isy/`
- **命名风格**：工具目录用下划线（如 `tools/pb_to_ts`），CLI 命令用中划线（如 `pb-to-ts`）。

```text
push-work/
├── AGENTS.md                  # 全仓规范（本文件）
├── go.work                    # 串联 atreus / idl / app/isy / app/admin / tools/isy
├── pnpm-workspace.yaml        # 串联 tools/pb_to_ts / web/admin
├── package.json               # 全局快捷命令入口（isy:* / go:* / admin:* / pb:* / check）
├── Makefile                   # Go / IDL / Wire / 构建与测试编排
├── biome.json                 # 前端统一 Biome 配置（GTS 风格 + 禁用 any）
├── local.env.example          # 本地环境模板（复制为 local.env，已 gitignore）
├── .husky/pre-commit          # 仅对暂存改动部分执行 lint / typecheck / test
├── atreus/                    # 基础框架模块（复用 go-kratos-template，零业务感知）
├── idl/                       # 统一 Protobuf 契约中心（auth/skill/job/push/admin）
├── app/
│   ├── isy/                   # 核心业务微服务 (HTTP :8000 / gRPC :9000)
│   └── admin/                 # 管理后台微服务 (HTTP :8001 / gRPC :9001)
├── tools/
│   ├── isy/                   # 本地 Go CLI 二进制（ingest/flush/sync/digest/login/profile/version）
│   └── pb_to_ts/              # 独立 Protobuf -> 严格 TS / HTTP POST Service 工具 (pb-to-ts)
├── plugin/                    # 可扩展多端薄适配层（claude/codex/antigravity/workbuddy/generic）
├── web/admin/                 # 管理台前端（Next.js App Router + React 19 + Tailwind v4 + shadcn/ui）
├── deploy/sql/                # 可部署数据库初始化脚本（isy_init.sql / admin_init.sql）
└── scripts/                   # 环境感知构建与 Antigravity 安装脚本
```

---

## 2. 微服务架构与分层铁律（对齐 `go-kratos-template`）

- **服务间零直接引用**：`app/isy` 与 `app/admin` **严禁互相 import Go 代码**，跨服务交互只能通过 `idl/` 定义的 gRPC 契约完成。
- **内部单向分层**：`DTO -> service -> DO -> biz -> DO -> data -> PO`
  - `internal/biz`：纯净 DO，**严禁携带 `protobuf` / `gorm` / `db` / `json` 等传输或存储标签**；声明 `Repo` 与 `Transaction` 接口。
  - `internal/data`：PO **必须未导出**（如 `jobPO`）；`New*Repo` 构造函数**必须返回 `biz.*Repo` 接口**；禁止导入 `internal/service` 或 `idl`。
  - `internal/service`：仅做 `DTO <-> DO` 转换，禁止导入 `internal/data` 或存储驱动。
  - 自动化守卫：每个微服务的 `internal/arch_test.go` 会在 `go test` 时做 AST 检查。
- **数据库演进与 Migration 铁律**：
  - MVP 使用 SQLite（WAL 模式），`deploy/sql/*.sql` 必须保留且保持标准 ANSI SQL / PostgreSQL 兼容；
  - **禁止在 Repo 代码里私自 `CREATE TABLE` / `ALTER TABLE`**；所有表结构与字段变更必须新增**前向递增、幂等、事务化**的迁移脚本至 `deploy/migrations/<service>/NNNN_description.sql`（如 `0002_notification_open_tickets.sql`）；
  - **严禁修改已发布的迁移文件**，严禁在生产迁移中 `DROP TABLE` / `TRUNCATE`；
  - 每次服务启动与部署均通过 `atreus/db.Up` 自动执行待处理迁移并写入 `schema_migrations`，失败立即回滚并拒绝启动，确保生产数据不丢失不异常。
- **Atreus API 约定**：使用 `atreus.With*`、`log.New(log.With*)`、`ahttp.NewServer(ahttp.With*)`、`agrpc.NewServer(agrpc.With*)`。

---

## 3. IDL 与协议契约

- 所有时间字段使用 `google.protobuf.Timestamp`；入参字段声明 `[(validate.rules)...]`；局部更新使用 `google.protobuf.FieldMask`；领域错误定义在 `error_reason.proto`。
- **`source_agent` 禁止写死封闭枚举**：统一使用开放字符串标识（正则 `^[a-z][a-z0-9_-]{1,31}$`），并在 `agent_registry` 表维护。
- **内网管理 RPC 隔离**：`app/isy` 供 `app/admin` 调用的 `Admin*` RPC **不声明 `google.api.http` 注解**，仅监听内网 gRPC 并校验 `ATREUS_INTERNAL_SERVICE_TOKEN`。
- **前后端 Protobuf 通信**：`web/admin` 与 `app/admin` 通过 **HTTP `POST` + `Content-Type: application/proto`** 传递序列化二进制 Protobuf 请求与响应，由 `tools/pb_to_ts`（`pb-to-ts`）自动生成强类型 `*Service.ts`。
- **统一响应体 `{ code, msg, data }` 与全局错误码**：
  - 所有 HTTP 接口响应统一封装为 **`{ code, msg, data }`**（`code = 0` 表示成功、`msg = "success"`、`data` 为原返回对象；二进制 Protobuf 使用 `common.v1.ApiEnvelope`）；
  - 由 `atreus/transport/http/envelope.go`（`EnvelopeResponseEncoder` / `EnvelopeErrorEncoder`）自动封包，前端 `@isy/pb-to-ts` 与插件 CLI `tools/isy/internal/client` 统一解包并按 `code !== 0` 判定异常；
  - 全局唯一错误码定义于 **`idl/common/v1/error_code.proto`**：
    - `0`：`OK`
    - `400 ~ 599`：服务公共错误码（如 `500 INTERNAL_ERROR` 服务崩溃、`502 NO_AUTH` 未认证/凭证失效、`403 FORBIDDEN`、`404 NOT_FOUND`、`503 SERVICE_UNAVAILABLE`）
    - `1001001 ~ 1001999`：`app/isy` 认证模块
    - `1002001 ~ 1002999`：`app/isy` 技能与 Agent 注册模块
    - `1003001 ~ 1003999`：`app/isy` 职位与匹配模块
    - `1004001 ~ 1004999`：`app/isy` 推送与触达模块
    - `2001001 ~ 2001999`：`app/admin` 管理后台认证、RBAC 与审计模块
- **生成文件只读**：严禁手改 `*.pb.go`、`*.pb.validate.go`、`*_http.pb.go`、`*_grpc.pb.go`、`*_errors.pb.go`、`wire_gen.go` 与 `src/generated/`。

---

## 4. 代码规范与工具链

### 4.1 Go（Google Go Style Guide）
- 遵循 **Google Go Style Guide**：导出符号写完整 GoDoc、显式处理错误、接收者一致、保持小接口。
- 提交前必须通过 `gofmt`、`go vet ./...`、`go test -race ./...`（含 `arch_test.go`）。

### 4.2 TypeScript / 前端（Google TypeScript Style Guide + 最新 Biome）
- `web/admin` 与 `tools/pb_to_ts` 统一遵循 **Google TypeScript Style Guide (gts)**，由根目录 `biome.json` 管理 lint、format 与 import 排序。
- **严格静态类型铁律**：开启 `strict: true`、`noImplicitAny: true`、`exactOptionalPropertyTypes: true`、`noUncheckedIndexedAccess: true`；**严禁出现 `any`、`as any`、`@ts-ignore`、`@ts-nocheck`**。

---

## 5. 核心业务设计红线

1. **隐私优先 + 空闲同步**：
   - 原始 Prompt、模型输出、代码片段、绝对路径与密钥**永不落盘、永不上传**；
   - 本地 `~/.isy/pending.jsonl` 仅追加脱敏技能关键词与计数；凭证 `~/.isy/credentials.json` 权限强制 `0600`；
   - 仅在 `SessionStart`、空闲节流（`Stop`）或手动 `isy sync` 时异步批量上报，断网保留增量幂等补传。
2. **技能来源区分（`origin`）**：
   - `tool_action`（1.2×）、`user_prompt`（1.0×）、`assistant_output`（0.35×）。
3. **身份与鉴权三套隔离**：
   - 插件端不可直传 `user_id`，统一携带 Bearer Token 由 `atreus/middleware/auth` 解析；
   - 禁止读取宿主 Agent 私有凭证或 Keychain 获取邮箱；
   - `app/admin` 强制校验 Admin JWT + RBAC 权限点（`super_admin` / `operator` / `analyst`），所有写操作与用户画像读取必须落审计日志。
4. **可扩展插件与推送**：
   - Agent 接入走 `AgentAdapter` + `AdapterRegistry` + 声明式 `generic` 适配器（不写死 3+1）；
   - 推送渠道走 `ChannelNotifier`（策略模式）+ `NotifierRegistry`（注册表模式），MVP 支持 `in_app` 与可扩展第三方渠道，每个渠道在 `notification_deliveries` 中独立记录 `is_reached` 触达标记。
5. **环境配置优先级**：
   - `isy:build` / `isy:install` / `isy:antigravity` 优先级：**`local.env`（最高，已 gitignore） > Shell 环境变量 > `env.<ISY_ENV>.env` > 默认 `http://127.0.0.1:8000`**。
   - **严禁将 `local.env`、密钥、生产密码提交到远端仓库**。
6. **插件面向用户的文案与单源多环境隔离**：
   - `plugin/*/plugin.json` 的 `description` 与 `README.md` 概览面向普通用户，讲**核心能力、隐私保护与精准推荐价值**，不堆砌内部技术实现细节；
   - `plugin/antigravity` 保持**单一源码**，禁止为 `dev` / `prod` 复制两份插件目录；安装脚本 `scripts/install-antigravity.sh --dev` 会在安装时自动按环境改写 `plugin.json`、`hooks.json` 与 `skills/`（包括 skill 目录名、frontmatter `name`、`displayName`、`suggestedPrompts` 及 CLI/`ISY_HOME`）；
   - 新增插件内容（如新 Skill、Hook、命令或配置）时，统一使用标准基名 `isy` 和 `$HOME/.local/bin/isy <subcmd>` 约定，**不要写死绝对路径、环境专属名称或凭证目录**（如 `~/.isy`、`isy-dev`），以确保单源自动隔离转换始终生效。

---

## 6. 常用命令

```bash
# Go 微服务
make init && make api && make wire && make test && make build
pnpm go:wire           # 生成 Wire 依赖注入
pnpm go:isy            # 启动 app/isy (:8000 / :9000)
pnpm go:admin          # 启动 app/admin (:8001 / :9001)

# 插件与 CLI
pnpm isy:build         # 编译 CLI（自动优先读取 local.env）
pnpm isy:install       # 编译并安装到 ~/.local/bin/isy
pnpm isy:antigravity   # 编译安装 + 挂载到 Antigravity + 引导首次登录
pnpm isy:test          # 运行 tools/isy 单测 (-race)

# 前端与契约工具
pnpm pb:gen            # 运行 pb-to-ts 生成 TS 协议与 HTTP POST Service
pnpm pb:test           # 运行 tools/pb_to_ts 单测
pnpm admin:dev         # 启动 web/admin 管理后台
pnpm check             # Biome + 严格 TypeScript 类型检查
```
