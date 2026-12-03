# kbdiag 2.0+ 系统设计规格与执行计划

状态: active | 更新日期: 2026-12-03 | 基线: `v2.0.0` (`5ce499d`, 已发布) | 规格评审: 经 Codex 20 场景对抗评审 + 用户最终拍板定稿

> **一句话定位**：面向 KingbaseES（V8R6 + V9，单二进制自适应）的**生产级只读诊断协议与命令行工具**——把数据库内核的可观测性翻译成低认知负荷、高证据密度、可组合穿透的运维语言。

---

## 1. 四条不可动摇的生产铁律

1. **绝不对生产带来二次伤害（默认低干扰、有预算、可取消、超限主动降级）**：单并发诊断连接、`default_transaction_read_only = on`、`lock_timeout = 500ms`、从连接开始的全生命周期 `--total-timeout` + `signal.NotifyContext` 取消闭环；默认禁止全库逐对象加 `AccessShareLock` 或 `COUNT(*)`；永不自动执行写修复或 `EXPLAIN ANALYZE`；2.2 `trace` 明确排除会 `ptrace` 暂停进程的 `pstack`/`gdb`。
2. **双版本单二进制、按能力自适应**：通过 Identify 探测完整 KES build、`database_mode`、`xid` 字节宽（4/8）、实际视图列与函数存在性选明确 SQL 变体，不靠猜测版本号。
3. **分证据等级诚实验收**：真实故障注入 + 阴性对照 + 诱饵 + 主备角色 + 三权限矩阵；2c4g 无法安全造出的分支诚实标 `L1/L2_only` 或 `not_run`，绝不假绿。
4. **全透明与凭据安全**：`--debug` 输出 `probe_id`/`variant`/`SQL hash`/耗时/行数/SQLSTATE/剩余预算，绝不输出绑定参数、DSN、密码或结果行；敏感字段（密码散列、FDW/DBLink options、原始业务 SQL）默认白名单脱敏；离线 HTML/取证包严格零 JS、CSP、Unix `0600` 原子落盘。

---

## 2. 锁定的 17 顶层命令树规格（零生造半截简写、零串味）

> 彻底移除 `maint`/`inst`/`obj` 等半截简写；拆开串味的 `wal checkpoint`、`session progress` 与混连 `esrep` 的 `ha`。原 `v2.0.0` 路径（`maint`/`inst`/`obj`/`ha` 及旧扁平命令）全部保留为**隐藏兼容别名**，JSON `Report.Command` 稳定 operation ID 与既有字段契约保持兼容。

| 帮助页分组 | 规范顶层命令 | 面（L1）→ 钻（L2） | 作用域 |
|---|---|---|---|
| **总入口（L0）** | `status` | `status`（登机第一眼） | instance + local disk |
| **1. 运行与并发** | `session`<br>`lock`<br>`txn`<br>`progress` | `session` → `session <pid>` / `session waits`<br>`lock`（`--tree`）→ `lock <pid>` / `lock --table <t>`<br>`txn` → `txn --xid=<id>` / `txn --gid=<gid>`<br>`progress`（正在跑的 `VACUUM`/`CREATE INDEX`/`CLUSTER`/`CHECKPOINT` 进度） | instance（锁对象名按连接库解析） |
| **2. 工作负载** | `sql` | `sql`（同 `sql top`）→ `sql show --id=<int64>`（`--sql-db`/`--sql-user`）<br>*(2.1: `sql temp`、`sql plan`)* | instance（累计统计，按 `dbid`/`userid` 区分） |
| **3. 存储与对象** | `space`<br>`object`<br>`vacuum`<br>`freeze` | `space`（文件系统/WAL/库/表空间总账）<br>`object`（汇总）→ `object table [name]` / `object index [name]` / `object seq [name]`（统一 `--schema`/`--all-schemas`）<br>`vacuum`（当前库死元组与 autovacuum，支持 `--schema`）<br>`freeze`（分段标全实例库龄 + 当前库/schema 表龄，跨库生成 `-d B` 命令） | `space`=instance+local；`object`/`vacuum`=database；`freeze`=instance+database |
| **4. 持久化与刷盘** | `wal`<br>`checkpoint` | `wal`（WAL 位置/体积/保留原因）→ `wal archive`<br>`checkpoint`（检查点频率 + checkpointer/bgwriter/后端写脏页分布） | instance |
| **5. 复制与实例** | `repl`<br>`slots`<br>`cluster`<br>`server` | `repl`（本节点内核流复制/同步/延迟）<br>`slots`（复制槽 WAL 保留、`xmin`/`catalog_xmin` 与消费者状态）<br>`cluster`（repmgr 外部拓扑，默认连 `esrep`，不与原生复制混连）<br>`server`（摘要）→ `server params` / `server license` *(2.1: `users`/`ext`/`jobs`/`host`)* | `repl`/`slots`/`server`=instance；`cluster`=`esrep` |
| **6. 综合巡检（压轴）** | `check` | `check [--html <file>]`（9 域有界健康巡检 + 离线 HTML） | instance + local disk |

