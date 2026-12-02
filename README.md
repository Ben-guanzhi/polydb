# polydb

<img src="assets/icon.png" width="96" alt="Polydb">


**poly**（多）+ **db**（数据库）——多库、多前端、多语言的数据库客户端。

polydb 是原单仓多产品线体系的聚合根：核心是 Rust 与 Go 双后端 + 共享契约，
Web / TUI / GUI 前端共用同一套契约；自 2026-12-02 起已按 `workspace-redesign §2.3`
逻辑拆分为三条独立产品线（见 [../REDESIGN-GAP-ANALYSIS-2026-12-01.md](../REDESIGN-GAP-ANALYSIS-2026-12-01.md) §0d）：

- `polydb-web`（`@polydb/web`，React/Vite + TS + Monaco）：Web 产品线，独立仓，由本仓的 `web/` 拆分产物推送。
- `polydb-server`（`github.com/polydb/polydb` 的 go/ 子树）：Go 服务端产品线，独立仓，由本仓的 `go/` 拆分产物推送。
- `polydb-gui`（Rust + GPUI）：桌面 GUI 产品线，仍在本仓 `rust/` 内维护。

三条产品线共用 L0 契约仓 `workspace-spec/migrated/`（唯一契约源）。
`polydb/spec` shim 已于 2026-12-02 删除（两个发布周期 + 工程切换全部完成后，见
[SHIM-MIGRATION-CONDITIONS.md](./SHIM-MIGRATION-CONDITIONS.md)）——genprotocol 通过
`POLYDB_SPEC_ROOT` 指向契约根，三语言向量测试同样从该契约根读取共享向量。

## 铁律

详见 [AGENTS.md](./agents.md)（唯一规则源）。核心约束：

1. 前端只经 `app-core`（进程内）或 `transport`（网络）访问数据，**不 import 任何 driver**。
2. driver 层无 UI 假设，`core` / `protocol` 无 IO。
3. 数据面禁用 JSON：REST 用 MessagePack，WebSocket 用 MessagePack（大结果集 Arrow 为预留扩展），控制面/元数据用 msgpack。
4. 密码不落库：连接参数只存 `password_ref`，明文只经 keyring（M8）。
5. Rust 与 Go 双实现，`workspace-spec/migrated/`（L0 契约仓）是唯一真相源；契约测试通过后才允许合并。

## 目录结构（聚合根；拆分后 web/go 已独立为产品仓）

```
polydb/（聚合根）
├── rust/          # Rust workspace（workspace: polydb）—— polydb-gui 产品线（桌面 GUI）
│   ├── crates/    # protocol / core / db-core / db-<name> / storage / app-core / transport / server / ui-*
│   └── apps/      # polydb-gui（GPUI；server 二进制在 crates/server 内）
├── go/            # Go module github.com/polydb/polydb—— polydb-server 产品线（服务端）；拆分后独立为 polydb-server 仓
│   ├── cmd/       # polydb-server / polydb-tui / polydb-cli
│   ├── pkg/       # protocol / core / dbcore / db<name> / storage / appcore / transport / server / keyring / sshtunnel
│   └── internal/tui/
├── web/           # React 前端（Vite + TS + Monaco）—— polydb-web 产品线的拆分来源，已独立为 polydb-web 仓
├── test/contract/ # 双后端对拍契约测试
├── docs/          # 各模块说明（drivers / frontends / docker / ssh-tunnel / keyring）
└── SHIM-MIGRATION-CONDITIONS.md  # shim 迁移记录（已于 2026-12-02 完成删除）

# 契约源在 workspace-spec/migrated/（L0 仓，不在本仓）：
#   genprotocol 经 POLYDB_SPEC_ROOT 指向它；三语言向量测试同样从该契约根读取。
```

## 产品线拆分说明（2026-12-02）

按 `workspace-redesign-and-ai-prompts.md` §2.3 的收敛目标，`web/` 与 `go/` 已逻辑拆分为两条独立产品线（见 [SPLIT-BOUNDARY.md](./SPLIT-BOUNDARY.md)、[SPLIT-RUNBOOK.md](./SPLIT-RUNBOOK.md)）：

