# polydb 物理拆仓 Runbook（建仓 + tag 时钟 + 跨仓 CI）

> 对应 `polydb/SPLIT-BOUNDARY.md` §五（物理拆仓前置条件）与
> `polydb/SPLIT-DRILL-REPORT.md`（本地演练已证明可行性）。
>
> 本 runbook 在「本地演练与备份演练已通过」之后执行。**严格按顺序执行，任一步失败即停止**，不要跳过。
> 所有操作在条件满足前不执行；删 shim 是唯一不可逆操作，必须在最后且全绿后进行。

## 0. 涉及层级与前置声明

- **涉及层级**：L0（workspace-spec 契约）、L4（polydb Web / Server 产品线）。L1–L3 不涉及。
- **前置前提（本地已满足，需复核）**：
  1. polydb 完整备份已做并验证可恢复（`dev-assets/ARCHIVE/backup-polydb-20261201.bundle`，13.57 MB；2026-12-11 从 `.scratch` 移入）。
  2. 本地 subtree split 演练通过（web `039c80c` / 119 文件、go `d41739c` / 375 文件，入口文件完整）。
  3. 5 个前置条件核对（本 runbook §3 附核查表）。

---

## 1. 执行前：前置条件核查表

执行以下核查，全部 ✅ 才能进入建仓步骤：

| # | 条件 | 核查命令/位置 | 期望 |
|---|---|---|---|
| 1 | 备份已做 | `dev-assets/ARCHIVE/backup-polydb-20261201.bundle` 存在（2026-12-11 从 `.scratch` 移入） | 13.57 MB，`git bundle list-heads` 含 `refs/heads/main` |
| 2 | 备份可恢复 | `git clone <bundle> <临时目录>` → HEAD 与 `polydb HEAD` 一致，web/go 文件数一致 | ✅ |
| 3 | shim 两发布周期 | `polydb` 有 ≥1 个 tag、`workspace-spec` 有 ≥1 个覆盖 shim 存续期的 tag（见 §4） | ✅ 待打 tag |
| 4 | 目标仓存在 | `GET /repos/Ben-guanzhi/polydb-web` 与 `polydb-server` | 若 404 属正常（待建） |
| 5 | git 建仓凭据 | `git config --global credential.helper` 为 wincred，且 `wincred` 有 `LegacyGeneric:target=git:https://Ben-guanzhi@github.com` 凭据，PAT scope 含 `repo` | ✅ 已具备 |
| 6 | 工作区干净 | 各相关仓 `git status --porcelain` 为空 | ✅ |

> 本机 git HTTPS push 已在本工作区多轮验证可达；若遇 `OpenSSL SSL_read: Connection was reset`，
> 可重试，必要时设置 `GIT_HTTP_LOW_SPEED_LIMIT=1` 避免中断。

---

## 2. 建仓步骤（按顺序）

### 2.1 建 polydb-web 仓

1. 用 PAT 创建私有仓库（先 private，后续按需改 public）：

```powershell
$token = $env:GITHUB_TOKEN  # 或从 ~/.config/gh/hosts.yml 读取
$body = @{ name = "polydb-web"; description = "polydb Web 产品线（React+TS）"; private = $true } | ConvertTo-Json
$resp = Invoke-RestMethod -Uri "https://api.github.com/user/repos" -Method POST -Headers @{ Authorization = "token $token"; Accept = "application/vnd.github+json" } -ContentType "application/json" -Body $body
```

若 `resp.message` 含 409（同名已存在），直接跳过本步（仓库已存在）。
仓库 id 记为 `$webRepoId`。

### 2.2 建 polydb-server 仓

```powershell
$body = @{ name = "polydb-server"; description = "polydb Go 服务端产品线（HTTP+WS+MCP）"; private = $true } | ConvertTo-Json
$resp = Invoke-RestMethod -Uri "https://api.github.com/user/repos" -Method POST -Headers @{ Authorization = "token $token"; Accept = "application/vnd.github+json" } -ContentType "application/json" -Body $body
```

仓库 id 记为 `$serverRepoId`。

### 2.3 本地 subtree split（非破坏性，原仓不动）

