---
title: "maint：清理、冻结与维护健康"
linkTitle: "maint"
description: "查看维护综合摘要、死元组与 autovacuum 积压以及 XID/MXID 冻结年龄。"
weight: 100
aliases: ["/docs/reference/vacuum/", "/docs/reference/freeze/"]
---

死元组积压或事务 ID 接近上限时，检查清理和冻结进度。

## 常用命令

```bash
kbdiag maint
kbdiag maint vacuum
kbdiag maint freeze
kbdiag maint freeze --schema app
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/freeze_warn.txt.golden`

```text
maint freeze WARN  standby  system@local  db=test  2026-09-27 21:20:09+08
WARN database test is 210000000 xids old, past autovacuum_freeze_max_age 200000000 (1936483647 xids left before new
  transaction IDs are refused): the anti-wraparound autovacuum is due or cannot finish

LIMITS
  freeze_max_age          : 200000000
  mxid_freeze_max_age     : 400000000
  vacuum_freeze_table_age : 150000000
  stop_limit              : 32-bit XID: 2146483647
```

## 关键信号与下一步

- 汇总默认看 `public`，单独运行 `freeze` 默认看全部 schema。库龄始终覆盖全实例。 只有 `vacuum` 和 `freeze` 支持 `--limit`，默认 20。
- 库级 XID 或 MXID 年龄达各自上限判 `WARN`，达适用的 32 位停止线判 `FAIL`。表龄仅作证据，单表判定用 `kbdiag object table schema.table`。
- `MAX%` 取较高年龄比例，`TO MAX` 显示对应余量（同比例取较小值），`TO STOP` 取适用停止线的最小余量。
- 主库 `global-off` 与 `no-counts` 分别提示自动清理和统计关闭，触发全局告警。`table-off` 仅在死元组超阈值时告警。
- 有待清理任务仍可判 `OK`。备库不执行自动清理，清理停滞时在主库运行 `kbdiag txn`。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
