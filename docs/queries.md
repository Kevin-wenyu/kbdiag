# kbdiag 2.0 查询清单

状态: active | 最后核对: 2026-10-07

**职责**：所有查询条目、所属版本、probe_id、DS、SQL 出处、开关、验证状态。版本条目以本文的"版本"列为唯一来源；PRD 只写版本目标和验收。
**参考**：`ora`（`~/Documents/oracle/ora:100-320`）、pgmetrics、pgBadger、pg_profile、pganalyze；digoal/skills（https://github.com/digoal/skills/tree/main/postgresql ，下文简称 **digoal**）；KingbaseES V8 官方文档（https://help.kingbase.com.cn/v8/ ，下文简称 **KES 文档**）
**SQL 来源纪律**：参考来源里的 SQL 只拿来参考，都要按下文"SQL 引入规则"在 VM 上验证过才能进代码
**原则**：先做简单的单次查询（看一眼就知道），连环分析放在后面（PRD §12）。v0.2 起的命令名只是暂定名。

**版本**：**v0.1** = 当前开发（8 项，7 条命令）；**v0.2** = 巡检类和复制延迟、repmgr（PRD §10）；**待排** = v0.2 之后按需排；**以后** = 暂不考虑
**验证状态**：只有进入下文"追溯表"的条目才有验证状态；不在追溯表里的一律视为 `未验证`

## 追溯表（进入开发的条目）

