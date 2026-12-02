# polydb-server（服务端产品线）

> 工作区五层架构中的 **L4 服务端产品线**（`workspace-redesign-and-ai-prompts.md` §2.3）。
> 所有权：`polydb-server`。契约源：`workspace-spec/migrated/`（L0 仓唯一真相源；`polydb/spec` shim 已于 2026-12-02 删除）。

## 定位

Go 实现：HTTP + WebSocket 服务端（`polydb-server`）、TUI（`polydb-tui`）、
MCP 只读工具（`polydb-mcp`）。通过 msgpack 控制面对 Web 前端提供数据，
与 Rust 实现共享 `workspace-spec/migrated/` 契约并接受 `test/contract/` 双端对拍（支持本地双后端与跨仓 HTTP 端点两种模式）。

## 独立构建

```bash
go build ./...
go test ./...
```

实测：18 包全绿（2026-12-01）。

## 拆分边界

按 §2.3，本产品线后续从 polydb 单仓独立。本轮先做逻辑拆仓（所有权、依赖方向、
独立构建入口），物理拆仓的阻塞条件与迁移清单见 `../SPLIT-BOUNDARY.md`。
本目录**不感知** Web 构建产物（无 `go:embed`、无 `web/dist` 引用）——这是拆分可行性的关键证据。
