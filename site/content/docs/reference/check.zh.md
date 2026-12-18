---
title: "check：十域健康巡检与离线 HTML 报告"
linkTitle: "check"
description: "单次有界只读巡检十个健康域，并可原子导出无脚本静态 HTML 报告。"
weight: 20
---

## 用途定位 {#purpose}

`kbdiag check` 在不扫描业务表体积的前提下，一次完成十个有界运维域的只读健康巡检，将 `FAIL` 严重问题置顶并显式汇报各域覆盖状态；同时支持导出零 JS 离线静态 HTML 报告（`--html`）。

## 常用命令 {#commands}

```bash
# 运行有界十域巡检
kbdiag check

# 导出零 JS 离线静态 HTML 巡检报告（默认脱敏 SQL）
kbdiag check --html ./patrol.html

# 在 HTML 中保留原始 SQL（仍强制脱敏凭据与敏感参数）
kbdiag check --html ./patrol-raw.html --html-raw-sql

# 同时向标准输出打印 JSON 并落盘同一份快照的 HTML 报告
kbdiag check --json --html ./patrol.html
```

## 子命令与局部参数 {#flags}

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag check` | `--html` | — | 导出离线零 JS 静态 HTML 报告（`0600` 原子落盘，拒绝符号链接与目录，默认脱敏 SQL）。 |
| `kbdiag check` | `--html-raw-sql` | `false` | 在 `--html` 报告中保留原始 SQL（仍强制脱敏凭据与敏感 GUC）；未同时传 `--html` 时不生成任何 HTML 文件。 |

## 十个有界巡检域 {#domains}

| # | 巡检域 | 采集探针 | 下钻命令 |
|---|---|---|---|
| 1 | `connections` | `inst.info` | `kbdiag session` |
| 2 | `license` | `license.info` | `kbdiag server license` |
| 3 | `disk` | `space.disk`、`space.wal` | `kbdiag space` |
| 4 | `replication` | `inst.downstreams`、`inst.upstream`、`repl.sync`、`repl.replay` | `kbdiag ha repl` |
| 5 | `slots` | `slot.list` | `kbdiag ha slots` |
| 6 | `archive` | `archive.status`、`archive.ready` | `kbdiag wal archive` |
| 7 | `freeze` | `freeze.databases`、`freeze.limits` | `kbdiag maint freeze` |
| 8 | `locks` | `lock.list` | `kbdiag lock` |
| 9 | `txn` | `session.activity`、`txn.prepared` | `kbdiag txn` |
| 10 | `indexes` | `obj.indexes`（全 schema `LIMIT 1` 单见证探测） | `kbdiag object index --invalid --all-schemas` |

## 真实输出与字段解读 {#output}

```text
check FAIL  primary  system@local  2026-09-27 21:20:09+08
FAIL  the license has expired: the instance keeps running, but it will not start again after a restart
WARN  PID 7 reached the lock wait threshold

SUMMARY
  version  : KingbaseES V008R006C009B0014
  findings : 1 FAIL, 1 WARN
  recovery : unverified (coverage measures evidence only)
  coverage : 10/10 covered, 0 missing

DOMAIN MATRIX
  DOMAIN       STATUS  VERDICT  DRILLDOWN
  connections  ok      OK       kbdiag session
  license      ok      FAIL     kbdiag server license
    the license has expired: the instance keeps running, but it will not start again after a restart
  disk         ok      OK       kbdiag space
  replication  ok      OK       kbdiag ha repl
  slots        ok      OK       kbdiag ha slots
  archive      ok      OK       kbdiag wal archive
    archive.ready=0
  freeze       ok      OK       kbdiag maint freeze
  locks        ok      WARN     kbdiag lock
    session 7 has waited 25s for AccessExclusiveLock on public.orders, blocked by 8
  txn          ok      OK       kbdiag txn
  indexes      ok      OK       kbdiag object index --invalid --all-schemas

NEXT
  kbdiag server license
  kbdiag session 8  # what the blocking session is doing
  kbdiag lock
  SELECT sys_reload_license('<new license.dat>')
    # do not restart this instance before the new license is loaded; the license itself comes from the vendor's sales;
    # or sys_ctl reload_license <file> (V8R6) / sys_ctl -D <data> reload_license -L <file> (V9); the KES FAQ says no
    # restart is needed, not tried by kbdiag: check with the verify step
  SELECT get_license_validdays()  # after the new license.dat is in place: -2 is permanent, else the days left
```

- **`recovery : unverified`**：提醒运维人员 `check` 只衡量在线实例证据覆盖率，不代表备份可恢复性已验证。
- **`NEXT`**：同时包含只读排查/核验命令与 SQL（`kind: "verify"`）以及人工修复建议 SQL（`kind: "fix"`），`kbdiag` 绝不自动执行。

## 判定规则与阈值 {#rules}

- 各域复用对应规则引擎判定（`inst.connections`、`license`、`space.disk_full` 小于单个 WAL 段、`repl`、`slots`、`archive`、`freeze.database_age`、`lock.waiting`、`txn.long`/`txn.prepared` + `session.idle_in_txn`、`obj.index_invalid`）。
- 总结论遵循 `FAIL > WARN > UNKNOWN > OK`，`FAIL` 置顶；局部域缺失证据不掩盖已确认的 `FAIL`/`WARN`。
- **`indexes` 域单见证设计**：为控制开销，`check` 仅跨全 schema 查 1 条 `not indisvalid or not indisready` 作为见证；触发 `WARN` 后请执行 `kbdiag object index --invalid --all-schemas` 获取完整无效索引清单。

## 权限、主备、版本与边界 {#boundaries}

> [!IMPORTANT] 远程 TCP、HTML 落盘与超时边界
> - **远程 TCP / 回环连接（`disk` 域）**：走 TCP（含 `localhost`/`127.0.0.1`/`::1`）无法采集本机文件系统，`disk` 域固定判为 `UNKNOWN`。
> - **`--html` 写失败退出码为 `3`**：先输出标准输出报告，若写盘失败（符号链接、目录、无权限或磁盘满），向 stderr 报错并返回退出码 **`3`**（`UNKNOWN`）。
> - **单独使用 `--html-raw-sql`**：未同时指定 `--html <file>` 时不会生成任何 HTML 文件。
> - **`--json --html <file>` 联用**：基于同一次采集结果同时输出 JSON 与落盘 HTML。
> - **总超时中断**：若中途触发 `--total-timeout`，停止启动后续探针并将未执行域标为 `UNKNOWN`。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag check` | `check` |

## 相关排查剧本 {#scenarios}

- [日常巡检与基线盘点]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [锁等待与阻塞链]({{< relref "/docs/scenarios/lock-waits" >}})
- [慢 SQL 与负载分析]({{< relref "/docs/scenarios/slow-sql" >}})
- [磁盘暴涨与 WAL 堆积]({{< relref "/docs/scenarios/disk-and-wal" >}})
