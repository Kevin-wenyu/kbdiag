---
title: "关于 kbdiag"
description: "定位、支持版本与运行边界。"
weight: 10
---

## 定位 {#purpose}

kbdiag 将 KingbaseES 系统证据整理为结论、支撑事实和下一步建议命令，服务 DBA、运维团队与巡检脚本，覆盖会话、锁、事务视界、负载、存储和复制等维度。

## 运行条件 {#requirements}

Linux amd64 或 arm64 单静态二进制直连，无需 ksql 或常驻代理。查询按能力选择，原生流复制诊断无需 repmgr。

主备矩阵实测 KES V8R6（`V008R006C009B0014`）和 V9R2（`V009R002C016`），均为 Oracle 兼容模式（`database_mode=oracle`）。其他兼容模式尚未完成同等级矩阵验证。

## 运行边界 {#boundaries}

诊断连接固定只读，带 500ms 锁超时、全流程执行预算与取消控制。kbdiag 不会修改数据、终止会话或在线执行 `EXPLAIN ANALYZE`。启用有限预算的 `--exact` 对象大小测量时可能申请关系锁，开启前请先查看 `object` 参考页。

`point`、`counter`、`delta`、`estimate` 区分不同的证据语义；缺失或权限遮蔽字段会显式呈现，已触发的 `FAIL` 也不会掩盖覆盖缺口。每次执行代表当前快照，而非持续监控守护进程。`check --html` 导出的离线文件严格零 JS、开启 CSP、默认脱敏 SQL 并以 `0600` 权限落盘。

## 下一步 {#next}

投入日常巡检或应急排障前，可先在命令手册核对权限需求、备库口径与判定规则。

[开始第一次检查]({{< relref "/docs/get-started" >}})
