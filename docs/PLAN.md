# kbdiag 2.0+ 系统设计规格与执行计划

状态: active | 更新日期: 2026-12-05 | 基线: `v2.0.2` (`d4fed40`, 已发布) | 规格评审: 经 Codex 20 场景对抗评审 + 用户最终拍板定稿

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

## 4. 活跃执行批次（从 `v2.0.1` `103d5b5` 向前推进）

| 批次 | 交付内容 | 状态 |
|---|---|---|
| **v2.0.0 基线** | 核心只读底座、全命令 ASCII 视觉统一、`check --html`、S1–S9 压测与 8 项对抗修复，已打 tag `v2.0.0` (`5ce499d`) | ✅ 已发布 |
| **Batch A（代码仓规格对齐 + 门面与护栏）** | 切齐 17 顶层规范命令树（保留 `maint`/`inst`/`obj`/`ha` 等隐藏兼容别名与稳定 JSON `Report.Command`）+ 导出权威 CLI Manifest + 彻底翻新中英 `README.md` 与 `docs/PRD.md`/`docs/queries.md` + 升级 `consistency_test.go` 强制校验 17 规范命令 + 收口 L1 80 列窄屏首行 + 全量审计修复 | ✅ 已完成 |
| **Batch B（文档仓整站中英翻新 + 清理旧页）** | `kbdiag-docs` 整站 7 组核心页（首页/入门/场景/`reference/_index`）全面对齐 17 规范命令（中英双语）+ 清理旧扁平页并用 Hugo `aliases` 零死链重定向 + 升级 `scripts/check-site.py` 校验 17 规范页与双语对等 + 全量文档审计修复与 `hugo --minify` 全绿 | ✅ 已完成 |
| **v2.0.1 基线** | Batch A / B 规格与文档对齐已发布，tag `v2.0.1` (`103d5b5`) | ✅ 已发布 |
| **v2.0.2（生产级纯加固 + 实测闭环）** | P0-1 凭据脱敏与防误修复；P0-2 锁行/采边预算与目标优先排序 + `slices.SortFunc`；P0-3 环境变量优先级、`-W`/`--sslmode`、`scram-sm3` 提示、HA 选项冲突、非敏感上下文与 `status` 后置库大小；P0-4 修正失真 E2E、补齐 L4 故障与 L5 三权限矩阵，已打 tag `v2.0.2` (`d4fed40`) | ✅ 已发布 |
| **v2.1.0（Batch C 定点深钻 + 跨域排障闭环）** | 3 个 L2 深钻（`slots <name>`、`txn --xid/--gid`、`object index <name>`薄画像）+ 4 条跨域链路 L4/L5 实测回归（发布硬 Gate）+ 3 项小修（`-W` 信号取消、`lock --tree` 区分未采边与空边、`sql top` 作用域提示）；`profile`/`trace` 延至 `v2.2.0` | 🚧 待 L6 验收（全 4 节点 E2E PASS） |
| **Batch D（2.2 预览分支对齐与 OS 级排障）** | 将 `Kevin-wenyu/v22-adversarial` (`86d65ef`) 对齐 17 规范树 + `trace <pid>`（`/proc` 只读 + 可选 `--perf`，严禁 `pstack`/`gdb`）+ 可选 `sql top --duration=10s` | ⏳ 待开始 |

### v2.1.0 阶段门禁与 4 条跨域排障链路发布硬 Gate

1. **阶段门禁（Stage 0 → 1 → 2 → 3 → 4）**：
   - **Stage 0 → 1**：Codex 对 `v2.1.0` 规格与本节门禁明确给出 **`AGREE`**，再提交 `docs/PLAN.md` 冻结；主控先行完成 `docs/PRD.md` 新探针登记与 3 项小修（含单测与 7 个 `sql top` golden），随后启动 W1（`codex`：`slots <name>`、`object index <name>`）与 W2（`copilot`：`txn --xid/--gid`）隔离 worktree 并行开发。
   - **Stage 1 → 2**：W1/W2 在隔离 worktree 通过 `go vet ./internal/...`、`go test -race -count=1 ./internal/...` 与零重叠边界核验后合入 `main`；主控完成 `cmd/kbdiag` 接线与 `docs/cli-manifest.json` 导出后，全量跑通 `go vet ./...`、`go test -race -count=1 ./...`（含跨包 `cmd/kbdiag/consistency_test.go`）方可进入 Stage 2 交叉 Review。
   - **Stage 2 → 3**：异构交叉 Review（`copilot` 审 W1，`codex` 审 W2+接线）无未闭环阻塞项后，方可启动 `barn` 4 节点真机回归。
   - **Stage 3 → 4**：下表 4 条跨域链路 L4/L5 全绿且独立 SQL 校验无残留后，诚实更新 `docs/queries.md` 与 `kbdiag-docs`，完成独立只读终审 `PASS` 后呈交用户做 L6 验收。
