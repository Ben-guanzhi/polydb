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

届时可安全执行：
- `git subtree split --prefix=web -b polydb-web` → 推送到 `polydb-web` 仓
- `git subtree split --prefix=go -b polydb-server` → 推送到 `polydb-server` 仓
- 原仓保留 `rust/` + `spec/` shim 指针，README 改为聚合说明

## 六、回滚

本轮只新增本文件 + 各产品线 README 的所有权说明，不改任何代码、路径或 git 历史。
回滚即删除本文件与对应 README 段落。
