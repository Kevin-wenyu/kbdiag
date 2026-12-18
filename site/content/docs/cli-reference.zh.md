---
title: "命令与参数速查"
linkTitle: "命令参数速查"
description: "由 Cobra 命令注册表自动生成的 kbdiag 全量 12 个命令、子命令与参数参考。"
weight: 45
---

> 本页由 `cli-manifest.json` 自动生成，覆盖全部 **12** 个规范顶层命令（6 组）、全部可见子命令及参数；请勿手工修改。

## 全局参数

所有命令均继承以下全局连接与控制参数（优先级：命令行参数 > `KINGBASE_*` > `PG*` > 默认值；所有命令均提供 `--help`，`--version` 仅限根命令 `kbdiag --version`）：

| 参数 | 短参数 | 默认值 | 说明 |
|---|---|---|---|
| `--dbname` | `-d` | `test` | 要连接的数据库名 |
| `--debug` | — | `false` | 向 stderr 输出探针 SQL 模板、耗时与行数（不打印密码、DSN 或结果行） |
| `--host` | `-h` | — | 数据库主机地址，或本地 Unix socket 目录（默认 `/tmp`） |
| `--json` | — | `false` | 以 JSON 格式输出诊断报告 |
| `--password` | `-W` | `false` | 交互式终端无回显提示输入密码 |
| `--port` | `-p` | `54321` | 数据库监听端口 |
| `--sslmode` | — | — | SSL 模式（读 `PGSSLMODE` 环境变量，默认 `prefer`） |
| `--timeout` | — | `10s` | 单条查询的语句超时时间 |
| `--total-timeout` | — | `30s` | 整条命令的总超时预算 |
| `--user` | `-U` | `system` | 数据库登录用户（`KINGBASE_*` 环境变量优先于 `PG*`；密码取自 `-W`、`KINGBASE_PASSWORD`、`PGPASSWORD` 或 `~/.pgpass`） |

## 总入口 {#group-0}

### `status`

- 用法：`kbdiag status` · 实战卡：[`status`]({{< relref "/docs/reference/status" >}})
- 说明：查看实例身份与基础健康状态：角色、复制、连接数、库容量与磁盘（两者兼有）

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag status sample` | — | 在短时有界窗口内采样分库计数增量、WAL 速率（主库生成、备库回放）与等待事件分布 |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag status sample` | `--duration` | `10s` | 采样窗口时长（范围 `1s` 至 `60s`） |

### `check`

- 用法：`kbdiag check` · 实战卡：[`check`]({{< relref "/docs/reference/check" >}})
- 说明：有界十域巡检：致命问题置顶，并显式报告各域覆盖情况（两者兼有）

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag check` | `--html` | — | 导出零 JS、内置 meta CSP、`0600` 权限的静态离线 HTML 报告 |
| `kbdiag check` | `--html-raw-sql` | `false` | 在离线 HTML 报告中包含原始 SQL 文本 |

## 运行与并发 {#group-1}

### `session`（别名：`sessions`）

- 用法：`kbdiag session [pid]` · 实战卡：[`session`]({{< relref "/docs/reference/session" >}})
- 说明：列出活动会话或钻取单个 PID；展示等待摘要（排障）

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag session waits` | — | 汇总当前所有会话的等待事件分布 |
| `kbdiag session progress` | — | 查看运行中的 VACUUM、CREATE INDEX、CLUSTER / VACUUM FULL 与 CHECKPOINT 进度 |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag session` | `--all` | `false` | 仅文本输出：列出全部会话，包含空闲会话与后台进程 |
| `kbdiag session` | `--app` | — | 仅文本输出：按精确 `application_name` 过滤展示会话 |
| `kbdiag session` | `--idle-in-txn-warn` | `300` | `idle in transaction` 持续秒数告警阈值（WARN） |
| `kbdiag session` | `--limit` | `50` | 最多展示行数，`0` 为不限制（告警判定仍覆盖全量已采行） |
| `kbdiag session` | `--lock-wait-warn` | `10` | 锁等待持续秒数告警阈值（WARN） |
| `kbdiag session` | `--min-xact-age` | `0` | 仅文本输出：仅展示事务持续时间 `>= N` 秒的会话 |
| `kbdiag session` | `--session-db` | — | 按数据库名仅筛选文本展示行；摘要、告警与 JSON 不受该筛选影响，JSON 返回行数仍受 `--limit` 约束 |
| `kbdiag session` | `--session-user` | — | 按数据库用户仅筛选文本展示行；摘要、告警与 JSON 不受该筛选影响，JSON 返回行数仍受 `--limit` 约束 |
| `kbdiag session` | `--sort` | `xact` | 仅文本输出：按 `xact`（事务时长）或 `query`（当前/最近语句时长）排序展示会话 |
| `kbdiag session` | `--sql-len` | `auto` | 仅文本输出：SQL 最大显示宽度（默认 `auto` 自动适配终端宽度；内部哨兵值为 `-1`，显式传入 `--sql-len=-1` 会被拒绝，`--sql-len=0` 不主动限制宽度，仍受 `track_activity_query_size` 约束） |
| `kbdiag session` | `--state` | — | 仅文本输出：按会话状态过滤（`active`、`idle`、`idle-in-txn` 或 `waiting` 任意非空闲等待） |
| `kbdiag session` | `--wait-type` | — | 仅文本输出：按 `wait_event_type` 过滤展示会话（如 `Lock`、`IO`、`LWLock`） |
| `kbdiag session` | `--wide` | `false` | 仅文本输出：额外展示 `client:port`、后端存续时长与 `queryid` 列 |

### `lock`（别名：`locks`）

- 用法：`kbdiag lock [pid]` · 实战卡：[`lock`]({{< relref "/docs/reference/lock" >}})
- 说明：列出锁等待会话及其直接阻塞源（排障）

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag lock` | `--limit` | `50` | 最多展示行数，`0` 为不限制（告警判定仍覆盖全量已采行） |
| `kbdiag lock` | `--lock-wait-warn` | `10` | 锁等待持续秒数告警阈值（WARN） |
| `kbdiag lock` | `--table` | — | 按关系名过滤锁等待 |
| `kbdiag lock` | `--tree` | `false` | 展示锁阻塞树与队列前驱会话 |

