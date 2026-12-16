# 当前唯一活跃计划 · CLI v2.4 · 2026-12-16

基线 release/v2-ready 65258cb，PR #22 尚未合入 main。
1. 固定 12 个可见顶层，保持旧路由与 JSON 身份，归位 NEXT，新增空间与 WAL 视图。清单、双语 README、Matrix 与本地全门禁同步提交。
2. 在 V8/V9 先测持锁行为，再实现纯目录分区树、跨 schema 叶容量与单表目录模式。实测组合分区、主备一致、四节点二进制校验和全量 Matrix。保留证据在主仓 .audit/cli-v24/。

仅本地交付，双仓文档同步、推送和发布另行审批。

# kbdiag 2.0+ 系统设计规格与执行计划

状态: 历史规格 | 更新日期: 2026-12-06 | 基线: `v2.2.0` (`55cbb34`, 已发布) | 规格评审: 经 Codex 红队审计与两阶段对抗确认

> **一句话定位**：面向 KingbaseES（V8R6 + V9，单二进制自适应）的**生产级只读诊断协议与命令行工具**——把数据库内核的可观测性翻译成低认知负荷、高证据密度、可组合穿透的运维语言。

---

## 1. 四条不可动摇的生产铁律

1. **绝不对生产带来二次伤害（默认低干扰、有预算、可取消、超限主动降级）**：单并发诊断连接、`default_transaction_read_only = on`、`lock_timeout = 500ms`、从连接开始的全生命周期 `--total-timeout` + `signal.NotifyContext` 取消闭环；默认禁止全库逐对象加 `AccessShareLock` 或 `COUNT(*)`；永不自动执行写修复或 `EXPLAIN ANALYZE`；2.2 `trace` 明确排除会 `ptrace` 暂停进程的 `pstack`/`gdb`。
2. **双版本单二进制、按能力自适应**：通过 Identify 探测完整 KES build、`database_mode`、`xid` 字节宽（4/8）、实际视图列与函数存在性选明确 SQL 变体，不靠猜测版本号。
3. **分证据等级诚实验收**：真实故障注入 + 阴性对照 + 诱饵 + 主备角色 + 三权限矩阵；2c4g 无法安全造出的分支诚实标 `L1/L2_only` 或 `not_run`，绝不假绿。
4. **全透明与凭据安全**：`--debug` 输出 `probe_id`/`variant`/`SQL hash`/耗时/行数/SQLSTATE/剩余预算，绝不输出绑定参数、DSN、密码或结果行；敏感字段（密码散列、FDW/DBLink options、原始业务 SQL）默认白名单脱敏；离线 HTML/取证包严格零 JS、CSP、Unix `0600` 原子落盘。

---

## 2. 锁定的 18 顶层命令树规格（零生造半截简写、零串味）

> 彻底移除 `maint`/`inst`/`obj` 等半截简写；拆开串味的 `wal checkpoint`、`session progress` 与混连 `esrep` 的 `ha`。原 `v2.0.0` 路径（`maint`/`inst`/`obj`/`ha` 及旧扁平命令）全部保留为**隐藏兼容别名**，JSON `Report.Command` 稳定 operation ID 与既有字段契约保持兼容。

| 帮助页分组 | 规范顶层命令 | 面（L1）→ 钻（L2） | 作用域 |
|---|---|---|---|
| **总入口（L0）** | `status` | `status`（登机第一眼） | instance + local disk |
| **1. 运行与并发** | `session`<br>`lock`<br>`txn`<br>`progress` | `session` → `session <pid>` / `session waits`<br>`lock`（`--tree`）→ `lock <pid>` / `lock --table <t>`<br>`txn` → `txn --xid=<id>` / `txn --gid=<gid>`<br>`progress`（正在跑的 `VACUUM`/`CREATE INDEX`/`CLUSTER`/`CHECKPOINT` 进度） | instance（锁对象名按连接库解析） |
| **2. 工作负载** | `sql`<br>`profile` | `sql`（同 `sql top`）→ `sql show --id=<int64>`（`--sql-db`/`--sql-user`）<br>`profile`（`--duration 1s..60s`，默认 `10s`，全实例 WAL + `sys_stat_database` + `sys_stat_activity` 有界增量采样）<br>*(后续扩展：`sql temp`、`sql plan`)* | instance（`sql`=累计统计；`profile`=有界时间窗增量） |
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
4. **双仓单一 Manifest CI 护栏（Release Gate）**：从 Cobra 路由注册自动生成权威 [`cmd/kbdiag/testdata/cli-manifest.json`](../cmd/kbdiag/testdata/cli-manifest.json)（可见规范树、隐藏别名、flags、operation IDs），与 `kbdiag-docs` 的 `cli-manifest.json` 共同由 `consistency_test.go`、`matrix_coverage_test.go` 和 `kbdiag-docs/scripts/check-site.py` 校验；**门面与双语文档站未通过护栏前，绝不打发布 Tag**。

