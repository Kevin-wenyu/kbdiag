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

## 验证与权限总览

自动化验证覆盖 KingbaseES V8R6（`V008R006C009B0014`）与 V9R2（`V009R002C016`）Oracle 兼容模式（`database_mode=oracle`）。下表汇总两类证据来源：第 2 列为 [`docs/queries.md`](docs/queries.md) 的双版本综合验证状态，第 3–5 列严格统计当前 MECE 矩阵（`e2e/matrix/cases.json`）与权限注入套件（`e2e/inject/permissions.sh`、`e2e/v202_test.go`）内的三档角色覆盖：

- **普通非监控账号（无 `sys_monitor`）**：MECE 矩阵使用 `kbdiag_lab_order`（具备实验业务表 DML 权限，见 `cmd/kbdiag-lab/init_clean.go:208,241`）；权限注入使用 `kbdiag_inj_ro`（显式设置 `default_transaction_read_only=on` 的专用只读账号，见 `e2e/inject/permissions.sh:7-11`）。
- **监控账号（授予 `sys_monitor`）**：矩阵中为 `kbdiag_lab_mon`；权限注入中为 `kbdiag_inj_monitor`。
- **特权账号**：`system`（覆盖对应主/备节点）。

第 3–5 列中的 `not_run` 明确指**该 `cases.json` + `permissions.sh` 统计范围内未覆盖**，不推定全覆盖；历史 VM 测试（`e2e/*_test.go`）与 [`docs/queries.md`](docs/queries.md) 中另保留使用 `kbdiag_ro` 的既有实测记录。

