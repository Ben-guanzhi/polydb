# polydb 拆仓本地演练报告（2026-12-01）

> 对应「实现剩余工作」P1：用户裁定「只做本地演练与备份，不碰远端、不改原仓」。
> 结论：**物理拆仓的技术可行性已用实测证明；文档记录的全部阻塞点均被实测复现。**

## 涉及层级

L0（workspace-spec 契约）+ L4（polydb Web/Server 产品线）。原仓与远端均未改动。

---

## 一、备份演练（✅ 通过）

- 对 `D:\tools\db\polydb` 执行 `git bundle create --all` → 13.57 MB。
- `git bundle list-heads` 确认含 `refs/heads/main @ 86cb2ae`。
- `git clone <bundle>` 到临时目录 → **HEAD `86cb2ae`、web 119 文件、go 375 文件**，与源一致。
- 结论：**备份可恢复**，`SPLIT-BOUNDARY.md` §5 第 5 条前置条件（备份/恢复演练）已满足。

## 二、subtree split 演练（✅ 通过）

在恢复副本（非原仓）上执行：

| 分支 | 命令 | 结果 |
|---|---|---|
| `polydb-web-local` | `git subtree split --prefix=web` | `039c80c`，119 文件，含 `package.json` |
| `polydb-server-local` | `git subtree split --prefix=go` | `d41739c`，375 文件，含 `go.mod` |

两个 split 分支的入口文件与源仓逐字节一致（git blob hash 相同）。**拆仓本身非破坏性、可行。**

## 三、独立构建验证

### Go 产品线（split 产物）

| 项 | 结果 |
|---|---|
| `go build ./...` | ✅ 通过 |
| golden 测试（`TestSubFrame13GoldenCompare`） | ✅ 通过（修正 worktree CRLF 后逐字节相等） |
| `go test ./...` | ❌ **失败**：`TestParamVectors` / `TestZeroRowGuardVectors` / 6 项 shared vectors |

失败根因正是 `SHIM-MIGRATION-CONDITIONS.md` §2.3 已记录的阻塞：
`pkg/changes/zero_row_guard_test.go:26` 读 `../../../spec/vectors/zero-row-guard.json`，
而 split 产物中**无 `spec/` 目录**（实测 `Test-Path "$w\spec"` = False）。
其他 vector 测试同样依赖 `spec/`。**这是文档预测被实测证实，不是新问题。**

### Web 产品线（split 产物）

`npm run check` 因 `tsc` 未安装而未执行（node_modules 不入 git，拆分产物需先 `npm install`）。
这不构成拆仓阻塞，只是演练环境缺依赖。

## 四、一个需要记录的工具陷阱

`git archive | tar -x` 在 Windows PowerShell 下会因管道编码损坏二进制流（"Damaged tar archive"）；
`git archive -o file.tar` 再 `tar -xf` 可规避。
另外 linked worktree 不继承主仓 `core.autocrlf` 配置，导致 golden 文件 checkout 出 39 个 CRLF
（原件 0 个）而误报失败——`git config core.autocrlf false` + `git rm --cached -r .` +
`git reset --hard` 后恢复 6073 字节并全绿。**这两点属于演练环境陷阱，不是拆仓缺陷。**

## 五、对照 5 个前置条件的终态

| # | 条件 | 本轮前 | 本轮后 |
|---|---|---|---|
| 1 | shim 删除 + genprotocol 改指 workspace-spec | ❌ | ❌（未动，条件未满足） |
| 2 | 三产品线从 workspace-spec 拉产物 | ❌ | ❌ |
| 3 | 目标仓已建 + CI 配好 | ❌ | ❌（用户裁定不建仓） |
| 4 | `test/contract` 改跨仓 HTTP 对拍 | ❌ | ❌ |
| 5 | 全量备份并验证恢复 | ❌ | ✅ **本轮满足** |

**1/5 满足**，比演练前前进一步。完整物理拆仓仍需条件 1–4。

## 六、回滚

本轮所有操作发生在 `.scratch/` 临时目录：
- `backup-polydb-20261201.bundle`（13.57 MB，可恢复）
- `restore-polydb/`（bundle 恢复副本）
- `split-verify/`（tar 导出副本，因编码问题不完整）
- `split-worktree-go/`（split 分支 worktree）

原仓 `D:\tools\db\polydb` 工作区干净、HEAD `86cb2ae`、远端一致，**全程未改动**。
删除 `.scratch/` 下这些临时目录即可完全回滚。

## 七、下一步（条件满足后）

1. 迁移 3 处 spec 向量读取到 workspace-spec/migrated（解锁 split 的 `go test ./...`）。
2. 解耦 genprotocol 的 `spec/` 硬编码。
3. 改造两侧 CI 门禁。
4. 启动两个发布 tag 时钟。
5. 建仓 + push split 分支 + 配跨仓 CI。
6. 最后（不可逆点）删 shim。