---

## 4. 活跃执行批次（从 `v2.1.0` 向前推进）

| 批次 | 交付内容 | 状态 |
|---|---|---|
| **v2.0.0 – v2.0.2 基线** | 核心只读底座、17 规范命令切齐、双语站整站翻新、凭据脱敏、锁边与 `--total-timeout` 安全加固，分别于 `v2.0.0` / `v2.0.1` / `v2.0.2` 发布 | ✅ 已发布 |
| **v2.1.0（Batch C 定点深钻 + 跨域排障闭环）** | 3 个 L2 深钻（`slots <name>`、`txn --xid/--gid`、`object index <name>`）+ 4 条跨域链路实测闭环 + `-W` 前置校验收口（`06b9044` / `31a06d1` / `4f8dddd`），已打 tag `v2.1.0` (`a6f14e7`) | ✅ 已发布 |
| **v2.1.1（Batch C.1 真实场景、MECE 矩阵与红队收口）** | 新增 `cmd/kbdiag-lab`、`e2e/matrix` MECE 全量矩阵及双语 `command-matrix`、修复 `indislive`/`LIKE` 转义/`kbdiag-lab` 清理边界/`[NEXT]` 连接透传与续行/文档与 CI `-race` + Manifest 门禁对齐，已发布 `v2.1.1` (`11e2d98`) | ✅ 已发布 |
| **v2.2.0（Batch D 全局极简对齐输出 + `profile` + `#16`/`#17`）** | 经 Codex 对抗审查锁定的 5 个极简对齐输出原语迁移全部原 17 命令 + `object index <name>` 归属表 `NEXT` (`#16`) + `obj.summary` 可选 `meta.empty_schemas` (`#17`) + 第 18 个规范命令 `kbdiag profile`（默认 10s 增量采样，V8/V9 对齐 `sys_stat_database`、`datid` + `stats_reset` 校验、中断回退最近成功快照 `t0 -> t_last`、真机 4 节点及双语文档闭环），已发布 `v2.2.0` (`55cbb34`) | ✅ 已发布 |

### `v2.1.x` 阶段门禁与 4 条跨域排障链路发布硬 Gate

1. **阶段门禁（Stage 0 → 1 → 2 → 3 → 4）**：
   - **Stage 0 → 1**：Codex 对 `v2.1.0` 规格与本节门禁明确给出 **`AGREE`**；主控完成 `docs/PRD.md` 与并行开发合入 `main`。
   - **Stage 1 → 2**：各工位通过 `go vet ./internal/...`、`go test -race -count=1 ./internal/...`；主控导出权威 [`cmd/kbdiag/testdata/cli-manifest.json`](../cmd/kbdiag/testdata/cli-manifest.json) 并全量跑通 `go vet ./...`、`go test -race -count=1 ./...`、`TestMECECommandMatrixCoverage` 与跨仓 `export_docs.py --check`。
   - **Stage 2 → 3**：交叉 Review（含 `v2.1.1` Codex 红队 68 项复核）无未闭环阻塞项后，在 `barn` 4 节点执行全量真机矩阵（校验远端 `linux/arm64` SHA-256）。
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


## 5. 剩余核心只读能力（2026-12-07，Output-First 待批准）

基线：`main @ 9176d14`。本节承接既有扩展位，不替换前述红线。
用户已指定三包交付方向；以下新增输出契约与安全边界仍待 §3 的 Output-First 拍板。
暂不修改 `kbdiag-docs`、不打正式发布 tag，不提前做 v3.0 命令收缩。

### 5.1 能力与依赖

