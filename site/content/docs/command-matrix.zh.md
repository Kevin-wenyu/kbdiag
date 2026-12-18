---
title: "命令组合测试矩阵"
linkTitle: "命令矩阵"
description: "基于 MECE 原则的 kbdiag 全量命令与参数组合基线，同步回归验证脚本。"
weight: 50
---

本页由 `e2e/matrix/cases.json` 自动生成，覆盖 **36 条非根规范路径、1 条根路径、5 条别名路径**（`TestMECECommandMatrixCoverage` 核对公开路径、声明的参数覆盖与用例去重）以及 **46 条兼容性与命令冒烟用例**，共 **175 条用例**。

- 查看核心排查入口：[命令手册]({{< relref "/docs/reference" >}})
- 查看输出约定与判定等级：[读懂证据]({{< relref "/docs/get-started/reading-results" >}})

## 域 A：全局、会话、锁、事务与巡检

| 用例 ID | 命令与参数组合 | 目标角色 / 用户 | 预期退出码 | 覆盖目的 | 参考卡片 |
|---|---|---|---|---|---|
| `A-global-help` | `kbdiag --help` | `本机` | `0` | 显示根命令帮助，不连接数据库。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-global-version` | `kbdiag --version` | `本机` | `0` | 显示构建版本，不连接数据库。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-global-valid-flags` | `kbdiag status --sslmode disable --timeout 10s --total-timeout 30s --json --debug` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 在主库上组合验证显式连接参数、JSON、debug 和超时标志的有效值。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-global-invalid-port-zero` | `kbdiag status --port=0` | `本机` / `system` (`test`) | `64` | 在连接前拒绝端口 0。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-global-invalid-sslmode` | `kbdiag status --sslmode=bogus` | `本机` / `system` (`test`) | `64` | 在提示密码或连接前拒绝不支持的 SSL 模式。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-global-timeout-zero` | `kbdiag status --timeout=0s` | `本机` / `system` (`test`) | `64` | 拒绝每条查询超时为 0，避免查询不受限。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-global-total-timeout-zero` | `kbdiag status --total-timeout=0s` | `本机` / `system` (`test`) | `64` | 在连接前拒绝总期限为 0。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-global-unreachable-host` | `kbdiag status --host 192.0.2.1 --port 54321 --total-timeout=2s` | `本机` / `system` (`test`) | `69` | 验证不可达端点返回连接不可用退出码。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-global-password-nontty` | `kbdiag status -W` | `本机` / `system` (`test`) | `64` | 验证非 TTY 标准输入下的密码提示以用法错误退出。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-status-primary` | `kbdiag status` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1` | 采集主库实例、复制和容量状态基线。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-status-standby-monitor` | `kbdiag status` | `备库` / `kbdiag_lab_mon` (`kbdiag_lab_crm`) | `0, 1, 3` | 使用监控账号检查备库状态及按角色选择的回放信息。 | [status]({{< relref "/docs/reference/status" >}}) |
| `A-session-filter-options` | `kbdiag session --all --wide --sort=xact --session-user=kbdiag_lab_order --session-db=kbdiag_lab_shop --app=kbdiag-lab --state=active --wait-type=Lock --limit=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证会话展示、身份、应用、等待类型、状态、排序和不限行数过滤。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-sort-query-waiting` | `kbdiag session --sort=query --state=waiting` | `主库` / `kbdiag_lab_mon` (`kbdiag_lab_shop`) | `0, 1, 3` | 使用监控账号验证按查询年龄排序及 waiting 状态过滤。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-state-idle` | `kbdiag session --state=idle` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1` | 单独验证 idle 状态过滤。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-state-idle-in-txn` | `kbdiag session --state=idle-in-txn` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1` | 针对实验环境的未提交事务夹具验证 idle-in-txn 过滤。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-warnings-and-zero-boundaries` | `kbdiag session --all --idle-in-txn-warn=0 --lock-wait-warn=0 --min-xact-age=0 --sql-len=0 --limit=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 覆盖阈值为 0、最小事务年龄为 0、SQL 宽度不限及行数限制 0 表示不限。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-negative-min-age` | `kbdiag session --min-xact-age=-1` | `主库` / `system` (`test`) | `64` | 在连接前拒绝负的最小事务年龄。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-negative-idle-threshold` | `kbdiag session --idle-in-txn-warn=-1` | `主库` / `system` (`test`) | `64` | 在连接前拒绝负的空闲事务告警阈值。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-negative-lock-threshold` | `kbdiag session --lock-wait-warn=-1` | `主库` / `system` (`test`) | `64` | 在连接前拒绝负的锁等待告警阈值。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-negative-limit` | `kbdiag session --limit=-1` | `主库` / `system` (`test`) | `64` | 拒绝负的会话显示行数限制。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-negative-sql-len` | `kbdiag session --sql-len=-1` | `主库` / `system` (`test`) | `64` | 拒绝显式指定的负 SQL 宽度。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-detail-waiter` | `kbdiag session {{WAIT_PID}} --idle-in-txn-warn=0 --lock-wait-warn=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 检查实时锁等待会话，验证详细等待、锁及阻塞者信息。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-detail-nonmonitor` | `kbdiag session {{BLOCKER_PID}} --json` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `1, 3` | 通过 TCP 检查非监控账号查看其他会话时的权限遮蔽；测试框架提供密码 KbLab_T3st9。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-invalid-pid` | `kbdiag session 0` | `主库` / `system` (`test`) | `64` | 在连接前拒绝 PID 0。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-waits-primary` | `kbdiag session waits` | `主库` / `kbdiag_lab_mon` (`kbdiag_lab_shop`) | `0, 1, 3` | 在实验环境锁事件期间使用监控账号汇总实时等待。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-session-waits-standby` | `kbdiag session waits` | `备库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证 waits 命令在备库角色下不会假设存在仅主库才有的活动。 | [session]({{< relref "/docs/reference/session" >}}) |
| `A-lock-tree-incident` | `kbdiag lock {{WAIT_PID}} --tree --table=public.orders --lock-wait-warn=0 --limit=0` | `主库` / `kbdiag_lab_mon` (`kbdiag_lab_shop`) | `0, 1, 3` | 使用监控账号追踪 public.orders 上的实时等待者及排队阻塞者。 | [lock]({{< relref "/docs/reference/lock" >}}) |
| `A-lock-tree-root` | `kbdiag lock --tree` | `主库` / `system` (`kbdiag_lab_shop`) | `1` | 验证真实持锁者、DDL 队列及下游等待者。 | [lock]({{< relref "/docs/reference/lock" >}}) |
| `A-lock-table-filter` | `kbdiag lock --table=public.orders --tree=false` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证按关系过滤并显式关闭阻塞树。 | [lock]({{< relref "/docs/reference/lock" >}}) |
| `A-lock-negative-limit` | `kbdiag lock --limit=-1` | `主库` / `system` (`test`) | `64` | 拒绝负的锁显示行数限制。 | [lock]({{< relref "/docs/reference/lock" >}}) |
| `A-lock-invalid-pid` | `kbdiag lock abc` | `本机` / `system` (`test`) | `64` | 在连接前拒绝无效的锁 PID。 | [lock]({{< relref "/docs/reference/lock" >}}) |
| `A-lock-extra-args` | `kbdiag lock 1 2` | `主库` / `system` (`test`) | `64` | 拒绝多个位置参数锁 PID。 | [lock]({{< relref "/docs/reference/lock" >}}) |
| `A-txn-slot-horizon` | `kbdiag txn --xid={{SLOT_XMIN}} --limit=0 --xact-warn=0 --prepared-warn=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 深入检查复制槽 xmin 视界，并覆盖事务阈值为 0 和不限行数。 | [txn]({{< relref "/docs/reference/txn" >}}) |
| `A-txn-prepared-gid` | `kbdiag txn --gid=kbdiag_lab_2pc_shop` | `主库` / `kbdiag_lab_mon` (`kbdiag_lab_shop`) | `0, 1, 3` | 使用监控账号按精确 GID 检查实验环境的 prepared 事务。 | [txn]({{< relref "/docs/reference/txn" >}}) |
| `A-txn-standby` | `kbdiag txn` | `备库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 验证备库事务报告不会假设备库可见仅主库存在的 prepared 事务。 | [txn]({{< relref "/docs/reference/txn" >}}) |
| `A-txn-xid-gid-conflict` | `kbdiag txn --xid=123 --gid=kbdiag_lab_2pc_shop` | `主库` / `system` (`test`) | `64` | 拒绝同时指定 XID 和 GID 深入查询条件。 | [txn]({{< relref "/docs/reference/txn" >}}) |
| `A-txn-zero-xid-invalid` | `kbdiag txn --xid=0` | `主库` / `system` (`test`) | `64` | 拒绝将 0 作为有效事务 XID 深入查询值。 | [txn]({{< relref "/docs/reference/txn" >}}) |
| `A-txn-negative-limit` | `kbdiag txn --limit=-1` | `主库` / `system` (`test`) | `64` | 拒绝负的事务显示行数限制。 | [txn]({{< relref "/docs/reference/txn" >}}) |
| `A-txn-negative-xact-threshold` | `kbdiag txn --xact-warn=-1` | `主库` / `system` (`test`) | `64` | 拒绝负的长事务告警阈值。 | [txn]({{< relref "/docs/reference/txn" >}}) |
| `A-txn-negative-prepared-threshold` | `kbdiag txn --prepared-warn=-1` | `主库` / `system` (`test`) | `64` | 拒绝负的 prepared 事务告警阈值。 | [txn]({{< relref "/docs/reference/txn" >}}) |
| `A-check-primary-html` | `kbdiag check --html=/tmp/kbdiag-matrix-check.html --html-raw-sql` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 执行主库综合健康检查，并生成包含原始 SQL 的 HTML 报告。 | [check]({{< relref "/docs/reference/check" >}}) |
| `A-check-standby-monitor` | `kbdiag check` | `备库` / `kbdiag_lab_mon` (`kbdiag_lab_crm`) | `0, 1, 2, 3` | 使用监控权限在备库验证健康检查覆盖范围及角色适用性。 | [check]({{< relref "/docs/reference/check" >}}) |
| `A-check-extra-arg` | `kbdiag check unexpected` | `本机` / `system` (`test`) | `64` | 拒绝位置参数，因为 check 不接受参数。 | [check]({{< relref "/docs/reference/check" >}}) |
| `V24-A-progress-primary-index` | `kbdiag session progress` | `主库` / `kbdiag_lab_mon` (`kbdiag_lab_shop`) | `0, 1, 3` | 使用监控账号观察 public.orders 上实时 CREATE INDEX 进度夹具。 | [session]({{< relref "/docs/reference/session" >}}) |
| `V24-A-progress-standby` | `kbdiag session progress` | `备库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证备库上的进度报告不会假设存在仅主库才有的操作。 | [session]({{< relref "/docs/reference/session" >}}) |

