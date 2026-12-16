# kbdiag

[English](#english) | [中文](#zh)

---

<a id="english"></a>

KingbaseES command-line diagnostics. One static binary that talks the wire protocol directly: no `ksql`, no interactive screens. Each command runs a single read-only look at a live instance and prints a verdict, the evidence, and the next command to run. Works on single nodes and on repmgr primary/standby clusters.

kbdiag 2.0 supports KES V8R6 + V9 with capability detection in one Go binary. The shell toolkit (`v1.x`) is frozen; use release [`v1.0.0`](https://github.com/Kevin-wenyu/kbdiag/releases/tag/v1.0.0) if you need it.

See [command field guides](https://github.com/Kevin-wenyu/kbdiag-docs) for diagnostic workflows.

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
~/kbdiag session        # who is connected, who is idle in transaction
~/kbdiag lock --tree           # who waits for a lock, and who blocks them
~/kbdiag object
~/kbdiag check --html health.html
echo $?                  # 0 OK, 1 WARN, 2 FAIL, 3 UNKNOWN
```

## Commands

**Troubleshooting**: `status` → `session` / `lock --tree` / `txn` / `sql top` / `sql show` / `status sample` / `maint vacuum` → `wal` / `wal archive` / `wal checkpoint` / `ha repl` / `ha slots` / `ha cluster` → `check --html health.html`.

**Inventory**: `status` → `server params` / `server license` → `space` → `object summary` / `object table` / `object index` / `object seq` → `maint freeze`.

Choose the relevant commands at each step; `/` separates alternatives. Modes describe intended use: `triage`, `inventory`, or `both`.

<!-- GENERATED:CLI-COMMANDS-EN:START -->
The canonical CLI has 12 visible diagnostic top-level commands in 6 help sections:

| Command | Subcommands, aliases, and local flags | Help section | Mode |
|---|---|---|---|
| `status` | sample; --duration | Start here | Both |
| `check` | --html; --html-raw-sql | Start here | Both |
| `session` | [pid]; waits; progress; alias sessions; --all; --app; --idle-in-txn-warn; --limit; --lock-wait-warn; --min-xact-age; --session-db; --session-user; --sort; --sql-len; --state; --wait-type; --wide | Runtime & Concurrency | Triage |
| `lock` | [pid]; alias locks; --limit; --lock-wait-warn; --table; --tree | Runtime & Concurrency | Triage |
| `txn` | alias trx; --gid; --limit; --prepared-warn; --xact-warn; --xid | Runtime & Concurrency | Triage |
| `sql` | top; show [signed-int64]; --by; --id; --limit; --sql-db; --sql-user | Workload | Both |
| `space` | db [name]; tablespace [name]; --limit | Storage, objects & maintenance | Both |
| `object` | summary; table [name] (alias tables); partition [name] (alias partitions, part); index [name] (alias indexes); seq [name] (alias sequence); alias obj; --all-schemas; --bounds; --by; --catalog-only; --exact; --exact-budget; --group-by; --invalid; --limit; --partitioned; --schema; --tree; --unused | Storage, objects & maintenance | Both |
| `maint` | summary; vacuum; freeze; --all-schemas; --limit; --schema | Storage, objects & maintenance | Both |
| `wal` | archive; checkpoint; retention | Durability & Flush | Triage |
| `ha` | summary; repl (alias replication); slots [name]; cluster; --events-limit | Replication & Server | Both |
| `server` | params; license; --name | Replication & Server | Inventory |

NEXT offers up to two diagnostic actions. SQL drilldowns keep the selected database and user.
<!-- GENERATED:CLI-COMMANDS-EN:END -->

Object, vacuum and freeze scopes accept repeatable `--schema`, mutually exclusive with `--all-schemas`. Qualified targets must match the selected schemas. Sizes use low-lock estimates by default; explicit `--exact` measures within a bounded budget.

Compatibility: `obj` (object alias), `maint vacuum/freeze`, `ha repl/slots/cluster`, and `inst params/license` remain supported.
Hidden compatibility routes include `checkpoint`, `progress`, `profile`, `vacuum`, `freeze`, `repl`, `slots`, `cluster` and flat `top`, `top-objects`, `archive`, `params`, `license`, `waits`, `table`, `seq` routes still work; compatibility commands are hidden from help.
JSON `Report.Command`, probe_id, finding.id and evidence contracts remain compatible.

Defaults: idle in transaction 300 s, lock wait 10 s, transaction 300 s, prepared transaction 900 s, all WARN. `--limit` only trims what is shown; findings always cover every row.

## Connection

<!-- GENERATED:CLI-CONN-EN:START -->
| Flag | Default / behavior |
|---|---|
| `-h, --host` | socket dir `/tmp` (local `/tmp/.s.KINGBASE.54321`) or TCP host/IP (`KINGBASE_HOST` / `PGHOST`) |
| `-p, --port` | `54321` (`KINGBASE_PORT` / `PGPORT`) |
| `-d, --dbname` | `test` (`KINGBASE_DATABASE` / `PGDATABASE`) |
| `-U, --user` | `system` (`KINGBASE_USER` / `PGUSER`) |
| `-W, --password` | prompt without echo on TTY (`KINGBASE_PASSWORD` / `PGPASSWORD` / `~/.pgpass`) |
| `--sslmode` | `prefer` (`PGSSLMODE`, e.g. `disable`, `require`) |
| `--timeout` | `10s` per query |
| `--total-timeout` | `30s` overall deadline for the whole command |
| `--json` | print the report as JSON |
| `--debug` | log probe SQL templates, timings and row counts to stderr |
| `-v, --version` | root command only: print build version |
<!-- GENERATED:CLI-CONN-EN:END -->

Precedence is explicit CLI flag > `KINGBASE_*` > `PG*` > default. Every connection is a read-only transaction (`default_transaction_read_only=on`, ignoring conflicting `PGTARGETSESSIONATTRS=read-write`) with a `lock_timeout`; kbdiag never changes anything. Suggested fixes (such as `ROLLBACK PREPARED`) are printed, never run. If the server requires `scram-sm3` authentication, kbdiag reports guidance to use a local Unix socket or a compatible authentication channel.

## Security & Privacy

Connections enforce read-only mode (`default_transaction_read_only=on`) and `lock_timeout=500ms`. kbdiag performs zero repairs: suggested actions are printed, never executed. Offline HTML redacts SQL by default and uses `0600` file permissions, a restrictive CSP, and zero JavaScript. `--html-raw-sql` explicitly includes raw SQL in HTML; text and JSON output can contain SQL, so review reports before sharing. See the [query inventory and risk levels](docs/queries.md).

## Output

```text
lock  WARN  (KingbaseES V008R006C009B0014, primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    db=test, 2026-12-06T09:08:05Z)

OVERVIEW
--------
  waiting : 1 sessions, 1 lock requests

BLOCKERS
--------
  PID 803881 [root holder]  (blocks 1 sessions)
    holds   : public.orders AccessExclusiveLock
    session : user=system app=pay-worker
    sql     : UPDATE public.orders SET status = 'PAID' WHERE id = 101

WAITING
-------
  PID 803890  waited 14s  by 803881
    lock  : AccessShareLock  public.orders

FINDINGS
--------
  [WARN] lock.waiting session 803890 has waited 14s for AccessShareLock on public.orders, blocked by 803881

NEXT
----
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'test' session 803881  # inspect blocker (1 waiter)
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'test' lock --tree  # inspect full blocking chain
```

- First line: command/operation ID, verdict, and target context (`role`, `user@location`, `endpoint`, `db`, timestamp; version shown when known).
- Findings: an id, a symptom, and a `verify` or `fix` next step (preserving `-h`/`-p`/`-U`/`-d`/`--sslmode`).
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

- KingbaseES V8R6 + V9 (V008R006C009B0014 / V009R002C016)
- Linux amd64 or arm64
- repmgr is optional

---

<a id="zh"></a>

KingbaseES 命令行诊断工具。单个静态二进制，直连线协议：不调 `ksql`，不进交互界面。每条命令对运行中的实例做一次只读查询，输出结论、证据和下一步该跑的命令。支持单机和 repmgr 主备集群。

kbdiag 2.0 用一个 Go 二进制按能力自适应支持 KES V8R6 + V9。shell 版（`v1.x`）已冻结，需要时用 [`v1.0.0`](https://github.com/Kevin-wenyu/kbdiag/releases/tag/v1.0.0)。

诊断流程参见[命令实战卡](https://github.com/Kevin-wenyu/kbdiag-docs)。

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
~/kbdiag session        # 谁连着，谁 idle in transaction
~/kbdiag lock --tree           # 谁在等锁，被谁挡住
~/kbdiag object
~/kbdiag check --html health.html
echo $?                  # 0 OK，1 WARN，2 FAIL，3 UNKNOWN
```

## 命令

**出问题了（排障）**：`status` → `session` / `lock --tree` / `txn` / `sql top` / `sql show` / `status sample` / `maint vacuum` → `wal` / `wal archive` / `wal checkpoint` / `ha repl` / `ha slots` / `ha cluster` → `check --html health.html`。

**想摸底（盘点）**：`status` → `server params` / `server license` → `space` → `object summary` / `object table` / `object index` / `object seq` → `maint freeze`。

每一步按问题选择相关命令，`/` 表示备选入口。模式表示用途：`triage`（排障）、`inventory`（盘点）或 `both`（两者兼有）。

<!-- GENERATED:CLI-COMMANDS-ZH:START -->
当前规范 CLI 有 12 个可见诊断顶层命令，分为 6 组：

| 命令 | 子命令、别名与本地参数 | 帮助分组 | 模式 |
|---|---|---|---|
| `status` | sample; --duration | 总入口 | 两者兼有 |
| `check` | --html; --html-raw-sql | 总入口 | 两者兼有 |
| `session` | [pid]; waits; progress; alias sessions; --all; --app; --idle-in-txn-warn; --limit; --lock-wait-warn; --min-xact-age; --session-db; --session-user; --sort; --sql-len; --state; --wait-type; --wide | 运行与并发 | 排障 |
| `lock` | [pid]; alias locks; --limit; --lock-wait-warn; --table; --tree | 运行与并发 | 排障 |
| `txn` | alias trx; --gid; --limit; --prepared-warn; --xact-warn; --xid | 运行与并发 | 排障 |
| `sql` | top; show [signed-int64]; --by; --id; --limit; --sql-db; --sql-user | 工作负载 | 两者兼有 |
| `space` | db [name]; tablespace [name]; --limit | 存储、对象与维护 | 两者兼有 |
| `object` | summary; table [name] (alias tables); partition [name] (alias partitions, part); index [name] (alias indexes); seq [name] (alias sequence); alias obj; --all-schemas; --bounds; --by; --catalog-only; --exact; --exact-budget; --group-by; --invalid; --limit; --partitioned; --schema; --tree; --unused | 存储、对象与维护 | 两者兼有 |
| `maint` | summary; vacuum; freeze; --all-schemas; --limit; --schema | 存储、对象与维护 | 两者兼有 |
| `wal` | archive; checkpoint; retention | 持久化与刷盘 | 排障 |
| `ha` | summary; repl (alias replication); slots [name]; cluster; --events-limit | 复制与实例 | 两者兼有 |
| `server` | params; license; --name | 复制与实例 | 盘点 |

NEXT 最多给出两条诊断建议。SQL 钻取保留所选行的库和用户。
<!-- GENERATED:CLI-COMMANDS-ZH:END -->

对象、vacuum 和 freeze 支持可重复的 `--schema`；与 `--all-schemas` 互斥。带 schema 的目标必须在所选范围内。默认低锁估算；显式 `--exact` 才在预算内测量大小。

兼容：`obj`（object 别名）、`maint vacuum/freeze`、`ha repl/slots/cluster`、`inst params/license` 保留。
旧 `checkpoint`、`progress`、`profile`、`vacuum`、`freeze`、`repl`、`slots`、`cluster` 和扁平入口 `top`、`top-objects`、`archive`、`params`、`license`、`waits`、`table`、`seq` 继续可用，兼容命令不显示在帮助中。
JSON 的 `Report.Command`、probe_id、finding.id 与 evidence 契约保持兼容。

默认阈值：idle in transaction 300 秒，等锁 10 秒，事务 300 秒，两阶段事务 900 秒，都报 WARN。`--limit` 只影响显示，判定始终覆盖全部行。

## 连接

<!-- GENERATED:CLI-CONN-ZH:START -->
| 参数 | 默认值 / 说明 |
|---|---|
| `-h, --host` | socket 目录 `/tmp`（本地 `/tmp/.s.KINGBASE.54321`）；写主机名或 IP 走 TCP（`KINGBASE_HOST` / `PGHOST`） |
| `-p, --port` | `54321`（`KINGBASE_PORT` / `PGPORT`） |
| `-d, --dbname` | `test`（`KINGBASE_DATABASE` / `PGDATABASE`） |
| `-U, --user` | `system`（`KINGBASE_USER` / `PGUSER`） |
| `-W, --password` | 交互式终端无回显输密（或用 `KINGBASE_PASSWORD` / `PGPASSWORD` / `~/.pgpass`） |
| `--sslmode` | `prefer`（`PGSSLMODE`，如 `disable`、`require`） |
| `--timeout` | 每条查询 `10s` |
| `--total-timeout` | 整条命令总预算 `30s` |
| `--json` | 输出 JSON |
| `--debug` | 向 stderr 输出探针 SQL 模板、耗时与行数（不打印密码、DSN 或结果行） |
| `-v, --version` | 仅根命令可用：打印构建版本 |
<!-- GENERATED:CLI-CONN-ZH:END -->

连接优先级为：显式命令行参数 > `KINGBASE_*` > `PG*` > 默认值。连接强制使用只读事务（`default_transaction_read_only=on`，自动忽略冲突的 `PGTARGETSESSIONATTRS=read-write`）并设了 `lock_timeout`，kbdiag 不改任何东西；建议的处理语句（如 `ROLLBACK PREPARED`）只打印，不执行。若服务端要求 `scram-sm3` 国密认证，kbdiag 会明确报错并引导改走本地 Unix socket 或兼容认证通道。

## 安全与隐私

连接强制只读（`default_transaction_read_only=on`），并设置 `lock_timeout=500ms`。工具零修复：处理建议只打印，不执行。离线 HTML 默认脱敏 SQL，以 `0600` 权限保存，采用严格 CSP，零 JavaScript；显式使用 `--html-raw-sql` 才在 HTML 中包含原始 SQL。文本和 JSON 输出可能含 SQL，分享前请检查报告内容。参见[查询清单与风险级别](docs/queries.md)。

## 输出

```text
lock  WARN  (KingbaseES V008R006C009B0014, primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    db=test, 2026-12-06T09:08:05Z)

OVERVIEW
--------
  waiting : 1 sessions, 1 lock requests

BLOCKERS
--------
  PID 803881 [root holder]  (blocks 1 sessions)
    holds   : public.orders AccessExclusiveLock
    session : user=system app=pay-worker
    sql     : UPDATE public.orders SET status = 'PAID' WHERE id = 101

WAITING
-------
  PID 803890  waited 14s  by 803881
    lock  : AccessShareLock  public.orders

FINDINGS
--------
  [WARN] lock.waiting session 803890 has waited 14s for AccessShareLock on public.orders, blocked by 803881

NEXT
----
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'test' session 803881  # inspect blocker (1 waiter)
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'test' lock --tree  # inspect full blocking chain
```

- 第一行：命令（或 operation ID）、结论和上下文（角色、用户@位置、连接端点 `endpoint`、库 `db`、采集时间；已识别版本时附带版本）。
- finding：编号、症状（英文，工具输出全部是英文）、下一步（`verify` 或 `fix`，保留 `-h`/`-p`/`-U`/`-d`/`--sslmode`）。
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

- KingbaseES V8R6 + V9（V008R006C009B0014 / V009R002C016）
- Linux amd64 或 arm64
- repmgr 可选