| 包 / 命令 | 职责 | 依赖与数据源核对 |
|---|---|---|
| 1 / `server host` | Linux 主机观测，CPU/load、内存/Swap、diskstats 增量、vm.*、THP | 复用连接本地性判定、局部缺失分类；读取 `/proc` 与 THP 的 `/sys/kernel/mm/transparent_hugepage`。仅 Unix socket + Linux 适用；TCP 包括 loopback 不读取本机作为服务器证据 |
| 1 / `vacuum bloat` | 表/索引目录估算 | `sys_class` + `sys_stats`，按能力核对目录列；禁止大小函数、pgstattuple、逐表加锁及堆扫描。索引类型、统计缺失或表达式统计不支持时标缺失，禁止套用堆表公式 |
| 1 / `sql temp` | 累计库级与语句级临时写入、当前本机临时文件 | `sys_stat_database`，复用 `topCheckSQL` 扩展定位及 schema 限定；文件扫描覆盖数据目录及表空间的 `pgsql_tmp`，不读文件内容；累计量与当前占用分开 |
| 2 / `trace <pid>` | 单进程 OS 与会话/锁关联 | 复用 Session/Locks 收集与规则；`/proc/<pid>/{stat,status,io,wchan,stack}`，读取前后核对 starttime 与 DB backend_start，身份不确定时不关联 |
| 2 / `bundle` | 串行只读取证及离线展示 | 复用核心报告采集、脱敏和 HTML 安全落盘；标准库 tar/gzip，不引入依赖 |
| 3 / `server users` | 账号属性清单 | 首选不暴露密码列的角色目录；显式投影白名单，禁止读出密码散列再过滤 |
| 3 / `server ext` | 当前库扩展资产 | `sys_extension` + `sys_namespace`，核对已有 inst.ext 契约及可复用路径 |
| 3 / `server jobs` | 调度资产、状态 | 探测 kdb_schedule 所在 schema、视图及实际列；未安装与无权限分开，禁止执行作业或读取原始作业正文 |
| 3 / `object invalid` | 无效对象元数据 | 优先已有索引有效性证据；其他对象须有可验证的目录状态字段才报告，覆盖不足显式列出 |
| 3 / `object package`、`object proc` | 包与例程元数据 | 按能力探测目录，不读取源代码；复用 `--schema` / `--all-schemas` 默认排除及互斥契约 |

可复用项已静态核对：`Config.Local/Loopback`、`classifyLocalIOErr`、`runLocalIO`、
`SQLTop` 扩展定位、`objScopeFlags`、report 输出原语。新增 KES 目录 SQL 尚未实机核验。

### 5.2 待拍板的输出与预算契约

- 沿用现有表格和 JSON 外壳。probe 的 `ok/skipped/error/not_applicable`、`redacted[]` 与报告 verdict 分开；UNKNOWN 不新增 Finding Level 枚举。
- 观测命令的 OK 仅表示列明范围采集完整，不证明系统健康。累计临时写入、大内存或高 CPU 单独不触发健康告警；膨胀数值明确标 `estimate`，不声称可回收空间。
- 本轮不新增可调告警阈值。目录确认的无效对象沿用 WARN；不支持的估算/目录变体返回 UNKNOWN。局部缺失保留已有 WARN/FAIL。
- host 和 trace 默认固定 1s 增量采样，受剩余 total-timeout 约束；采样不足不输出伪造的零速率。trace 默认不执行外部命令；显式 `--perf` 才启用固定 1s、限频、有限输出采样，不 sudo，不自动重试，不生成未脱敏的 perf.data。
- 读取限制在已知伪文件；文件扫描逐批检查 context、限制条目和读取字节，超预算保留已采部分并标 UNKNOWN。采集预算独立于显示上限，截断范围不据此判 OK。
- 临时目录只列文件计数/总字节及必要脱敏元数据，不遍历任意 symlink、不读文件正文。表空间路径仅用数据库目录识别并校验目标；身份和路径不能确认时跳过。
- bundle 拟用 `bundle --output <file.tar.gz>`，拒绝覆盖已有文件；核心内容为 status/check、server、space、session、lock、txn、repl、slots、wal、checkpoint、freeze、vacuum 的 JSON 及离线 HTML、覆盖与缺失清单。共用一个只读连接并串行采集，整体共用 total-timeout，不逐命令重置预算。
- bundle 默认不含业务 SQL、例程源码、作业正文、原始内核栈/原始 perf 输出、环境变量、DSN 或密码；取证材料走字段白名单。归档临时文件同目录 0600，成功封包后无覆盖原子发布；部分采集包显式标 partial，打包失败清理临时文件。
- bundle 的 verdict 取证据优先级，成功写文件不等于 OK；HTML 零 JS、有 CSP，所有动态内容转义。归档内仅固定相对文件名，无路径穿越。

### 5.3 四态输出样本（草案，数值为示意，非实测）

每行是现有一屏输出的摘要；完整输出仍包含 target / scope / temporal / coverage。
权限不足使用 redacted 记录实际不可见列；不把权限不足写成 not_applicable。

