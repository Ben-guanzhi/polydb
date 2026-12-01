# polydb-web — Web 产品线

> 工作区五层架构中的 **L4 Web 产品线**（`workspace-redesign-and-ai-prompts.md` §2.3）。
> 所有权：`polydb-web`。契约源：`workspace-spec/openapi/`（标注 `owner: polydb-web`）
> 与 `workspace-spec/gen/ts`（TypeScript 生成绑定，CI 强制 tsc 验证）。

## 定位

React/Vite + Monaco 前端，通过 msgpack 控制面与 `polydb-server` 通信。
前端只经 `src/api/` 的契约类型访问数据，不直接依赖任何 driver。

## 独立构建

本目录在 polydb 仓内作为子树维护（`polydb/Makefile` 的 `check-web` / `test-web` /
`lint-web` / `build-web` 入口），可独立校验与构建，不依赖 Go 后端：

```bash
cd web
npm run check   # tsc --noEmit
npm test        # vitest
npm run lint    # eslint
npm run build   # tsc + vite build
```

实测：`tsc --noEmit` 与 `vite build` 均通过（2026-11-30）。

## 契约来源

- `src/api/index.ts`：由 `tools/genprotocol` 从 `polydb/spec/` 生成（POLYDB Protocol Types）。
- 上移后的唯一契约源在 `workspace-spec/`：
  - `openapi.yaml` / `asyncapi.yaml`：Web 专用契约（owner: polydb-web）
  - `gen/ts/spec.ts`：跨语言生成的 TS 绑定（与 Go/Rust 绑定同源于 proto）

迁移期策略：`polydb/spec/` 保留为 shim 两个发布周期，之后本目录的 API 类型
改由 `workspace-spec/gen/ts` 直接生成。

## 拆仓路线

按 §2.3 拆分计划，`polydb/web/` 后续独立为 Web 产品仓，`polydb/go/` 服务层并入 db-dev。
拆分时需同步更新 `polydb/Makefile` 的 web 构建入口与 `go.work` 引用。

2026-12-01 更新：本轮先做**逻辑拆仓**——所有权（`polydb-web`）、依赖方向
（只经 `spec/` 生成产物）、独立构建入口均已在本目录与 `polydb/SPLIT-BOUNDARY.md` 固化。
物理拆仓的阻塞条件（目标仓不存在、genprotocol 四门禁跨仓失效、不可逆）与迁移清单
见 `polydb/SPLIT-BOUNDARY.md` §四/§五。
