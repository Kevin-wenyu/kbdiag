---
title: "wal：WAL 体量、保留、归档与检查点"
linkTitle: "wal"
description: "检查 WAL 位点、sys_wal 目录大小、保留原因（wal retention）、归档健康度（wal archive）与检查点（wal checkpoint）。"
weight: 120
aliases: ["/docs/reference/archive/", "/docs/reference/checkpoint/"]
---

## 用途定位 {#purpose}

`kbdiag wal` 用于查看当前 WAL LSN 与时间线、`sys_wal` 目录体量、WAL 保留参数、复制槽滞留与归档 `.ready` 积压。下设 `wal archive`、`wal checkpoint` 与 `wal retention` 三个专项子命令。

## 常用命令 {#commands}

```bash
# 查看 WAL 位点、sys_wal 体量、上限与滞留总览
kbdiag wal

# 聚焦排查 WAL 滞留原因（最大复制槽保留跨度与最老 .ready 归档文件）
kbdiag wal retention

# 检查 archive_mode、脱敏后的 archive_command 与归档失败记录
kbdiag wal archive

# 查看最近一次检查点 / 重启点与累计检查点统计
kbdiag wal checkpoint
```

## 子命令与局部参数 {#flags}

`wal` 的 4 条路径均无局部参数（可配合 `--json`、`--timeout`、`--total-timeout` 等全局参数）：

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag wal` | — | — | WAL 位点、`sys_wal` 文件数与体积、保留上限、复制槽跨度与归档队列总览。 |
| `kbdiag wal retention` | — | — | 与 `kbdiag wal` 采集逻辑同源，进一步突出展示最大复制槽保留量与最老 `.ready` 文件。 |
| `kbdiag wal archive` | — | — | 归档参数、最近成功/失败 WAL 文件、失败次数与 `.ready`/`.done` 队列计数。 |
| `kbdiag wal checkpoint` | — | — | 最近检查点（备库展示 `LAST RESTARTPOINT`）、定时/请求触发次数、刷盘耗时与 `max_wal_size`/`checkpoint_timeout`。 |

## 真实输出与字段解读 {#output}

```text
wal OK  primary  system@local  2026-09-27 21:20:09+08

POSITION
  lsn  : 0/A9128C08
  file : 0000000300000000000000A9  current_tli=3

SYS_WAL
  usage        : 179 files, 2688 MB
  max_wal_size : 1024 MB
  wal_keep     : 8192 MB  (512 x 16 MB)

RETENTION
  Slot spans and pending archives can overlap; do not sum them or add them to disk usage.
  archiving : 1 .ready file waiting, 174 .done
  slots (1):
    SLOT           STATE   RETAINED  RESTART_LSN
    repmgr_slot_2  active   0 bytes  0/A9128C08

NEXT
  kbdiag wal archive
```

- **`wal` 与 `wal retention` 采集同源**：两者共享 `wal.position`、`space.wal`、`slot.list`、`archive.ready` 同一组探针，`wal retention` 额外高亮最大槽滞留量与最老待归档文件。
- **复制槽保留量不可直接求和**：多个复制槽及待归档 `.ready` 文件保留的 WAL 区间可能高度重叠，不能把各槽保留字节直接相加，也不可再叠加到磁盘占用上。

## 判定规则与阈值 {#rules}

| Finding ID | 级别 | 触发条件 |
|---|---|---|
| `archive.noop`（`wal archive`） | `WARN` | 归档已启用（主库 `archive_mode != off`，备库 `archive_mode = always`），且规范化后的 `archive_command` 为空操作（`exit 0`、`true`、`:`、`/bin/true`、`/usr/bin/true`）。 |
| `archive.failing`（`wal archive`） | `WARN` | 归档已启用且 `last_failed_time` 晚于 `last_archived_time`（或从未成功归档过）。 |
| `wal` / `wal retention` / `wal checkpoint` | 纯展示 | 无阈值告警（`rule.Display`）；目录枚举函数或控制信息探针失败/无权限时降级 **`UNKNOWN`**。 |

## 权限、主备、版本与边界 {#boundaries}

> [!WARNING] 目录权限、备库归档与检查点观测边界
> - **`sys_ls_waldir()` / `sys_ls_archive_statusdir()` 权限**：无目录列表权限的低权限账号会报 `42501`（`insufficient_privilege`），在没有已确认 `WARN` 告警覆盖时会导致 `wal`/`wal retention`/`wal archive` 降级为 **`UNKNOWN`**。
> - **备库 WAL 位点自适应**：备库自动改用 `sys_last_wal_replay_lsn()`，避免调用主库专用的 `sys_current_wal_lsn()` 报错。
> - **备库归档判定**：备库仅在 `archive_mode = always` 时参与归档规则判定（`archive.noop`/`archive.failing`）；当 `archive_mode = on` 时虽不适用归档规则，但若 `archive.ready`（`sys_ls_archive_statusdir()`）采集失败，仍会导致 `wal archive` 判 **`UNKNOWN`**。
> - **`archive_command` 脱敏**：命令中嵌入的密码、token 或 URI 凭据在输出前自动脱敏。
> - **`wal checkpoint` 观测边界**：展示自上次统计重置以来的累计值及控制文件记录的最近一次检查点/重启点，不输出实时刷盘速率；查看正在进行的检查点请配合 `kbdiag session progress`。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag wal` | `wal` |
| `kbdiag wal archive` | `archive` |
| `kbdiag wal checkpoint` | `checkpoint` |
| `kbdiag wal retention` | `wal.retention` |

## 相关排查剧本 {#scenarios}

- [磁盘暴涨与 WAL 堆积]({{< relref "/docs/scenarios/disk-and-wal" >}})
- [主备复制、复制槽与集群状态]({{< relref "/docs/scenarios/ha-and-replication" >}})
- [表清理、膨胀与冻结水位]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})
- [`space` 手册]({{< relref "/docs/reference/space" >}}) — 确认 WAL 所在文件系统是否逼近 `< 1 WAL segment`
- [`ha` 手册]({{< relref "/docs/reference/ha" >}}) — 钻取滞留 WAL 的非活跃复制槽