```powershell
cd D:\tools\db\polydb
git subtree split --prefix=web -b polydb-web-split
git subtree split --prefix=go -b polydb-server-split
```

校验拆分完整性：

```powershell
git ls-tree -r --name-only polydb-web-split | Measure-Object | Select-Object -ExpandProperty Count   # 期望 119
git ls-tree -r --name-only polydb-server-local 2>$null | Measure-Object | Select-Object -ExpandProperty Count  # 375
git cat-file -e polydb-web-split:package.json        # web 入口
git cat-file -e polydb-server-split:go.mod          # go 入口
```

### 2.4 推送 split 分支到新仓 main

为两个 split 分支配置远程并推送：

```powershell
# polydb-web-split
git -C D:\tools\db\polydb remote add origin https://Ben-guanzhi/polydb-web.git
git -C D:\tools\db\polydb push -u origin polydb-web-split

# polydb-server-split
git -C D:\tools\db\polydb remote add origin https://Ben-guanzhi/polydb-server.git
git -C D:\tools\db\polydb push -u origin polydb-server-split
```

首次推送后，为新仓打 `v0.1.0` tag：

```powershell
git -C D:\tools\db\polydb tag -a v0.1.0 -m "initial release: Web/Server product line" polydb-web-split
git -C D:\tools\db\polydb push origin v0.1.0
```

### 2.5 新仓独立构建/测试（在 split 分支上验证）

```powershell
# web 仓（clone 后 cd polydb-web）
cd D:\tools\db\polydb-web
npm install            # tsc/测试需要 node_modules（不入 git）
npm run check          # tsc --noEmit
npm test               # vitest
npm run build          # tsc + vite build

# server 仓（clone 后 cd polydb-server）
cd D:\tools\db\polydb-server
cd go
go build ./...
go test ./...          # 注意：vector 测试需 spec/ 邻接，见 §5 第 1 步
```

若 go 仓 `go test ./...` 出现 `TestParamVectors`/`TestZeroRowGuardVectors`/shared vectors 失败（缺 `spec/`）：

进入 §5.1，把 polydb 仓作为 `spec/` 邻接（或切到带 spec 的临时目录）运行，通过后切回新仓 `main`。

---

## 3. 解耦 genprotocol 路径（前提 3 的一部分，必做）

只有解耦，新仓才能独立跑 genprotocol 四门禁。按顺序：

1. **打两个发布 tag 时钟**（shim 两周期条件）：
   - `workspace-spec` 打 `v0.2.0`（覆盖 shim 存续期）：
     ```powershell
     cd D:\tools\db\workspace-spec
     git tag -a v0.2.0 -m "release: contract repo v0.2.0" $(git rev-parse HEAD)
     git push origin v0.2.0
     ```
   - `polydb` 打首个 tag `v0.1.0`（见 §2.4，此时已打）：
     ```powershell
     cd D:\tools\db\polydb
     git tag -a v0.2.0 -m "release: polydb v0.2.0" $(git rev-parse HEAD)
     git push origin v0.2.0
     ```
   > tag 必须覆盖 shim 存续期（shim 引入于 2026-12-01 19:50，当前为 2026-12-02，两周期已满足）。

2. **解耦 `main.go` 根定位**（让 `-spec` 默认指向 workspace-spec，而非硬编码 `polydb/spec`）：
   定位 `polydb/tools/genprotocol/main.go` 中 `repoRoot` 查找 `spec/schemas/common.json` 的逻辑，
   改为优先查找 `D:\tools\db\workspace-spec`（或环境变量 `POLYDB_SPEC_ROOT`），找不到再回退本地 `polydb/spec`（过渡期兼容）。
   同步 `dispatch.go` 中硬编码的 `repo/spec/schemas/common.json` 路径。
   每步独立提交，验证 `go run . ts --check` / `ops --check` 在新仓（或带 spec 临时目录）通过。

3. **迁移 3 处向量读取**（新仓 go 测试不通过时的必做）：
   - `polydb/go/pkg/changes/zero_row_guard_test.go:26` → 改读 `workspace-spec/migrated/vectors/zero-row-guard.json`
   - `polydb/web/src/lib/zeroRowGuard.test.ts:24` → 改读 workspace-spec 的对应向量（或按 workspace-spec 生成路径）
   - `polydb/rust/crates/ui-gui/src/changes.rs:823-828` → 改读 workspace-spec 向量（或按 workspace-spec 生成路径）
   每处独立提交，验证对应测试通过。

