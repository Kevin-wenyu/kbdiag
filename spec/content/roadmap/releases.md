---
title: "版本排期与候选"
description: "v2.5.0 已发布基线、v2.5.1 微修队列（active）与 v2.6 候选范围（proposed）。"
weight: 10
---

> 本页为活跃排期权威源（`docs/PLAN.md` 仅作发版/里程碑快照）。`kbdiag-spec-plan` Mode C 仅检查本页中的 `active` 项，不把 `field-observations.md` 当作阻塞任务。

## 当前基线：`v2.5.0`（`released`）

- **发布 Tag**：`v2.5.0`（`049cca56320bcbff1cd609dc9fe8e2f4b6fb02d4`，2026-12-18）
- **后续收口**：PR #41–#45 已合入 `main@56435d37`（OINK 亮色对比度修复、175/175 双语矩阵、12 篇 L3 命令手册、7 篇 L2 排障剧本、信任包与 `post-v250-report.md` 320/320 回归归档）。
- **最高优先级原则**：真实 KES 测试/生产现场反馈的误报、漏报或误导输出，始终优先于任何新特性。

## `v2.5.1` 微修与边界体检队列（状态：`active`，不扩命令面）

仅承接失效边界摸底、现场缺陷修复、测试矩阵补齐与文档/工具收口：

- **第一优先：4 类失效边界实测体检**（建立真实体感后再定新功能）：低权限/缺 `sys_monitor` 只读账号、锁竞争与超短 `--total-timeout`、非 `oracle` 兼容模式或另一 KES 小版本、备库/异常复制拓扑。
- 现场反馈的高优先级缺陷与 KES 兼容小修（单点纵向闭环 + 回归测试）。
- 补齐 `e2e/matrix/cases.json` 中当前标 `not_run` 的普通非监控账号（`kbdiag_lab_order` / `kbdiag_inj_ro`）与监控账号（`kbdiag_lab_mon` / `kbdiag_inj_monitor`）组合覆盖（如 `lock` / `txn` / `space` / `wal`）。
- 按需为 `e2e/matrix/run.py` 增补单用例过滤参数（如 `--case`）；日常验证结果记入 `spec/content/verifications/`（发版时统一回刷 `docs/queries.md`）。
- 已知待清理技术债候选（按触及模块顺手收口）：`sql show` `blks/call` 在 `>=1000` 时的 `%g` 科学计数法显示、`e2e/v02_test.go` 过期归档断言、备库 `txn` 在 `OK` 下的冗余 `UNKNOWN` 提示、`site/scripts/check-site.py` 工作目录依赖。

## `v2.6` 候选范围（状态：`proposed`，待立项）

以下方向**均尚未立项或获批**，须在收集现场反馈并完成 `Output-First` 4 态样本评审与 Kevin 明确批准后启动：

- **主机与深层只读观测**：`server host`（本机 `/proc` 与 THP 观测）、`maint`/`vacuum bloat`（纯目录膨胀估算）、`sql temp`（累计与当前临时文件观测）、无暂停 `trace <pid>`（仅 `/proc` + 显式 `--perf`，严禁 `pstack`/`gdb`）。
- **只读取证归档**：`bundle --output <file.tar.gz>`（单连接串行采集、严格字段白名单脱敏、零 JS HTML、`0600` 原子落盘）。
- **目录与调度资产盘点**：`server users` / `server ext` / `server jobs`、`object invalid` / `object package` / `object proc`（按能力探测目录，不读密码散列与源码正文）。
- **多兼容模式验证评估**：基于现场反馈评估 PG 兼容模式矩阵验证投入。

> 上述候选方向的 2026-12-07 原始四态草案完整归档于 `docs/chronicle/2026-12-18.md`，重新立项时可检索复核。
