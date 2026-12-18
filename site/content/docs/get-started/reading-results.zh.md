---
title: "读懂结果"
description: "区分零值、缺测与遮蔽，查找命令对应的 JSON ID。"
weight: 10
---

先核对目标和采集时间，再看结论和缺失证据。

```bash
kbdiag check --json
```

`verdict` 优先级为 `FAIL > WARN > UNKNOWN > OK`。告警与缺测可以同时出现，沿 `findings` 查看告警，在 `data` 中按探针 ID 找证据。

## 数值与缺口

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

`status` 按 `used_bytes / (used_bytes + avail_bytes)` 算磁盘使用率。`space` 比较可用字节数和一个 WAL 段的大小。

## 命令与 JSON 对照

按命令路径查 `command`。传入 PID 或表名可能改变 ID。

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
| `sql`, `sql top` | `top` |
| `sql show` | `sql.show` |
| `space` | `space` |
| `space db` | `space.db` |
| `space tablespace` | `space.tablespace` |
| `object`, `object summary` | `obj.summary` |
| `object table` | `obj.tables` |
| `object table <name>` | `table` |
| `object partition` | `obj.partition` |
| `object index` | `obj.indexes` |
| `object seq` | `seq` |
| `maint`, `maint summary` | `maint.summary` |
| `maint vacuum` | `vacuum` |
| `maint freeze` | `freeze` |
| `wal` | `wal` |
| `wal archive` | `archive` |
| `wal checkpoint` | `checkpoint` |
| `wal retention` | `wal.retention` |
| `ha`, `ha summary` | `ha.summary` |
| `ha repl` | `repl` |
| `ha slots` | `slots` |
| `ha cluster` | `cluster` |
| `server` | `inst.summary` |
| `server params` | `params` |
| `server license` | `license` |

[快速入门]({{< relref "/docs/get-started" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md) · [安全与隐私](https://github.com/Kevin-wenyu/kbdiag/blob/main/SECURITY.md)