2. **全局契约约束**：
   - 保持 `FAIL > WARN > OK > UNKNOWN` 优先级与 `docs/PRD.md §5` 现有 Finding Level 枚举（`OK | WARN | FAIL`，信息性 UNKNOWN 说明使用 `LevelOK` + `verdictOf(fs, true)`）；局部缺失/部分测量（如 `--exact` 失败、V8 无 `wal_status` 列、`EdgesPartial`、`BlockedBy == nil`、备库 `txn.prepared` `not_applicable`）不得掩盖同报告已确认的 `WARN`/`FAIL`。
   - 源/明细探针在目标未找到或命名歧义时保留 `Status="ok"` + `Rows=[]` + `Verdict=UNKNOWN`（退出码 `3`）；派生定位探针 `txn.target` 为唯一例外，始终保留 1 行摘要（未命中时 `match_kind="none"`）；非法/互斥参数组合统一返回退出码 `64`。
   - **危险分支继续诚实保留 `L1/L2_only`**（如磁盘满停机线、XID 冻结停止线，不在真实集群制造破坏性故障）。

| 跨域排障链路 | 跳转验证路径 | 故障注入与诱饵设计 | 阴性对照与恢复 | 权限 / 角色预期与退出码 |
|---|---|---|---|---|
| **Chain 1: 锁等待与阻塞源头** | `status` → `lock` / `lock --tree` → `session <blocker_pid>` → `sql show <queryid>` | 主库注入 `kbdiag_inj_*` 行锁/表锁等待链 + `idle in transaction` 阻塞源，叠加无关空闲会话诱饵；备库注入 advisory 锁等待链 | 释放/提交夹具事务后再次运行，确认锁树清零且无残留等待 | V8/V9 主库及备库（`kbdiag_ro`/`sys_monitor`/`system`）：阻断链路下 `lock` 返回 `WARN`（exit `1`）；遮蔽会话在 `kbdiag_ro` 下诚实标 `Redacted`；释放后 `OK`（exit `0`） |
| **Chain 2: 事务 / 2PC 与阻塞钻取** | `txn` → `txn --gid=<gid>` & `txn --xid=<xid>` → `lock <pid>` / `session <pid>` | 主库准备两个并发 `kbdiag_inj_*` 2PC 事务（验证 `sys_blocking_pids=0` 仅在全库唯一 2PC 时精确归因；存在多个并发 2PC 时禁止仅凭 `relation`/`locktype` 做排他归因，诚实保留模糊提示且不计入确切 `BlockingPIDs`），并测试长 `backend_xid` 与 `backend_xmin` horizon 持有者分离及 `txn.target` 64-bit 字符串 ID | `ROLLBACK PREPARED` 后复检：`txn` 恢复 `OK`，再查已回滚 `--gid` 返回 `UNKNOWN`（exit `3`） | 主库 `txn --gid`/`--xid` 命中长事务或持锁阻塞时 `WARN`（exit `1`）或纯 horizon 引用 `OK`（exit `0`）；备库 `txn --gid` 因 `txn.prepared=not_applicable` 返回 `UNKNOWN`（exit `3`）；无效参数返回 exit `64` |
| **Chain 3: 复制槽与年龄门限钻取** | `status` → `slots` → `slots <inactive_slot>` → `txn --xid=<slot_xmin>` | 主库创建非活跃 `kbdiag_inj_slot_*` 物理/逻辑测试槽（留存 WAL/携带 `xmin`）并对照现网活跃复制槽诱饵；验证 V8 无 `wal_status` 列按版本能力缺失处理而非报错或 `Redacted` | 删除 `kbdiag_inj_slot_*` 后复检：`slots` 恢复 `OK`，再钻取已删槽名返回 `UNKNOWN`（exit `3`） | 主库未消费测试槽返回 `WARN`（exit `1`）；不存在的槽名在主备均返回 `slot.not_found` `UNKNOWN`（exit `3`，非 `not_applicable`）；`kbdiag_ro` 可读槽元数据 |
| **Chain 4: TOP SQL 到热点表/索引钻取** | `sql top` → `sql show <queryid>` → `object table <tbl>` / `object index <idx>` | 隔离 `kbdiag_inj_*` 表执行可控查询填充统计，并在多 schema 建同名索引诱饵（验证歧义返回 `UNKNOWN` exit `3`）及 invalid 索引/有效索引对照；同步覆盖 `--exact` 与 `sql top` 默认全实例作用域提示 | 清理测试对象并验证 `object index <missing>` 返回 `UNKNOWN`（exit `3`）；`--unused`/`--invalid` 与 `object index <name>` 互斥返回 exit `64` | 主库三权限：`sys_stat_statements` 已追踪时 `sql top` 首行含实例级作用域提示，`object index` 返回单索引画像（valid=`OK`/invalid=`WARN`）；备库索引扫描列保留 `NULL` 不填 `0` |

