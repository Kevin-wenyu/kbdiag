---
title: "关于 kbdiag"
description: "产品定位、已验证版本矩阵、只读安全红线与证据语义。"
weight: 60
---

## 产品定位 {#purpose}

`kbdiag` 是面向 KingbaseES（V8R6 与 V9R2）的只读命令行诊断与基线摸底工具：出事时沿证据链快速定位瓶颈与根因，平时以低锁（默认目录估算）、有界方式摸清容量、配置漂移与结构风险。

## 运行条件与已验证矩阵 {#requirements}

- **免客户端与免代理依赖**：Linux `amd64` / `arm64` 单静态二进制直连线协议，无需 `ksql` 客户端或常驻主机代理（仅交互式 `-W` 输入密码时调用系统 `stty` 关闭终端回显）。
- **能力自适应 SQL**：通过建连识别（`Identify`）探测能力并选择查询变体，不靠猜版本号；原生流复制诊断不依赖 `repmgr`。
- **已验证矩阵**：四节点主备真机矩阵覆盖 KES V8R6（`V008R006C009B0014`）与 V9R2（`V009R002C016`），均为 Oracle 兼容模式（`database_mode=oracle`）。其他兼容模式尚未完成同等级矩阵验证。

## 运行边界与安全红线 {#boundaries}

> [!IMPORTANT] 严格只读与零自动修复
> 所有诊断连接均强制 `default_transaction_read_only = on`、`lock_timeout = 500ms`、单并发连接、全生命周期 `--total-timeout` 与 `SIGINT`/`SIGTERM` 取消控制。`kbdiag` 绝不修改数据、终止或取消会话，也不在线执行 `EXPLAIN ANALYZE`。

- **`object` 的关系锁边界**：`object` 总览与列表模式默认仅基于系统目录估算，不逐表申请关系锁；显式开启带预算的 `--exact`（默认预算 `20`）时可能申请 `AccessShareLock`。例外在于具名单对象钻取：具名单表（`kbdiag object table <name>`）默认会执行精确大小与索引定义查询（可加 `--catalog-only` 跳过），具名索引（`kbdiag object index <name>`）默认会调用 `pg_get_indexdef`，两者均可能获取关系锁（受 `lock_timeout = 500ms` 约束）。繁忙库操作前请先阅读 [`object` 手册]({{< relref "/docs/reference/object" >}})。
- **绝不假装 OK**：`skipped`/`error` 探针绝不判 `OK`；角色或传输方式不适用使用 `not_applicable`；权限遮蔽记入 `redacted[]`；局部缺失绝不掩盖同一报告中已确认的 `WARN`/`FAIL`。
- **三层边界严格分离**：采集预算（`--timeout`、`--total-timeout`、`--exact-budget`、`lock_timeout`）、展示上限（`--limit` + `truncated`）与规则判定范围互相独立，`--limit` 绝不缩小告警判定范围。
- **证据语义清晰区分**：严格区分 `point`（瞬时快照）、`counter`（自重置以来的累计值）、`delta`（`status sample` 短窗增量速率）与 `estimate`（目录估算）；每次执行均为单次快照而非持续监控守护进程。
- **离线 HTML 与 `--debug` 边界**：`check --html` 以 `0600` 原子落盘零 JS、强 CSP 静态报告并默认脱敏 SQL；`--debug` 仅向 stderr 输出严格白名单内的元信息。

## 下一步 {#next}

{{< cards >}}
{{< card title="第一次检查" link="/zh/docs/get-started/" icon="fa-solid fa-rocket" >}}
安装二进制并完成首次 `status` 与 `check` 巡检。
{{< /card >}}
{{< card title="连接与认证" link="/zh/docs/connection/" icon="fa-solid fa-plug" >}}
核对 Unix 套接字与 TCP 边界、环境变量优先级与只读护栏。
{{< /card >}}
{{< card title="命令手册" link="/zh/docs/reference/" icon="fa-solid fa-terminal" >}}
查阅全部 12 个规范命令、作用域规则与兼容迁移表。
{{< /card >}}
{{< /cards >}}