### `txn`（别名：`trx`）

- 用法：`kbdiag txn` · 实战卡：[`txn`]({{< relref "/docs/reference/txn" >}})
- 说明：排查长事务、两阶段提交（2PC）与 XID 地平线（排障）

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag txn` | `--gid` | — | 按精确 GID 钻取单个两阶段提交（2PC）事务 |
| `kbdiag txn` | `--limit` | `50` | 最多展示行数，`0` 为不限制（告警判定仍覆盖全量已采行） |
| `kbdiag txn` | `--prepared-warn` | `900` | 两阶段预备事务存续秒数告警阈值（WARN） |
| `kbdiag txn` | `--xact-warn` | `300` | 事务存续秒数告警阈值（WARN） |
| `kbdiag txn` | `--xid` | — | 按正整数 uint64 XID 钻取指定事务或地平线引用 |

## 工作负载 {#group-2}

### `sql`

- 用法：`kbdiag sql` · 实战卡：[`sql`]({{< relref "/docs/reference/sql" >}})
- 说明：累计高开销 SQL 统计；默认等价于 sql top（两者兼有）

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag sql top` | — | 基于 sys_stat_statements 展示累计高开销 SQL；未开启采集时明确提示 |
| `kbdiag sql show [signed-int64]` | — | 按有符号 queryid 钻取单条累计 SQL 画像 |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag sql` | `--by` | `time` | 排序维度：`time`（总耗时）、`mean`（均值）、`calls`（调用次数）、`io`（读块数）或 `temp`（临时块写入） |
| `kbdiag sql` | `--limit` | `20` | 最多展示行数，`0` 为不限制（告警判定仍覆盖全量已采行） |
| `kbdiag sql` | `--sql-db` | — | 按数据库名过滤语句统计 |
| `kbdiag sql` | `--sql-user` | — | 按用户名过滤语句统计 |
| `kbdiag sql top` | `--by` | `time` | 排序维度：`time`（总耗时）、`mean`（均值）、`calls`（调用次数）、`io`（读块数）或 `temp`（临时块写入） |
| `kbdiag sql top` | `--limit` | `20` | 最多展示行数，`0` 为不限制（告警判定仍覆盖全量已采行） |
| `kbdiag sql top` | `--sql-db` | — | 按数据库名过滤语句统计 |
| `kbdiag sql top` | `--sql-user` | — | 按用户名过滤语句统计 |
| `kbdiag sql show` | `--id` | — | 有符号十进制 int64 `queryid`（允许 `0`） |
| `kbdiag sql show` | `--sql-db` | — | 按语句所属数据库过滤 |
| `kbdiag sql show` | `--sql-user` | — | 按语句所属用户过滤 |

## 存储、对象与维护 {#group-3}

### `space`

- 用法：`kbdiag space` · 实战卡：[`space`]({{< relref "/docs/reference/space" >}})
- 说明：查看空间占用去向：文件系统、WAL、数据库与表空间（两者兼有）

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag space db [name]` | — | 按数据库容量排行或钻取单个数据库 |
| `kbdiag space tablespace [name]` | — | 按表空间容量排行并展示存储路径 |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag space db` | `--limit` | `50` | 最多展示行数，`0` 为不限制（告警判定仍覆盖全量已采行） |
| `kbdiag space tablespace` | `--limit` | `50` | 最多展示行数，`0` 为不限制（告警判定仍覆盖全量已采行） |

### `object`（别名：`obj`）

- 用法：`kbdiag object` · 实战卡：[`object`]({{< relref "/docs/reference/object" >}})
- 说明：盘点与诊断数据库对象（两者兼有）

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag object summary` | — | 按 schema 汇总对象数量与估算容量 |
| `kbdiag object table [name]` | `tables` | 按条件排行表或钻取单张表详情 |
| `kbdiag object partition [name]` | `partitions, part` | 查看分区表拓扑、层级结构与叶子表容量估算 |
| `kbdiag object index [name]` | `indexes` | 排行索引或钻取单个索引详情 |
| `kbdiag object seq [name]` | `sequence` | 检查序列余量与耗尽风险 |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag object` | `--all-schemas` | `false` | 包含当前库全部用户 schema |
| `kbdiag object` | `--exact` | `false` | 在有界预算内计算精确字节大小 |
| `kbdiag object` | `--exact-budget` | `20` | 精确大小测量的最大对象数硬预算 |
| `kbdiag object` | `--schema` | `[]` | 指定纳入的 schema（可重复传入） |
| `kbdiag object summary` | `--all-schemas` | `false` | 包含当前库全部用户 schema |
| `kbdiag object summary` | `--exact` | `false` | 计算精确大小（受 `--exact-budget` 预算约束） |
| `kbdiag object summary` | `--exact-budget` | `20` | 精确大小测量的对象数量硬预算 |
| `kbdiag object summary` | `--schema` | `[]` | 指定纳入的 schema（可重复传入） |
| `kbdiag object table` | `--all-schemas` | `false` | 包含当前库全部用户 schema |
| `kbdiag object table` | `--by` | `size` | 按 `size`、`rows`、`dead` 或 `seq_scan` 排序 |
| `kbdiag object table` | `--catalog-only` | `false` | 单表钻取时跳过可能获取 `AccessShareLock` 的精确大小与索引定义探针，改用系统目录估算 |
| `kbdiag object table` | `--exact` | `false` | 计算精确大小（受 `--exact-budget` 预算约束） |
| `kbdiag object table` | `--exact-budget` | `20` | 精确大小测量的对象数量硬预算 |
| `kbdiag object table` | `--limit` | `20` | 列表最多展示行数 |
| `kbdiag object table` | `--partitioned` | `false` | 展示分区父表与叶子表 |
| `kbdiag object table` | `--schema` | `[]` | 指定纳入的 schema（可重复传入） |
| `kbdiag object partition` | `--all-schemas` | `false` | 包含当前库全部用户 schema |
| `kbdiag object partition` | `--bounds` | `false` | 从系统目录读取并展示分区边界表达式（不触发逐表大小测量锁，仍受目录锁与超时约束） |
| `kbdiag object partition` | `--by` | `leaves` | 按 `leaves`（叶子数）或 `size`（估算容量）排序分区根表 |
| `kbdiag object partition` | `--group-by` | — | 按 `schema` 分组汇总分区叶子容量 |
| `kbdiag object partition` | `--limit` | `20` | 列表最多展示行数 |
| `kbdiag object partition` | `--schema` | `[]` | 指定纳入的 schema（可重复传入） |
| `kbdiag object partition` | `--tree` | `false` | 展示完整分区层级树 |
| `kbdiag object index` | `--all-schemas` | `false` | 包含当前库全部用户 schema |
| `kbdiag object index` | `--by` | `size` | 按 `size`（容量）或 `scans`（扫描次数）排序 |
| `kbdiag object index` | `--exact` | `false` | 计算精确大小（受 `--exact-budget` 预算约束） |
| `kbdiag object index` | `--exact-budget` | `20` | 精确大小测量的对象数量硬预算 |
| `kbdiag object index` | `--invalid` | `false` | 仅展示失效或未就绪索引 |
| `kbdiag object index` | `--limit` | `20` | 列表最多展示行数 |
| `kbdiag object index` | `--schema` | `[]` | 指定纳入的 schema（可重复传入） |
| `kbdiag object index` | `--unused` | `false` | 展示零扫描索引（仅作复核参考） |
| `kbdiag object seq` | `--all-schemas` | `false` | 包含当前库全部用户 schema |
| `kbdiag object seq` | `--limit` | `20` | 列表最多展示行数 |
| `kbdiag object seq` | `--schema` | `[]` | 指定纳入的 schema（可重复传入） |

### `maint`

- 用法：`kbdiag maint` · 实战卡：[`maint`]({{< relref "/docs/reference/maint" >}})
- 说明：自动清理、事务冻结与维护健康状态（两者兼有）

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag maint summary` | — | 维护域健康总览（自动清理积压与冻结年龄） |
| `kbdiag maint vacuum` | — | 定位死元组最多的表、评估 autovacuum 清理与当前运行中的 VACUUM |
| `kbdiag maint freeze` | — | 评估各数据库距离事务 ID 回卷的余量，以及当前库最老的表 |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag maint` | `--all-schemas` | `false` | 包含当前库全部用户 schema |
| `kbdiag maint` | `--schema` | `[]` | 指定纳入的 schema（可重复传入） |
| `kbdiag maint summary` | `--all-schemas` | `false` | 包含当前库全部用户 schema |
| `kbdiag maint summary` | `--schema` | `[]` | 按表所属 schema 过滤（可重复传入） |
| `kbdiag maint vacuum` | `--all-schemas` | `false` | 包含当前库全部用户 schema |
| `kbdiag maint vacuum` | `--limit` | `20` | 最多展示行数，`0` 为不限制（告警判定仍覆盖全量已采行） |
| `kbdiag maint vacuum` | `--schema` | `[]` | 按表所属 schema 过滤（可重复传入） |
| `kbdiag maint freeze` | `--all-schemas` | `false` | 包含当前库全部用户 schema |
| `kbdiag maint freeze` | `--limit` | `20` | 最多展示行数，`0` 为不限制（告警判定仍覆盖全量已采行） |
| `kbdiag maint freeze` | `--schema` | `[]` | 按表所属 schema 过滤（可重复传入） |

## 持久化与刷盘 {#group-4}

### `wal`

- 用法：`kbdiag wal` · 实战卡：[`wal`]({{< relref "/docs/reference/wal" >}})
- 说明：定位 WAL 位置、sys_wal 占用与积压滞留原因：参数、复制槽与归档（排障）

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag wal archive` | — | 检查 WAL 归档健康：配置、最近成功/失败记录与待归档文件 |
| `kbdiag wal checkpoint` | — | 查看最近检查点、定时与请求检查点比例、脏页刷盘来源与相关参数 |
| `kbdiag wal retention` | — | 对比复制槽重启 LSN、归档积压与 WAL 保留参数 |