- `polydb-web`：React/Vite 前端，独立仓（React+TS+Monaco，经 msgpack 控制面连服务端），已建仓、推送 split 分支并打 v0.1.0，含独立 CI。
- `polydb-server`：Go 服务端（HTTP+WS+MCP），独立仓，已建仓、推送 split 分支并打 v0.1.0，含独立 CI。
- 本仓保留 `rust/`（polydb-gui 产品线），作为聚合根；契约源已上移至 `workspace-spec/migrated/`，本仓 `spec/` shim 已删除。

拆分前已做：split 分支重建、独立构建验证、新仓 CI 配置、git bundle 备份可恢复验证。
物理拆仓的完整前置条件与迁移步骤见 `SPLIT-BOUNDARY.md` §五、`SHIM-MIGRATION-CONDITIONS.md`。


## 快速开始

前置依赖：Rust（stable，含 protoc 若用 sqlx 生成）、Go 1.25+、Node 20+。

```bash
# Rust 后端（本地，默认 127.0.0.1:8080，POLYDB_ADDR 覆盖）
cd rust && cargo build -p polydb-server && cargo run -p polydb-server

# Go 后端（Web 服务端，默认 127.0.0.1:8080，POLYDB_ADDR 覆盖）
cd go && go run ./cmd/polydb-server

# Web 前端
cd web && npm install && npm run dev
# Vite 代理 /api 与 /ws → POLYDB_SERVER_URL || http://127.0.0.1:8080

# TUI（本机直连 app-core）
cd go && go run ./cmd/polydb-tui

# TUI 远程模式（连 polydb-server 的 REST 接口）
cd go && go run ./cmd/polydb-tui -server http://127.0.0.1:8080

# GUI（Rust + GPUI，进程内 app-core）
cd rust && cargo run -p polydb-gui

# CLI（本地 SQLite 最小查询器，非交互）
cd go && go run ./cmd/polydb-cli -db test.db -e "SELECT 1 AS x"
printf 'SELECT 42 AS answer' | go run ./cmd/polydb-cli -db :memory:

# 契约测试
cd test/contract && go test -count=1 ./...
# Rust 后端需要先 `cargo build -p polydb-server`
```

## 里程碑进度

| 里程碑 | 内容 | 状态 |
|---|---|---|
| M0 | 定义 spec/，生成 Rust/Go/TS 协议代码 | ✓ |
| M1 | Rust app-core + LocalTransport + GPUI 跑通（GUI 作为原型沉淀，功能重心在 Web） | ✓ |
| M2 | Go app-core + HTTP server，契约测试通过 | ✓ |
| M3 | Web 前端接 Go 后端 | ✓ |
| M4 | Go TUI（bubbletea） | ✓ |
| M5 | MySQL / MSSQL / Oracle 双实现 + Rust PG 补齐 | ✓ |
| M6 | Redis（KvDriver）双实现 + 前端 Redis 模式 | ✓ |
| M7 | 契约测试全覆盖 + CI 双跑 + Docker 发布 | ✓ |
| M8 | SSH 隧道 + keyring 双实现（范围经确认排除 Pub/Sub/Cluster） | ✓ |
| M9 | WebSocket 传输层 + 查询流双实现（Pub/Sub/Cluster 明确留待后续） | ✓ |
| M10 | 服务端 Bearer 鉴权 + 连接级只读（双实现 + 契约测试） | ✓ |
| M11 | 表数据浏览器：服务端分页/排序/过滤（双实现 + Web TableDataView） | ✓ |
| M12 | 变更跟踪编辑流：编辑队列 → Review SQL → 单事务提交 + 影响行数校验 | ✓ |
| M13 | 导出/复制增强：CSV/JSON/NDJSON/Markdown/SQL INSERT/IN 子句 | ✓ |
| M14 | 编辑器工作台增强（查询参数 UI、EXPLAIN 可视化、历史全文搜索——核实既有实现已覆盖） | ✓ |
| M15 | 应用级暗色主题 + 连接分组/颜色（双实现 + Web UI） | ✓ |
| M16 | 结构编辑器 + ER 图（TableStructureEditor / ERDiagram，Web UI） | ✓ |
| M17 | AI 面板 + MCP 工具（AIPanel / polydb-mcp） | ✓ |

