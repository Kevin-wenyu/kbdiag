# E2E Captures Index

本目录记录 `kbdiag` 在 `barn`（KES V8R6 + V9）及真实场景验证中产出的代表性原始证据与摘要。

## 命名与入库规范

- **统一命名规则**：新目录采用 `YYYY-MM-DD-<topic>/`（既有历史目录保留原名，不破坏引用）；每个目录须包含 `README.md` 说明基线 SHA、二进制 SHA-256、测试条件与结论。
- **隐私与体积约束**：禁止写入明文密码、真实生产账号、外部任务系统 ID、本机用户绝对路径或真实内网 IP（统一使用占位符，如 `<kes8-primary-ip>`、`<external-archive-dir>`）；大体积原始压测或主机探测日志保留在仓库外归档，仅在此处登记索引与结论。

## 证据清单

| 日期 | 目录 / 批次 | 主题 | 核心结论 | 位置 |
|---|---|---|---|---|
| 2026-09-28 | `v02/` | v0.2 初版 L3/L4 采集基线 | 覆盖归档/空间/锁/会话/槽位/事务等基础命令 V8/V9 原始输出基线 | 仓内：`e2e/testdata/captures/v02/` |
| 2026-09-28 | `stage9/` | 锁等待 JSON 样本 | `waits_node1_lock.json` 锁等待链路捕获样本 | 仓内：`e2e/testdata/captures/stage9/` |
| 2026-12-04 | `v202/` | `v2.0.2` L4/L5 实测日志 | 55 等待者、多库同 OID 诱饵、V9 `waitstart`、短预算与取消零残留实测基线 | 仓内：`e2e/testdata/captures/v202/` |
| 2026-12-07 | `pr_a_scale/` | PR-A 对象定点查询规模对比（10 schema / 22k 表 / 102k 索引 / 3k 序列） | `object index` 耗时从 `5.46s/7.93s` 降至 `0.99s/1.84s`，峰值内存降至 `~14-16 MB`；`object seq` 确认低开销 | 仓内：`e2e/testdata/captures/pr_a_scale/` |
| 2026-12-07 | `pr_a_p0_evidence/` | PR-A P0 边界与矩阵证据 | `object seq` 7 次交错复测中位 `0.599s`、`EXPLAIN` 与未授权边界、矩阵基线 | 仓内：`e2e/testdata/captures/pr_a_p0_evidence/` |
| 2026-12-07 | `xmin_horizon_verify/` | PR #12 `xmin` 地平线全场景实测（含 2a V8 临时无槽备库） | 验证 `HORIZON`/`HOLDERS`/`HORIZON COVERAGE`、备库隔离、`--limit=1` 不改归因、三档权限与 V8 无槽 `feedback_retainer`（`s2b` 末尾 1 行含临时路径的回显已移除） | 仓内：`e2e/testdata/captures/xmin_horizon_verify/` |
| 2026-12-07 | `object_scale_bench/` | PR-A 规模压测原始基线（28 KB，3 文件） | 记录 `object_scale_bench` 改前规模采样原始数据（含 `<remote-bin-path>` 等环境路径），由 `pr_a_scale/` 汇总 | 仓外归档：`<external-archive-dir>/2026-12-08-agy-closeout/object_scale_bench/`（备份：`kbdiag-captures-backup-2026-12-08.tar.gz`） |
| 2026-12-07 | `pr1_host/` | PR-1 主机权限/本地连接原始采集（52 KB，5 文件） | 记录 `kes8`/`kes9`（`<kes8-primary-ip>` / `<kes9-primary-ip>`）在非特权/超管 OS 与数据库权限下的行为基线（含 `<kbdiag_ro_lab_pw>` 占位） | 仓外归档：`<external-archive-dir>/2026-12-08-agy-closeout/pr1_host/`（备份：`kbdiag-captures-backup-2026-12-08.tar.gz`） |
| 2026-12-07 | `xmin_horizon_audit/` | `xmin` 地平线视图只读前置探查（36 KB，5 文件） | 确认 V8/V9 `sys_stat_replication.backend_xmin` schema 存在性与 `txid_current_snapshot()` 报错边界；本批次已被 `xmin_horizon_verify/` 取代 | 仓外归档：`<external-archive-dir>/2026-12-08-agy-closeout/xmin_horizon_audit/`（备份：`kbdiag-captures-backup-2026-12-08.tar.gz`） |