## 复制与实例 {#group-5}

### `ha`

- 用法：`kbdiag ha` · 实战卡：[`ha`]({{< relref "/docs/reference/ha" >}})
- 说明：主备复制与 repmgr 集群状态（两者兼有）

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag ha summary` | — | 主备复制与 repmgr 集群健康总览 |
| `kbdiag ha repl` | `replication` | 从当前节点视角看复制：主库展示备库延迟与同步配置，备库展示接收与回放状态 |
| `kbdiag ha slots [name]` | — | 列出复制槽或钻取单个槽位详情；标记非活跃或已丢 WAL 的槽位 |
| `kbdiag ha cluster` | — | 从 repmgr 视角核对集群节点、角色、上游与近期事件（未传 -d 时默认连 esrep 库） |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag ha cluster` | `--events-limit` | `5` | 最多展示的已采集历史事件条数（`0` 表示展示全部已采集事件） |

### `server`

- 用法：`kbdiag server` · 实战卡：[`server`]({{< relref "/docs/reference/server" >}})
- 说明：实例配置参数与授权许可状态（盘点）

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag server params` | — | 列出非默认参数及其生效来源，标记需重启才生效的变更 |
| `kbdiag server license` | — | 查看授权剩余天数与许可详情；30 天内 WARN，过期 FAIL（下次启动将失败） |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag server params` | `--name` | — | 按精确参数名查询（包含默认值，反映当前诊断会话生效值） |
