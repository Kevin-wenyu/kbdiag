---
title: "sql：累计负载排行与 queryid 画像"
linkTitle: "sql"
description: "按累计消耗排序 SQL，并按有符号 queryid 钻取画像与活跃会话。"
weight: 70
aliases: ["/docs/reference/top/"]
---

## 用途定位 {#purpose}

`kbdiag sql`（默认等价于 `kbdiag sql top`）基于 `sys_stat_statements` 对全实例累计 SQL 开销排行；`sql show` 按有符号 64 位 `queryid` 钻取画像，并在支持的内核上关联当前活跃会话。它呈现的是**累计计数（`counter`）**，不是慢查询日志。

## 常用命令 {#commands}

```bash
# 默认按累计总耗时排序（等价于 sql top --by time --limit 20）
kbdiag sql --by time --limit 20 --sql-db test --sql-user system

# 分别按平均耗时、调用次数、共享块读取数（shared_blks_read）与临时块溢出排序
kbdiag sql top --by mean --limit 10
kbdiag sql top --by calls --sql-db test --sql-user system
kbdiag sql top --by io
kbdiag sql top --by temp

# 钻取正数、0 或负数有符号 64 位 queryid
kbdiag sql show --id=1480111386685905898 --sql-db test --sql-user system
kbdiag sql show --id=0
kbdiag sql show --id=-7940872052162490440
kbdiag sql show -- -7940872052162490440
```

## 子命令与局部参数 {#flags}

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag sql` | `--by` | `time` | 排序指标：`time`（总耗时）、`mean`（单次均耗）、`calls`（调用次数）、`io`（共享块读取数 `shared_blks_read`）或 `temp`（临时块溢出）。 |
| `kbdiag sql` | `--limit` | `20` | 最多展示语句条数（`0` 为不限制）。 |
| `kbdiag sql` | `--sql-db` | — | 按语句所属数据库名过滤统计。 |
| `kbdiag sql` | `--sql-user` | — | 按语句所属数据库用户过滤统计。 |
| `kbdiag sql top` | `--by` | `time` | 排序指标：`time`、`mean`、`calls`、`io` 或 `temp`。 |
| `kbdiag sql top` | `--limit` | `20` | 最多展示语句条数（`0` 为不限制）。 |
| `kbdiag sql top` | `--sql-db` | — | 按数据库名过滤语句统计。 |
| `kbdiag sql top` | `--sql-user` | — | 按数据库用户过滤语句统计。 |
| `kbdiag sql show` | `--id` | — | 必填有符号十进制 `int64` `queryid`（允许 `0`；负数用 `--id=-42` 或位置参数 `-- -42`；与位置参数互斥）。 |
| `kbdiag sql show` | `--sql-db` | — | 按数据库名过滤匹配的 `queryid` 条目。 |
| `kbdiag sql show` | `--sql-user` | — | 按数据库用户过滤匹配的 `queryid` 条目。 |

## 真实输出与字段解读 {#output}

```text
sql top OK  primary  system@local  2026-09-27 21:20:09+08

STATEMENTS
  7 profiles by total execution time; cumulative since last reset (time unknown); read/temp in blocks
  scope: instance-wide across all databases (header shows connection db)
  track=none: retained profiles may predate disabled collection or reflect other settings.
  QUERYID                 TOTAL  SHARE  CALLS     MEAN      MAX    HIT%    BLKS/C  READ  TEMP  USER@DB
  1480111386685905898    1.75 s  59.4%      1   1.75 s   1.75 s  100.0%  2.03e+05     2   342  system@test
    rows=200000
    sql: insert into public.kbdiag_inj_top select g, md5(g::text) from generate_series($1,$2) g
  2032348613423320804    503 ms  17.0%      1   503 ms   503 ms  100.0%        33     0     0  system@test
    rows=1
    sql: select pg_sleep($1)
  -7940872052162490440  6.56 ms   0.2%      1  6.56 ms  6.56 ms  100.0%       344     0     0  system@test
    rows=0
    sql: drop table public.kbdiag_inj_top

NEXT
  kbdiag sql show --id=1480111386685905898 --sql-db='test' --sql-user='system'
```

- **按 `(dbid, userid, queryid)` 独立统计**：同一 `queryid` 在不同库或不同用户下各自独立成行；钻取时可配合 `--sql-db` 与 `--sql-user` 精准锁定条目。
- **有符号 64 位 `queryid`**：哈希值经常为负数，且允许为 `0`；传负数时须使用 `--id=-42` 或 `-- -42` 防止被解析成标志。

## 判定规则与阈值 {#rules}

- `sql` / `sql top` / `sql show` 属于**纯展示类（`rule.Display`）**，不设固定耗时或调用次数阈值。
- 以下情形结论降级为 **`UNKNOWN`**：
  - `sys_stat_statements` 未配置在 `shared_preload_libraries` 或当前库未安装扩展；
  - `sys_stat_statements.track = none` 且可见行数为 0；
  - 非 `sys_monitor` 权限导致语句文本被遮蔽（`<insufficient privilege>` 或 `queryid` 为 NULL）；
  - KES V8R6 上 `sql show` 无法关联活跃会话（见下方边界）。

## 权限、主备、版本与边界 {#boundaries}

> [!IMPORTANT] KES V8R6 活跃会话关联限制与统计范围
> - **V8R6 活跃关联限制**：`sql.show.active` 依赖 `sys_stat_activity.queryid`（**V9** 支持，**V8R6** 缺失）。在 V8R6 上即使累计统计 `sql.show` 查询成功，`sql.show.active` 也会因能力缺失标记 `skipped`，导致 `sql show` 综合结论为 **`UNKNOWN`**。
> - **`sql show` 必选参数校验**：既不传 `--id` 也不传位置参数，或两者同时传入，均直接返回退出码 `64`。
> - **权限遮蔽核查**：`sql show` 会单独统计被遮蔽行数，避免低权限账号把 0 行结果误判为“该语句不存在”。
> - **累计窗口语义**：数据自上次 `sys_stat_statements_reset()` 起持续累计；排查瞬时抖动请配合 `kbdiag status sample`。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag sql`、`kbdiag sql top` | `top` |
| `kbdiag sql show <signed-int64>` | `sql.show` |

## 关联排查场景 {#scenarios}

- [排查慢 SQL 与累计热点]({{< relref "/docs/scenarios/slow-sql" >}})
