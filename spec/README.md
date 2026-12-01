# polydb/spec —— 迁移期 shim（指向 workspace-spec）

> 两个发布周期内，本目录保留原契约文件以满足 polydb 的 `genprotocol` 四门禁；
> **权威副本已上移到工作区 L0 契约仓**：`D:\tools\db\workspace-spec\migrated\`。

- 契约分类与归属：见 `workspace-spec/migrated/README.md`
- 哈希锁定：`workspace-spec/migrated/MANIFEST.json`
- 同步门禁：`node workspace-spec/scripts/check-spec-sync.mjs`（两侧字节不一致即红灯）

**规则**：修改本目录任何契约前，先在 `workspace-spec/migrated/` 改权威副本，
同步本目录文件，再重新生成 MANIFEST.json 并跑 `check-spec-sync.mjs`。
两个发布周期后本目录删除，`genprotocol` 输入改为 workspace-spec。

**2026-12-01 核查**：前置条件尚未满足（0 个发布 tag、genprotocol 硬编码 `spec/`、
3 处测试读本目录向量、同步门禁 CI 依赖），本轮**不删除**。迁移条件、4 类红灯分析与
7 步最小路径见 `polydb/SHIM-MIGRATION-CONDITIONS.md`。
