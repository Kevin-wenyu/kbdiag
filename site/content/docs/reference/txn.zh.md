---
title: "txn：长事务、2PC 与最老视界诊断"
linkTitle: "txn"
description: "排查长事务、未完成的两阶段提交（2PC）与最老 xmin/xid 视界持有者。"
weight: 50
---

长事务未结束或 vacuum 清理受阻时，查找未完成的两阶段提交和最老视界持有者。

## 常用命令

```bash
kbdiag txn
kbdiag txn --xid=6175
kbdiag txn --gid='kbdiag_inj_2pc'
kbdiag txn --json
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/txn_prepared.txt.golden` · `--xact-warn 1 --prepared-warn 1`

```text
txn WARN  primary  system@local  2026-09-26 19:42:53+08
WARN  two-phase transaction kbdiag_inj_2pc prepared 2s ago and not finished, holding back the vacuum horizon
UNKNOWN  repl_feedback, slots: horizon not collected (older horizon holder may exist)

HORIZON
  WARN primary_cleanup  oldest=6175 user_table=6175 catalog=-
  xid=6175 owner 2PC kbdiag_inj_2pc
  Candidates do not prove tuple retention.
```

## 关键信号与下一步

- 普通事务满 300 秒、预备事务满 900 秒报 WARN。样例均降至 1 秒。2PC 最终结果须向协调者确认。
- 用正整数 `--xid` 或保留原始空格的 `--gid` 二选一查询。目标未找到或多个 2PC 阻塞者无法区分时可能返回 UNKNOWN。
- 用 `backend_xid` 和 2PC 确认持有者。快照或槽位引用不能证明持有事务或阻止了元组清理。用户表与系统目录视界分开看。
- 非活跃槽的 `xmin` 或 `catalog_xmin` 引用无持有者的目标时立即报 WARN。即使复制视图的 `backend_xmin` 为空，也用 `kbdiag ha slots` 查备库反馈。
- 备库 `HORIZON` 为 UNKNOWN 不改变本地总览判定。完整视界与预备事务到主库核查。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
