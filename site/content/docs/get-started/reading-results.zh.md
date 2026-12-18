---
title: "读懂证据"
description: "终端输出结构、判定等级、覆盖标记、作用域边界与 JSON 字段。"
weight: 10
---

## 输出结构

先核对命令、判定、目标与采集时间，再看告警和证据覆盖率。下面的磁盘权限不足和锁查询超时使覆盖率降至 8/10。即使没有 FAIL 或 WARN，也只能判 UNKNOWN。终端会按宽度换行，自动化请解析 `--json`。

回归测试夹具 `internal/scenario/testdata/check_partial_unknown.txt.golden`

```text
check UNKNOWN  primary  system@local  2026-09-27 21:20:09+08
UNKNOWN  disk: insufficient_privilege
UNKNOWN  locks: 57014: statement timeout
  Access: ask the DBA to verify sys_monitor membership and probe permissions.

SUMMARY
  version  : KingbaseES V008R006C009B0014
  findings : 0 FAIL, 0 WARN
  recovery : unverified (coverage measures evidence only)
  coverage : 8/10 covered, 2 missing

DOMAIN MATRIX
  DOMAIN       STATUS   VERDICT  DRILLDOWN
  connections  ok       OK       kbdiag session
  license      ok       OK       kbdiag server license
  disk         skipped  UNKNOWN  kbdiag space
    incomplete evidence; missing: space.disk=skipped
  replication  ok       OK       kbdiag ha repl
  slots        ok       OK       kbdiag ha slots
  archive      ok       OK       kbdiag wal archive
    archive.ready=0
  freeze       ok       OK       kbdiag maint freeze
  locks        error    UNKNOWN  kbdiag lock
    incomplete evidence; missing: lock.list=error
  txn          ok       OK       kbdiag txn
  indexes      ok       OK       kbdiag object index --invalid --all-schemas

NEXT
  kbdiag lock
```

## 结论、作用域与缺失证据

解读表格和指标前，先核对目标实例、采集时间与覆盖缺口：

- **`point`** 为瞬时快照；**`counter`** 为统计重置后累计值；**`delta`** 为差值；**`estimate`** 基于系统目录统计（`relpages`）低锁估算。
- 当前库作用域（`object`、`maint vacuum`、`maint freeze` 表明细与锁表名解析）不能外推实例内其他数据库。
- `redacted[]` 记录权限遮蔽（如缺少 `sys_monitor`、`sys_read_all_settings`）；`skipped`、`error` 表示未采成功；`not_applicable` 表示当前角色或环境不适用，不计为失败。

| 值 | 含义 |
|---|---|
| `0` | 当前统计窗口内的零值。先检查统计重置时间和跟踪开关。 |
| `0 rows` | 零行。先核对采集状态与范围，再判断是否无匹配。 |
| `never` | 统计中无时间记录，重置前可能执行过。 |
| `?` | 未知或不可见，检查采集缺口和权限。 |
| `? (masked)` | 权限遮蔽。 |
| `-` | 按列表示无值、未观察到关系或不适用。 |
| `no_wait` | 采样瞬间未观察到等待，无法推断 CPU 使用率。 |
| `<=Ns (est.)` | 缺少 waitstart，以 state_change 估算的等待上界。 |
| `clock skew` | 出现负年龄，检查时钟及采样时序。 |
| `truncated` | 省略的结果行数。展示上限不缩小判定范围。 |
| `not_applicable` | 角色或环境不适用。域仍可能缺少必要证据。 |
| `redacted[]` | 权限或活动跟踪受限的字段记录，与 HTML 的 SQL 隐私处理独立。 |

`status` 磁盘使用率为 `used_bytes / (used_bytes + avail_bytes)`，达到 90% 报 WARN，达到 95% 报 FAIL。`space` 按可用空间与一个 WAL 段比较。判定优先级为 FAIL > WARN > UNKNOWN > OK。

## 示例口径说明

各页标明示例来源。夹具中的时间、数值和兼容模式仅用于输出回归测试。分享前请检查 SQL、字面量和环境信息。

## JSON 与下一步动作

运行 `kbdiag check --json` 或 `kbdiag session <pid> --json` 获取结构化结果，顶层字段为 `command`、`verdict`、`context`、`findings`、`data`（按 `probe_id` 索引的 map）与 `redacted`。后续建议包含只读复核命令（`kbdiag ...`），以及需人工干预时的 SQL 或运维操作提示；所有建议处置动作仅作展示供审阅，**`kbdiag` 绝不会自动执行**。

### 公开命令与操作 ID

| CLI | JSON `command` |
|---|---|
| `status` | `status` |
| `status sample` | `profile` |
| `check` | `check` |
| `session` | `sessions` |
| `session <pid>` | `session` |
| `session waits` | `waits` |
| `session progress` | `progress` |
| `lock` | `locks` |
| `txn` | `txn` |
| `sql` | `top` |
| `sql top` | `top` |
| `sql show` | `sql.show` |
| `space` | `space` |
| `space db` | `space.db` |
| `space tablespace` | `space.tablespace` |
| `object` | `obj.summary` |
| `object summary` | `obj.summary` |
| `object table` | `obj.tables` |
| `object table <name>` | `table` |
| `object partition` | `obj.partition` |
| `object index` | `obj.indexes` |
| `object seq` | `seq` |
| `maint` | `maint.summary` |
| `maint summary` | `maint.summary` |
| `maint vacuum` | `vacuum` |
| `maint freeze` | `freeze` |
| `wal` | `wal` |
| `wal archive` | `archive` |
| `wal checkpoint` | `checkpoint` |
| `wal retention` | `wal.retention` |
| `ha` | `ha.summary` |
| `ha summary` | `ha.summary` |
| `ha repl` | `repl` |
| `ha slots` | `slots` |
| `ha cluster` | `cluster` |
| `server` | `inst.summary` |
| `server params` | `params` |
| `server license` | `license` |

[返回快速入门]({{< relref "/docs/get-started" >}})