## 域 B：SQL、空间与对象分析

| 用例 ID | 命令与参数组合 | 目标角色 / 用户 | 预期退出码 | 覆盖目的 | 参考卡片 |
|---|---|---|---|---|---|
| `sql-default-path` | `kbdiag sql --by=time --limit=20 --sql-db=kbdiag_lab_shop --sql-user=system` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 3` | 验证 sql 默认入口按累计耗时排序，并应用数据库和用户筛选。 | [sql]({{< relref "/docs/reference/sql" >}}) |
| `sql-top-zero-limit` | `kbdiag sql top --by=io --limit=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 3` | 验证显式 top 子命令、I/O 排序及 limit 0 显示边界。 | [sql]({{< relref "/docs/reference/sql" >}}) |
| `sql-top-limited-user` | `kbdiag sql top --by=calls --limit=5 --sql-db=kbdiag_lab_shop --sql-user=kbdiag_lab_order` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 3` | 使用受限实验账号验证 SQL 统计筛选与权限分支。 | [sql]({{< relref "/docs/reference/sql" >}}) |
| `sql-show-by-id` | `kbdiag sql show --id={{TOP_QUERYID}} --sql-db=kbdiag_lab_shop --sql-user=system` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 3` | 按语句过滤检查已捕获的 queryid 档案及匹配会话。 | [sql]({{< relref "/docs/reference/sql" >}}) |
| `sql-show-restricted-user` | `kbdiag sql show --id={{TOP_QUERYID}} --sql-db=kbdiag_lab_shop --sql-user=kbdiag_lab_order` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 3` | 验证实验账号的查询档案可见性及受限权限处理。 | [sql]({{< relref "/docs/reference/sql" >}}) |
| `sql-show-conflicting-id` | `kbdiag sql show --id={{TOP_QUERYID}} {{TOP_QUERYID}}` | `本机` | `64` | 确认显式 --id 与位置参数同时提供时返回用法错误。 | [sql]({{< relref "/docs/reference/sql" >}}) |
| `space-local-host` | `kbdiag space` | `主库` / `system` (`test`) | `0, 3` | 检查本机文件系统、WAL、数据库大小和表空间采集。 | [space]({{< relref "/docs/reference/space" >}}) |
| `object-root-all-exact` | `kbdiag object --all-schemas --exact --exact-budget=20` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证汇总快捷入口的全 schema 范围和预算内精确测量。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-root-schema-filter` | `kbdiag object --schema=kbdiag_lab_s1 --schema=kbdiag_lab_s2` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证 object 默认总览按可重复 --schema 过滤指定 schema。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-summary-schema-exact` | `kbdiag object summary --schema=kbdiag_lab_s1 --schema=kbdiag_lab_s2 --exact --exact-budget=1` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证 schema 可重复筛选及较小的精确测量预算。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-summary-scope-conflict` | `kbdiag object summary --schema=kbdiag_lab_s1 --all-schemas` | `本机` | `64` | 确认对象汇总的互斥范围选项在连接前报错。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-table-zero-limit` | `kbdiag object table --schema=kbdiag_lab_s1 --schema=kbdiag_lab_s2 --by=dead --limit=0 --partitioned` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证 schema 筛选、死元组排序、分区展示和 limit 0。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-table-exact` | `kbdiag object table --schema=kbdiag_lab_s1 --by=size --limit=20 --exact --exact-budget=20` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 在安全的实验 schema 内测量精确表大小，避开事故模式下被锁定的 public.orders。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-table-scope-conflict` | `kbdiag object table --schema=kbdiag_lab_s1 --all-schemas` | `本机` | `64` | 确认表清单的互斥范围选项在访问数据库前被拒绝。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-index-unused-zero-limit` | `kbdiag object index --all-schemas --by=scans --unused --limit=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 全 schema 检查零扫描索引，按扫描数排序且不限制显示条数。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-index-invalid` | `kbdiag object index --schema=public --by=size --invalid --limit=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证 invalid 索引筛选能发现已知实验索引。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-index-exact-target` | `kbdiag object index --schema=public --exact --exact-budget=1 --by=size --limit=20 idx_orders_merchant_created` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 在最小预算内检查已知可快速精确测量的索引目标。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-index-target-filter-conflict` | `kbdiag object index --unused idx_shared` | `本机` | `64` | 确认仅适用于列表的索引筛选不能与指定索引查询组合。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-seq-schema-zero-limit` | `kbdiag object seq --schema=kbdiag_lab_s1 --limit=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 检查指定实验 schema 的序列范围风险，并验证 limit 0。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-seq-all-schemas-standby` | `kbdiag object seq --all-schemas --limit=20` | `备库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 在备库全 schema 范围内检查序列清单。 | [object]({{< relref "/docs/reference/object" >}}) |
| `sql-top-by-temp` | `kbdiag sql top --by=temp --sql-db=kbdiag_lab_shop --limit=5` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 3` | 验证按临时块溢写排序及库级作用域提示。 | [sql]({{< relref "/docs/reference/sql" >}}) |
| `sql-top-by-mean` | `kbdiag sql top --by=mean --limit=5` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 3` | 验证 sql top 按平均耗时排序。 | [sql]({{< relref "/docs/reference/sql" >}}) |
| `object-table-target-exact` | `kbdiag object table kbdiag_lab_s1.item_ref --exact` | `本机` / `system` (`test`) | `64` | 单表定点查询时在连库前拒绝 --exact 等列表专用参数。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-table-target` | `kbdiag object table kbdiag_lab_s1.item_ref` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 按 6 维线索定点钻取单张带 schema 前缀的表。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-index-target-invalid` | `kbdiag object index idx_bad_unique` | `主库` / `system` (`kbdiag_lab_shop`) | `1` | 精准命中失效索引 idx_bad_unique 并返回 WARN (1)。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-index-target-ambiguous` | `kbdiag object index idx_shared` | `主库` / `system` (`kbdiag_lab_shop`) | `3` | 确认跨 schema 重名索引报错 obj.index_ambiguous 并退出 3。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-index-target-standby-null` | `kbdiag object index idx_orders_merchant_created` | `备库` / `system` (`kbdiag_lab_shop`) | `0, 1` | 验证备库单索引钻取将 5 项扫描计数标为 NULL (standby)。 | [object]({{< relref "/docs/reference/object" >}}) |
| `object-index-empty-target` | `kbdiag object index ''` | `本机` | `64` | 空索引名参数在连库前以 64 用法错误拒绝。 | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-vacuum-schema-zero-limit` | `kbdiag maint vacuum --schema=public --limit=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 检查范围内全部 vacuum 判定，并取消表格显示上限。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-vacuum-all-schemas-standby` | `kbdiag maint vacuum --all-schemas --limit=20` | `备库` / `system` (`kbdiag_lab_shop`) | `0, 3` | 验证备库全 schema vacuum 报告及 not_applicable 处理。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-vacuum-restricted-user` | `kbdiag maint vacuum --schema=public --limit=20` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 1, 3` | 使用受限实验账号验证 vacuum 目录可见性和采集不完整时的报告。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-vacuum-scope-conflict` | `kbdiag maint vacuum --schema=public --all-schemas` | `本机` | `64` | 确认 vacuum 范围选项冲突时在连接前返回用法错误。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-freeze-schema-zero-limit` | `kbdiag maint freeze --schema=kbdiag_lab_s1 --limit=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 检查实例级 XID 风险及指定 schema 全部关系，不限制显示条数。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-freeze-all-schemas-standby` | `kbdiag maint freeze --all-schemas --limit=20` | `备库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 验证备库全 schema freeze 报告，同时保留集群级数据库判定。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-freeze-scope-conflict` | `kbdiag maint freeze --schema=kbdiag_lab_s1 --all-schemas` | `本机` | `64` | 确认 freeze 范围选项冲突时在访问数据库前返回用法错误。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-B-profile-primary` | `kbdiag status sample --duration=3s` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 在主库上采样 3 秒数据库计数器增量、WAL 生成速率与等待事件。 | [status]({{< relref "/docs/reference/status" >}}) |
| `V24-B-profile-standby` | `kbdiag status sample --duration=3s` | `备库` / `system` (`test`) | `0, 1, 3` | 在备库上采样 3 秒 WAL 回放吞吐与数据库增量活动。 | [status]({{< relref "/docs/reference/status" >}}) |
| `V24-B-profile-ro` | `kbdiag status sample --duration=3s` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证非监控角色仍能输出数据库增量，并如实报告被脱敏遮蔽的等待观测。 | [status]({{< relref "/docs/reference/status" >}}) |
| `V24-B-profile-duration-invalid` | `kbdiag status sample --duration=0s` | `本机` | `64` | 在输密或建连前拒绝非法的 --duration 取值。 | [status]({{< relref "/docs/reference/status" >}}) |
| `V24-B-profile-duration-exceeds-budget` | `kbdiag status sample --duration=10s --total-timeout=10s` | `本机` | `64` | 在建连前拒绝与 --total-timeout 冲突的 --duration 窗口配置。 | [status]({{< relref "/docs/reference/status" >}}) |

