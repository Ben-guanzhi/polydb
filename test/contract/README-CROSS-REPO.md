# 契约测试：本地模式 vs 跨仓（端点）模式

polydb 的 `test/contract/` 双后端对拍支持两种运行模式；`client.go` 本就是纯 HTTP 客户端，
所以断言层零改动，只在「后端从哪里来」上分叉。

## 涉及层级

L0（契约门禁不可绕过）+ L4（polydb-server Go 产品线 / polydb-gui Rust 产品线）。

## 两种模式

### 本地模式（默认，同仓白盒对拍）

- **不设** `POLYDB_GO_BASE` / `POLYDB_RUST_BASE` 时进入。
- Go 后端：`httptest.NewServer` 进程内起服务（`backends.go`），可观测 `ProviderHub` 内部状态。
- Rust 后端：`exec` 相对路径 `../../rust/target/debug/polydb-server`（`rustBinary()`），
  需先 `cd rust && cargo build -p polydb-server`。
- provider 进程：`go build github.com/polydb/polydb/cmd/polydb-provider` 现场编译。
- CI 落点：`.github/workflows/ci.yml` 的 contract job（同仓 checkout + 5 个 DB 服务容器）。

### 跨仓（端点）模式（2026-12-02 新增）

- **设置** `POLYDB_GO_BASE` / `POLYDB_RUST_BASE` 任一非空即进入。
- 测试进程**不构建任何后端**，通过 HTTP 连已部署实例（黑盒对拍）。
- 支持只连一个端点（另一个不纳入本轮测试，日志明确说明）。
- CI 落点：`.github/workflows/contract-cross-repo.yml`（`workflow_dispatch` 注入端点）。
- 消除的依赖：Go 端 `replace ../../go` 进程内起服务、Rust 端相对路径二进制、
  provider 源码现场编译、同仓 checkout——满足拆仓条件 4「不依赖同仓 checkout」。

## 纪律红线（端点模式尤其重要）

1. **端点配置后拨号失败必须 `t.Fatalf`，绝不 skip**：`dialExternalBackend` 用 `/api/health`
   （鉴权豁免）探测，10s 内不健康即 fatal。否则会出现「两个端点都没连上、0 后端、
   全部测试假绿」——比不测更糟。
2. **服务缺失⇒跳过只适用于 DB 拨号失败**：凭证错误（401/403）仍按 `net_unavailable.go`
   的 `isAuthFailure` 报错，不静默跳过。端点模式原样保留这些判断。
3. **hub 级白盒断言不进入端点模式**：`provider_config_test.go` 的
   `b.hub.AttachedCountForKey` 依赖进程内对象，仅本地模式可测；它走
   `backendWithProviderConfigFile`（本地分支），不受端点注入影响。
   Rust server 二进制归属 polydb-gui 产品线（聚合根仓），端点模式的 Rust 实例须由该
   产品线的构建流水线产出。
4. **不误杀外部进程**：`TestMain` 在端点模式下不执行 `taskkill`——测试进程没启动外部
   后端，不能按镜像名杀本机进程。
5. **门禁不变**：两种模式的 `go test -count=1 ./...` 都必须作为合并门禁，不通过不允许合并。

## 验证「断言真的在比较」

按 polydb AGENTS §7 纪律：改断言后须用「故意写错的期望值」验证其生效。
端点模式接入的验证：

- `external_endpoints_test.go`：验证 env 读取与健康端点返回 `remote` Backend；
- 端点不可达必须 fatal（可通过给 `POLYDB_GO_BASE=http://127.0.0.1:1` 观察测试红来验证）。

## 迁移与回滚

- 迁移：先合端点注入（本地模式默认不变）→ 新增跨仓 workflow → 待 L0 契约发布化后
  评估完全独立成仓。
- 回滚：删端点分支与跨仓 workflow 即回到本地双后端对拍；不改 DB 场景断言、不删 shim。

## 相关文档

- `SPLIT-BOUNDARY.md` §五条件 4
- `SHIM-MIGRATION-CONDITIONS.md`（shim 删除是独立不可逆点，本改造不涉及）
- `.github/workflows/ci.yml`（本地模式 contract job）
- `.github/workflows/contract-cross-repo.yml`（端点模式）
