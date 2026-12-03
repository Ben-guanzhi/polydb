# 从 polydb/spec 上移的契约（分类与归属）

> 迁移策略（§3.3 第 5 步）：**非破坏式上移**。本目录是契约的权威副本；
> `polydb/spec/` 保留原文件（polydb 的 `genprotocol` 四门禁仍以本地 spec 为准），
> 只新增 `README.md` 指向此处。两个发布周期后删除 `polydb/spec/`，
> 届时把 `genprotocol` 的输入改为 workspace-spec。

## 分类盘点（§3.3 第 1 步）

| 类别 | 文件 | 归属 | 处置 |
| --- | --- | --- | --- |
| a) 内核已有等价物 | `schemas/error.json`、`schemas/query.json`、`schemas/connection.json`、`schemas/schemadiff-ops.json` | 全局 / dbcore | 与 dbcore 公开契约去重；字段语义对齐 `capability.proto` / `grid.proto`；保留 polydb DTO 外壳 |
| b) Rust 方言层私有契约（评估升格） | `vectors/zero-row-guard.json`、`behavior.md`（分页/取消/超时/重连/§14–15 diff/DDL）、`encoding.md`、`arrow/result_set.json` | 全局 | **升格为通用契约**：跨语言一致性用例已纳入 `conformance/`；Rust 方言实现只能依赖生成产物 |
| c) Web 专用契约 | `openapi.yaml`、`asyncapi.yaml`、`schemas/ws.json`、`schemas/driver-broker.json` | `polydb-web` | 保留并标注 owner；Web 线拆仓后由 Web 产品维护 |
| 混合（多产品共用） | `schemas/common.json`、`schemas/metadata.json`、`schemas/redis.json`、`schemas/transaction.json`、`zero-row-guard.md` | 全局 / 多宿主 | 保留在全局区，由各宿主按需生成绑定 |

## 哈希锁定

`MANIFEST.json` 记录每个文件的 SHA-256，`polydb/spec/README.md` 的指针含同一份哈希。
CI 校验：任意一侧改动而另一侧未同步 → 红灯。运行：

```bash
node scripts/check-spec-sync.mjs
```

## 生成链

本目录契约与 `../proto/*.proto` 一起作为 L0 输入：
- Go/Rust/TS 绑定由 `scripts/gen-bindings.mjs` 生成到 `../gen/`（版本绑定 spec commit）；
- 一致性用例由 `../conformance/` 驱动，Go 直连 dbcore 与 Rust 生成绑定逐字节对拍。