## 域 C：进度、维护、WAL、复制与实例

| 用例 ID | 命令与参数组合 | 目标角色 / 用户 | 预期退出码 | 覆盖目的 | 参考卡片 |
|---|---|---|---|---|---|
| `C-wal-primary` | `kbdiag wal` | `主库` / `system` (`test`) | `0, 1, 3` | 检查主库 WAL 位置、sys_wal 保留、槽位与归档就绪态。 | [wal]({{< relref "/docs/reference/wal" >}}) |
| `C-wal-standby` | `kbdiag wal` | `备库` / `system` (`test`) | `0, 1, 3` | 验证备库改用回放 LSN，不因主库 WAL 函数报错。 | [wal]({{< relref "/docs/reference/wal" >}}) |
| `C-wal-archive-primary` | `kbdiag wal archive` | `主库` / `system` (`test`) | `0, 1, 3` | 检查主库归档模式、成功/失败计数与待归档文件。 | [wal]({{< relref "/docs/reference/wal" >}}) |
| `C-wal-archive-standby` | `kbdiag wal archive` | `备库` / `system` (`test`) | `0, 1, 3` | 验证备库归档探针按角色安全判定或标记不适用。 | [wal]({{< relref "/docs/reference/wal" >}}) |
| `C-server-summary` | `kbdiag server` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 运行 server 默认摘要（实例信息、修改参数与许可状态）。 | [server]({{< relref "/docs/reference/server" >}}) |
| `C-server-params-primary` | `kbdiag server params` | `主库` / `system` (`test`) | `0, 1, 3` | 列出非默认参数、配置来源及待重启生效项。 | [server]({{< relref "/docs/reference/server" >}}) |
| `C-server-params-name` | `kbdiag server params --name max_connections` | `主库` / `system` (`test`) | `0, 1` | 按名称核对生效值、单位、来源和待重启状态。 | [server]({{< relref "/docs/reference/server" >}}) |
| `C-server-params-nonmonitor` | `kbdiag server params` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证非监控账号查看参数配置来源的权限降级表现。 | [server]({{< relref "/docs/reference/server" >}}) |
| `C-server-license` | `kbdiag server license` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 检查许可有效期、剩余天数、版本与连接上限。 | [server]({{< relref "/docs/reference/server" >}}) |
| `V24-C-checkpoint-standby` | `kbdiag wal checkpoint` | `备库` / `system` (`test`) | `0, 1, 3` | 验证备库上的 restartpoint/检查点输出。 | [wal]({{< relref "/docs/reference/wal" >}}) |
| `V24-C-repl-standby` | `kbdiag ha repl` | `备库` / `system` (`test`) | `0, 1, 3` | 检查备库 WAL 接收器状态与接收/回放延迟。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-repl-nonmonitor` | `kbdiag ha repl` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证非监控账号查看复制状态时的权限降级表现。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-slots-overview-primary` | `kbdiag ha slots` | `主库` / `system` (`test`) | `0, 1` | 列出全部复制槽并标记非活跃滞留 WAL 槽位。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-slots-target-active` | `kbdiag ha slots repmgr_slot_2` | `主库` / `system` (`test`) | `0` | 定点钻取活跃集群物理槽 repmgr_slot_2。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-slots-target-inactive-warn` | `kbdiag ha slots kbdiag_lab_standby_slot` | `主库` / `system` (`test`) | `1` | 定点钻取滞留 WAL 的非活跃槽 kbdiag_lab_standby_slot 并断言 WARN (1)。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-slots-target-standby-missing` | `kbdiag ha slots kbdiag_lab_no_such_slot` | `备库` / `system` (`test`) | `3` | 确认备库查不存在槽位返回 slot.not_found 与退出码 3。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-slots-empty-name` | `kbdiag ha slots ''` | `本机` | `64` | 空槽位名参数在连库前以 64 用法错误拒绝。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-slots-nonmonitor` | `kbdiag ha slots` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证非监控账号仍可正常查询复制槽总览。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-cluster-default-esrep` | `kbdiag ha cluster --events-limit=5` | `主库` / `system` (`default`) | `0, 1, 3` | 未显式指定 -d 时自动探连 esrep 并按 --events-limit 显示事件。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-cluster-all-events-standby` | `kbdiag ha cluster --events-limit=0` | `备库` / `system` (`default`) | `0, 1, 3` | 在备库侧显示全部已采集的 repmgr 事件（--events-limit=0）。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-cluster-explicit-non-repmgr-db` | `kbdiag ha cluster` | `主库` / `system` (`kbdiag_lab_shop`) | `3` | 确认显式 -d 指向非 repmgr 库时报告缺失 repmgr schema 并退 3。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-C-cluster-negative-events-limit` | `kbdiag ha cluster --events-limit=-1` | `本机` | `64` | 负数 --events-limit 在连库前以 64 用法错误拒绝。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-maint` | `kbdiag maint --schema public` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 maint --schema public | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-maint-all` | `kbdiag maint --all-schemas` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 maint --all-schemas | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-maint-summary` | `kbdiag maint summary --schema public` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 maint summary --schema public | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-maint-summary-all` | `kbdiag maint summary --all-schemas` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 maint summary --all-schemas | [maint]({{< relref "/docs/reference/maint" >}}) |
| `V24-ha` | `kbdiag ha` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 ha | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-ha-summary` | `kbdiag ha summary` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 ha summary | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-space-db` | `kbdiag space db --limit 2` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 space db --limit 2 | [space]({{< relref "/docs/reference/space" >}}) |
| `V24-space-tablespace` | `kbdiag space tablespace --limit 2` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 space tablespace --limit 2 | [space]({{< relref "/docs/reference/space" >}}) |
| `V24-wal-retention` | `kbdiag wal retention` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 wal retention | [wal]({{< relref "/docs/reference/wal" >}}) |
| `V24-trx` | `kbdiag trx` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 trx | [txn]({{< relref "/docs/reference/txn" >}}) |
| `V24-object-sequence` | `kbdiag object sequence` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 object sequence | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-ha-replication` | `kbdiag ha replication` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 核验 ha replication | [ha]({{< relref "/docs/reference/ha" >}}) |
| `V24-object-partition-list` | `kbdiag object partition --by size --limit 10` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 3` | 基于系统目录估算列出分区根表并按叶子容量排序，避免逐表大小测量锁（仍受目录锁与超时约束）。 | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-object-partition-composite-drill` | `kbdiag object partition xpart_p.audit24_trade --tree --bounds --group-by schema` | `主库` / `system` (`kbdiag_lab_shop`) | `0` | 钻取二级复合分区树、基于系统目录读取的分区边界（避免逐表大小锁）与按 schema 分组的叶子容量。 | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-object-partition-standby` | `kbdiag object partition xpart_p.audit24_trade --tree --bounds --group-by schema` | `备库` / `system` (`kbdiag_lab_shop`) | `0` | 验证主备节点纯目录分区拓扑与边界输出一致。 | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-object-partition-cross-schema-gap` | `kbdiag object partition --schema xpart_p` | `主库` / `system` (`kbdiag_lab_shop`) | `3` | 当 --schema 范围外的跨 schema 叶子缺失时显式标缺口并降级 UNKNOWN。 | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-object-partition-all-schemas` | `kbdiag object partition --all-schemas --by leaves` | `主库` / `system` (`kbdiag_lab_shop`) | `0` | 使用 --all-schemas 覆盖全库 schema 获取完整跨 schema 叶子汇总。 | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-object-partition-alias-part` | `kbdiag object part --limit 5` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 3` | 核验隐藏别名 object part 指向 object partition。 | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-object-partition-alias-partitions` | `kbdiag object partitions --limit 5` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 3` | 核验隐藏别名 object partitions 指向 object partition。 | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-object-partition-invalid-flags` | `kbdiag object partition --by bogus` | `本机` | `64` | 连库前拒绝 object partition 非法 --by 参数（exit 64）。 | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-object-table-catalog-only` | `kbdiag object table xpart_c.orders_xpart_p2 --catalog-only` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1` | 以 --catalog-only 低锁模式诊断单表，跳过 AccessShareLock 大小与索引定义探针。 | [object]({{< relref "/docs/reference/object" >}}) |
| `V24-object-table-catalog-only-list-reject` | `kbdiag object table --catalog-only` | `本机` | `64` | 列表模式下拒绝 --catalog-only 参数（exit 64）。 | [object]({{< relref "/docs/reference/object" >}}) |