### v2.0.2 验证口径与执行范围

- **P0-1 / W1 (`v202-scale-security`)**：权限遮蔽与敏感输出安全，保持 `redacted` / `skipped` / `not_applicable` 的明确区别；默认对象大小为目录估算，显式 `--exact` 才测量。
- **P0-2 / W1**：显示上限、采集预算、判定范围分离；超过 50 等待 PID 的锁边覆盖与 `lock <pid>` / `session <pid>` 定点钻取，不把未采集阻塞边伪装成空列表。
- **P0-3 / W2 (`v202-conn-cli`)**：连接参数和 CLI 边界、从连接开始的总预算、SIGINT 取消与数据库端零活跃残留；TCP 磁盘域必须 `not_applicable`。
- **P0-4 / W3 (`v202-e2e-verify`)**：仅变更 `e2e/` 与本计划；barn 双版本主备实跑同一套测试，独立 SQL 核验多库同 OID 诱饵、V9 `waitstart`、55 等待者、FAIL 共存缺失域、短预算、取消清理、SQL 统计身份与 PID 链路，以及普通只读 / `sys_monitor` / `system` 三档权限。
- 脚本的 DDL 与清理仅针对 `kbdiag_inj_*` 夹具和会话；连接耗尽场景占满实验主库普通连接槽，取消场景短时锁住实验主库 `sys_stat_archiver` 视图并自动释放。统计采集仅设会话或专用测试角色参数，不重置全局统计、不改服务器配置；备库只执行只读查询和 advisory 锁注入。
- L6 最终验收由用户按可复现命令确认；编译成功、冒烟成功均不替代 L4/L5。

### P0-4 实测结果（2026-12-04）

- 编译与静态检查：`go vet ./...`、`go test -tags vm -c ./e2e -o /dev/null`、`go test -race -count=1 ./...`（8 包 1106 passed）、注入脚本 `bash -n`、`git diff --check` 均通过；E2E 文件有 `vm` build tag。
- 合入 W1 (`cbbea2b`)、W2 (`46abae1`)、W3 (`751c755`) 与主控接线/锁排序修复（`dc1926c` / `3f828d5`）后，完整选择器 `TestV202|TestNonMonitorUser/status|TestTopObjects` 在 `barn` 四节点（`kes8-node1` 56.9s、`kes8-node2` 35.3s、`kes9-node1` 97.4s、`kes9-node2` 59.1s）全部 **PASS**（备库对主库专属注入夹具按设计 skip）；运行后独立核验无残留诊断会话与测试夹具。
- 危险分支（磁盘满、冻结停止线）继续诚实保留 `L1/L2_only`；L6 最终验收由用户按可复现命令确认。
