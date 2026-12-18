---
title: "连接与认证"
description: "连接参数优先级、Unix 套接字与 TCP 回环边界、密码来源、超时与只读护栏。"
weight: 20
---

`kbdiag` 通过线协议单连接直连 KingbaseES，不依赖 `ksql` 客户端，也不需要部署常驻代理。

## 默认连接与套接字 / TCP 边界 {#defaults}

| 连接项 | 默认值 | 说明 |
|---|---|---|
| 主机 / 套接字目录 | `/tmp` | 本机 Unix 域套接字 `/tmp/.s.KINGBASE.<port>`（注意是 `.s.KINGBASE.`，不是 `.s.PGSQL.`）。 |
| 端口 | `54321` | 校验范围 `1..65535`，非法端口直接返回退出码 `64`。 |
| 用户 | `system` | 需具备目标库 `CONNECT` 权限；授予 `sys_monitor` 可解除其他会话与语句的权限遮蔽。 |
| 数据库 | `test` | 例外：`kbdiag ha cluster` 默认自动连接 `esrep`，仅在 CLI 显式传 `-d`/`--dbname` 时覆盖。 |
| SSL 模式 | `prefer` | 通过 `--sslmode` 或 `PGSSLMODE` 控制。 |

> [!IMPORTANT] 本机 Unix 套接字与 TCP 回环的区别
> 仅当 `--host` 为空（默认 `/tmp`）或以 `/` 开头（套接字目录路径）时，`kbdiag` 才视作**本机连接**（`location: "local"`）。传入 `localhost`、`127.0.0.1` 或 `::1` 均走 TCP（`location: "remote"`），**不会**自动视作本机套接字。依赖本机文件系统的探测（如 `status`/`space`/`check` 的磁盘容量、`ha cluster` 读取本机 `repmgr.conf`）仅在 Unix 套接字模式下执行。

## 参数与环境变量优先级 {#precedence}

所有连接设置均遵循严格优先级：**CLI 显式参数 > `KINGBASE_*` > `PG*` > 内置默认值**。空字符串环境变量会被跳过，取第一个非空值。

| 设置项 | 1. CLI 参数 | 2. `KINGBASE_*` | 3. `PG*` | 4. 默认值 |
|---|---|---|---|---|
| 主机 / 套接字目录 | `-h`、`--host` | `KINGBASE_HOST` | `PGHOST` | `/tmp` |
| 端口 | `-p`、`--port` | `KINGBASE_PORT` | `PGPORT` | `54321` |
| 用户 | `-U`、`--user` | `KINGBASE_USER` | `PGUSER` | `system` |
| 数据库 | `-d`、`--dbname` | `KINGBASE_DATABASE` | `PGDATABASE` | `test`（`ha cluster` 未传 `-d` 时为 `esrep`） |
| SSL 模式 | `--sslmode` | *（不读取）* | `PGSSLMODE` | `prefer` |
| 密码 | `-W`、`--password` | `KINGBASE_PASSWORD` | `PGPASSWORD` | `~/.pgpass` / `PGPASSFILE` |

`--sslmode` / `PGSSLMODE` 支持 6 个可选值：`disable`、`allow`、`prefer`、`require`、`verify-ca`、`verify-full`；传入其他非空值返回退出码 `64`。

> [!NOTE] `ha cluster` 的库名选择
> `KINGBASE_DATABASE` 与 `PGDATABASE` **不会**覆盖 `ha cluster` 默认连接 `esrep` 的行为。若 repmgr 元数据不在 `esrep` 库中，请显式传入 `-d <db>`。

## 密码来源 {#passwords}

{{< tabs group="auth" default="tty" >}}
{{< tab label="交互输入（-W）" value="tty" >}}
传入 `-W`（或 `--password`）可在终端关闭回显后交互输入密码：

```bash
kbdiag -h 10.0.0.12 -p 54321 -U kbdiag_ro -d test -W status
```

- 参数与标志校验在弹出密码提示**之前**执行，因此非法用法会直接返回退出码 `64`，不会卡在密码提示。
- `-W` 依赖交互式终端（`stty -echo`）。在非交互 shell、crontab 或 CI 流水线中使用 `-W` 会直接返回退出码 `64`，提示改用 `KINGBASE_PASSWORD` 或 `PGPASSWORD`。
- 在等待输入密码期间收到 `SIGINT`/`SIGTERM` 或触发 `--total-timeout`，以退出码 `3`（`UNKNOWN`）结束。
{{< /tab >}}
{{< tab label="环境变量" value="env" >}}
非交互脚本优先使用 `KINGBASE_PASSWORD`，其次兼容 `PGPASSWORD`：

```bash
KINGBASE_PASSWORD='<secret>' kbdiag -h 10.0.0.12 -p 54321 -U kbdiag_ro -d test check
```

