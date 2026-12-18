---
title: "server：实例摘要、参数与授权检查"
linkTitle: "server"
description: "查看完整版本与兼容模式、非默认及待重启（pending_restart）参数、授权剩余天数及绑定 MAC/连接上限。"
weight: 170
aliases: ["/docs/reference/inst/", "/docs/reference/params/", "/docs/reference/license/"]
---

聚合实例摘要（`server`）、非默认与 `pending_restart` 参数（`server params`）以及授权有效期与绑定信息（`server license`）。只读检查：不修改参数、不执行 reload 或重启。

## 用法

```bash
kbdiag server
kbdiag server params
kbdiag server params --name work_mem
kbdiag server license
kbdiag server --json
```

## 子命令与参数

| 命令 / 参数 | 说明 |
|---|---|
| `server` | 展示完整身份版本、连接余量、授权摘要及非默认参数预览 |
| `server params` | 列出所有非默认与待重启参数及其配置文件路径与行号 |
| `server params --name <name>` | 按名称精确查找，包含默认值。空白名称返回 64。 |
| `server license` | 展示授权剩余天数、`license.dat` 路径、绑定 MAC 与授权连接数 |
| `--json` | 输出结构化 JSON（`inst.identity`、`inst.info`、`params.changed`、`license.info`） |

## 判定与输出解读

- **`FAIL`（`exit=2`）**：`license.expired`（运行中实例可暂存，下次重启失败；主备需分别核对本机授权），或 `server` 本身命中普通用户连接耗尽（`inst.connections`）。
- **WARN（1）** 包括 `license.expiring`（剩余 0–30 天，−2 表示永久）及 `params.pending_restart`。仅参数值未被遮蔽时提供回退 SQL，遮蔽时只提示核实。
- **UNKNOWN（3）** 探针失败或参数可见性不足，即使可见变更为零也可能出现。核查当前实例支持的 `sys_read_all_settings` 或 `pg_read_all_settings` 角色。
- **隐私提示**：`license.dat` 路径与绑定 `mac` 默认原样输出（不遮蔽），外发报告前请按需脱敏。

## 实测示例（KES V9R2 主库节选，80 列）

```text
server  OK  (KingbaseES V009R002C016, primary, system@local,
    endpoint=/tmp/.s.KINGBASE.54321, 2026-12-06T15:17:52Z)

INST.IDENTITY
-------------
  ok, 1 rows
  full_version=KingbaseES V009R002C016 | server_version_num=120001 |
    database_mode=oracle | role=primary

INST.INFO
---------
  ok, 1 rows
  version=V009R002C016 | start_time=2026-12-06T15:17:09Z | uptime_s=43.4 |
    connections=4 | max_connections=100 | superuser_reserved_connections=3 |
    data_directory=/data/kingbase/data | port=54321 | usable_connections=97
...
```

```text
server params  OK  (KingbaseES V009R002C016, primary, system@local,
    endpoint=/tmp/.s.KINGBASE.54321, 2026-12-06T15:17:53Z)

PENDING RESTART
---------------
  count : 0

CHANGED
-------
  count : 45 parameters not at their default (sources other than default,
    override and this connection)
  row 1
    name    : archive_command
    setting : exit 0
    source  : configuration file
    file    : kingbase.conf:236
  row 2
    name    : archive_mode
    setting : always
    source  : configuration file
    file    : kingbase.conf:234
  ...
```

```text
server license  OK  (KingbaseES V009R002C016, primary, system@local,
    endpoint=/tmp/.s.KINGBASE.54321, 2026-12-06T15:17:54Z)

LICENSE
-------
  left            : 168 days
  file            : /data/kingbase/app/KESRealPro/V009R002C016/Server/bin/../../
    license.dat
  product         : KingbaseES
  edition         : -
  version         : V009
  produced on     : 2026-01-14
  validity        : 180
  floating base   : -
  mac             : 00:00:00:00:00:00
  max connections : 0
  KES checks the license only when the instance starts
  note: file path and MAC are shown verbatim (not redacted); scrub before
    sharing
```

## 关联命令

- [`kbdiag check`]({{< relref "/docs/reference/check" >}}) — 一次性巡检连接数与授权等十个核心域
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — 对照 `max_connections` 查看当前会话明细
- [`kbdiag status`]({{< relref "/docs/reference/status" >}}) — 检查实例运行时长、主备角色与磁盘状态
