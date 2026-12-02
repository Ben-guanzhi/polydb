# polydb 逻辑拆仓边界（2026-12-01）

> 对应 `workspace-redesign-and-ai-prompts.md` §2.3：`polydb/web/` 独立为 Web 产品线、
> `polydb/go/` 服务层进化为独立产品线。
>
> **本轮采用「逻辑拆仓」而非物理拆仓。** 理由与迁移条件见文末。

## 一、三条产品线的所有权

| 产品线 | 目录 | module / 包 | 构建入口 | 所有权 |
|---|---|---|---|---|
| Web 产品线 | `web/` | `@polydb/web` | `npm run check/test/build` | `polydb-web` |
| 服务端产品线 | `go/` | `github.com/polydb/polydb` | `go build ./...` / `go test ./...` | `polydb-server` |
| 桌面 GUI 产品线 | `rust/` | `polydb-gui` | `cargo build --workspace` | `polydb-gui` |

## 二、依赖方向（唯一允许的方向）

```
                    ┌──────────────────┐
                    │  spec/  (L0)     │  ← 唯一契约源
                    │  四门禁不可绕过  │
                    └────────┬─────────┘
                             │ genprotocol
             ┌───────────────┼───────────────┐
             ▼               ▼               ▼
      web/src/api/    go/pkg/protocol/  rust/crates/protocol/
             │               │               │
             ▼               ▼               ▼
      @polydb/web     polydb-server    polydb-gui
       (L4 Web)        (L4 Server)      (L4 Desktop)
```

**硬约束**：
1. 三条产品线都只依赖 `spec/` 的生成产物，彼此之间**没有代码依赖**。
2. Web 通过 msgpack 控制面与 `polydb-server` 通信（网络边界），不 import Go 代码。
3. 服务端不感知 Web 的构建产物（无 `go:embed`、无 `web/dist` 引用）。
4. 任何接口变更仍走 AGENTS.md 铁律 6：先改 spec → 四门禁 → 再改代码。

## 三、独立构建验证（本轮实测）

| 命令 | 结果 |
|---|---|
| `cd web && npm run check`（tsc --noEmit） | ✅ 通过 |
| `cd web && npm test`（vitest） | ✅ 通过 |
| `cd go && go build ./...` | ✅ 通过 |
| `cd go && go test ./...` | ✅ 通过（18 包全绿） |

两条产品线已具备**独立构建能力**——这是物理拆分的前置条件。

## 四、为什么本轮不做物理拆仓

1. **目标仓不存在**：`Ben-guanzhi/polydb-web` / `polydb-server` 均 404，环境无 `gh` CLI，
   无法创建远端仓并推送。
2. **会破坏契约门禁**：AGENTS.md 铁律 6 要求 genprotocol 四门禁在同一仓同时校验
   spec ↔ 三端实现；物理拆开后 `check` / `ops` / `ts --check` / `docs` 跨仓无法执行，
   双实现一致性保障消失。
3. **不可逆**：`git filter-branch` / 子目录拆仓会改写历史；当前工作区未有备份策略。
4. **收益未兑现**：拆仓的唯一实质收益是独立发版，而三条产品线当前共用 spec 契约版本，
   独立发版需要先把 spec 发布化（workspace-spec 已完成，但 polydb 仍读本地 shim）。

## 五、物理拆仓的迁移条件（全部满足后执行）

1. `polydb/spec/` shim 已删除，`genprotocol` 输入改指 `workspace-spec`（两个发布周期后）。
2. 三条产品线各自从 `workspace-spec` 拉取生成产物，不再依赖本地 spec 目录。
3. 目标远端仓已创建，且 CI 已配置从 workspace-spec 生成绑定的步骤。
4. `test/contract/` 双后端对拍改为跨仓 HTTP 契约测试（不依赖同仓 checkout）。
5. 完成一次全量备份并验证可恢复。

### 2026-12-02 已推进的拆仓基础设施（建仓 + CI 基础已落地）

已完成项：
- **建仓**：用 GitHub API 创建 `polydb-web`（repo id 1480137801）与 `polydb-server`（repo id 1480138150）两仓，均为私有。
- **拆分分支**：`git subtree split --prefix=web -b polydb-web-split`（119 文件）、
  `git subtree split --prefix=go -b polydb-server-split`（375 文件），均 force-push 到对应新仓，各打 `v0.1.0` tag。
- **独立 CI**：polydb-web 跑 tsc/lint/test/build；polydb-server 跑 Go 构建测试 + docs 门禁 + 向量 oracle 独立推导。
- **拆仓基础设施**：server-split 引入 `tools/genprotocol`（gen-ops/ts/check/ops/docs）、`tools/oracle`（6 个独立推导脚本）、共享向量语料 `test/schema-*-vectors`；genprotocol `productRoot` 支持无本地 spec 的拆分仓；契约产物通过 `POLYDB_SPEC_ROOT` 指向 `workspace-spec/migrated`；server 的 protocol-gates 为「docs + 向量 oracle」（check/ops 依赖 Rust 产品线产物，保留在聚合根 polydb 仓 CI）。
- **备份**：`git bundle --all` 13.57 MB，clone 验证 HEAD `86cb2ae`、web 119 文件、go 375 文件一致。

未完成项（条件满足后执行）：
- 条件 1：shim 两发布周期后删除（见 `SHIM-MIGRATION-CONDITIONS.md`，需先补发布 tag + 解耦 genprotocol 路径 + 迁移 3 处向量读取 + 改造门禁）。
- 条件 2：三产品线从 workspace-spec 拉取生成产物（依赖条件 1）。
- 条件 3：已满足。
- 条件 4：已满足 — `test/contract` 已支持跨仓 HTTP 端点模式（`POLYDB_GO_BASE` /
  `POLYDB_RUST_BASE` 注入，纯 HTTP 连已部署实例、断言层零改动；端点配置后拨号失败
  `t.Fatalf` 防假绿；本地双后端白盒对拍保留）。CI 落点 `.github/workflows/contract-cross-repo.yml`，
  说明见 `test/contract/README-CROSS-REPO.md`。
- 条件 5：已满足。

届时可安全执行（完整路径见 `SPLIT-RUNBOOK.md`）：
- `git subtree split --prefix=web -b polydb-web`（已推，可在原仓重做或直接使用现分支）→ 推送到 `polydb-web` 仓。
- `git subtree split --prefix=go -b polydb-server`（同上）→ 推送到 `polydb-server` 仓。
- 原仓保留 `rust/` + `spec/` shim 指针，README 改为聚合说明（2026-12-02 已按此完成聚合说明）。
- 最后（不可逆点）按 `SHIM-MIGRATION-CONDITIONS.md` §3 删 shim。
