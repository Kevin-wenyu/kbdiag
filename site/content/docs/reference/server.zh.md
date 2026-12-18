---
title: "server：实例摘要、参数与授权检查"
linkTitle: "server"
description: "查看完整版本与兼容模式、非默认及待重启（pending_restart）参数、授权剩余天数及绑定 MAC/连接上限。"
weight: 170
aliases: ["/docs/reference/inst/", "/docs/reference/params/", "/docs/reference/license/"]
---

重启前逐节点核对实例版本、待生效参数和授权。

## 常用命令

```bash
kbdiag server
kbdiag server params
kbdiag server params --name work_mem
kbdiag server license
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/inst_summary_primary.txt.golden`

`mode=pg` 是夹具数据，主备矩阵实测使用 Oracle 兼容模式。

```text
server UNKNOWN  primary  system@local  2026-09-27 21:20:09+08
UNKNOWN  parameters: masked=1

INSTANCE
  version     : KingbaseES V009R002C016
  mode        : pg
  role        : primary
```

## 关键信号与下一步

- 授权过期判 `FAIL`，可能导致重启失败。剩余 0–30 天判 `WARN`，`-2` 表示永久。
- 普通用户连接耗尽也会使总览判 `FAIL`，检查连接余量。
- 遇到 `params.pending_restart` 告警，核对配置文件和行号。仅值可见时提供回退 SQL。
- 参数被遮蔽时，即使可见变更为零也可能判 `UNKNOWN`。核实实例支持的 `sys_read_all_settings` 或 `pg_read_all_settings` 角色。
- 外发前注意脱敏，授权路径和 MAC 默认原样显示。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