| 命令 | V8R6 / V9R2（`docs/queries.md`） | 普通非监控账号（`cases.json`: `kbdiag_lab_order` / `permissions.sh`: `kbdiag_inj_ro`） | 监控账号（`cases.json`: `kbdiag_lab_mon` / `permissions.sh`: `kbdiag_inj_monitor`） | 特权账号（`cases.json` 与 `permissions.sh`: `system`） | 权限与边界说明 |
|---|---|---|---|---|---|
| `status` | `passed` / `passed` | 矩阵：`status sample`（`kbdiag_lab_order`，主库）；`status` 矩阵 `not_run` | 矩阵：`status`（`kbdiag_lab_mon`，备库） | 矩阵：`status`（主库）、`status sample`（主/备） | 本机磁盘与 WAL statfs 仅 Unix socket；非监控账号遮蔽他人活动 |
| `check` | `passed` / `passed`（磁盘满/冻结停止线 `L1/L2_only`） | 矩阵：`not_run`；注入：`kbdiag_inj_ro`（主/备） | 矩阵：`kbdiag_lab_mon`（备库）；注入：`kbdiag_inj_monitor`（主/备） | 矩阵：主库；注入：主/备 | 非监控账号遮蔽活动并跳过 `archive.ready`；远程 TCP 磁盘域标 `not_applicable` |
| `session` | `passed`（`session`、`waits`）；`smoke_ok`（`progress`） | 矩阵：`session <pid>`（`kbdiag_lab_order`，主库）；`waits`/`progress` `not_run` | 矩阵：`session`、`waits`、`progress`（`kbdiag_lab_mon`，主库） | 矩阵：`session`、`progress`（主库）；`waits`、`progress`（备库） | 跨用户 SQL/等待/进度需 `sys_monitor`；非监控账号记入 `redacted[]` |
| `lock` | `passed` / `passed` | `not_run` | 矩阵：`lock <pid> --tree`（`kbdiag_lab_mon`，主库） | 矩阵：`lock`（主库） | V8 `wait_s` 需 `sys_monitor`；V9R2 读 `waitstart`；阻塞边采集上限 50 等待 PID |
| `txn` | `passed` / `passed`（V9R2 无槽 `backend_xmin` 仅单测） | `not_run` | 矩阵：`txn --gid`（`kbdiag_lab_mon`，主库） | 矩阵：`txn`（主/备） | 备库 `txn.prepared` 标 `not_applicable`；非监控账号隐藏他人 SQL/状态 |
| `sql` | `passed` / `passed` | 矩阵：`sql top`、`sql show`（`kbdiag_lab_order`，主库）；注入：`sql show`（`kbdiag_inj_ro`，主/备） | 矩阵：`not_run`；注入：`sql show`（`kbdiag_inj_monitor`，主/备） | 矩阵：`sql`、`sql top`、`sql show`（主库）；注入：主/备 | 依赖 `sys_stat_statements`；非监控账号隐藏他人语句文本与活动 SQL |
| `space` | `passed` / `passed`（`disk_full` `L1/L2_only`） | `not_run` | `not_run` | 矩阵：`space`、`db`、`tablespace`（主库） | 本机盘仅 Unix socket；无权时 `sys_ls_waldir()` 与表空间大小诚实降级 |
| `object` | `passed`（`summary`/`table`/`partition`/`index`）；`smoke_ok`（`seq`） | 矩阵：`not_run`；注入：`object`（`kbdiag_inj_ro`，主/备） | 矩阵：`not_run`；注入：`object`（`kbdiag_inj_monitor`，主/备） | 矩阵：全部子命令（主库），`index`/`partition`/`seq`（备库）；注入：主/备 | 默认低锁目录估算；`--exact` 与单对象钻取可能获 `AccessShareLock`；`seq` 检查 `SELECT`/`USAGE` |
| `maint` | `passed`（`vacuum`）；`smoke_ok`（`freeze`，停止线 `L1/L2_only`） | 矩阵：`maint vacuum`（`kbdiag_lab_order`，主库）；`summary`/`freeze` `not_run` | `not_run` | 矩阵：`maint`、`summary`、`vacuum`、`freeze`（主库）；`vacuum`、`freeze`（备库） | 备库 `vacuum` 表/进度标 `not_applicable`；冻结停止线保持 `L1/L2_only` |
| `wal` | `smoke_ok` / `smoke_ok` | `not_run` | `not_run` | 矩阵：`wal`、`archive`、`checkpoint`、`retention`（主库）；`wal`、`archive`、`checkpoint`（备库） | `sys_ls_waldir()`、`sys_ls_archive_statusdir()`、`sys_control_checkpoint()` 遇 `42501` 跳过 |
| `ha` | `passed`（`repl`/`slots`）；`smoke_ok`（`cluster`） | 矩阵：`ha repl`、`ha slots`（`kbdiag_lab_order`，主库）；`summary`/`cluster` `not_run` | `not_run` | 矩阵：`ha`、`summary`、`repl`、`slots`、`cluster`（主库）；`repl`、`slots`、`cluster`（备库） | `ha cluster` 需 `esrep` / `repmgr.*` 读权限及主库本机 `repmgr.conf` |
| `server` | `smoke_ok` / `smoke_ok`（授权过期 `L1/L2_only`） | 矩阵：`server params`（`kbdiag_lab_order`，主库）；`server`/`license` `not_run` | `not_run` | 矩阵：`server`、`params`、`license`（主库） | 受限参数需 `sys_read_all_settings`/`pg_read_all_settings` 或超管；授权过期 `L1/L2_only` |

完整台账与复跑说明：[查询与验证总表](docs/queries.md) · [命令矩阵（中文）](https://kevin-wenyu.github.io/kbdiag/zh/docs/command-matrix/) · [Command matrix（EN）](https://kevin-wenyu.github.io/kbdiag/docs/command-matrix/) · [实验矩阵复跑指南](e2e/matrix/README.md) · [post-v2.5.0 回归报告](e2e/matrix/post-v250-report.md)

## 范围与安全

用有 `CONNECT` 权限的只读账号。终端可能显示可见 SQL 和字面量，`check --html` 默认隐藏 SQL。盘点默认使用目录估算，`--exact` 和单对象查询可能获取关系锁。

主备矩阵实测 KES V8R6（`V008R006C009B0014`）和 V9R2（`V009R002C016`），仅限 Oracle 兼容模式（`database_mode=oracle`）。

[查询与权限](docs/queries.md) · [安全与隐私](SECURITY.md) · [读懂结果](https://kevin-wenyu.github.io/kbdiag/zh/docs/get-started/reading-results/) · [完整参数](https://kevin-wenyu.github.io/kbdiag/zh/docs/cli-reference/)
