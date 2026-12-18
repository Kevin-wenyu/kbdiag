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

## 输出示例

此夹具的 `mode=pg` 仅用于展示字段。实测矩阵使用 Oracle 兼容模式。

回归测试夹具 `internal/scenario/testdata/inst_summary_primary.txt.golden`

```text
server UNKNOWN  primary  system@local  2026-09-27 21:20:09+08
UNKNOWN  parameters: masked=1

INSTANCE
  version     : KingbaseES V009R002C016
  mode        : pg
  role        : primary
  started     : -
  uptime      : -
  connections : 8/100
  data_dir    : -

LICENSE
  left            : permanent
  edition         : Enterprise
  file            : -
  max connections : -

PARAMETERS  changed=1  pending_restart=0
  NAME      SETTING  UNIT  PENDING
  work_mem  64MB     -     false

NEXT
  kbdiag server params
  kbdiag server license
```

## 关联命令

- [`kbdiag check`]({{< relref "/docs/reference/check" >}}) — 一次性巡检连接数与授权等十个核心域
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — 对照 `max_connections` 查看当前会话明细
- [`kbdiag status`]({{< relref "/docs/reference/status" >}}) — 检查实例运行时长、主备角色与磁盘状态
