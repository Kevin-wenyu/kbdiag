---
title: "server：实例摘要、参数与授权检查"
linkTitle: "server"
description: "查看完整版本与兼容模式、非默认及待重启（pending_restart）参数、授权剩余天数及绑定 MAC/连接上限。"
weight: 170
aliases: ["/docs/reference/inst/", "/docs/reference/params/", "/docs/reference/license/"]
---

## 用途定位 {#purpose}

`kbdiag server` 一次性盘点实例身份（完整版本、`database_mode`、运行时长）、连接余量、非默认与待重启参数以及授权状态。下设 `server params`（配置漂移与待重启核查）与 `server license`（授权到期倒计时与绑定信息）。

## 常用命令 {#commands}

```bash
# 实例综合盘点摘要（身份、连接、变更参数与授权）
kbdiag server

# 列出全部非默认参数并标出待重启（pending_restart）项
kbdiag server params

# 按精确参数名查询单个参数（包含仍为默认值的参数）
kbdiag server params --name max_connections

# 检查授权剩余天数、绑定 MAC 与连接数上限
kbdiag server license
```

## 子命令与局部参数 {#flags}

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag server` | — | — | 实例身份、连接上限、非默认参数与授权综合盘点（操作 ID `inst.summary`）。 |
| `kbdiag server params` | `--name` | — | 按精确名称查询单个参数（包含默认配置项；空值或纯空白返回退出码 `64`）。 |
| `kbdiag server license` | — | — | 读取 `get_license_validdays()`、授权到期状态与授权元信息（操作 ID `license`）。 |

## 真实输出与字段解读 {#output}

```text
server params WARN  primary  system@local  2026-09-27 21:20:09+08
WARN parameter max_connections was changed (kingbase.auto.conf:9) but the instance still runs with 100: the new value
  takes effect only after a restart, the next one included

PARAMETERS  changed=5  pending_restart=1
  Non-default settings visible to this role and database. Session overrides hide configured application_name,
    default_transaction_read_only, lock_timeout and statement_timeout.
  NAME              SETTING      SOURCE                FILE                  PENDING
  max_connections   100          configuration file    kingbase.auto.conf:9  true
    context=kingbase  boot_val=-  reset_val=-
  search_path       app, public  database              -                     false
    context=user  boot_val=-  reset_val=-
  work_mem          64 MB        user                  -                     false
    context=user  boot_val=-  reset_val=-

NEXT
  select sourcefile, sourceline, setting, applied, error from sys_file_settings where name = 'max_connections'
    # the value waiting in the file (needs a superuser)
```

- **严格区分诊断会话有效值、配置文件值与待重启值**：
  - `SETTING` 是当前诊断会话在 `sys_settings` 中的**实时生效值**。
  - `PENDING=true` 表示 `kingbase.conf` 或 `kingbase.auto.conf` 已修改了需要重启才生效的参数（`context=kingbase`/`postmaster`），当前实例仍按 `SETTING` 运行，**配置文件中的新值**将在下次重启时生效。
  - 由于 `kbdiag` 在会话层强制覆盖了 `application_name`、`default_transaction_read_only`、`lock_timeout` 与 `statement_timeout`，这 4 项在 `sys_settings` 中体现的是诊断会话值而非默认配置值（输出头部已显式提示）。

## 判定规则与阈值 {#rules}

| Finding ID | 级别 | 触发条件 |
|---|---|---|
| `params.pending_restart`（`server params`、`server`） | `WARN` | 任意可见参数满足 `pending_restart = true`。 |
| `license.expired`（`server license`、`server`） | `FAIL` | `get_license_validdays()` 返回 `< 0` 且 `!= -2`（如 `-1`）：实例当前仍运行，但**下次重启将无法启动**。 |
| `license.expiring`（`server license`、`server`） | `WARN` | `get_license_validdays()` 返回 `0..30`（`0` 表示当天到期，`1` 表示 1 天，`2..30` 表示剩余 N 天）。 |
| 授权正常 | `OK` | `get_license_validdays()` 返回 **`-2`**（永久授权）或 **`> 30`** 天。 |
| `inst.connections`（`server`） | `FAIL` | `connections >= max_connections - superuser_reserved_connections`（`usable > 0` 时）。 |

## 权限、主备、版本与边界 {#boundaries}

> [!IMPORTANT] 敏感参数脱敏、超管可见性与逐节点授权核查
> - **敏感参数与隐私边界**：敏感 GUC 与嵌入凭据（`password`/`secret`/`token`/`api_key`/URI 密码）会自动脱敏为 `<redacted>`；若某参数运行值已被脱敏，`NEXT` 中会自动省略 `ALTER SYSTEM SET` 回滚建议 SQL，避免将占位符写回配置文件。
> - **受限参数可见性**：未具备超管或 `sys_read_all_settings` / `pg_read_all_settings` 角色的账号无法读取 superuser-only 参数（`sys_settings` 中 `sourcefile`/值被遮蔽），会记入 `redacted[]` 并在无 `WARN` 时判 `UNKNOWN`；通过 `--name` 查询不可见的具名参数也可能返回 `skipped`。查阅 `sys_file_settings` 中等待生效的文件值需超管权限。
> - **主备逐节点核查授权**：授权规则在**主库与备库均独立判定**；计划重启或主备切换前，务必对集群内每个节点分别执行 `kbdiag server license`。
> - **授权函数缺失或返回 NULL**：若 `get_license_validdays()` 不可用或返回 NULL，诚实降级为 **`UNKNOWN`**。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag server` | `inst.summary` |
| `kbdiag server params` | `params` |
| `kbdiag server license` | `license` |

## 相关排查剧本 {#scenarios}

- [日常巡检与基线盘点]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [连接打满与会话排查]({{< relref "/docs/scenarios/connections-and-sessions" >}})
- [主备复制、复制槽与集群状态]({{< relref "/docs/scenarios/ha-and-replication" >}})
- [连接与认证]({{< relref "/docs/connection" >}}) — 了解建连阶段强制设置的 4 项会话级安全护栏
- [`check` 手册]({{< relref "/docs/reference/check" >}}) — 授权与连接上限同样内置于十域健康巡检中