## 兼容性与命令冒烟测试

| 用例 ID | 命令与参数组合 | 目标角色 / 用户 | 预期退出码 | 覆盖目的 | 参考卡片 |
|---|---|---|---|---|---|
| `C-compat-A-progress-primary-index` | `kbdiag progress` | `主库` / `kbdiag_lab_mon` (`kbdiag_lab_shop`) | `0, 1, 3` | 使用监控账号观察 public.orders 上实时 CREATE INDEX 进度夹具。 | [session]({{< relref "/docs/reference/session" >}}) |
| `C-compat-A-progress-standby` | `kbdiag progress` | `备库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证备库上的进度报告不会假设存在仅主库才有的操作。 | [session]({{< relref "/docs/reference/session" >}}) |
| `C-compat-vacuum-schema-zero-limit` | `kbdiag vacuum --schema=public --limit=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 检查范围内全部 vacuum 判定，并取消表格显示上限。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `C-compat-vacuum-all-schemas-standby` | `kbdiag vacuum --all-schemas --limit=20` | `备库` / `system` (`kbdiag_lab_shop`) | `0, 3` | 验证备库全 schema vacuum 报告及 not_applicable 处理。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `C-compat-vacuum-restricted-user` | `kbdiag vacuum --schema=public --limit=20` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 1, 3` | 使用受限实验账号验证 vacuum 目录可见性和采集不完整时的报告。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `C-compat-vacuum-scope-conflict` | `kbdiag vacuum --schema=public --all-schemas` | `本机` | `64` | 确认 vacuum 范围选项冲突时在连接前返回用法错误。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `C-compat-freeze-schema-zero-limit` | `kbdiag freeze --schema=kbdiag_lab_s1 --limit=0` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 检查实例级 XID 风险及指定 schema 全部关系，不限制显示条数。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `C-compat-freeze-all-schemas-standby` | `kbdiag freeze --all-schemas --limit=20` | `备库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 验证备库全 schema freeze 报告，同时保留集群级数据库判定。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `C-compat-freeze-scope-conflict` | `kbdiag freeze --schema=kbdiag_lab_s1 --all-schemas` | `本机` | `64` | 确认 freeze 范围选项冲突时在访问数据库前返回用法错误。 | [maint]({{< relref "/docs/reference/maint" >}}) |
| `C-compat-C-checkpoint-primary` | `kbdiag checkpoint` | `主库` / `system` (`test`) | `0, 1, 3` | 检查定时/请求检查点比例、刷盘耗时与检查点配置。 | [wal]({{< relref "/docs/reference/wal" >}}) |
| `C-compat-C-checkpoint-standby` | `kbdiag checkpoint` | `备库` / `system` (`test`) | `0, 1, 3` | 验证备库上的 restartpoint/检查点输出。 | [wal]({{< relref "/docs/reference/wal" >}}) |
| `C-compat-C-repl-primary` | `kbdiag repl` | `主库` / `system` (`test`) | `0, 1, 3` | 检查主库下游备库延迟与同步复制配置。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-repl-standby` | `kbdiag repl` | `备库` / `system` (`test`) | `0, 1, 3` | 检查备库 WAL 接收器状态与接收/回放延迟。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-repl-nonmonitor` | `kbdiag repl` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证非监控账号查看复制状态时的权限降级表现。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-slots-overview-primary` | `kbdiag slots` | `主库` / `system` (`test`) | `0, 1` | 列出全部复制槽并标记非活跃滞留 WAL 槽位。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-slots-target-active` | `kbdiag slots repmgr_slot_2` | `主库` / `system` (`test`) | `0` | 定点钻取活跃集群物理槽 repmgr_slot_2。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-slots-target-inactive-warn` | `kbdiag slots kbdiag_lab_standby_slot` | `主库` / `system` (`test`) | `1` | 定点钻取滞留 WAL 的非活跃槽 kbdiag_lab_standby_slot 并断言 WARN (1)。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-slots-target-standby-missing` | `kbdiag slots kbdiag_lab_no_such_slot` | `备库` / `system` (`test`) | `3` | 确认备库查不存在槽位返回 slot.not_found 与退出码 3。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-slots-empty-name` | `kbdiag slots ''` | `本机` | `64` | 空槽位名参数在连库前以 64 用法错误拒绝。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-slots-nonmonitor` | `kbdiag slots` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证非监控账号仍可正常查询复制槽总览。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-cluster-default-esrep` | `kbdiag cluster --events-limit=5` | `主库` / `system` (`default`) | `0, 1, 3` | 未显式指定 -d 时自动探连 esrep 并按 --events-limit 显示事件。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-cluster-all-events-standby` | `kbdiag cluster --events-limit=0` | `备库` / `system` (`default`) | `0, 1, 3` | 在备库侧显示全部已采集的 repmgr 事件（--events-limit=0）。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-cluster-explicit-non-repmgr-db` | `kbdiag cluster` | `主库` / `system` (`kbdiag_lab_shop`) | `3` | 确认显式 -d 指向非 repmgr 库时报告缺失 repmgr schema 并退 3。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-C-cluster-negative-events-limit` | `kbdiag cluster --events-limit=-1` | `本机` | `64` | 负数 --events-limit 在连库前以 64 用法错误拒绝。 | [ha]({{< relref "/docs/reference/ha" >}}) |
| `C-compat-01-sessions` | `kbdiag sessions` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag sessions' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-02-locks` | `kbdiag locks --limit=5` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag locks' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-03-waits` | `kbdiag waits` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag waits' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-04-progress` | `kbdiag session progress` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 可见命令 'kbdiag session progress' 的冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-05-top` | `kbdiag top --limit=3` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag top' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-06-top-objects` | `kbdiag top-objects --limit=3` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag top-objects' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-07-obj` | `kbdiag obj` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag obj' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-08-table` | `kbdiag table kbdiag_lab_s1.item_ref` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag table' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-09-seq` | `kbdiag seq --limit=3` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag seq' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-10-vacuum` | `kbdiag maint vacuum --limit=3` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 可见命令 'kbdiag maint vacuum' 的冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-11-freeze` | `kbdiag maint freeze --limit=3` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 2, 3` | 可见命令 'kbdiag maint freeze' 的冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-12-checkpoint` | `kbdiag wal checkpoint` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 可见命令 'kbdiag wal checkpoint' 的冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-13-archive` | `kbdiag archive` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag archive' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-14-repl` | `kbdiag ha repl` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 可见命令 'kbdiag ha repl' 的冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-15-license` | `kbdiag inst license` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag inst license' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-16-params` | `kbdiag params` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag params' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-17-license` | `kbdiag license` | `主库` / `system` (`test`) | `0, 1, 2, 3` | 隐藏兼容路由 'kbdiag license' 的向后兼容冒烟验证。 | [手册总览]({{< relref "/docs/reference" >}}) |
| `C-compat-B-profile-primary` | `kbdiag profile --duration=3s` | `主库` / `system` (`kbdiag_lab_shop`) | `0, 1, 3` | 在主库上采样 3 秒数据库计数器增量、WAL 生成速率与等待事件。 | [status]({{< relref "/docs/reference/status" >}}) |
| `C-compat-B-profile-standby` | `kbdiag profile --duration=3s` | `备库` / `system` (`test`) | `0, 1, 3` | 在备库上采样 3 秒 WAL 回放吞吐与数据库增量活动。 | [status]({{< relref "/docs/reference/status" >}}) |
| `C-compat-B-profile-ro` | `kbdiag profile --duration=3s` | `主库` / `kbdiag_lab_order` (`kbdiag_lab_shop`) | `0, 1, 3` | 验证非监控角色仍能输出数据库增量，并如实报告被脱敏遮蔽的等待观测。 | [status]({{< relref "/docs/reference/status" >}}) |
| `C-compat-B-profile-duration-invalid` | `kbdiag profile --duration=0s` | `本机` | `64` | 在输密或建连前拒绝非法的 --duration 取值。 | [status]({{< relref "/docs/reference/status" >}}) |
| `C-compat-B-profile-duration-exceeds-budget` | `kbdiag profile --duration=10s --total-timeout=10s` | `本机` | `64` | 在建连前拒绝与 --total-timeout 冲突的 --duration 窗口配置。 | [status]({{< relref "/docs/reference/status" >}}) |