4. **改造门禁**：
   - `workspace-spec/scripts/check-spec-sync.mjs` 从「跨仓字节比对」改为「MANIFEST 自校验」（保留 17 契约 SHA-256 三方核对逻辑，去掉 polydb checkout 依赖）。
   - `workspace-spec/.github/workflows/spec-gates.yml` 移除 polydb checkout 依赖的 Gate 2，改为对 workspace-spec 自身跑四门禁。
   - `polydb/.github/workflows/ci.yml:103-104` 改为对 workspace-spec 输入跑四门禁。
   每处独立提交，跑 CI 验证。

5. **CI 凭证注入**：新仓 CI 需从 workspace-spec 拉生成产物，需带 PAT 访问私有仓
   （`repo` scope 的 wincred 凭据已具备）。在 `.github/workflows/` 中注入凭据
   （环境变量/密钥，避免硬编码 token），验证 CI 能拉到 workspace-spec 生成产物。

---

## 4. 验收清单（每一步后逐条核对）

- [ ] 前置核查表 6 项全 ✅
- [ ] 备份已做且可恢复验证通过
- [ ] subtree split 完整性校验通过（文件数/入口文件）
- [ ] 两新仓已建、`v0.1.0` tag 已打
- [ ] 新仓独立 `go build ./...` / `npm run check` / `npm test` 通过
- [ ] genprotocol 路径已解耦（ts --check / ops --check 通过）
- [ ] 3 处向量读取已迁移
- [ ] 两处门禁已改、CI 凭证已注入、CI 验证通过
- [ ] polydb 原仓 README 改为聚合说明（保留 rust/ + spec shim 指针，指向新产品线）
- [ ] workspace-spec、polydb、新仓三者 `head == origin/main`

---

## 5. 不可逆点与回滚

**唯一不可逆操作**：删 `polydb/spec` shim（两个发布周期 + 解耦 + 向量迁移 + 门禁改造全部完成后）。
删 shim 的完整步骤见 `polydb/SHIM-MIGRATION-CONDITIONS.md` §三，**必须在所有前置条件满足后执行**，
删除前再次跑 17 契约哈希核对 + 三语言 vector 测试 + 四门禁，全绿再 `rm -rf polydb/spec`。

**回滚（建仓/拆分/解耦阶段，可无损回退）**：
1. 新仓 `main` 未推送或推送后未接 CI：直接删除新仓与 split 分支即可，原 polydb 仓完好。
2. 拆分/解耦改动未提交：`git checkout HEAD` 回退，原仓与本地演练产物不受影响（在 `.scratch` 的除外）。
3. 删 shim 的**回滚**：本 runbook 执行删 shim 前，必须保留备份。回滚步骤 = 从备份恢复 polydb 原仓
   （`git clone <backup> polydb-restore` → 切回 main），无需动已推送的新产品线。

---

## 6. 风险与注意事项

1. **标签时钟**：tag 是后续 CI 门禁与「两个发布周期」条件的关键，务必在解耦前打，且覆盖 shim 存续期。
2. **genprotocol 解耦**：是跨仓 CI 能跑的关键，改动 `main.go` 时注意保留 `--spec` 覆盖参数（过渡期兼容）。
3. **向量迁移**：3 处读取必须精确改路径，避免新仓测试假绿（用「故意写错的期望值」验证断言生效，按 polydb 契约测试纪律）。
4. **新仓构建差异**：web 需 `npm install`（node_modules 不入 git）；go 仓首次 `go test` 需先跑向量迁移（见 §2.5）。
5. **网络中断**：GitHub HTTPS 偶发 reset/超时，重试即可；必要时设 `GIT_HTTP_LOW_SPEED_LIMIT=1`。
6. **不破坏 polydb 原仓**：subtree split 是非破坏性的（原仓保留 `rust/` + spec 指针），所有改动只在 split 分支与临时目录进行。