请勿将明文密码写入命令行参数或提交到脚本仓库。`--debug` 绝不输出密码或 DSN。
{{< /tab >}}
{{< tab label=".pgpass / PGPASSFILE" value="pgpass" >}}
未传 `-W` 且未设置密码环境变量时，`kbdiag` 自动读取 `~/.pgpass`（或 `PGPASSFILE` 指定的文件；出于安全建议将文件权限设为 `0600`，但底层 `pgpassfile` 读取实现本身不强制校验 `0600` 权限位）：

```text
# hostname:port:database:username:password
localhost:54321:test:kbdiag_ro:secret
10.0.0.12:54321:*:kbdiag_ro:secret
```

使用本机 Unix 套接字连接（`-h /tmp` 或省略 `-h`）时，`.pgpass` 按主机名 `localhost` 匹配条目。
{{< /tab >}}
{{< /tabs >}}

## 超时与只读护栏 {#guardrails}

每条诊断连接在建连阶段即强制施加以下安全约束：

| 护栏项 | 固定值 / 默认值 | 作用 |
|---|---|---|
| 建连超时 | `5s` | 限制 TCP / 套接字握手等待时长。 |
| 单语句超时（`--timeout`） | `10s`（必须 `> 0`） | 下发会话级 `statement_timeout`（小于 1ms 的正数向上取整为 `1ms`，永不为 `0`）。 |
| 全局总超时（`--total-timeout`） | `30s`（必须 `> 0`） | 覆盖整条命令全生命周期（含密码提示与本机 I/O）。 |
| 只读事务 | `default_transaction_read_only = on` | 会话级禁止任何数据写入与 DDL。 |
| 锁等待上限 | `lock_timeout = 500ms` | 防止元数据探测排队阻塞在繁忙 DDL 之后。 |
| 应用标识 | `application_name = kbdiag` | 便于在 `sys_stat_activity` 中识别诊断会话。 |

同时，`kbdiag` 会显式清除进程继承的 `options`（`PGOPTIONS`），防止外部环境变量削弱只读或超时护栏；并清空 `ValidateConnect`，避免 `target_session_attrs=read-write` 与 `default_transaction_read_only = on` 冲突。

## 默认端口本地套接字候选提示 {#socket-hints}

默认本机连接失败时，`kbdiag` 可能会在错误信息后附带 `/tmp` 下的本地套接字候选提示：

```text
Hint: local KES socket candidates (unverified): 54322, 54323 (specify -p <port>).
```

该提示严格受以下 6 条边界约束：

1. 未显式传入 `-p`/`--port`，且环境中未设置 `KINGBASE_PORT` 与 `PGPORT`。
2. 目标端口为默认值 `54321`。
3. 目标主机为默认 `/tmp`（省略 `-h` 或显式 `/tmp`）。
4. 错误为本地 `ENOENT` 或 `ECONNREFUSED` 拨号失败（非数据库服务端错误、非超时或信号取消）。
5. 最多按端口升序展示 **5** 个未验证的 `/tmp/.s.KINGBASE.<port>` 套接字候选。
6. `kbdiag` **绝不自动连接**候选端口，仍需由运维人员显式指定 `-p <port>`。

## 认证协议与信号取消边界 {#limits}

> [!WARNING] 不支持 SCRAM-SM3 国密认证
> 当前版本 `kbdiag` 未内置 `SCRAM-SM3` 国密线协议认证。若目标实例强制要求 `SCRAM-SM3`，连接将返回退出码 `69` 并输出明确提示。请为只读诊断账号配置 `MD5` / `SCRAM-SHA-256`，或在合规前提下通过本机 Unix 套接字使用 `peer` / `trust` 认证。

- **信号取消（`SIGINT` / `SIGTERM`）**：按 Ctrl+C 或发送 `SIGTERM` 会通过上下文取消在途诊断工作（在途 SQL、密码输入、本机 `statfs`/文件读取与 `status sample` 采样循环，采样命令保留已完成样本）。最终退出码取决于中断所处阶段与已取得证据，而非统一返回 `3`：`-W` 密码提示中断返回 `3`，`conn.Open` 建连阶段中断返回 `69`，`conn.Identify` 失败返回 `3`，进入采集/报告阶段后按报告判定与错误处理规则返回。

## 下一步 {#next}

{{< cards >}}
{{< card title="第一次检查" link="/zh/docs/get-started/" icon="fa-solid fa-rocket" >}}
通过本地套接字或远程 TCP 运行 `status` 与 `check`，快速读懂退出码。
{{< /card >}}
{{< card title="读懂结果" link="/zh/docs/get-started/reading-results/" icon="fa-solid fa-file-code" >}}
掌握 JSON 顶层结构、判定优先级、HTML 隐私边界与 `--debug` 调试元信息。
{{< /card >}}
{{< card title="命令手册" link="/zh/docs/reference/" icon="fa-solid fa-terminal" >}}
按六大运维分组查阅全部 12 个规范命令与 36 条路径。
{{< /card >}}
{{< /cards >}}