*(2.1/2.2 扩展位：`profile`、`trace <pid>`、`bundle`、`triage`、`history` + `object view`/`proc`/`package`/`trigger`/`foreign`/`invalid` + `vacuum bloat` / `server users`/`ext`/`jobs`/`host` + `sql temp`/`plan`。)*

---

## 3. 锁定的 4 条内核证据契约与防机械开发流程

1. **单事实源 + 跨域复用**：每个 `probe_id` 与规则只有唯一注册归属；同一执行内复用不重采；跨域因果在 `scenario` 关联，不靠挪菜单掩盖耦合。
2. **身份、时态、作用域、覆盖同现**：逐 probe 标明实际目标、覆盖范围（当前库正常绝不外推全实例）、证据时态（瞬时 `point` / 累计 `counter` / 增量 `delta` / 估算 `estimate`）与缺失/遮蔽；`FAIL` 不掩盖 `UNKNOWN/missing`。
3. **Output-First 防机械开发**：任何新命令或待深化的 L2 实体钻取，**写代码前先出 1 屏 4 态输出样本（健康 / 异常 / 权限遮蔽 / 超时部分）+ 数据源可行性核对**，用户拍板后再由 Codex 实现 + 单测 + V8/V9 实测。
4. **双仓单一 Manifest CI 护栏（Release Gate）**：从 Cobra 路由注册自动生成权威 `manifest`（可见规范树、隐藏别名、flags、operation IDs），`kbdiag` `consistency_test.go` 与 `kbdiag-docs` `scripts/check-site.py` 共同校验；**门面与双语文档站未通过护栏前，绝不打发布 Tag**。

---

## 4. 活跃执行批次（从 `v2.0.0` `5ce499d` 向前推进）

| 批次 | 交付内容 | 状态 |
|---|---|---|
| **v2.0.0 基线** | 核心只读底座、全命令 ASCII 视觉统一、`check --html`、S1–S9 压测与 8 项对抗修复，已打 tag `v2.0.0` (`5ce499d`) | ✅ 已发布 |
| **Batch A（代码仓规格对齐 + 门面与护栏）** | 切齐 17 顶层规范命令树（保留 `maint`/`inst`/`obj`/`ha` 等隐藏兼容别名与稳定 JSON `Report.Command`）+ 导出权威 CLI Manifest + 彻底翻新中英 `README.md` 与 `docs/PRD.md`/`docs/queries.md` + 升级 `consistency_test.go` 强制校验 17 规范命令 + 收口 L1 80 列窄屏首行 + 全量审计修复 | ✅ 已完成 |
| **Batch B（文档仓整站中英翻新 + 清理旧页）** | `kbdiag-docs` 整站 7 组核心页（首页/入门/场景/`reference/_index`）全面对齐 17 规范命令（中英双语）+ 清理旧扁平页并用 Hugo `aliases` 零死链重定向 + 升级 `scripts/check-site.py` 校验 17 规范页与双语对等 + 全量文档审计修复与 `hugo --minify` 全绿 | ✅ 已完成 |
| **Batch C（高价值 L2 深钻 + 跨域回归）** | 按 Output-First 4 态样本先拍板，依次精修 `slots <name>`、`txn --xid/--gid`、`object index <name>` + 4 条固定跨域链路回归 → 验收发 **`v2.0.1`** / **`v2.1.0`** | ⏳ 待开始 |
| **Batch D（2.1/2.2 预览分支规格对齐）** | 将 `Kevin-wenyu/v22-adversarial` (`86d65ef`) 对齐 17 规范树（`server users/ext/jobs/host`、`object view/proc/...`、`vacuum bloat` 等）+ 输出样本复核 → 发布 `v2.1`/`v2.2` | ⏳ 待开始 |