| 命令 | 完整采集 | 异常证据 / 边界 | 权限遮蔽 | 超时部分 |
|---|---|---|---|---|
| server host | `OK cpu_busy=12% sample=1s memory_available=6GiB temporal=delta` | `OK load1=16 observation_only=true`；远程/非 Linux：`UNKNOWN host=not_applicable` | `UNKNOWN diskstats=skipped redacted=[diskstats]` | `UNKNOWN cpu_rate=- coverage=partial` |
| vacuum bloat | `OK table=app.t estimated_excess=12MiB temporal=estimate` | `OK estimated_excess=2GiB estimate_only=true`；不支持索引类型：`UNKNOWN estimate=-` | `UNKNOWN stats=skipped redacted=[stats]` | `UNKNOWN coverage=partial estimate_scope=collected_only` |
| sql temp | `OK database_temp_bytes=2GiB current_tmp_bytes=0 temporal=mixed` | `OK statement_temp_blocks=800000 counter_not_rate=true` | `UNKNOWN statements=skipped redacted=[queryid]` | `UNKNOWN files=partial database_counter=available` |
| trace 123 | `OK pid=123 cpu_busy=3% io_read_rate=0B/s sample=1s` | `WARN pid=123 blocked=true`；进程身份不符：`UNKNOWN correlation=unverified` | `UNKNOWN stack=skipped redacted=[stack]` | `UNKNOWN cpu_rate=- session=available coverage=partial` |
| bundle | `OK output=evidence.tar.gz coverage=complete` | `WARN output=evidence.tar.gz findings=preserved` | `UNKNOWN output=evidence.tar.gz redacted=[domain.field]` | `UNKNOWN output=evidence.tar.gz coverage=partial`；封包失败不留最终文件 |
| server users | `OK roles=8 scope=instance` | `OK superusers=2 observation_only=true` | `UNKNOWN roles=skipped redacted=[roles]` | `UNKNOWN roles=partial` |
| server ext | `OK extensions=3 scope=database` | `OK extensions=0 scope=database`（空集不是异常） | `UNKNOWN extensions=skipped redacted=[extensions]` | `UNKNOWN extensions=partial` |
| server jobs | `OK jobs=2 scope=database` | `UNKNOWN scheduler=not_applicable`（未安装） | `UNKNOWN jobs=skipped redacted=[jobs]` | `UNKNOWN jobs=partial` |
| object invalid | `OK invalid=0 scope=requested_schemas` | `WARN object=app.i valid=false` | `UNKNOWN objects=skipped redacted=[validity]` | `WARN invalid=1 coverage=partial`（已确认告警不被缺失掩盖） |
| object package | `OK packages=2 scope=requested_schemas` | `UNKNOWN packages=not_applicable`（无目录能力） | `UNKNOWN packages=skipped redacted=[packages]` | `UNKNOWN packages=partial` |
| object proc | `OK routines=12 scope=requested_schemas` | `OK routines=0 scope=requested_schemas`（空集不是异常） | `UNKNOWN routines=skipped redacted=[routines]` | `UNKNOWN routines=partial` |

### 5.4 纵向实施与验证

每个能力先做失败测试，再走 facts → probe → pure rule → scenario → report → CLI 的最小纵向闭环；
每步按 <=5 文件拆实现提交，清单/矩阵/生成文档在对应 PR 内完成，不把横向半成品合入 main。

| PR | 任务与验收 | 检查点 | 风险与回滚 |
|---|---|---|---|
| 1 | host / bloat / temp 各自完成解析边界、缺失/遮蔽/取消与四态输出；确认 P2 无密码提示直接 64 | 每完成一个能力跑对应包测试；每两个能力跑 guardrails + CLI 契约；PR 前跑下方全部本地门禁 | 统计缺失与文件扫描误归属：显式降级；整 PR revert |
| 2 | trace 的 PID 复用/远程/退出进程/perf 缺失/超时，bundle 的敏感字段诱饵、0600、原子发布/失败清理、HTML 转义/CSP/零 JS | trace 闭环后先检查边界；bundle 集成后跑全部本地门禁 | 进程身份与归档泄露风险：拒绝不确定关联、白名单；整 PR revert |
| 3 | users / ext / jobs 与 invalid / package / proc 按真实列能力选变体，复用 schema 范围；无扩展与无权限分别测试 | server 和 object 两组分别验证；PR 前跑全部本地门禁 | KES build 目录差异：不猜版本、安全降级；整 PR revert |

所有新增可见命令/flag 同步 `cli-manifest.json`、`e2e/matrix/cases.json`，运行
`python3 scripts/sync-cli-docs.py`。更新 PRD 契约与 queries 数据源/验证状态，不新增 docs 文件。
PR 标题 Conventional Commits，正文包含模板六个必填章节；golden 变更另写原因。

本地门禁逐项保留真实结果：

```sh
go vet ./...
GOOS=linux GOARCH=amd64 go vet ./...
go test -race -count=1 ./...
go test -tags vm -c ./e2e -o /dev/null
python3 -m unittest discover -s scripts -p 'test_*.py'
python3 scripts/sync-cli-docs.py --check-main
```

每个 PR 独立只读审查后再合入；barn 四节点/三权限的 SQL 兼容、角色及降级实测未执行时在
`## NOT RUN 项` 明列，不能以本地 parser 测试替代。用户 L6 验收与正式发布继续保留。

- [ ] 用户批准本节 Output-First 样本及新增预算/取证白名单契约。
- [ ] PR 1 完成、验证、审查与合入。
- [ ] PR 2 完成、验证、审查与合入。
- [ ] PR 3 完成、验证、审查与合入。
- [ ] 用户依据复现命令与实测证据确认 L6 验收。
