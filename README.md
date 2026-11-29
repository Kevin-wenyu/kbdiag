# kbdiag

[English](#english) | [中文](#中文)

---

<a name="english"></a>

KingbaseES command-line diagnostics. One static binary that talks the wire protocol directly: no `ksql`, no interactive screens. Each command runs a single read-only look at a live instance and prints a verdict, the evidence, and the next command to run. Works on single nodes and on repmgr primary/standby clusters.

This is kbdiag 2.0, rewritten in Go; `v2.0.0-alpha.1` is its first release. The shell toolkit (`v1.x`) is frozen; use release [`v1.0.0`](https://github.com/Kevin-wenyu/kbdiag/releases/tag/v1.0.0) if you need it.

## Install

Build a static Linux binary (Go from `go.mod`), then copy it to the database host:

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(git describe --tags --match 'v2*' --always)" -o kbdiag ./cmd/kbdiag
scp kbdiag kingbase@db-host:~/kbdiag
```

Use `GOARCH=arm64` for ARM hosts. The binary has no runtime dependencies.

## Quick start

```bash
sudo -iu kingbase        # run as the database OS user
~/kbdiag status          # what is this instance
~/kbdiag sessions        # who is connected, who is idle in transaction
~/kbdiag locks           # who waits for a lock, and who blocks them
echo $?                  # 0 OK, 1 WARN, 2 FAIL, 3 UNKNOWN
```

## Commands

The visible 2.0 command tree has 12 diagnostic top-level commands:

- `status`, `session [pid]` (`waits`, `progress`; alias `sessions`), `lock [pid]` (`--tree`, `--table`; alias `locks`), and `txn`
- `sql` (`top`, `show --id=<signed-int64>`; `show` filters with `--sql-user` and `--sql-db`)
- `obj` (`summary`, `table [name]`, `index [name]`, `seq`; object scopes accept repeatable `--schema` or `--all-schemas`, which are mutually exclusive)
- `space`, `wal` (`archive`, `checkpoint`), `maint` (`vacuum`, `freeze`), `ha` (`repl`, `slots`, `cluster`), and `inst` (`params`, `license`)
- `check` (`--html <file>` writes a private static HTML report; `--html-raw-sql` opts into showing collected SQL)

The tables below document hidden flat-command compatibility handlers; the nested tree above is the canonical CLI.

### Hidden compatibility handlers

| Command | What it shows | Flags |
|---|---|---|
| `status` | Version, data directory, port, role; each standby (on a primary) or the WAL upstream (on a standby); uptime, connections used / usable, database sizes, disk of the data directory (local runs only). FAIL when ordinary users can no longer connect; WARN when a standby is not receiving WAL | |
| `sessions` | Who holds the connections (by state, wait events, and top sources), then active/waiting/blocking/idle-in-txn client sessions; WARN on long idle in transaction. Filters affect text only; JSON is unfiltered (subject to `--limit`, use `--limit 0` for all) | `--all`, `--wide`, `--sort xact/query`, `--session-user U`, `--session-db D`, `--app A`, `--state S`, `--wait-type T`, `--min-xact-age S`, `--sql-len N`, `--limit N`, `--idle-in-txn-warn S` |
| `session <pid>` | One session: who and what it is, its full SQL, the lock it waits for and who blocks it, whom it blocks, what it holds | `--lock-wait-warn S`, `--idle-in-txn-warn S` |
| `locks` | Who blocks the most (and what it holds), then every lock wait, longest first, with its direct blockers; WARN on long waits | `--limit N`, `--lock-wait-warn S` |
| `txn` | The oldest xid holding back vacuum and who holds it, open transactions, prepared (2PC) ones; WARN on old ones | `--limit N`, `--xact-warn S`, `--prepared-warn S` |
| `waits` | What the sessions doing something wait on, grouped by wait event and state, biggest pile first; idle sessions and background processes only counted | |
| `slots` | Replication slots, inactive ones and the ones keeping the most WAL first; WARN on inactive ones | |
| `space` | Where the space goes: the filesystems holding the data directory, WAL and tablespaces (local runs only), WAL size against `max_wal_size` and `wal_keep_segments`, database and tablespace sizes. FAIL when the filesystem holding the data directory or WAL has less free space than one WAL segment; everything else is shown only | |
| `freeze` | How far each database is from transaction ID wraparound, and the oldest tables of this one; WARN past `autovacuum_freeze_max_age`, FAIL at the stop limit where new transaction IDs are refused | `--limit N` |
| `vacuum` | The tables with the most dead tuples and where autovacuum's threshold is for each, what is vacuuming now; WARN when nothing will clean them (autovacuum or track_counts off, or a table past its threshold with autovacuum off for it). Primary only | `--limit N` |
| `archive` | Whether WAL archiving works: the settings, the last success and failure, WAL waiting to be archived; WARN when the last attempt failed | |
| `params` | The parameters someone set (not at their default) and where: file and line; WARN for each change that waits for a restart | |
| `repl` | Replication from this node's side: on a primary the synchronous settings and how far each standby is behind; on a standby its upstream, receive and replay. WARN when fewer synchronous standbys stream than asked for, replay is paused, or a standby receives no WAL. Lag is shown, not judged | |
| `cluster` | repmgr's view (nodes, roles, upstreams, latest events) checked against this node; WARN on two primaries, inactive nodes, a role repmgr has wrong, a standby not attached, and on a primary when repmgr.conf asks for synchronous replication but commits are asynchronous now (read from this node's repmgr.conf, local runs only). Connects to database `esrep` unless `-d` is given | |
| `top-objects` | The largest tables (heap, indexes, TOAST) and indexes of this database (lock-free estimate by default); `--exact` sizes at most 50 estimated candidates per list. Shows only | `--limit N`, `--exact` |
| `table <name>` | One table: size, rows, vacuum and analyze, freeze age, access, indexes; judged with the freeze and vacuum rules. The name follows SQL rules (unquoted folds to lower case); not found is UNKNOWN | |
| `top` | Cumulative top SQL from `sys_stat_statements` (since the last reset), with each statement's share of all execution time; says so when statements are not being collected. Shows only | `--limit N`, `--by time/mean/calls/io/temp` |
| `progress` | How far running VACUUM, CREATE INDEX, CLUSTER / VACUUM FULL and CHECKPOINT have got. Shows only | |
| `checkpoint` | The last checkpoint, timed vs requested checkpoints, who writes dirty buffers (checkpointer, bgwriter, backends), and the settings. Shows only | |
| `wal` | Where WAL is, how much `sys_wal` holds, and what keeps it: `max_wal_size`, `wal_keep_segments`, each slot, files waiting to be archived. Shows only | |
| `seq` | Sequences of this database by how much of their range is used; FAIL when one cannot hand out another value | `--limit N` |
| `check` | Bounded nine-domain health summary; explicit missing coverage, fatal findings first | `--html <file>`, `--html-raw-sql` |
| `license` | Days the license has left, the license file, edition, version, production date, MAC and connection limit. KES checks the license only when the instance starts: WARN within 30 days of expiry (the server's own warning line), FAIL once expired (it runs on but will not start again). User and project names are not shown | |

Defaults: idle in transaction 300 s, lock wait 10 s, transaction 300 s, prepared transaction 900 s, all WARN. `--limit` only trims what is shown; findings always cover every row.

## Connection

| Flag | Default |
|---|---|
| `--host` | `/tmp` (local socket `/tmp/.s.KINGBASE.54321`); a host name or IP for TCP |
| `-p, --port` | `54321` |
| `-d, --dbname` | `test` |
| `-U, --user` | `system` |
| `--timeout` | `10s` per query |
| `--json` | print the report as JSON |

The password comes from `PGPASSWORD` or `~/.pgpass`. Every connection is a read-only transaction with a `lock_timeout`; kbdiag never changes anything. Suggested fixes (such as `ROLLBACK PREPARED`) are printed, never run.

## Output

```text
locks  WARN  (KingbaseES V008R006C009B0014, primary, system@local, 2026-09-26T19:41:41+08:00)

[WARN] lock.waiting  session 803890 has waited 14s for AccessShareLock on public.kbdiag_inj_lock, blocked by 803881
  verify: kbdiag session 803881  # what the blocking session is doing

blockers: 1
  pid     blocks  holds
  803881  1       public.kbdiag_inj_lock AccessExclusiveLock

waiting: 1
  pid     object                  wants            waited  blocked by
  803890  public.kbdiag_inj_lock  AccessShareLock  14s     803881
```

- First line: command, verdict, and context (version, role, user@location, collection time).
- Findings: an id, a symptom, and a `verify` or `fix` next step.
- Data: laid out for reading, sizes and durations in readable units; `-` is null, `?` is hidden from this account. `--json` gives every probe's raw table (bytes, seconds) with stable field names.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | OK |
| 1 | WARN |
| 2 | FAIL |
| 3 | UNKNOWN: something could not be collected or seen, so kbdiag will not claim OK |
| 64 | Usage error |
| 69 | Cannot connect |

## Privileges

Run as `system` over the local socket for the full picture. An account without a monitoring role cannot see other sessions' state, timings or SQL; kbdiag lists those fields under `redacted` and answers UNKNOWN instead of OK, unless what it can see is already WARN or FAIL. Granting `sys_monitor` lifts this. On a standby, prepared transactions are `not_applicable` (run `txn` on the primary); this does not change the verdict.

## Requirements

- KingbaseES V8R6 (tested on V008R006C009B0014)
- Linux amd64 or arm64
- repmgr is optional

---

<a name="中文"></a>

KingbaseES 命令行诊断工具。单个静态二进制，直连线协议：不调 `ksql`，不进交互界面。每条命令对运行中的实例做一次只读查询，输出结论、证据和下一步该跑的命令。支持单机和 repmgr 主备集群。

这是用 Go 重写的 kbdiag 2.0，首个发布版本是 `v2.0.0-alpha.1`。shell 版（`v1.x`）已冻结，需要时用 [`v1.0.0`](https://github.com/Kevin-wenyu/kbdiag/releases/tag/v1.0.0)。

## 安装

编译 Linux 静态二进制（Go 版本见 `go.mod`），拷到数据库主机：

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(git describe --tags --match 'v2*' --always)" -o kbdiag ./cmd/kbdiag
scp kbdiag kingbase@db-host:~/kbdiag
```

ARM 主机用 `GOARCH=arm64`。二进制没有运行时依赖。

## 快速开始

```bash
sudo -iu kingbase        # 以数据库 OS 用户运行
~/kbdiag status          # 这是个什么实例
~/kbdiag sessions        # 谁连着，谁 idle in transaction
~/kbdiag locks           # 谁在等锁，被谁挡住
echo $?                  # 0 OK，1 WARN，2 FAIL，3 UNKNOWN
```

## 命令

当前可见的 2.0 命令树共 12 个诊断顶层命令：

- `status`、`session [pid]`（`waits`、`progress`；别名 `sessions`）、`lock [pid]`（`--tree`、`--table`；别名 `locks`）、`txn`
- `sql`（`top`、`show --id=<signed-int64>`；`show` 可用 `--sql-user`、`--sql-db` 过滤）
- `obj`（`summary`、`table [name]`、`index [name]`、`seq`；对象范围可重复指定 `--schema`，或指定 `--all-schemas`，两者互斥）
- `space`、`wal`（`archive`、`checkpoint`）、`maint`（`vacuum`、`freeze`）、`ha`（`repl`、`slots`、`cluster`）、`inst`（`params`、`license`）
- `check`（`--html <file>` 写入私有静态 HTML 报告；`--html-raw-sql` 才会在报告中显示采集到的 SQL）

下表记录隐藏的扁平兼容入口；嵌套命令树才是当前规范 CLI。

### 隐藏兼容入口

| 命令 | 看什么 | 参数 |
|---|---|---|
| `status` | 版本、数据目录、端口、角色；主库列出每个备库，备库看上游在不在收 WAL；运行时长、连接数已用/可用、各库大小、数据目录所在磁盘（只在本机运行时有）。普通用户已经连不上报 FAIL，备库没在收 WAL 报 WARN | |
| `sessions` | 连接是谁占的（按状态、等待事件和 Top 来源汇总），再列出活跃/等待/阻塞他人/事务闲置的客户端会话；idle in transaction 过久报 WARN。过滤只影响文本列表，JSON 不过滤（受 `--limit` 限制，`--limit 0` 导出全量） | `--all`、`--wide`、`--sort xact/query`、`--session-user 用户`、`--session-db 库`、`--app 应用`、`--state 状态`、`--wait-type 类型`、`--min-xact-age 秒`、`--sql-len N`、`--limit N`、`--idle-in-txn-warn 秒` |
| `session <pid>` | 一个会话：是谁、在干什么、完整 SQL，在等什么锁、被谁挡住，挡住了谁，持有哪些锁 | `--lock-wait-warn 秒`、`--idle-in-txn-warn 秒` |
| `locks` | 谁挡的人最多、它持有什么锁，再列出每个等锁的会话（等得最久的在前）和直接挡路者；等太久报 WARN | `--limit N`、`--lock-wait-warn 秒` |
| `txn` | 最老的 xid 压着 vacuum、是谁压的，开着的事务，两阶段事务；过久报 WARN | `--limit N`、`--xact-warn 秒`、`--prepared-warn 秒` |
| `waits` | 在干活的会话在等什么，按等待事件和状态汇总，人多的在前；idle 会话和后台进程只计数 | |
| `slots` | 复制槽，未激活的和保留 WAL 最多的排前面；未激活报 WARN | |
| `space` | 空间账：数据目录、WAL、表空间所在的文件系统（只在本机运行时有），WAL 大小对照 `max_wal_size` 和 `wal_keep_segments`，各库和表空间大小。数据目录或 WAL 所在文件系统的可用空间不够一个 WAL 段时 FAIL，其余只展示 | |
| `freeze` | 各库离事务号回卷还有多远，当前库最老的表；超过 `autovacuum_freeze_max_age` 报 WARN，到了拒绝分配新事务号的停止线报 FAIL | `--limit N` |
| `vacuum` | 死元组最多的表和各自的 autovacuum 触发线，正在跑的 vacuum；没人会清时报 WARN（autovacuum 或 track_counts 关了，或表级关了 autovacuum 又过了线）。只在主库上有表统计 | `--limit N` |
| `archive` | 归档是不是在正常工作：设置、最后一次成功和失败、等着归档的 WAL；最后一次尝试失败时报 WARN | |
| `params` | 哪些参数不是默认值、在哪设的（文件和行号）；改了但要重启才生效的每个报 WARN | |
| `repl` | 从本节点看复制：主库看同步设置和每个备库落后多少；备库看上游、接收和回放。同步备库不够数、回放暂停、备库没在收 WAL 时报 WARN；延迟只展示，不判 | |
| `cluster` | repmgr 眼里的集群（节点、角色、上游、最近事件），和本节点对照；两个主库、inactive 节点、repmgr 记错的角色、没挂上来的备库报 WARN；主库上 repmgr.conf 要求同步复制、提交此刻却是异步的也报 WARN（读本节点的 repmgr.conf，只在本机运行时）。没给 `-d` 时连 `esrep` 库 | |
| `top-objects` | 当前库最大的表（堆、索引、TOAST 分列）和最大的索引（默认无锁估算）；`--exact` 每个列表最多对 50 个估算候选做精确大小采集。只展示 | `--limit N`、`--exact` |
| `table <name>` | 一张表：大小、行数、vacuum 和 analyze、冻结年龄、访问、索引；用 freeze、vacuum 的规则判。名字按 SQL 规则（不带引号的折成小写）；找不到是 UNKNOWN | |
| `top` | `sys_stat_statements` 的累计 Top SQL（自上次重置以来），带每条占全部执行时间的比例；没在收集时明说。只展示 | `--limit N`、`--by time/mean/calls/io/temp` |
| `progress` | 正在跑的 VACUUM、CREATE INDEX、CLUSTER / VACUUM FULL、CHECKPOINT 到哪了。只展示 | |
| `checkpoint` | 最近一次 checkpoint，定时和被请求的各多少，脏页是谁写的（checkpointer、bgwriter、后端），相关参数。只展示 | |
| `wal` | WAL 写到哪了、`sys_wal` 多大，以及是什么让它留着：`max_wal_size`、`wal_keep_segments`、每个槽、等着归档的文件。只展示 | |
| `seq` | 当前库的序列，按用掉的比例排；取不出下一个值时报 FAIL | `--limit N` |
| `check` | 九域有界健康总览：致命发现优先，明确列出缺失域；复用原始 probe 与 rule | `--html <file>`、`--html-raw-sql` |
| `license` | 授权还剩几天，以及授权文件、版本模板、版本号、生产日期、绑定的 MAC、最大连接数。KES 只在实例启动时校验授权：剩 30 天以内报 WARN（服务器自己的提示线），到期报 FAIL（实例照跑，但再启动就起不来）。不展示用户名称和项目名称 | |

默认阈值：idle in transaction 300 秒，等锁 10 秒，事务 300 秒，两阶段事务 900 秒，都报 WARN。`--limit` 只影响显示，判定始终覆盖全部行。

## 连接

| 参数 | 默认值 |
|---|---|
| `--host` | `/tmp`（本地 socket `/tmp/.s.KINGBASE.54321`）；写主机名或 IP 走 TCP |
| `-p, --port` | `54321` |
| `-d, --dbname` | `test` |
| `-U, --user` | `system` |
| `--timeout` | 每条查询 `10s` |
| `--json` | 输出 JSON |

密码从 `PGPASSWORD` 或 `~/.pgpass` 取。连接是只读事务并设了 `lock_timeout`，kbdiag 不改任何东西；建议的处理语句（如 `ROLLBACK PREPARED`）只打印，不执行。

## 输出

```text
locks  WARN  (KingbaseES V008R006C009B0014, primary, system@local, 2026-09-26T19:41:41+08:00)

[WARN] lock.waiting  session 803890 has waited 14s for AccessShareLock on public.kbdiag_inj_lock, blocked by 803881
  verify: kbdiag session 803881  # what the blocking session is doing

blockers: 1
  pid     blocks  holds
  803881  1       public.kbdiag_inj_lock AccessExclusiveLock

waiting: 1
  pid     object                  wants            waited  blocked by
  803890  public.kbdiag_inj_lock  AccessShareLock  14s     803881
```

- 第一行：命令、结论和上下文（版本、角色、用户@位置、采集时间）。
- finding：编号、症状（英文，工具输出全部是英文）、下一步（`verify` 看什么或 `fix` 怎么处理）。
- 数据：按阅读排版，大小和时长换成易读单位；`-` 表示空值，`?` 表示当前账号看不到。`--json` 给每个探针的原始表（字节、秒），字段名稳定。

## 退出码

| 退出码 | 含义 |
|---|---|
| 0 | OK |
| 1 | WARN |
| 2 | FAIL |
| 3 | UNKNOWN：有东西没采到或看不到，所以不说 OK |
| 64 | 参数错误 |
| 69 | 连不上数据库 |

## 权限

以 `system` 走本地 socket 能看到全部信息。没有监控角色的账号看不到别人会话的状态、时间和 SQL；kbdiag 把这些字段列进 `redacted`，结论给 UNKNOWN 而不是 OK；看得到的部分已经是 WARN 或 FAIL 时照报 WARN 或 FAIL。授予 `sys_monitor` 后解除。备库上两阶段事务是 `not_applicable`（到主库跑 `txn`），不影响结论。

## 运行要求

- KingbaseES V8R6（在 V008R006C009B0014 上测试）
- Linux amd64 或 arm64
- repmgr 可选
