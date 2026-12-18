---
title: "第一次检查"
description: "构建、连接、巡检，并沿规范命令深钻。"
weight: 30
---

## 1. 准备与安装 {#install}

主备矩阵实测 KES V8R6（`V008R006C009B0014`）和 V9R2（`V009R002C016`），均为 Oracle 兼容模式（`database_mode=oracle`）。其他兼容模式尚未完成同等级矩阵验证。

源码构建需 Go 1.27.1+，Linux ARM64 使用 `GOARCH=arm64`。

```bash
git clone https://github.com/Kevin-wenyu/kbdiag.git
cd kbdiag
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(git describe --tags --match 'v2*' --always)" -o kbdiag ./cmd/kbdiag
scp kbdiag kingbase@db-host:~/kbdiag
```
在主机使用获准的 OS 账号，运行 `chmod +x ~/kbdiag`，再用 `~/kbdiag --version` 确认版本（编译时未传 `-ldflags "-X main.version=..."` 时会显示 `dev`）。

## 2. 连接 {#connection}

默认参数为 `-h /tmp`、`-p 54321`、`-d test`、`-U system`（本地 socket 为 `/tmp/.s.KINGBASE.54321`）。优先级为：显式命令行参数 > `KINGBASE_*` > `PG*` > 默认值（支持 `KINGBASE_HOST`/`PGHOST`、`KINGBASE_PORT`/`PGPORT`、`KINGBASE_DATABASE`/`PGDATABASE`、`KINGBASE_USER`/`PGUSER`、`KINGBASE_PASSWORD`/`PGPASSWORD`、`PGSSLMODE`）。远程 TCP 连接使用 `-h <hostname>`，交互式终端无回显输密使用 `-W`/`--password`，SSL 模式使用 `--sslmode`，查看帮助请用 `--help`。密码也可从 `KINGBASE_PASSWORD`、`PGPASSWORD` 或 `~/.pgpass` 读取。`--timeout` 限制单条 SQL 超时，`--total-timeout` 限制整个命令的总超时。若服务端要求 `scram-sm3` 国密认证，kbdiag 会明确报错并引导改走本地 Unix socket 或兼容认证通道。

使用已获准的监控账号。`sys_monitor` 能解除普通账号不可见的字段；权限不足会明确报告，不会默认为空。TCP 连接不能提供数据库主机本地文件系统测量。

### 最小权限

先用专用只读登录账号，确认目标库的 `CONNECT` 权限。`kbdiag_ro` 只是示例账号名。先看 `redacted[]` 和跳过的探针，再按需要申请额外权限。

- 查看他人活动可评估 `sys_monitor`。查看受限参数时核对实例是否提供 `sys_read_all_settings` 或 `pg_read_all_settings`。
- 仅对必要序列申请 `SELECT`。使用 repmgr 时核对元数据库、schema 及 `repmgr.nodes`、`repmgr.events` 的读取权限。
- 分别核对 `sys_ls_waldir()` 和 `sys_ls_archive_statusdir()` 的执行权限。无需目录证据时可接受部分覆盖。

不建议授予 `SUPERUSER` 或写权限。本清单用于权限核对，本次未重跑授权前后真机对照。

## 3. 执行 {#run-check}

```bash
~/kbdiag status
~/kbdiag check --html ./patrol.html
echo $?
~/kbdiag session
~/kbdiag lock --tree
~/kbdiag sql top
```
HTML 报告默认不保存原始业务 SQL 并脱敏配置凭据（密码、连接串、环境变量密钥等），以 `0600` 权限原子写入，分享前建议先核对内容。详细输出结构见 [读懂输出]({{< relref "/docs/get-started/reading-results" >}})。

## 4. 读退出码 {#exit-codes}

| 代码 | 含义 |
|---|---|
| 0 | 已采集作用域内 OK |
| 1 | WARN：需要核查 finding |
| 2 | FAIL：可见证据中的紧急问题 |
| 3 | UNKNOWN：必要证据缺失或遮蔽 |
| 64 | 命令或参数错误 |
| 69 | 无法连接 |

执行后立即读取 `$?`。WARN/FAIL 可与覆盖缺口并存，二者都要看；退出码为 1 或 2 时，作用域与权限缺口仍然有效。

## 5. 深钻 {#next-check}

阻塞链用 `lock --tree`，再查 `session <pid>`；等待分布用 `session waits`；累计负载用 `sql top`，再查 `sql show --id=<int64>`。`object table [name]`、`maint vacuum`、`maint freeze` 检查选定数据库，其他库用 `-d` 切换。

[读懂输出]({{< relref "/docs/get-started/reading-results" >}}) · [全部 12 张实战卡]({{< relref "/docs/reference" >}})