| # | 命令 | probe_id | DS | SQL 出处 | 开关 | 备库行为 | 验证状态 |
|---|---|---|---|---|---|---|---|
| B1+D1 | `sessions`（D1 由默认列表吸收：只列不是 idle 的客户端会话） | `session.activity` | 04, 10, 11 | 自写，列按 KES V8R6 手册"动态性能视图 4.1 sys_stat_activity"核对（2026-09-23）；SQL 在 `internal/probe/session.go` | `track_activities`、`track_activity_query_size` | 正常 | 已验证 2026-09-26（`e2e/sessions_test.go`、`e2e/commands_test.go`，打磨后的文本断言，node1 主库 + node2 备库） |
| B2 | `session <pid>` | `session.activity`、`lock.list` | 05, 06 | 复用 B1 和 C1 的 SQL，在 `internal/scenario/lock.go` 里按 pid 过滤；2026-09-26 打磨后文本改成键值加 waiting for / blocking / holds 三段 | 同上 | 正常 | 已验证 2026-09-26（`e2e/commands_test.go`，打磨后的文本断言和级别，node1 主库 + node2 备库） |
| C1 | `locks` | `lock.list` | 05, 06, 07, 09 | 自写，`sys_locks` + `sys_blocking_pids()`；SQL 在 `internal/probe/lock.go` | — | 正常 | 已验证 2026-09-26（`e2e/commands_test.go`，打磨后的文本断言和级别，node1 主库 + node2 备库） |
| B4 | `txn` | `session.activity`、`txn.prepared` | 04, 06, 18 | 自写，`sys_prepared_xacts`；SQL 在 `internal/probe/txn.go` | — | 2PC 部分 `not_applicable` | 已验证 2026-09-26（`e2e/commands_test.go`，打磨后的文本断言和级别，node1 主库 + node2 备库） |
| E1 | `waits` | `wait.summary` | 05, 13 | 自写，`sys_stat_activity` 按等待事件和状态聚合；SQL 在 `internal/probe/wait.go` | `track_activities` | 正常 | 已验证 2026-09-26（`e2e/commands_test.go`，打磨后的文本断言和级别，node1 主库 + node2 备库） |
| A1 | `status` | `inst.info`、`inst.downstreams`、`inst.upstream`、`inst.databases`、`inst.disk` | 01, 02, 03 | 自写；SQL 在 `internal/probe/inst.go`；`inst.disk` 不是 SQL，是 statfs | — | 主库上 `inst.upstream` 为 `not_applicable`；远程运行时 `inst.disk` 为 `not_applicable` | `inst.info`、`inst.databases`、`inst.downstreams` 逐行、`inst.upstream`（备库 streaming 和主库 `not_applicable`）、`inst.disk`（socket 读到、TCP 为 `not_applicable`）、连接数用满 FAIL、`kbdiag_ro` 下无遮蔽：已验证 2026-09-26（`e2e/commands_test.go`，node1 主库 + node2 备库）；`inst.upstream` 的 WARN、遮蔽时的 `redacted[]`、`inst.disk` 的 `skipped`/`error`：未验证（只有 L1/L2，见注记）；2026-09-27 加的 `wal_receiver_timeout_s` 列和卡住的 walreceiver（`slot.sh`，备库视角）：已验证 2026-09-28（`TestStatus/stuck_walreceiver`，node2） |
| I2 | `slots` | `slot.list` | 16, 22 | 自写，`sys_replication_slots`；SQL 在 `internal/probe/slot.go` | — | 按角色取 LSN | 已验证 2026-09-26（`e2e/commands_test.go`，打磨后的文本断言和级别，node1 主库 + node2 备库） |
| F1 | `space` | `space.disk`、`space.wal`、`inst.databases`、`space.tablespaces` | 16, 25 | 自写；SQL 在 `internal/probe/space.go`；`space.disk` 是 statfs | — | 正常；远程运行时 `space.disk` 为 `not_applicable` | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestSpace`，node1 主库 + node2 备库，提交 `b9bfe35`）；`space.disk_full` FAIL 只有 L1/L2（要真把盘填满） |
| G2 | `freeze` | `freeze.databases`、`freeze.tables`、`freeze.limits` | 19 | 自写；SQL 在 `internal/probe/freeze.go` | — | 正常（年龄和主库相同） | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestFreeze`，node1 主库 + node2 备库，提交 `b9bfe35`）；年龄的 WARN/FAIL 只有 L1/L2（实验库年龄几千），停止线常数 2026-10-07 反汇编核实（见注记） |
| G1 | `vacuum` | `vacuum.tables`、`vacuum.progress`、`vacuum.settings` | 17, 18 | 自写；SQL 在 `internal/probe/vacuum.go` | `track_counts`、`autovacuum` | 表和进度 `not_applicable`，不判定 | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestVacuum`，node1 主库 + node2 备库，提交 `b9bfe35`），含 `dead_tuples.sh` 注入；kbdiag_ro 看别人的 VACUUM 时 phase 为 NULL 记 `redacted[]`（手工）；`vacuum.disabled`、`track_counts=off` 只有 L1/L2 |
| H2 | `archive` | `archive.status`、`archive.ready` | 16, 26 | 自写；SQL 在 `internal/probe/archive.go` | `archive_mode` | 正常；`archive_mode=on` 的备库不判定 | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestArchive`，node1 主库 + node2 备库，提交 `b9bfe35`）；`archive_command` 为空时 KES 的行为未核实 |
| A2 | `params` | `params.changed` | 27 | 自写；SQL 在 `internal/probe/params.go` | — | 正常 | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestParams`，node1 主库 + node2 备库，提交 `b9bfe35`），含 `pending_restart.sh` 注入，down 后标志清掉（手工） |
| I1+I4 | `repl` | `repl.downstreams`、`repl.sync`、`repl.replay`、`inst.upstream` | 20, 21, 28 | 自写；SQL 在 `internal/probe/repl.go`，`inst.upstream` 复用 | — | 按角色切换视角 | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestRepl`，node1 主库 + node2 备库，提交 `b9bfe35`）；`repl.sync_short` 只在 repmgr 降级前一两秒出现，测试按 kbdiag 读到的名单判两支；`repl.replay_paused` 只有 L1/L2（注入会卡住主库提交） |
| I3 | `cluster` | `cluster.nodes`、`cluster.events`、`inst.downstreams`、`cluster.sync` | 23, 24 | repmgr 自己的表（`repmgr.nodes`、`repmgr.events`）；SQL 在 `internal/probe/cluster.go` | — | 正常；`cluster.detached` 只在主库判 | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestCluster`，node1 主库 + node2 备库，提交 `b9bfe35`），含 `slot.sh` → `cluster.detached`；`cluster.primaries`、`cluster.inactive`、`cluster.role_mismatch` 只有 L1/L2 |
| F2 | `top-objects` | `object.tables`、`object.indexes` | 29 | 自写；SQL 在 `internal/probe/object.go` | — | 正常 | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestTopObjects`，node1 主库 + node2 备库，提交 `b9bfe35`） |
| F3 | `table <t>` | `table.info`、`table.size`、`table.stats`、`table.indexes`、`freeze.limits`、`vacuum.settings` | 17, 19, 30 | 自写；SQL 在 `internal/probe/table.go` | `track_counts` | `table.stats` `not_applicable` | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestTable`，node1 主库 + node2 备库，提交 `b9bfe35`），含 `table.sh` 注入 |
| D2 | `top` | `sql.top` | 10, 11, 12 | 自写；SQL 在 `internal/probe/top.go` | `sys_stat_statements.track`、`shared_preload_libraries` | 正常 | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestTop`，node1 主库 + node2 备库，提交 `b9bfe35`）（只有 `track=none` 的 skipped 一支；有数据那支只有 L1/L2，不改服务器配置） |
| D5 | `progress` | `progress.list`、`progress.checkpoint` | 15, 31 | 自写；SQL 在 `internal/probe/progress.go` | — | 正常 | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestProgress`，node1 主库 + node2 备库，提交 `b9bfe35`）；CREATE INDEX 的进度手工核对 |
| H3 | `checkpoint` | `checkpoint.last`、`checkpoint.stats`、`checkpoint.settings` | 13, 32 | 自写；SQL 在 `internal/probe/checkpoint.go` | — | 正常（restartpoint） | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestCheckpoint`，node1 主库 + node2 备库，提交 `b9bfe35`） |
| H1 | `wal` | `wal.position`、`space.wal`、`slot.list`、`archive.ready` | 16, 22 | 自写；SQL 在 `internal/probe/wal.go`，其余复用 | — | 回放位置、没有文件名 | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestWAL`，node1 主库 + node2 备库，提交 `b9bfe35`） |
| F7 | `seq` | `seq.list` | 33 | 自写；SQL 在 `internal/probe/seq.go` | — | 正常 | 已验证 2026-09-28（`e2e/v02_test.go` 的 `TestSeq`，node1 主库 + node2 备库，提交 `b9bfe35`），含 `seq.sh` 注入（FAIL、退出码 2，备库不判） |
| A4 | `license` | `license.info` | 34 | 自写；`get_license_validdays()` 和 `get_license_info()`（KES FAQ「License 相关」、V9 手册「License 管理」）；SQL 在 `internal/probe/license.go` | — | 正常（主备都判） | 已验证 2026-10-19（`e2e/v02_test.go` 的 `TestLicense`，node1 主库 + node2 备库，system 和 kbdiag_ro，未提交的工作区，基于 `6038450`）；WARN/FAIL：未验证（只有 L1/L2，见注记） |

注记：
- B1：`track_activities` 按当前连接的 `current_setting` 判断，关着就把 probe 标 `skipped`。实测发现，关掉之后已经 idle 的会话要等处理到 SIGHUP 才显示 `disabled`，所以不能靠逐行的 state 判断。`track_activity_query_size` 只决定 SQL 截断到多长，不是开关，不影响 status。被遮蔽的行统一以 `query='<insufficient privilege>'` 为标记；`backend_xid`/`backend_xmin` 不在遮蔽范围内。验证手段：L3 夹具取值 + L4 注入（诱饵是同时存在的长查询）+ L5 的 `kbdiag_ro` 一格；300 秒阈值用 §6.5 的 A（阈值缩放到 1 秒）测，没有真等 300 秒；`idle in transaction (aborted)` 只有 L1 覆盖，没有注入。L5 逐列断言了遮蔽值，但注入会话走本地 socket，client_addr 本来就是 NULL，所以"client_addr 被遮蔽"这一点没有被真正区分出来。只给某个会话关掉的情况（`ALTER ROLE ... SET` 或会话自己 SET）不走 `skipped`：那一行 state 是 `disabled`，state_age_s、wait_event* 是 NULL，query 是空串，而 xact_age_s、query_age_s 保留旧值（实测）；这类行记进 `redacted[]`（reason `track_activities_off`），verdict 给 UNKNOWN，由 L4 `untracked.sh` 验证；L5 同时断言 15 列齐全、顺序不变，`rows_affected` 等于输出里带标记的行数（`--limit 0` 下全部行都在输出里）。2026-09-26 打磨：文本默认只给汇总和不是 idle 的客户端会话，`--all` 列全部，`--active` 删除；JSON 不变。文本排版由 L2 golden 覆盖（草样和阶段 0 实采）；VM 上的文本断言（默认不列 checkpointer、`--all` 列出、`--all` 不改 JSON）和 `--active` 返回 64 已在 2026-09-26 两节点跑通（阶段 9）
- C1/B2：`sys_locks` 在 V8R6 上没有 `waitstart` 列，`wait_s` 用等锁会话的 `now()-state_change` 近似，是上限：语句开始后先干了别的再等锁，就会算长一点。L3 用 ksql 在调用前后各取一次 `now()-state_change` 夹住它。被两阶段事务挡住时 `sys_blocking_pids()` 返回 `{0}`，而 prepared 事务的锁行 pid 为 NULL（实测）；这种 blocker 在 finding 里写成"未提交的两阶段事务"，下一步指向 `kbdiag txn`，由 `prepared_waiter.sh` 注入验证（仅主库）。备库上建不了表也拿不到 AccessExclusive，`lock.sh` 在备库改用 advisory lock，所以备库行的 relation 是 NULL。阈值 10 秒用 §6.5 的 A 缩放到 1 秒测。非监控账号看不到别人的 `state_change`，`wait_s` 记进 `redacted[]`，verdict UNKNOWN（L5 一格）。阶段 0 实采：kbdiag_ro 能完整看到 `sys_locks`，只有 `wait_s` 因为要借 activity 的 `state_change` 而被遮蔽。2026-09-26 打磨：文本改成 blockers 段（挡住几个会话、在同一对象上持有什么锁；自己也在排队的写 queued ahead）加 waiting 段（按等待时长排）；advisory 等没有 relation 的锁按锁类型比对象，所以同一挡路者的多个 advisory 锁会一起列出。文本由 L2 golden 覆盖（5 份手排草样来自阶段 0 实采）；VM 上的文本断言（blocker 行第二列是 `1`、session 的 finding 不指向自己）2026-09-26 两节点跑通。2PC 挡路者自己的锁行（pid 为 NULL）阶段 0 没采到，是因为原始 ksql 带了 `pid <> sys_backend_pid()`，把 NULL 也滤掉了；阶段 9 实测它在，node1 上是 `kbdiag_inj_2pc` 的 RowExclusiveLock，文本 holds 显示它，JSON 也保留它（原来被 pid 非空的过滤丢掉，阶段 9 修）
- B4：`txn.long` 的 300 秒和 `txn.prepared` 的 900 秒都用 A（缩放到 1 秒）测；默认阈值下同一注入不出 finding 作为反例。备库上 `txn.prepared` 为 `not_applicable`（主库的 2PC 在备库查不到，实测）。2026-09-26 打磨：两条都只报 WARN，删 `--xact-fail`，`--prepared-fail` 改名 `--prepared-warn`；文本改成 oldest xid（按 2^32 取模比较，列出持有它的会话和 2PC）加 open transactions 加 prepared 三段；被遮蔽的会话 KES 仍给 xid/xmin（阶段 0 实采），所以照样列出、其余列写 `?`；什么都看不到的写 `N sessions hidden`（多半是 idle 会话，不是事务）；有一个来源没采到时 oldest xid 注明"可能有更老的"或写 unknown。文本由 L2 golden 覆盖（6 份手排草样来自阶段 0 实采）；VM 上的文本断言和改级别后的 e2e（WARN、退出码 1，`--xact-fail`/`--prepared-fail` 返回 64）2026-09-26 两节点跑通。主库上最老的 xid 是注入的那个（idle_txn、2PC），walsender 和槽不出现在 txn 里；备库分配不了 xid，列里写 `-`（实测）
- E1：锁等待注入后断言 waiter 落在 `Lock/relation`（备库 `Lock/advisory`）组里；`track_off` 下 `skipped`；`kbdiag_ro` 下三列遮蔽，`rows_affected` 等于遮蔽组的会话总数。只按会话做计数，不判断，所以没有 finding。2026-09-26 打磨：文本只列在干活的组（`Activity` 类等待是进程在主循环里空闲，归后台；state 为空且没有等待事件的也归后台；后台进程卡在其他等待上照样列出，state 写 `(background)`；遮蔽和 untracked 的会话只计数），按会话数、active 优先排，active 却没有等待事件的写 `(running)`，pids 最多列 10 个；idle 和后台进程合成一行 `not shown:` 计数。文本由 L2 golden 覆盖（5 份手排草样来自阶段 0 实采）；VM 上"KSH 进程归后台"的断言 2026-09-26 两节点跑通。阶段 9 发现 `ksh writer` 这类后台进程正在跑查询、又没有等待事件时被当成客户端会话列成 `(running)`；用户选 A：SQL 加一列后台进程 pid（`array_agg ... filter`，排除 client backend、parallel worker 和被遮蔽的行），只给文本用、不进 JSON，2026-09-26 两节点用 system 和 kbdiag_ro 实跑核对过取值（遮蔽行为 NULL）；L2 用阶段 9 实采复原那一刻，e2e 断言后台 pid 不出现在 `(running)` 行（这个竞态很少碰上，e2e 通过不能说明碰上过）；后台进程卡在真正等待上照样列出这一条只有 L2
- A1：连接数用 `sys_stat_database.numbackends` 求和，只数连到库的后端，不含后台进程。L3 逐项和 ksql 比：启动时间、`max_connections`、保留连接、数据目录、端口、库名列表、下游（主库 1 行、备库 0 行，`application_name`/`state`/`sync_state` 逐行比）、上游（备库上和 `sys_stat_wal_receiver` 比）、磁盘（和 `df -B1` 比，允许采集间隔内的小差）。没有 CONNECT 权限时库大小为 NULL，记进 `redacted[]` 但不影响 verdict；这一点只有 L2 覆盖，VM 上所有库对 `kbdiag_ro` 都可连。`inst.connections` 只有 FAIL（已用 ≥ 可用），用 L4 `conn.sh` 真实填满测（两节点）；填满时 kbdiag 自己的 system 连接走保留槽仍连得上（DS-03）。80% WARN 和 `--conn-warn`/`--conn-fail` 2026-09-26 删除：因应用而异，没有客观线。`inst.upstream` 的 WARN（备库没有接收进程或状态不是 `streaming`）目前只有 L1/L2，还没有注入：`slot.sh` 用 SIGSTOP 暂停 walreceiver，进程还在，共享内存里的 status 停在 `streaming`，造不出这两种（只会让 `last_msg_age_s` 一直涨）——2026-09-27 起这正好是第三种：last_msg 超过 `wal_receiver_timeout`（从 `sys_settings` 按单位换算成秒，列 `wal_receiver_timeout_s`，实采 30000 ms）时 WARN，e2e 在备库视角用 `slot.sh` 测（2026-09-28 node2 通过）；而停实例会被 kbha 拉起，注入方法待定。用户 2026-09-26 定为已知限制：先不为它动 sudo 或集群网络，等 slots 或复制延迟打磨做复制中断注入时顺带补上。非监控账号：和 PG 不同，KES V8R6 对不授任何监控角色的 `kbdiag_ro` 放开了 `sys_stat_replication` 全部列、`sys_stat_wal_receiver` 全部列和 `current_setting('data_directory')`（2026-09-26 两节点 ksql 和 L5 实测；同一账号看别人会话的 SQL 仍是 `<insufficient privilege>`），所以 status 在 `kbdiag_ro` 下没有遮蔽、verdict 和 system 一样。代码仍保留 PG 式遮蔽的处理（`state`/`sync_state` 为 NULL 记 `redacted[]` 不影响 verdict；upstream `status` 为 NULL 记 `redacted[]`、备库 UNKNOWN；`data_directory` 看不到时 `inst.disk` 为 `skipped`），这些分支只有 L2 覆盖，VM 上造不出来。`inst.disk` 只展示、不参与 verdict
- I2：主库上的槽由 `slot.sh`（暂停备库 walreceiver）造成 inactive；备库上的槽由 `standby_slot.sh` 建，保留的 WAL 必须按 `sys_last_wal_replay_lsn()` 算（备库上 `sys_current_wal_lsn()` 报错），L3 断言它非空且 ≥ 0。2026-09-26 打磨：`slot.inactive` 从 FAIL 改 WARN；symptom 的 WAL 量改用和 pg_size_pretty 一致的单位（原来一律按 MB 取整，45 kB 会写成 0 MB）；逻辑槽的 catalog_xmin 写进 symptom 和 evidence（实验环境 wal_level=replica 建不了逻辑槽，只有 L1/L2）；next 改指 `kbdiag status` 并说"到这个槽的下游节点上运行"；文本按不活跃、保留 WAL 多少排序。文本由 L2 golden 覆盖（5 份手排草样来自阶段 0 实采）；改级别后的 e2e（`slot.inactive` WARN、退出码 1，主库 `slot.sh` 和备库 `standby_slot.sh`）2026-09-26 两节点跑通，`kbdiag_ro` 输出和 system 一致
- F1（v0.2 阶段 2，云会话）：`space.disk` 是 `inst.disk` 之外第二个 statfs，路径是 data_directory、`data_directory/sys_wal`（常是指向另一块盘的符号链接，statfs 跟过去）和 location 非空的表空间；按设备号 `st_dev` 合并同一文件系统；任何一个目录 stat 失败整条 probe 为 `error`（不带行，同 PRD §5）。`space.tablespaces` 的大小按权限用 CASE 包住（CREATE 权限、当前库的默认表空间、`sys_monitor` 成员），因为 kbdiag_ro 调 `pg_tablespace_size(sys_global)` 会让整条 SQL 失败（阶段 0 实采）；`sys_monitor` 这个角色名和这条 CASE 2026-09-28 在 VM 上跑通。`space.wal` 对 kbdiag_ro 是 `skipped`（`sys_ls_waldir` 被拒，实采）。只判一条（用户 2026-09-27 定）：数据目录或 WAL 目录所在文件系统的可用空间不到一个 WAL 段（`space.wal` 的 `wal_segment_bytes`）时 `space.disk_full` FAIL，只有 L1/L2（造不出满盘）；其余只展示，有 probe 没采到或有大小看不到就是 UNKNOWN。L2 golden 来自阶段 0 实采（node1 system、kbdiag_ro）加手造的多文件系统和错误。2026-09-28 VM 已验证：两条 SQL 实跑、CASE 的权限分支、kbdiag_ro 下的 UNKNOWN；实验环境的 `sys_wal` 不是符号链接，跨文件系统的合并只有 L2。远程运行（`space.disk` not_applicable）verdict 是 UNKNOWN；某个表空间 statfs 失败时 probe 是 error 但保留数据目录和 WAL 两行照判（审查 2026-10-07）
- G2（v0.2 阶段 3，云会话）：WARN 线是服务器参数 `autovacuum_freeze_max_age`（multixact 用 `autovacuum_multixact_freeze_max_age`），FAIL 线是 PG12 内核的 xidStopLimit（回卷线 2^31 − 1 之前 100 万；multixact 是之前 100；常数写在 `facts.XIDStopAge`、`MXIDStopAge`；PG14 才改成 300 万，阶段 3 审查纠正）——KES V8R6 相同：2026-10-07 反汇编 V008R006C009B0014 的 `kingbase`，`TransactionIdLimitSet` 是回卷线 = oldest + 0x7fffffff、停止线 = 回卷线 − 0xf4240、警告线再减 0x989680，`MultiTransactionIdLimitSet` 停止线 = 回卷线 − 0x64；没有文档，实测造不出来（KES 拒绝改目录表，强制 autovacuum 会把年龄压回去）。`relfrozenxid = 0` 的表（实采 `_kingbase_loginfo` 和它的 TOAST）`age()` 是 2147483647，SQL 排除。xid 和整数比较按文本比（`relfrozenxid::text <> '0'`），因为 PG12 内核的 xid 没有和整数的 `<>`。表只展示、不单独判（库的年龄就是它最老的表）；表大小用 `relpages × block_size` 估算，不用 `pg_total_relation_size`（它对每个表加 AccessShareLock，一个 VACUUM FULL 就能让整条 probe 在 lock_timeout 上失败）。库名带空格或引号时 next 的 `-d` 加引号，带控制字符时改成 `kbdiag freeze --json`（同 txn 对 gid 的做法）。tables 没采到不影响 verdict（只展示）。limits 没采到时只能判 FAIL，年龄在停止线以下就是 UNKNOWN。L2 golden：node1 实采（OK）、手造的 2.1 亿年龄（WARN，备库视角）和边界（停止线、int32 最大、控制字符库名、limits/tables 采集失败）
- G1（v0.2 阶段 4，云会话）：触发线由 rule 从 `reloptions` 原样数组算（`autovacuum_vacuum_threshold`、`autovacuum_vacuum_scale_factor` 覆盖，`autovacuum_enabled` 取 PG 的布尔写法），不依赖 `pg_options_to_table` 在 KES 上是否可用。备库上 `sys_stat_user_tables` 全是 0（实采），autovacuum launcher 也不在（`vacuum_node2_sys_workers` 0 行），所以表和进度 `not_applicable`、不判定。`vacuum.progress` 在阶段 0 两个账号都是 0 行（当时没有 vacuum 在跑），kbdiag_ro 看别人的 vacuum 时 phase、relation、计数都是 NULL（2026-09-28 手工实跑），代码按 NULL 记 `redacted[]`。修复 SQL 里的表名按 quote_ident 的规则加引号（含 PG12 的非 unreserved 关键字），带控制字符或格式字符的改指 `--json`。触发线按服务器的 float4 算；`autovacuum_enabled` 按 parse_bool 认前缀（`fa`、`of` 也是 false）。`track_counts=off` 时 `vacuum.tables` 为 `skipped`（计数器不再动，不能当成当前值），`vacuum.disabled` 照报。修复语句里的 `sys_reload_conf()` 存在（2026-09-28 核实）。L4 注入 `e2e/inject/dead_tuples.sh`（2026-09-28 VM 通过）
- H2（v0.2 阶段 5，云会话）：客观线是"最后一次失败晚于最后一次成功"（或从没成功过而有失败时间）；`archive_command` 为空时不判（归档进程不再尝试，旧的失败会一直是"最后一次"），实验环境天然如此（阶段 0 实采：failed 17961，最后成功 2026-09-16），VM 上不用注入。先排除主动配置：`archive_mode=off` 不判；`archive_mode=on` 的备库不归档（PG12 行为，实验环境是 always，未验证），不判。`archive_command` 为空时文本只写 `(empty)`，不判（PG 文档说 WAL 会一直留着，KES 没实采；用户 2026-09-27 定按建议，VM 核实后再说）。`archive.ready` 对 kbdiag_ro 是 skipped（实采），它只展示，不影响 verdict。L2 golden：node1 system（WARN）、node2 的 kbdiag_ro（OK，ready skipped）、手造的从没成功/关闭/备库 on/控制字符
- A2（v0.2 阶段 6，云会话）：只列有人设过的参数（`source` 不是 default、override、client、session；kbdiag 自己的连接参数是 client），加上所有 `pending_restart` 的：原来是默认值的参数被 `ALTER SYSTEM` 改了、还没重启时 `source` 仍是 default、`sourcefile` 为 NULL（VM 2026-09-28 实采，阶段 13 修，之前这种最常见的情况一条都报不出来），finding 里就不写位置。客观线是服务器的 `pending_restart`；实验环境没有（`params_*_pending` 0 行），L4 注入 `e2e/inject/pending_restart.sh`：`ALTER SYSTEM` 把 `max_files_per_process` 加一再 reload，撤注入先把运行值写回、reload、等标志清掉，再 RESET（PG12 的 reload 只在文件值等于运行值时清标志，只 RESET 会一直挂到重启；阶段 6 审查纠正），不重启（2026-09-28 VM 核实 down 后 `pending_restart=f`、`sys_file_settings` 0 行）。kbdiag 自己连接时设的四个参数（application_name、default_transaction_read_only、lock_timeout、statement_timeout）来源是 client，配置里的值看不到；按角色、按库的设置只看得到当前角色和库的；文本里写明。kbdiag_ro 的 `sourcefile`/`sourceline` 是 NULL、少 27 行超级用户专属参数（实采），记 `redacted[]`、没有 finding 时 UNKNOWN。不做 `params <pattern>`（用户 2026-09-27 定按建议）；`sys_file_settings.error` 不看（kbdiag_ro 调不了；用户 2026-09-27 定按建议先不做）。修复语句里的 `sys_reload_conf()` 存在（2026-09-28 核实）
- I1+I4（v0.2 阶段 7，云会话）：落后字节按本节点当前位置算（主库 `sys_current_wal_lsn()`，备库按收到和回放中较远的，级联 walsender 发到这里）。`repl.sync_short` 只在 `synchronous_commit` 是 on/remote_write/remote_apply 时判（这是 kbdiag 这个连接的值，按角色或库另设的看不到）；要几个从名单解析（`ANY/FIRST N (...)`、`N (...)`、`a, b`，带引号的名字可以含逗号和括号），有几个直接数服务器给的 `sync_state` 为 sync/quorum 的（服务器自己挑候选：streaming 或 stopping、flush 有效、名字不分大小写），解析不了的名单不判、UNKNOWN。OK 不代表提交在流动：remote_apply 下候选停止回放，它仍算候选，只能从 replay_lag 看出来。阶段 0 实采：备库 walreceiver 暂停后主库 `sys_stat_replication` 0 行，而同步提交没有卡住（2026-09-28 从 hamgr.log 证实：repmgr.conf 是 `synchronous='quorum'`，备库断开约 2 秒内 repmgrd 把 `synchronous_standby_names` 清空降成异步，重连后改回；不是 KES 内核行为），所以 symptom 写"要么提交在等，要么已经不等了"，只报 WARN。备库最近回放的事务在空闲主库上能到 7 小时（实采），只展示，收到=回放时写 caught up。`repl.replay_paused` 只有 L1/L2：实验环境是 `ANY 1( node2)` 加 remote_apply，暂停备库回放会让主库上所有提交（包括 repmgrd、kbha 的）一直等，阶段 7 审查指出后删了注入脚本；修复语句里的 `sys_wal_replay_resume()` 存在（2026-09-28 核实）。主库上 `slot.sh` 应该造出 `repl.sync_short`；备库上同一次注入应该造出卡住的 walreceiver（`inst.upstream`，last_msg 超过 `wal_receiver_timeout`，用户 2026-09-27 选 B）。`sys_stat_wal_receiver.conninfo` 不采（可能带密码）。备库上的当前位置不用 `greatest`：KES oracle 模式下它遇到 NULL 就返回 NULL（2026-10-07 实测 `greatest(1, null)` 为 NULL），只靠归档恢复的备库收到位置是 NULL，改用 CASE
- I3（v0.2 阶段 8，云会话）：元数据在 `esrep` 库（阶段 0），kbdiag 只占一个连接，所以 `cluster` 没给 `-d` 时连 `esrep`。先查 `sys_namespace` 有没有 `repmgr`（所有人可读；`to_regclass` 在没有 USAGE 的 schema 上的行为没实采），没有就 `not_applicable`；kbdiag_ro 查表被拒（实采 `permission denied for schema repmgr`）→ skipped、UNKNOWN。本节点先问 repmgr 扩展的 `get_local_node_id()`（存在才调，repmgrd 设在共享内存里，可能没有；2026-09-28 实测 node1=1、node2=2），再按 `slot_name = primary_slot_name` 认（实采 node1 `repmgr_slot_1`、node2 `repmgr_slot_2`，node1 的这个值在 `kingbase.auto.conf`，是它当过备库留下的；从没当过备库的主库可能没有，这正是先问函数的原因）。没有 `esrep` 库（3D000）时退回默认库，由它报 `not_applicable`。kbdiag_ro 的 reason 附上要授予的权限。备库有没有挂上来按 walsender 的 application_name 对节点名（不分大小写，实采 `node2` = `node2`）。`repmgr cluster show` 的 Status 列（逐个连节点）做不了。L4：`slot.sh` 暂停备库 walreceiver → 主库 `cluster.detached` WARN（阶段 0 实采 `repmgr cluster show` 同时报 not attached，退出码 25）。`esrep` 拒绝这个用户（服务器返回任何错误）时退回默认库、元数据 skipped，不给 69；显式 `-d` 的库没有 repmgr schema 时 skipped 不是 not_applicable（审查 2026-10-07）。`cluster.sync`（2026-10-07）：主库上读本节点的 repmgr.conf（`sys_bindir` 来自 esrep 的 `repmgr.conf` 表，路径 `$sys_bindir/../etc/repmgr.conf`，用 `node_id`、`data_directory` 核对），和 `current_setting('synchronous_standby_names')` 对照；被 repmgrd 清空后 KES 返回空串（VM 实测）。两节点 e2e 已验证：主库健康时 `synchronous` 和文件一致、名单和 ksql 一致，备库 not_applicable，`slot.sh` 注入时 `cluster.detached` 加 `cluster.sync_degraded`（以 kbdiag 读到的名单为准）；`slot.sh` 的 down 会等名单恢复。repmgrd 没切回来那一支只有 L1/L2
- F2（v0.2 阶段 9，云会话）：精确大小（`pg_total_relation_size` 等）。它们对每个关系加 AccessShareLock，有表被 AccessExclusiveLock 锁着（VACUUM FULL、TRUNCATE、多数 ALTER TABLE）时整条 probe 在 lock_timeout 上 skipped，不给部分结果；freeze 为此改用了 relpages 估算，这里不改：top-objects 要回答"现在谁占了空间"，估算在批量导入后不准。覆盖全部 schema（系统表偶尔也大）；分区表本身是 0，分区各自列出，文本写明。堆 = `pg_table_size` 减 TOAST（含 FSM/VM，三部分加起来等于总大小）。查询期间被删掉的表大小是 NULL（`try_relation_open`），外层过滤掉，不然整条 probe 会因为扫 NULL 失败。TOAST 表的索引按父表 relkind 排除（也排除 `pg_toast_temp_N`）。lock_timeout 时文本提示去看 `kbdiag locks`。kbdiag_ro 看到的大小和 system 相同（实采）；unlogged 表在备库上读成 0（阶段 9 审查指出，未实采）。查询期间被删掉的表，三个大小函数谁先碰到都可能是 NULL，三列都过滤（审查 2026-10-07；原来只过滤总大小）
- F3（v0.2 阶段 10，云会话）：名字用 `to_regclass($1::text)` 参数绑定解析（实采：`kbdiag_inj_tbl` 和 `KBDIAG_INJ_TBL` 解析到同一张表，`public."KBDIAG_INJ_TBL"` 是 NULL），找不到给 0 行，命令 UNKNOWN（3）加 stderr 提示，同 `session <pid>`；空名字是 64。解析到索引、视图、序列时同样 UNKNOWN，文本写明是什么。其余 probe 用 oid 参数。解析和大小分成两个 probe（阶段 10 审查）：大小函数要加锁，表被 VACUUM FULL 之类独占时 `table.size` 在 lock_timeout 上 skipped，文本提示 `kbdiag locks`，其余照常采到；`table.info` 没采到时后面的 probe 是 skipped（不是"没有这张表"的 not_applicable）。统计视图用 `sys_stat_user_tables`、`sys_statio_user_tables`、`sys_stat_user_indexes`（实采过的），所以系统表、分区表、TOAST 表没有统计行（`table.stats` 0 行，文本写 statistics: none 和原因）；`track_counts=off` 时 `table.stats` skipped。全局 autovacuum 或 track_counts 关着时同样报 `vacuum.disabled`。判定复用 `ageFinding`（freeze.table_age）和 `VacuumThreshold`（vacuum.table_disabled）。修复 SQL 按 quote_ident 加引号；名字带控制字符时写 `<table>`，让读者用自己输入的名字。注入 `e2e/inject/table.sh` 重建阶段 0 的测试表（2026-09-28 VM 通过）。`table.indexes` 的大小只在 `table.size` 读到时才读（`pg_relation_size` 对索引加锁，VACUUM FULL、CLUSTER、TRUNCATE 独占着索引），否则 `bytes` 是 NULL，列表照常（审查 2026-10-07）
- D2（v0.2 阶段 11，云会话）：先从 `sys_extension` 找扩展装在哪个 schema（然后按 schema 限定读视图，不走 search_path，别的对象顶替不了；阶段 11 审查），再看 `sys_stat_statements.track`（`sys_settings` 里没有这一行说明库没加载）；没装、没加载就 `skipped` 写明怎么开。本连接看到 `track=none` 时照样读（角色、库可以自己设 track，旧数据 save=on 也会留着），一行都没有才 `skipped` 写明开关、UNKNOWN（感知开关：查到空要分清"真的没有"和"没开"）；有行时文本注明。`track=all` 时比例会把函数里的语句和调用者重复算（1.11 没有 toplevel 列），文本注明。并列时按总时间、次数、queryid、文本排，结果稳定。实验环境 `track=none`，VM 上天然测这一支；有数据的一支只有 L2（阶段 0 在一个会话里 `SET track='top'` 采的样本），VM 上要改服务器配置才能造，不做（用户 2026-09-27 定按建议）。列名按 1.11 的 `total_exec_time`/`mean_exec_time`（实采）；`sys_stat_statements_info` 不存在，重置时间拿不到，标题写明。用户名用 PG 内核的 `pg_get_userbyid`（没实采）。kbdiag_ro 看别人的语句：query 遮蔽、queryid 为 NULL、数值可见（实采），记 `redacted[]`、UNKNOWN。`--by` 在 Go 里排，JSON 行也按它排、受 `--limit` 截断
- D5（v0.2 阶段 14，云会话）：PG 的三个进度视图用一条 UNION ALL 并成同一组列，KES 特有的 checkpoint 视图单独一个 probe（阶段 0：V8R6 只有这四个；checkpoint 视图只实采到列名，值都 cast，`start_time` 也 cast 成 timestamptz，出错时不连累另三个；审查后拆开）。已做/总量按阶段取（审查纠正：块计数在扫描结束后停在最后的值，索引阶段、排序加载阶段要换计数）；运行时长从 `xact_start` 算，同 `vacuum.progress`。被遮蔽的行 phase、relid、计数都是 NULL（PG12），backend_type 也被遮蔽，这时命令写 `VACUUM or autovacuum`，不说成手工（同一个视图被遮蔽时 phase 等为 NULL 已在 `vacuum` 下手工核实，2026-09-28；`progress` 的遮蔽分支没单独实跑，只有 L2）。有数据的实采只有一行 CREATE INDEX（`progress_node1_sys_index_running`），golden 用它；运行时长是编的（实采没有开始时间）。被遮蔽的 CREATE INDEX、CLUSTER 行 `command` 是 NULL（2026-10-07 VM 实测：原来让整条 probe 报 `cannot scan NULL into *string`），SQL 用 coalesce 写成 `CREATE INDEX or REINDEX`、`CLUSTER or VACUUM FULL`，e2e `TestProgress` 加了这一支
- H3（v0.2 阶段 15，云会话）：`sys_stat_bgwriter` 是 PG12 的列（实采）；时间从毫秒换成秒。`sys_control_checkpoint()` 给最近一次 checkpoint（kbdiag_ro 可调，实采）。只展示：被请求的 checkpoint 多了说明 `max_wal_size` 相对写入量小，但累计计数算不出服务器自己用的 `checkpoint_warning` 间隔；`buffers_backend_fsync > 0`（node2 实采是 9）表示 fsync 请求没能交给 checkpointer（队列满，或 checkpointer 当时没在跑），只展示、不报 WARN（用户 2026-09-27 定按建议）。阶段 15 审查纠正三处（按 PG12 源码）：备库的计数是 restartpoint 尝试（没有新记录时每 15 秒一次），文本不给比例；备库控制文件的 checkpoint 时间是主库写记录的时间；`buffers_backend` 还含关系扩展、环形缓冲、startup，文本写成 backends and others。参数按各自的单位换算，不再假定 s/MB。实验环境 `checkpoints_req` 为 0，只能看阴性
- H1（v0.2 阶段 16，云会话）：新 probe 只有 `wal.position`，其余复用 `space.wal`、`slot.list`、`archive.ready`（同一 probe、同样的列）。备库上 `sys_current_wal_lsn()`、`sys_walfile_name()` 报错（实采），CASE 挡住。只展示：槽和归档各自在 `slots`、`archive` 里判，这里只指过去，不让同一个问题三处各报一次。实采：`sys_replication_slots` 没有 `wal_status`/`safe_wal_size`，参数里没有 `max_slot_wal_keep_size`，说不出槽会不会被作废。kbdiag_ro 调不了 `sys_ls_waldir`、`sys_ls_archive_statusdir`，UNKNOWN
- F7（v0.2 阶段 17，云会话）：剩余次数和已用比例在 rule 里用 `math/big` 精确算（bigint 序列跨满 int64，int64 相减会溢出），按步长和方向取上限或下限。客观线只有"取不出下一个值"（FAIL：nextval 报错，插入失败），会循环的不算；快用完的阈值（digoal 的 10 万/1 万/1000）是经验值，只展示比例（用户 2026-09-27 定按建议不报 WARN）。kbdiag_ro 的 `last_value` 全是 NULL（实采），和"从没调用过"一样，所以 SQL 加 `has_sequence_privilege(oid, 'SELECT, USAGE')` 分开（PG 内核函数，没实采；按 oid 而不是名字，阶段 17 审查）。备库不判（序列值是 WAL 副本，预写 32 个）。修复语句：序列自己的限值比类型小就挪它，否则 int/smallint 改 bigint（列要先改），bigint 换键。redacted 的提示是授予序列 SELECT，不是 sys_monitor。注入 `e2e/inject/seq.sh`（`maxvalue 3` 取到头，2026-09-28 VM 通过）。序列背后列的类型错配没做（要查 `sys_depend`；用户 2026-09-27 定按建议先不做）
- A4（2026-10-19）：一条 SQL 取 `get_license_validdays()` 和 `get_license_info()`；后者是一段 text，每行 `名称 --- 启用 --- 值` 或 `名称 ------ 禁用`，第一行 `License Type --- <路径>`，在 probe 里解析（`internal/probe/license.go`，按实采格式测）。V8R6C9 没有手册里说的 `license_information` 视图（实采）。两个函数 PUBLIC 可执行，备库也能调用（实采）。不取用户名称、项目名称、序列号：诊断用不到，又是客户信息；实验室的授权是一份真实客户的，所以 capture `license_node1_sys_info.txt` 把这三项换成了 `<redacted>`。实验室两台都是永久授权（-2），快到期和已过期造不出来（要一份快到期的授权文件），WARN/FAIL 只有 L1/L2。有效期间 0、MAC 全 0、最大连接数 0 是什么意思手册没写，文本原样展示，不加解释。next 里的换授权步骤 `SELECT sys_reload_license('<file>')` 来自 KES FAQ 4.5，函数在 V8R6C9 上存在（`sys_proc`），但没在 KES 上执行过（实验室授权是永久的，换授权是写操作）；`sys_ctl` 的写法分版本：V8R6C9 的 `--help` 是 `sys_ctl reload_license LICENSE_FILE`，V9 FAQ 是 `sys_ctl -D <data> reload_license -L <file>`（审查发现原先只写了 V9 的写法）。"不用重启"也只是 FAQ 的说法，note 里写明。

填写规则：
- probe_id 格式 `<域>.<对象>`，和 finding.id 共用域前缀（PRD §5）；上表的 probe_id 和 PRD §5.1 示例一致；一个 probe 就是一条 SQL（例外：`inst.disk`、`space.disk` 是 statfs），列名属于契约
- "SQL 出处"写来源 URL/文件，或"自写"；"验证状态"写 `未验证` 或 `已验证 YYYY-MM-DD`，只在 L3/L4 在 VM 上跑通后改
- 用了 L4 以外的覆盖手段（engineering.md §6.5 的 A~E）或有没覆盖到的部分，写在该行下方的注记里

---

## A. 实例与配置

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| A1 | `status` | 版本、角色（主/备）、每个下游备库、上游和 WAL 接收状态、启动时长、连接数/可用数、库列表和大小、数据目录、端口、数据目录所在磁盘 | ora `version`、pgmetrics | `version()`、`sys_is_in_recovery()`、`sys_postmaster_start_time()`、`sys_database`、`sys_stat_replication`、`sys_stat_wal_receiver`、statfs | v0.1 |
| A2 | `params [pattern]` | 参数当前值、来源（默认/配置文件/ALTER SYSTEM）、是否待重启生效；可只看非默认值 | ora `params` | `sys_settings`（`source`、`pending_restart`） | v0.2 |
| A3 | `ext` | 装了哪些扩展、哪些在 `shared_preload_libraries` 里 | pgmetrics | `sys_extension`、`sys_available_extensions` | 待排 |
| A4 | `license` | License 类型、到期时间、剩余天数 | —（KES 特有） | `get_license_validdays()`、`get_license_info()`（2026-10-19 实采） | 下一版（用户 2026-10-19 同意提前） |
| A5 | `ready` | 可观测性就绪：KWR/KSH、`log_checkpoints`、`log_lock_waits`、`log_min_duration_statement`、`track_io_timing` 开没开——出事时能不能拿到证据 | 案例 1 的教训 | `sys_settings` | 待排 |

## B. 会话与连接

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| B1 | `sessions` | 当前会话列表，按状态/用户/应用/库/客户端过滤；标出长时间运行和 idle in transaction | ora `sessions`、pgmetrics | `sys_stat_activity` | v0.1 |
| B2 | `session <pid>` | 单会话详情：完整 SQL、事务开始时间、当前等待、持有哪些锁、是否被人挡住、客户端地址 | ora `fulltext`、`last_sql_hash` | `sys_stat_activity` + `sys_locks` + `sys_blocking_pids()` | v0.1 |
| B3 | `conn` | 连接数分布：按用户/应用/库/客户端 IP/状态汇总，离上限还有多远 | pgBadger（连接统计）、pgmetrics | `sys_stat_activity` 聚合 | v0.2 |
| B4 | `txn` | 长事务、idle in transaction、最老的 `backend_xmin` 是谁；**以及未结束的两阶段提交（2PC）事务**，它们同样会压住视界，而且没有对应会话，容易被漏掉 | pgmetrics、digoal `pg-bloat-root-cause` | `sys_stat_activity`、`sys_prepared_xacts` | v0.1 |

## C. 锁

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| C1 | `locks` | 谁在等锁、被谁直接挡住、等了多久、锁的对象和模式 | ora `wait_txlock`、`hold_txlock` | `sys_locks` + `sys_blocking_pids()` | v0.1 |
| C2 | `locks --table <t>` | 某张表上现在有哪些锁 | pgmetrics | `sys_locks` 按 relation 过滤 | 待排 |
| C3 | `locks --tree` | 多级阻塞链，一直追到源头 | ora `hold/wait_txlock` 组合 | 递归 `sys_blocking_pids()` | 待排（连环分析的第一步） |

## D. SQL

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| D1 | `running` | 正在执行的 SQL，按已运行时长排序 | ora `execute` | `sys_stat_activity`（`state='active'`） | v0.1 |
| D2 | `top [--by time\|calls\|io\|temp\|rows]` | 累计 Top SQL（**明确标注是累计值及统计起点**） | ora `top_*`、pg_profile | `sys_stat_statements` | v0.2 |
| D2b | `top --interval 60s` | **最近** N 秒的 Top SQL：采两次样取差值，只看当下；如果两次采样之间统计被重置过，就拒绝计算 | digoal `pg-top-sql-analyze`、`pg-perf-insight` | 同上 | 待排 |
| D3 | `sqlstat <queryid>` | 单条 SQL 的执行统计：次数、平均/最大耗时、IO、临时文件 | ora `sqlstats` | `sys_stat_statements` | 待排 |
| D4 | `plan <queryid\|sql>` | 执行计划（只 EXPLAIN，不执行；带 ANALYZE 需显式参数） | ora `plan`/`eplan` | `EXPLAIN` | 待排 |
| D5 | `progress` | 正在进行的 VACUUM / CREATE INDEX / CLUSTER / CHECKPOINT 进度（V8R6 没有 ANALYZE、basebackup 的视图） | ora `longops` | `sys_stat_progress_*` | v0.2（后备队列，用户 2026-09-27 同意提前） |
| D6 | `temp` | 谁在用临时文件、用了多少 | ora `sql_use_temp_segment`、`tempu` | `sys_stat_database.temp_bytes`、`sys_stat_statements` | 待排 |

## E. 等待与负载

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| E1 | `waits` | 此刻各会话在等什么，按等待事件汇总 | ora `events` | `sys_stat_activity`（`wait_event_type`/`wait_event`） | v0.1 |
| E2 | `ash [分钟]` | 过去 N 分钟的活跃会话历史（按时间/等待事件/SQL 汇总） | ora `ash`、`ash_sql` | KSH（`sys_kwr.collect_ksh` 开启时），否则说明缺失 | 待排 |
| E3 | `host` | 主机 CPU/内存/负载/磁盘 IO（仅本机运行时） | pgmetrics（system stats） | `/proc` | 待排 |

## F. 空间与对象

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| F1 | `space` | 库大小、表空间大小、磁盘剩余、WAL 目录大小 | ora `space` | `pg_database_size`、`sys_tablespace`、`statfs` | v0.2 |
| F2 | `top-objects` | 最大的表/索引 Top N（含 TOAST） | ora `segsize` | `pg_total_relation_size` | v0.2 |
| F3 | `table <t>` | 单表概况：大小、行数估计、死元组、最近 vacuum/analyze、索引列表、年龄 | ora `tabstats`、`optstats`、`idxdesc` | `sys_stat_user_tables`、`sys_class`、`sys_index` | v0.2 |
| F4 | `colstats <t>` | 列统计：NULL 比例、distinct、相关性 | ora `colstats` | `sys_stats` | 以后 |
| F5 | `bloat` | 表/索引膨胀：默认用估算（快）；加 `--exact <t>` 对单表用 kbstattuple 精确测量（会扫全表，需显式指定） | ora `tab_frag`/`index_frag`、pgmetrics、digoal `pg-find-bloat` | 估算 SQL；KES 文档里的 `kbstattuple` 扩展 | 待排 |
| F6 | `indexes --unused\|--dup` | 从未使用、重复的索引。要把 digoal 列出的误判点写进输出：统计起点（`stats_reset`、重启时间）；**备库上的扫描不计入主库**；支撑外键的索引不建议删；分区表要把所有分区加起来看；账号权限不足时结果会不全 | pganalyze、pg_profile、digoal `pg-find-unused-index` | `sys_stat_user_indexes`、`sys_index`、`sys_constraint` | 待排 |
| F7 | `seq` | 快用完的序列：剩余可调用次数；int/smallint 类型的序列单独标出 | pgmetrics、digoal `pg-runtime-risk` | `sys_sequences` | v0.2（后备队列，用户 2026-09-27 同意提前） |
| F8 | `partitions <t>` | 分区表的分区列表和大小 | — | `sys_inherits`、`kdb_partman` | 以后 |

## G. 维护（vacuum / 冻结）

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| G1 | `vacuum` | 死元组最多的表、最近 autovacuum 时间、当前在跑的 autovacuum worker | pgmetrics、pgBadger | `sys_stat_user_tables`、`sys_stat_activity` | v0.2 |
| G2 | `freeze` | 库级、表级事务年龄，离回卷还有多远 | pgmetrics | `age(datfrozenxid)`、`age(relfrozenxid)` | v0.2 |
| G2b | `freeze --buckets` | 冻结风暴风险：按年龄分桶，看有多少表、多大体量会在相近时间一起触发 freeze | digoal `pg-runtime-risk` | 同上 + `pg_total_relation_size` | 待排 |
| G3 | `stats-age` | 统计信息是否过时：自上次 analyze 以来的修改量占触发阈值的百分比；从未 analyze 的表；表级 reloptions 覆盖了全局阈值的情况 | digoal `pg-runtime-risk` | `sys_stat_user_tables.n_mod_since_analyze`、`sys_class.reloptions` | 待排 |

## H. WAL / 检查点 / 归档

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| H1 | `wal` | 当前位置、`sys_wal` 目录大小、谁在保留 WAL（槽/`wal_keep_segments`/归档）；生成速率要两次采样，不在这一版 | pgmetrics | `sys_current_wal_lsn()`、`sys_replication_slots` | v0.2（后备队列，用户 2026-09-27 同意提前；速率待排） |
| H2 | `archive` | 归档是否正常：失败次数、最后成功/失败时间 | pgmetrics | `sys_stat_archiver` | v0.2 |
| H3 | `checkpoint` | 检查点频率、定时 vs 请求触发比例、bgwriter 统计 | pgBadger、pg_profile | `sys_stat_bgwriter` | v0.2（后备队列，用户 2026-09-27 同意提前） |

## I. 复制与集群

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| I1 | `repl` | 主库视角：备库列表、各阶段延迟（write/flush/replay）、同步/异步 | pgmetrics | `sys_stat_replication` | v0.2 |
| I2 | `slots` | 复制槽：是否活跃、保留了多少 WAL、`xmin` 是否压着视界 | pgmetrics | `sys_replication_slots` | v0.1 |
| I3 | `cluster` | repmgr 集群视图：节点、角色、上游、状态 | —（KES/repmgr 特有） | repmgr 元数据表 | v0.2 |
| I5 | `ha` | 单点风险：同步备库数量、`synchronous_standby_names`、`synchronous_commit` 是否是 off/local | digoal `pg-runtime-risk` | `sys_stat_replication.sync_state`、`sys_settings` | 待排 |
| I4 | 备库视角 | 接收状态、回放延迟、是否暂停回放 | pgmetrics | `sys_stat_wal_receiver`、`sys_last_xact_replay_timestamp()` | v0.2（并入 `repl`，在备库上运行时自动切换视角） |

## J. 历史（依赖 KWR/KSH，不开就明说）

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| J1 | `kwr snaps` | 有哪些快照、时间范围 | ora `snap`、`awr_all_snap` | `perf.kwr_snapshots` | 待排 |
| J2 | `kwr report --at <时间>` | 自动找覆盖某时间点的快照区间，生成 KWR 报告 | ora `awr_*`、pg_profile | `perf.kwr_report()` | 待排 |
| J3 | `kwr top --at <时间>` | 某时间窗内的 Top SQL / Top 等待 | ora `awr_sql_elaps_time`、`awr_top10_events` | `sys_kwr` 内部表（需调研） | 以后 |
| J4 | `ksh --at <时间>` | 某时点前后每秒的会话采样：谁在跑、在等什么。开了 KSH 才有；没开就明说，并告诉用户怎么打开 | ora `ash`、KES 文档 | KES 文档：`perf.session_history`（内存环形缓冲区）、`perf.ksh_history`（落库）、`perf.ksh_report*()` | 待排 |

KES 文档确认过的接口（sys_kwr 1.8，还要在 VM 上核对）：
- `perf.kwr_snapshots`
- `perf.create_snapshot()`
- `perf.kwr_report(start_id, end_id, format, database)`
- `perf.ksh_report(start_ts, duration, slot_width, database)`
- `perf.ksh_report_by_snapshots(...)`（1.6 起支持）

参数：`sys_kwr.interval` 默认 60 分钟，`sys_kwr.history_days` 默认 8 天，`sys_kwr.collect_ksh` 默认 off。KSH 每秒采样一次；官方文档原话是开启"会有一定的性能损耗"。

## K. 日志

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| K1 | `log --since <时间>` | 某时间窗内的 ERROR/FATAL/PANIC，按类型汇总 | pgBadger、pganalyze Log Insights | `sys_log` 目录（仅本机） | 待排 |
| K2 | `log --slow` / `--locks` / `--checkpoints` | 日志里的慢 SQL、锁等待、检查点记录 | pgBadger | 同上 | 待排 |

## L. 作业与安全

| # | 暂定名 | 回答的问题 | 参考来源 | KES 数据源 | 版本 |
|---|---|---|---|---|---|
| L1 | `jobs` | `kdb_schedule` 作业状态、最近失败 | —（KES 特有） | `kdb_schedule` 表 | 以后 |
| L2 | `users` | 用户/角色、超级用户列表、密码过期；应用是否在用超级用户连接 | pgmetrics、digoal `pg-security-audit` | `sys_roles`、`sys_stat_activity` | 以后 |
| L3 | `lo` | 大对象占用空间 | digoal `pg-runtime-risk` | `sys_largeobject_metadata` | 以后 |

**不收录**（属于审计/建议类，不是查询）：digoal 的 `pg-design-audit`（表结构设计审查）、`pg-sql-audit`（上线前 SQL 审查）、`pg-parameter-tuning-advisor`（参数调优建议）。这几项留到"断"层或以后再考虑。

**合计**：51 项，另有下文"KES 原生统计视图"一节新增的 7 项，一共 58 项；v0.1 8 项，v0.2 12 项。

---

## kbdiag 自己的特点（参考工具都没有，或做得不够）

1. **原生懂 KingbaseES**：`sys_` 视图、Oracle 兼容模式下的语义差异、`.s.KINGBASE` socket、repmgr、`kdb_schedule`、License、`sys_kwr`/KSH。参考工具都是为 PostgreSQL 或 Oracle 做的，拿到 KES 上要么跑不通，要么结果不准。
2. **零安装**：单个二进制文件，拷过去就能跑，备库上也能跑。ora 依赖 sqlplus，pgBadger 依赖 Perl，pg_profile 要装扩展，pganalyze 要装 agent 和 SaaS。
3. **诚实的输出**：
   - 查不了的写明原因（权限、备库、远程、扩展没开），不静默跳过
   - 累计值和当前值分开标注
   - 截断的写明"还有 M 条没显示"
   - 查到空结果时，区分"真的没有"和"开关没开"（`track_sql`、`collect_ksh` 等），并指出具体是哪个开关
4. **查询之间有"下一步"指引**：简单查询不做关联分析，但会在结果里指出下一步该查什么。例如 `sessions` 里某个会话被挡住，就提示"`kbdiag locks` 查看阻塞者"。这样保持了简单，又不孤立，也为以后的连环分析铺好了路。
5. **机器可读、可接监控**：所有命令统一 JSON 结构，退出码采用 Nagios 约定，可以直接挂到监控或巡检脚本里。
6. **中文输出**：面向国内 DBA，结果默认中文，帮助信息用英文。

## KES 原生统计视图（来自 digoal/kingbase，2026-09-23 在 VM 上实测）

digoal 的 `kingbase/` 技能大部分是把 PG 版逐个移植过来，阈值原文就写着"与 PG 版完全一致"，而且他是在 **V9R1C10** 上验证的，我们的 VM 是 V8R6C9。真正有价值的是他记下的 KES 特有内容。下面这些视图在我们的 V8R6 VM 上**都存在**：

| 视图 | 内容 | VM 行数 | 开关（GUC） |
|---|---|---|---|
| `sys_stat_sql`、`sys_stat_sqltime`/`sqlio`/`sqlwait`/`sqlcount` | SQL 画像，db_time/cpu/wait 分开计，含 top 等待事件 | 0 | `track_sql`（VM 上是 off） |
| `sys_stat_wait`、`sys_stat_waitaccum` | 实例级累计等待事件（相当于 Oracle 的 `V$SYSTEM_EVENT`） | 0 | `track_sql`（digoal 说法，待核实） |
| `sys_stat_dbtime`、`sys_stat_dmlcount` | DB Time 总量、DML 分类计数 | 0 | `track_sql` |
| `sys_stat_instevent`/`instlock`/`instio`、`sys_stat_msgaccum` | 实例级事件/锁/IO 聚合 | instevent 18 行 | `track_instance`（VM 上是 off 却有数据，待查） |
| `sys_stat_metric`、`sys_stat_metric_history` | 指标时序（相当于 `V$SYSMETRIC_HISTORY`） | 322 行 | 待查（KWR 没开也有数据） |
| `sys_stat_wal_buffer` | WAL buffer 写盘状况 | 1 | — |
| `sys_stat_transaction`、`sys_stat_shmem`、`sys_stat_progress_checkpoint` | 事务、共享内存、检查点进度 | 有数据 | — |
| `perf.kwr_snap_idx_suggest` | **KWR 自带的索引建议** | — | `sys_kwr.enable` |

VM 上还装了这些扩展：
- `sys_freespacemap`（查看 FSM，和案例 1 直接相关）
- `walminer`（WAL 解析）
- `sys_hm`（健康检查，目前只看到数据文件检查两项）
- `kdb_partman`、`kdb_schedule`

**由此在清单里新增的项**：

| # | 暂定名 | 回答的问题 | 数据源 | 版本 |
|---|---|---|---|---|
| E4 | `waits --system` | 实例级累计等待分布；采两次样取差值，就能看到"最近 N 秒系统在等什么"。**不依赖 KSH** | `sys_stat_wait`、`sys_stat_instevent` | 待排 |
| D7 | `top --native` | 用 KES 原生 SQL 画像（db_time 拆成 CPU 和等待）做 Top SQL，比 `sys_stat_statements` 多了等待维度 | `sys_stat_sql*` | 待排 |
| J5 | `metric [--since]` | 系统指标时序（QPS/TPS/命中率等） | `sys_stat_metric_history` | 待排 |
| J6 | `kwr idx-suggest` | 读 KWR 已经算好的索引建议 | `perf.kwr_snap_idx_suggest` | 以后 |
| F9 | `fsm <index>` | 索引/表的 FSM 空闲页分布（案例 1 取证用） | `sys_freespacemap` | 以后 |
| H4 | `walminer` 封装 | 按 LSN/时间范围解析 WAL | `walminer` | 以后 |
| L4 | `hm` | 调用 `sys_hm` 做数据文件检查 | `sys_hm` | 以后，需要先调研 |

**由此得出的设计原则：感知开关**。KES 的很多视图是否有数据，取决于 `track_sql`、`track_instance`、`sys_kwr.enable`、`sys_kwr.collect_ksh`、`log_*` 这些开关。kbdiag 查到空结果时，**必须区分"真的没有"和"开关没开"**，并报出具体是哪个开关。每个 probe 都要登记自己依赖的开关，A5 `ready` 就是把这张表完整输出一遍。

**KES 语义坑（digoal 实测得出；标了"待核实"的要在我们 V8R6 上确认）**：
- `round(double precision, int)` 没有这个重载，需要显式 `::numeric`（待核实）
- 装了 `sys_squeeze` 后会出现它自己的逻辑复制槽，不能当孤儿槽报警
- 默认库是 `kingbase`，没有 `postgres` 库
- `sys_monitor` 等价于 `pg_monitor`
- 统计无用索引、膨胀时，要排除内置 schema：`sys_catalog`、`sys_hm`、`sysaudit`、`sysmac`、`src_restrict`、`xlog_record_read`、`anon`、`dbms_job`、`dbms_scheduler`、`kdb_schedule`、`perf`
- 二级分区要查 `sys_catalog.sys_subpartition_table`，`sys_partitioned_table` 里只有一级分区
- PG12 内核里对应的参数是 `wal_keep_segments`，没有 `wal_keep_size`
- 连接池可能是 KBProxy
- digoal 说 V9 上 `max_prepared_transactions` 默认是 0；我们 VM 上是 100
- 我们 VM 上 `log_min_duration_statement=1000`，`log_checkpoints` 和 `log_lock_waits` 都是 on；digoal 说默认都是关的。**客户环境不能假设这些已经打开**

## SQL 引入规则（参考来源 → 代码）

参考来源里的 SQL（digoal、ora、pgmetrics、KES 文档示例）**不能直接照抄**。每条都要过下面几关：

1. **改写成 KES 语义**：
   - 视图改用 `sys_` 前缀
   - 布尔值经 pgx 读成 Go `bool`；在 ksql 里显示为 `t`/`f`
   - Oracle 模式下 `NULL || 'x'` 的结果是 `'x'`，空串会被当成 NULL（`ora_input_emptystr_isnull=on`）
   - `COALESCE`/`NULLIF` 做兜底的地方逐个检查
   - 本机时间格式、`IntervalStyle=kingbase` 会影响时长的输出
2. **核对 KES 文档**：确认视图/函数在 V8R6 上存在、列名相同（比如 `sys_prepared_xacts`、`sys_stat_statements` 的列名）；有差异就记下来
3. **在 VM 上实跑**：先在 Lima 集群上跑通，再用故障注入造出目标状态（L3 取值断言 + L4 场景测试），确认数值正确，而不是"能跑出结果"就算过
4. **记录出处**：probe 代码注释里写明来源（URL/文件），以及 VM 验证日期

## 默认阈值参考（来自 digoal `pg-runtime-risk/references/thresholds.md`，还要按 KES 默认参数校准）

| 指标 | 关注 | 警告 | 严重 |
|---|---|---|---|
| 普通用户连不上（`inst.connections`，已实现） | — | — | 已用 ≥ 可用（`max_connections - superuser_reserved_connections`），不可调 |
| 备库没在收 WAL（`inst.upstream`，已实现） | — | 没有 WAL 接收进程，状态不是 `streaming`，或 last_msg 超过 `wal_receiver_timeout`（为 0 时不判）；不可调 | — |
| idle in transaction 占连接数比例（未实现，digoal 参考值） | — | > 20% | — |
| 物理复制回放延迟（未采用：`repl` 只展示延迟，没有服务器端的客观线） | > 1 分钟 / 100MB | > 5 分钟 / 1GB | > 30 分钟 / 10GB |
| 复制槽未激活（`slot.inactive`，已实现） | — | `active=false`（2026-09-26 从 FAIL 改为 WARN） | — |
| 库年龄 `age(datfrozenxid)`（未采用，见下一行） | > 10 亿 | > 15 亿 | > 20 亿 |
| 库/表的 xid、multixact 年龄（`freeze.database_age`、`freeze.table_age`，已实现） | — | ≥ `autovacuum_freeze_max_age`（multixact 用 `autovacuum_multixact_freeze_max_age`）；服务器参数，不可调 | xid ≥ 2^31−1−100 万，multixact ≥ 2^31−1−100（PG12 停止线；KES V8R6 相同，反汇编核实） |
| 序列剩余可调用次数（未采用：`seq` 只展示比例） | < 10 万 | < 1 万 | < 1000 |
| 序列取不出下一个值（`seq.exhausted`，已实现） | — | — | 剩余 0 次且不循环；不可调 |
| 数据目录或 WAL 所在盘（`space.disk_full`，已实现） | — | — | 可用空间 < 一个 WAL 段；不可调 |
| 2PC 事务存在时长（`txn.prepared`，已实现） | — | ≥ 900 秒（`--prepared-warn`；2026-09-26 从 FAIL 改为 WARN） | — |
| 单个会话 idle in transaction 时长（`session.idle_in_txn`，已实现） | — | ≥ 300 秒（`--idle-in-txn-warn`） | — |
| 单个事务时长（`txn.long`，已实现） | — | ≥ 300 秒（`--xact-warn`） | —（2026-09-26 删掉 1800 秒 FAIL 和 `--xact-fail`） |
| 单个会话等锁时长（`lock.waiting`，已实现） | — | ≥ 10 秒（`--lock-wait-warn`） | — |

连接数的分母取普通用户可用数而不是 `max_connections`：用满这部分时业务已经连不上，只剩超级用户能进，这才是 FAIL 的含义。用满之前不报：多少算"快满"因应用而异，没有客观线（2026-09-26 删掉了 80% WARN 和两个参数）。连接数只数连到库的后端，超级用户占保留槽时已用可以超过可用数。

最后三行不来自 digoal：idle in transaction 和事务时长的 300 秒沿用 shell 版 `KB_WARN_TXN=300`（`idle in transaction (aborted)` 也算在内）；等锁 10 秒是自定的起点，大规模使用后按实际误报再调（事务 1800 秒 FAIL 已在 2026-09-26 删除）。

归档检查要先排除主动配置，再判断异常。`archive`（H2）实际排除的是：`archive_mode=off`；`archive_mode=on` 的备库（只有 always 才归档）；`archive_command` 为空（KES 此时的行为未实采）。digoal 列的另两条不需要排除：`/bin/true` 总是成功，不会触发 `archive.failing`；`archive_timeout` 窗口只影响"多久没归档"这类判断，`archive` 不做这种判断。

其余 v0.2 finding（`vacuum.*`、`archive.failing`、`params.pending_restart`、`repl.*`、`cluster.*`）是开关或状态，没有数值阈值，级别见 PRD §5.2。

## digoal 的"诊断输出契约"（留给断层参考）

digoal 所有诊断类技能都遵循同一份输出契约（`_shared/diagnostic-output-contract.md`），必须包含 10 个部分：结论、推演过程、证据链、证据权威性、适用边界、前提条件、前提变化后的新结论、置信度、分级建议动作、未覆盖的点。

- **对 v0.1 简单查询来说太重**，不采用。
- **以后做"断"层时可以借鉴**，尤其是"证据权威性分级"（实测、推断、用户描述）和"前提不成立时结论怎么变"这两点，和我们"不假装 OK"的原则一致。
