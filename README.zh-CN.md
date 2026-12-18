# kbdiag

面向 **KingbaseES（KES V8R6 + V9R2）** 的只读命令行诊断与基线摸底工具——单个静态二进制，12 个规范命令：给结论、给证据、给下一步。

[English](README.md) | **简体中文**

[![CI](https://github.com/Kevin-wenyu/kbdiag/actions/workflows/ci.yml/badge.svg)](https://github.com/Kevin-wenyu/kbdiag/actions/workflows/ci.yml)
[![Docs](https://github.com/Kevin-wenyu/kbdiag/actions/workflows/github-pages.yaml/badge.svg)](https://kevin-wenyu.github.io/kbdiag/zh/)
[![Go](https://img.shields.io/badge/Go-1.27.1%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![KingbaseES](https://img.shields.io/badge/KingbaseES-V8R6%20%7C%20V9R2-1f6feb)](docs/queries.md)

> **完整在线文档与 DBA 实战卡**：**[https://kevin-wenyu.github.io/kbdiag/zh/](https://kevin-wenyu.github.io/kbdiag/zh/)**

## 为什么选择 kbdiag

- **单静态二进制，零主机依赖**：直连 KingbaseES 线协议，无需 `ksql`、Python 或任何运行时，拷到数据库主机即可直接运行。
- 诊断不写数据库。默认盘点使用低锁目录估算，避免逐表获取大小测量锁。`--exact` 和单对象查询可能获取关系锁。每个连接设置 `lock_timeout=500ms`。
- **KES V8R6 / V9R2 自适应**：按能力探测选 SQL 变体而非猜版本，统一兼容 4/8 字节 XID、单机与 `repmgr` 主备集群，权限不足或采集缺口诚实标 `redacted`/`UNKNOWN`。

主备矩阵实测 KES V8R6（`V008R006C009B0014`）和 V9R2（`V009R002C016`），均为 Oracle 兼容模式（`database_mode=oracle`）。其他兼容模式尚未完成同等级矩阵验证。

## 安装与快速上手

从 [GitHub Releases](https://github.com/Kevin-wenyu/kbdiag/releases) 下载预编译 Linux 静态二进制（`linux/amd64` 或 `linux/arm64`），或一行源码编译：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o kbdiag ./cmd/kbdiag
```

源码构建需 Go 1.27.1+，Linux ARM64 改用 `GOARCH=arm64`。在目标机运行 `./kbdiag --version`，上述命令未通过 `-ldflags` 注入版本，显示 `dev`。

将二进制拷至数据库主机，以 `kingbase` 系统用户直接运行（默认走本机 `/tmp/.s.KINGBASE.54321` socket）：

```bash
./kbdiag status                                                       # 登机第一眼：角色、连接（含自身）、客户端活动（不含自身）、复制延迟、本机磁盘
./kbdiag lock --tree                                                  # 阻塞等待链与源头持锁者
./kbdiag object partition -d app sales.trade --tree --bounds          # 目录估算复合分区树与分区边界
./kbdiag wal retention                                                # 复制槽、归档积压与 WAL 保留原因
./kbdiag check --html ./patrol.html                                   # 有界十域健康巡检 + 零 JS 离线 HTML 报告
```

**退出码（Nagios 约定）**：`0` OK · `1` WARN · `2` FAIL · `3` UNKNOWN · `64` 参数错误 · `69` 连接失败

v2.5 的 `status` 还检查长事务、锁等待时长、独立 WAL 盘、同步复制、复制槽和归档。新增告警或缺测可能改变退出码，升级监控脚本前请核对 `status --json`。

## 最小权限

先用专用只读登录账号，确认目标库的 `CONNECT` 权限。`kbdiag_ro` 只是示例账号名。先看 `redacted[]` 和跳过的探针，再按需要申请额外权限。

- 查看他人活动可评估 `sys_monitor`。查看受限参数时核对实例是否提供 `sys_read_all_settings` 或 `pg_read_all_settings`。
- 仅对必要序列申请 `SELECT`。使用 repmgr 时核对元数据库、schema 及 `repmgr.nodes`、`repmgr.events` 的读取权限。
- 分别核对 `sys_ls_waldir()` 和 `sys_ls_archive_statusdir()` 的执行权限。无需目录证据时可接受部分覆盖。

不建议授予 `SUPERUSER` 或写权限。本清单用于权限核对，本次未重跑授权前后真机对照。

## 真机输出预览

KES V9R2 实测输出（`kbdiag object partition -d kbdiag_lab_shop xpart_p.audit24_trade --tree --bounds --group-by schema`）：

```text
object partition  OK  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    db=kbdiag_lab_shop, 2026-12-16T04:49:32Z)

PARTITION SUMMARY
-----------------
  roots=1  branches=2  leaves=5  scope=non-system  descendants=all schemas
  Leaf heap estimates only (relpages). Parent/branch pages, indexes and TOAST excluded.
  xpart_p.audit24_trade [root] RANGE (trade_day)
  depth=2 direct=3 level2=4 branches=2 leaves=5 default=true cross_schema=true
  tree=0 bytes  in_scope=0 bytes

PARTITION TREE
--------------
  xpart_p.audit24_trade [root] RANGE (trade_day) direct=3 level2=4 branches=2 leaves=5
    xpart_c.audit24_default [leaf] 0 bytes  DEFAULT
    xpart_c.audit24_feb [branch] LIST (region) direct=2 level2=0 branches=0 leaves=2  FOR VALUES FROM (20260201) TO (20260301)
      xpart_c.audit24_east [leaf] 0 bytes  FOR VALUES IN (1, 2)
      xpart_p.audit24_other [leaf] 0 bytes  DEFAULT
    xpart_p.audit24_jan [branch] HASH (account_id) direct=2 level2=0 branches=0 leaves=2  FOR VALUES FROM (20260101) TO (20260201)
      xpart_c.audit24_h1 [leaf] 0 bytes  FOR VALUES WITH (modulus 2, remainder 1)
      xpart_p.audit24_h0 [leaf] 0 bytes  FOR VALUES WITH (modulus 2, remainder 0)

CAPACITY BY LEAF SCHEMA
-----------------------
  xpart_c  leaves=3  heap=0 bytes
  xpart_p  leaves=2  heap=0 bytes
```

## 命令

<!-- GENERATED:CLI-COMMANDS-ZH:START -->
共 **12** 个规范顶层命令（6 组，与 `kbdiag --help` 一致）：

| 命令 | 子命令与定位 | 实战卡 |
|---|---|---|
| `status` | `sample` · 两者兼有 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/status/) |
| `check` | 两者兼有 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/check/) |
| `session` | `[pid]`, `waits`, `progress` · 排障 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/session/) |
| `lock` | `[pid]` · 排障 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/lock/) |
| `txn` | 排障 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/txn/) |
| `sql` | `top`, `show [signed-int64]` · 两者兼有 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/sql/) |
| `space` | `db [name]`, `tablespace [name]` · 两者兼有 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/space/) |
| `object` | `summary`, `table [name]`, `partition [name]`, `index [name]`, `seq [name]` · 两者兼有 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/object/) |
| `maint` | `summary`, `vacuum`, `freeze` · 两者兼有 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/maint/) |
| `wal` | `archive`, `checkpoint`, `retention` · 排障 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/wal/) |
| `ha` | `summary`, `repl`, `slots [name]`, `cluster` · 两者兼有 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/ha/) |
| `server` | `params`, `license` · 盘点 | [查看文档](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/server/) |
<!-- GENERATED:CLI-COMMANDS-ZH:END -->

- **全量参数、连接配置与兼容别名**：[命令与参数速查](https://kevin-wenyu.github.io/kbdiag/zh/docs/cli-reference/) · [命令组合矩阵](https://kevin-wenyu.github.io/kbdiag/zh/docs/command-matrix/)
- **查询清单、只读安全红线与安全策略**：[docs/queries.md](docs/queries.md) · [SECURITY.md](SECURITY.md) · [MIT 协议](LICENSE)
