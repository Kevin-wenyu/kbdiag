# kbdiag

用一个只读命令行工具检查 **KingbaseES（KES V8R6 + V9R2）**，从告警追到具体会话。

[![Go](https://img.shields.io/badge/Go-1.27.1%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![KingbaseES](https://img.shields.io/badge/KingbaseES-V8R6%20%7C%20V9R2-1f6feb)](docs/queries.md)

[English](README.md) | **简体中文** · [快速入门](https://kevin-wenyu.github.io/kbdiag/zh/docs/get-started/)

## 安装

Linux（amd64/arm64）从 [Releases](https://github.com/Kevin-wenyu/kbdiag/releases) 下载对应文件，改名为 `kbdiag`，执行 `chmod +x kbdiag`。

macOS 或 Linux 源码构建需 Go 1.27.1+，在仓库根目录执行 `CGO_ENABLED=0 go build -o kbdiag ./cmd/kbdiag`。

运行 `./kbdiag --version` 核对版本。自行构建未注入版本时显示 `dev`。

## 第一次检查

在数据库主机上依次查看实例状态、十域巡检结果和会话列表。

```bash
./kbdiag status
./kbdiag check
./kbdiag session
```

`10/10` 表示十个域都有证据，恢复能力仍未验证。

回归测试夹具节选 · [check_ok.txt.golden](internal/scenario/testdata/check_ok.txt.golden)

```text
check OK  primary  system@local  2026-09-27 21:20:09+08

SUMMARY
  version  : KingbaseES V008R006C009B0014
  findings : 0 FAIL, 0 WARN
  recovery : unverified (coverage measures evidence only)
  coverage : 10/10 covered, 0 missing
```

## 命令

<!-- GENERATED:CLI-COMMANDS-ZH:START -->
| 命令 | 子命令与用途 | 手册 |
|---|---|---|
| `status` | `sample` · 两者兼有 | [看实例状态](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/status/) |
| `check` | 两者兼有 | [做十域巡检](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/check/) |
| `session` | `[pid]`, `waits`, `progress` · 排障 | [查活动会话](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/session/) |
| `lock` | `[pid]` · 排障 | [找阻塞源](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/lock/) |
| `txn` | 排障 | [查长事务](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/txn/) |
| `sql` | `top`, `show [signed-int64]` · 两者兼有 | [找高开销 SQL](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/sql/) |
| `space` | `db [name]`, `tablespace [name]` · 两者兼有 | [看磁盘余量](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/space/) |
| `object` | `summary`, `table [name]`, `partition [name]`, `index [name]`, `seq [name]` · 两者兼有 | [查表与索引](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/object/) |
| `maint` | `summary`, `vacuum`, `freeze` · 两者兼有 | [查清理与冻结](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/maint/) |
| `wal` | `archive`, `checkpoint`, `retention` · 排障 | [查 WAL 积压](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/wal/) |
| `ha` | `summary`, `repl`, `slots [name]`, `cluster` · 两者兼有 | [看主备复制](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/ha/) |
| `server` | `params`, `license` · 盘点 | [查参数与授权](https://kevin-wenyu.github.io/kbdiag/zh/docs/reference/server/) |
<!-- GENERATED:CLI-COMMANDS-ZH:END -->

## 范围与安全

用有 `CONNECT` 权限的只读账号。终端可能显示可见 SQL 和字面量，`check --html` 默认隐藏 SQL。盘点默认使用目录估算，`--exact` 和单对象查询可能获取关系锁。

主备矩阵实测 KES V8R6（`V008R006C009B0014`）和 V9R2（`V009R002C016`），仅限 Oracle 兼容模式（`database_mode=oracle`）。

[查询与权限](docs/queries.md) · [安全与隐私](SECURITY.md) · [读懂结果](https://kevin-wenyu.github.io/kbdiag/zh/docs/get-started/reading-results/) · [完整参数](https://kevin-wenyu.github.io/kbdiag/zh/docs/cli-reference/)
