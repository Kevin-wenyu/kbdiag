---
title: "object：对象盘点、表、索引与序列检查"
linkTitle: "object"
description: "按 schema 盘点当前库对象，并钻取表、索引与序列。"
weight: 90
aliases: ["/docs/reference/obj/", "/docs/reference/table/", "/docs/reference/top-objects/", "/docs/reference/seq/"]
---

摸底时先找大对象，再按名称检查表、索引或序列。

## 常用命令

```bash
kbdiag object
kbdiag object table public.kbdiag_inj_tbl
kbdiag object partition --by=size
kbdiag object index --unused
kbdiag object seq
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/table_primary.txt.golden`

```text
object table OK  primary  system@local  db=test  2026-09-27 22:42:52+08

TABLE
  Relation : public.kbdiag_inj_tbl (table, permanent) oid=117580
  Estimate : rows=15000 pages=308
  Storage  : total=3472 kB heap=2488 kB indexes=976 kB TOAST=8192 bytes
```

## 关键信号与下一步

- 总览、表列表、索引列表或详情支持 `--exact`，默认 `--exact-budget=20`。超预算或锁超时可判 UNKNOWN。具名表默认测量大小，用 `--catalog-only` 跳过。
- 分区叶子缺失时判 `UNKNOWN`，核对跨 schema 的叶分区后再看总量。
- 索引失效或未就绪判 `WARN`，详情还检查 live 状态。同名时指定 schema，零扫描需在主库复核。
- 单表冻结年龄达上限判 `WARN`，达停止线判 `FAIL`。用 `kbdiag maint vacuum` 核查禁用自动清理且死元组超阈值的表。
- 序列按已用比例降序。主库非循环序列剩余不足一个步长判 `FAIL`，已有会话可能仍持有缓存值。 备库不判耗尽。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
