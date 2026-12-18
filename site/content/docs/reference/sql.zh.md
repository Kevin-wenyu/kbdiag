---
title: "sql：累计负载排行与 queryid 画像"
linkTitle: "sql"
description: "按累计消耗排序 SQL，并按有符号 queryid 钻取画像与活跃会话。"
weight: 70
aliases: ["/docs/reference/top/"]
---

基于 `sys_stat_statements` 定位累计开销最高的语句（`sql` / `sql top`），再用有符号 64 位 `queryid` 钻取累计画像并关联当前活跃会话（`sql show`）。全程只读，**绝不在线执行 `EXPLAIN`**。

## 用法

```bash
kbdiag sql                                 # 默认按总耗时排序（等同 sql top）
kbdiag sql top --by=calls --limit=20       # 排序：time | mean | calls | io | temp
kbdiag sql top --sql-db=app --sql-user=app # 筛选库/用户，并透传进 NEXT 命令
kbdiag sql show --id=-8006383000735440858  # 指定有符号 64 位 queryid
kbdiag sql show -- -8006383000735440858    # 负数位置参数前需加 --
```

## 子命令与参数

| 参数 | 说明 |
|---|---|
| `sql` / `sql top` | 排序累计消耗（`--by=time\|mean\|calls\|io\|temp`，`--limit N` 默认 `20`；`--limit=0` 仅解除展示上限，判定仍覆盖全部记录） |
| `sql show --id=<int64>` | 展示单条语句累计画像，并关联共享该 `queryid` 的当前活跃会话 |
| `--sql-db`、`--sql-user` | 过滤统计条目所属库与用户（不改变连接自身的 `-d` / `-U`） |
| `--json` | 输出结构化 JSON（`sql.top`、`sql.show`、`sql.show.active`） |

## 判定与输出解读

- **`OK`（`exit=0`）**：成功采集累计排行与活跃关联；不同 `(dbid, userid)` 下即使 `queryid` 相同也独立展示，绝不跨身份求和。`sql top` 未传 `--sql-db`/`--sql-user` 时会在 `STATEMENTS` 首行提示 `scope: instance-wide across all databases`（连接头部 `db=` 仍指当前连接库）。
- **`UNKNOWN`（`exit=3`）**：缺少统计扩展、`track=none` 且无记录、非监控账号看不到 `queryid`，或服务端缺少 `sys_stat_activity.queryid`（如 KES V8R6 上 `sql show` 明确标记活跃关联 `unavailable`，绝不伪报零活跃）。
- **统计窗口提示**：累计值自上次重置起累加；`track=none` 时仍可能保留此前采集的历史记录。
- `--by io` 按读取块数排序，`--by temp` 按临时块写入数排序，两者均为块数。

## 实测示例（KES V9R2 主库）

```text
sql show  OK  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    db=kbdiag_lab_shop, 2026-12-06T12:21:09Z)

PROFILE
-------
  queryid=827240334874048532; cumulative since statistics reset (reset time unknown)
  identity  : dbid=33215 userid=33211 queryid=827240334874048532
  scope     : database=kbdiag_lab_shop user=kbdiag_lab_order
  execution : calls=46491 total=1h 30m mean=117 ms max=29m 59s rows=46491
  blocks    : shared hit=5025937 read=6 temp written=0
  sql       : UPDATE audit_log SET body = $2 || extract($3 from clock_timestamp())::text WHERE id = $1
  track=none: retained profiles may predate disabled collection

ACTIVE
------
  current active sessions; separate from cumulative counters
  no matching active sessions visible in this snapshot
```

## 关联命令

- [`kbdiag status sample`]({{< relref "/docs/reference/status" >}}) — 在有界时间窗内采样实时 WAL、分库增量与活跃等待
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — 钻取 `ACTIVE` 命中 PID 的完整上下文与持锁状态
- [`kbdiag lock`]({{< relref "/docs/reference/lock" >}}) — 排查语句累计总耗时是否受锁等待拖累
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — 当 `temp` 或 `io` 偏高时核查磁盘与空间余量