后续可选项（含未启用的 Arrow IPC / 大字段旁路）见 [docs/plan-tablepro-parity.md](./docs/plan-tablepro-parity.md)。

## 门禁

```bash
# 协议防漂移（spec ↔ rust ↔ go ↔ ts，新增/变更 spec 后必须跑）
make check-protocol        # 或 cd tools/genprotocol && go run . ts --check && go run . check && go run . ops --check
make gen-ops               # 改 spec/schemas/schemadiff-ops.json 后重新生成 Go/Rust op 表

# Rust
cd rust && cargo fmt --all --check && cargo clippy --workspace --all-targets -- -D warnings && cargo test --workspace

# Go
cd go && gofmt -l ./pkg ./cmd ./internal && \
  go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0 run ./... && \
  go test ./...

# Web
cd web && npm run check && npm run build

# 契约测试（本机实测 ~360s，历史 314–377s：超时须 >6 分钟）
cd test/contract && go test -count=1 -timeout 600s ./...
```

CI 定义在 `.github/workflows/ci.yml`（Rust / Go / Web / contract 四 job，Postgres/MySQL/Redis/MSSQL/Oracle 起容器真跑；MSSQL 用 `mssql/server:2022`，Oracle 用 `gvenzl/oracle-free:23-slim`）。

## 关键设计

- **能力分层驱动抽象**（AGENTS.md §4）：`DatabaseDriver` 基础层 + `SqlDriver` / `KvDriver` 特化层；Rust 用 `Arc<dyn SqlDriver>` / `Arc<dyn KvDriver>`（trait object）动态分派。
- **编码格式**（[spec/encoding.md](./spec/encoding.md)）：控制面/元数据/WS 全部 MessagePack；JSON 仅作调试与握手 fallback；Arrow 用于大结果集流式传输（**预留扩展，未实现**，当前数据面一律 MessagePack）。
- **存储层**：本地 SQLite + WAL，当前单表 `connections`（`password_ref` + `ssh_tunnel` JSON 列）；密码只存 `password_ref`，实际值经 keyring —— Rust 与 Go 默认都是本地加密文件后端，Go 额外支持全系统凭据管理器。
- **数据面/控制面分离**：控制面走 HTTP REST（`/api/...`），查询走 HTTP（同步）或 WebSocket（`/ws`，流式与取消）。
- **错误结构统一**：`{code, message, detail, retryable, cause}`，错误码 `POLYDB_ERR_*`。

## 文档

- [AGENTS.md](./agents.md) — 项目规则源（架构、铁律、命名、命令）
- [docs/drivers.md](./docs/drivers.md) — 驱动矩阵与实现约定
- [docs/frontends.md](./docs/frontends.md) — Web / TUI / GUI 前端
- [docs/docker.md](./docs/docker.md) — Docker 发布与运行
- [docs/ssh-tunnel.md](./docs/ssh-tunnel.md) — SSH 隧道配置
- [docs/keyring.md](./docs/keyring.md) — 密钥环（密码存储）
- [spec/](./spec) — 契约唯一真相源

## 环境变量

前缀 `POLYDB_*`：`POLYDB_ADDR`（监听）、`POLYDB_DATA_DIR`（数据目录）、`POLYDB_MASTER_PASSWORD`（keyring 主密码）、`POLYDB_KEYRING`（`file` | `os`）、`POLYDB_SERVER_URL`（Web 代理目标）、`POLYDB_TEST_PG/MYSQL/MSSQL/ORACLE/REDIS`（契约测试 DSN）。

## License

[MIT](./LICENSE) — Copyright (c) 2026 polydb contributors.

## 整合状态（2026-10-23）

按 [../WORKSPACE.md](../WORKSPACE.md) 的「共享内核 + 多前端」方案，polydb 已是 `dbcore`
的正式消费者（`go/pkg/dbcore/bridge` 再导出 + 契约测试 7/7），在本轮中作为**契约基线**保留。
后续动作：Go 侧逐步去掉 `protocol.*` 依赖，并让 `pkg/dbcore` 的方言文本改由
`dbcore/sqltext` 提供；Rust 侧不在本轮范围。

