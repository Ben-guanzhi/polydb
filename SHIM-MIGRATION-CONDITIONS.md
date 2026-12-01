# polydb/spec shim 迁移条件（2026-12-01 核查）

> 对应 `workspace-redesign-and-ai-prompts.md` §3.3：「`polydb/spec` 保留为 shim，两个发布周期后删除」。
> 本轮结论：**不删**。内容面已就绪，治理面与工程面均未就绪；强删会打红 4 类门禁。

## 一、当前状态

- `polydb/spec/` 共 18 文件 = 17 份契约 + `README.md`（指针 shim）。
- `README.md:3-4`：两个发布周期内保留原契约以满足 genprotocol 四门禁，权威副本已上移到
  `workspace-spec/migrated/`；`:10-12`：两周期后删目录、genprotocol 输入改指 workspace-spec。
- 17 份契约 SHA-256 三方核对（migrated 实算 / polydb 实算 / MANIFEST 记录）：**MISMATCH 0**。
  `check-spec-sync.mjs` 实测 17/17 字节一致。**内容面完全就绪。**

## 二、为什么现在不能删（4 类确定性红灯）

### 1. 治理面：「两个发布周期」无证据

| 仓 | tag 状态 | 结论 |
|---|---|---|
| `polydb` | `git tag -l` **为空** | 无发布周期 |
| `workspace-spec` | 仅 `v0.1.0`（2026-11-28 20:01），此后 23 次提交 0 新 tag | 不满足两个周期 |
| shim 存续 | `dced36e` 引入于 2026-12-01 07:28，约 12 小时 | 远未到期 |

强删违反 shim README 自定约束与 `SPLIT-BOUNDARY.md:63`。

### 2. 工程面：genprotocol 硬编码 `spec/`

| 命令 | 读入路径 | 证据 |
|---|---|---|
| 根定位 | 向上找 `spec/schemas/common.json`，找不到即 fatal | `tools/genprotocol/main.go:19,55-68` |
| 默认 `-spec` | `filepath.Join(repo,"spec")`，五命令共用 | `main.go:21`、分发 `:39-48` |
| `ts` | `LoadSpec(specDir)` 读 9 个 schema + asyncapi.yaml | `main.go:39-40,78-106`、`specload.go:31-52` |
| `check` | 同上 + dispatch 内联 | `main.go:41-42,108-131` |
| `ops` | `specDir/schemas/schemadiff-ops.json` | `main.go:45-46`、`gen_ops.go:194-206` |
| `dispatch` | **硬编码** `repo/spec/schemas/common.json`（不走 `-spec`） | `main.go:43-44,133-141`、`dispatch.go:362` |
| `docs` | 把 `spec/` 计入权威文档树扫描 | `main.go:47-48`、`docs.go:107-118` |

CI 门禁：`polydb/.github/workflows/ci.yml:103-104`、`Makefile:16-20`。

### 3. 测试面：3 处直接读 shim 内向量

- `go/pkg/changes/zero_row_guard_test.go:5,26`
- `web/src/lib/zeroRowGuard.test.ts:24`
- `rust/crates/ui-gui/src/changes.rs:823-828`

均读 `spec/vectors/zero-row-guard.json`，删目录即红。

### 4. CI 面：同步门禁跨仓依赖

`workspace-spec/scripts/check-spec-sync.mjs:18-22` 会对 17 文件报 `MISSING in polydb/spec`；
`workspace-spec/.github/workflows/spec-gates.yml:25-36,64-71` 为同步门禁专门 checkout polydb。
删 shim 必须同步改造两侧 CI。

### 5. 语义面：两套契约模型未收敛

- `polydb/web/src/api/index.ts:1-2` 由本地 `spec/` 生成，导出 polydb 领域类型（19,980 字符）；
  `workspace-spec/gen/ts/spec.ts` 由 proto commit `212b9c2` 生成，导出 Capability/CatalogSnapshot
  等**另一套模型**（4,282 字符）；两者 SHA-256 不同。
- Go（`go/pkg/protocol/doc.go:1`）与 Rust（`rust/crates/protocol/src/lib.rs:3`「手工维护、非代码生成」）
  同样未消费 workspace-spec/gen 产物。

即使把 `-spec` 指向 `migrated/`，也只是维持现状，并未兑现 `web/README.md:32,35` 的 `gen/ts` 方案。

## 三、最小迁移路径（按顺序执行）

1. **补发布周期**：在 workspace-spec 或 polydb 真实打出覆盖 shim 存续期的两个 tag
   （如 `v0.2.0`/`v0.3.0`），否则违反自定约束。
2. **解耦路径硬编码**：改 `main.go:19,21,55-68`——根标记改由 `.git`/`go.mod` 定位，
   `-spec` 默认改指 `workspace-spec/migrated`（保留 `--spec` 覆盖做过渡）；同步改 `dispatch.go:362`。
3. **迁移 3 处向量读取**到 `workspace-spec/migrated/vectors/zero-row-guard.json`。
4. **改造门禁**：`check-spec-sync.mjs` 从「两侧字节比对」改为「MANIFEST 自校验」；
   移除 `spec-gates.yml:25-36,64-71` 的 polydb checkout/Gate 2；
   `ci.yml:103-104` 改为对 workspace-spec 输入跑四门禁。
5. **同步文档**：删除/改写 shim README，更新 `AGENTS.md:43/85/251/280/520`、
   `go/README.md:4`、`web/README.md:29-35`、`SPLIT-BOUNDARY.md:63-72`。
6. **全绿后删目录**：跑四门禁 + 17 契约哈希 + 三语言 vector 测试，再执行删除。
7. **（可选，更大工程）**若目标包含 `gen/ts` 方案，还需把 `migrated/` 的 17 契约与
   proto 派生的 `gen/*` 模型收敛为同一套类型——这是独立于「删 shim」的工作。

## 四、回滚与风险

- 本轮**未删除任何文件、未改任何代码**，只新增本文档。回滚即删除本文档。
- 后续执行步骤 2–6 时每步独立提交，任一步失败可回退到上一步，不触及契约内容本身。
- 唯一不可逆点是步骤 6 的 `rm -rf spec/`，必须在前 5 步全绿且 tag 齐备后执行。

## 五、当前门禁实测（2026-12-01）

| 门禁 | 结果 |
|---|---|
| 17 契约 SHA-256 三方核对 | ✅ MISMATCH 0 |
| `check-spec-sync.mjs` | ✅ 17/17 字节一致 |
| `genprotocol dispatch` | ✅ OK |
| `genprotocol check` | ✅ OK（69 spec types vs rust + go） |
| `genprotocol ops --check` | ✅ OK（9 ops） |
| `genprotocol docs` | ✅ OK（152 POLYDB_* refs） |
| `genprotocol ts --check` | ⚠️ 基线漂移（`web/src/api/index.ts` stale），本轮未碰 spec/生成文件 |
