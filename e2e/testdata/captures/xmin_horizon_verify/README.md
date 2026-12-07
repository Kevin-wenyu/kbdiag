# `xmin` 地平线归因（PR #12 / `feat-xmin-horizon`）真机实测预期与证据

- **测试分支**: `Kevin-wenyu/feat-xmin-horizon` (`e331275`)
- **远端 `linux/arm64` 二进制 SHA-256**:
  - 专项场景验证: `76a8124b9f7672390d9fa19e0ad036d3f2f4faa4241aeb549871e83a9291f31c`（4 节点校验一致）
  - 226 用例矩阵（`e2e/matrix/run.py`）: `106fe6ef5fc5729b5e2f8b92e064e12011cb6b6d5b54278a8d116104ba414b03`
- **实测约束**: 先置预期元凶与预期退出码再实跑；实测期间严禁修改源码或 golden；所有测试对象均使用 `kbdiag_inj_*` 前缀并在场景结束及全部结束时独立 SQL 核验零残留。
- **拓扑说明**: `repmgr` 带槽拓扑下备库 `hot_standby_feedback` 记入物理槽 `repmgr_slot_2.xmin`，主库 `sys_stat_replication.backend_xmin` 为 `NULL`；场景 2a 通过临时无槽备库在 V8 实测非空 `backend_xmin` 与 `feedback_retainer`，V9（`kes9-node1`）单次复用 `sys_basebackup` 超 90 秒未完成已终止并清理，V9 无槽非空 `backend_xmin` 分支保持“仅单元测试验证”。
- **入仓清理说明**: `s2b_slotless_feedback_kes8.txt` 末尾 1 行因含本地临时路径（bash 终止回显）已在入仓前移除，其余内容与原始输出一致。

## 前置预期矩阵（实跑前锁定）

| 场景 | 目标节点 | 注入元凶 / 前置条件 | 预期归因 / 关键字段 | 预期退出码 | 证据文件 |
|---|---|---|---|---|---|
| 1. 干净基线 | V8/V9 主备 4 节点 | 无阻塞事务/2PC/槽/备库反馈 | 主库 `HORIZON` 无滞留源；备库 `horizon=UNKNOWN (primary_cleanup)` 不覆盖普通 `txn` 本地 verdict；备库 `txn --gid=nonexistent` 仍 `UNKNOWN` | 主/备 `txn`: `0`<br>备库 `txn --gid`: `3` | `s1_clean_{kes8,kes9}.txt` |
| 2. 备库反馈 (`hot_standby_feedback`) | V8/V9 主库（备库施压） | 备库长只读事务 + `hot_standby_feedback=on`（`repmgr_slot_2` 带槽） | 主库 `txn.feedback` 检出 `streaming`（因带槽 `backend_xmin` 为 `NULL`，反馈记入 `repmgr_slot_2.xmin` 即 `slot_retainer`），排除诊断自身 PID | `0`（按既有阈值） | `s2_feedback_{kes8,kes9}.txt` |
| 2a. 临时无槽备库反馈 | V8 主库 (`kes8-node1`) | 临时无槽备库（`primary_slot_name = ''`、`hot_standby_feedback = on`）+ `REPEATABLE READ` 长只读事务 | 主库 `txn.feedback` 同步检出无槽流 `backend_xmin`（`372628`）与 `feedback_retainer`（`pid:19551`）及带槽 `repmgr_slot_2`（`NULL`/`372629`），随后停库删除临时目录零残留 | `0` | `s2b_slotless_feedback_kes8.txt` |
| 3. 多元凶排序 + `--limit=1` | V8/V9 主库 | 同时存在：(a) 备库 `feedback_retainer`、(b) 主库 `idle in txn` 持有 `xid`/`xmin` (`owner`/`snapshot_reference`)、(c) 主库 2PC `kbdiag_inj_2pc_horizon`、(d) 携带 `xmin` 的非活跃复制槽 `kbdiag_inj_slot_horizon` | `--limit=1` 仅截断 `OPEN TRANSACTIONS` 展示，不改变 `HORIZON` / `HOLDERS`；JSON 中 `txn.horizon` / `txn.horizon_holders` / `txn.feedback` 含全部观测源、XID 为十进制字符串、`null`/`[]` 合规 | `1` (`WARN`) | `s3_multi_{kes8,kes9}.txt` |
| 4. 三档权限矩阵 | V8/V9 主库（在场景 3 活跃态下） | `system` / `kbdiag_inj_monitor` (`sys_monitor`) / `kbdiag_ro` | `system` 与 `sys_monitor` 完整可见；`kbdiag_ro` 诚实呈现会话遮蔽与 `redacted`/`missing_sources`，区分 `NULL state` 与 `NULL xmin`，且不掩盖同报告已确认 `WARN` | `1` (`WARN`) | `s4_priv_{kes8,kes9}.txt` |
| 5. `vacuum`/`freeze` 零新查询 | V8/V9 主库 | `--debug` 执行 `vacuum` 与 `freeze` | `--debug` 输出不含 `txn.feedback` 或其他新增查询 | `0` / `1`（视现库状态） | `s5_debug_{kes8,kes9}.txt` |
| 6. 清理与零残留核验 | V8/V9 主备 4 节点 | 释放会话、回滚 2PC、删槽/表/角色 | 4 节点 `kbdiag_inj_*` 会话/2PC/槽/表/角色全为 0 | `0` | `s6_cleanup_verify.txt` |
