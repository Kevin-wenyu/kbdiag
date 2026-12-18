---
title: "第一次检查"
description: "安装 kbdiag、通过本地套接字或远程 TCP 完成首次十域巡检、读懂退出码与排查连接失败。"
weight: 10
---

先运行 `kbdiag status` 确认目标实例身份与基础状态，再运行 `kbdiag check` 一次性排查十个有界运维域。

{{% steps %}}

### 安装 `kbdiag` {#install}

从 [GitHub Releases](https://github.com/Kevin-wenyu/kbdiag/releases) 下载 Linux `amd64` 或 `arm64` 静态二进制文件，重命名为 `kbdiag`，赋予执行权限后放入 `PATH`。

也可在 Linux / macOS 上使用 Go 1.27.1+ 从源码安装：

```bash
CGO_ENABLED=0 go install ./cmd/kbdiag
kbdiag --version
```

建议准备专用只读账号并授予目标库 `CONNECT` 权限；授予 `sys_monitor` 可解除其他会话 SQL 与等待细节的 `<insufficient privilege>` 遮蔽。

<a id="connection"></a>

### 连接实例并执行首次巡检 {#run-check}

{{< tabs group="connect" default="socket" >}}
{{< tab label="本机 Unix 套接字" value="socket" >}}
在数据库主机本地通过 `/tmp/.s.KINGBASE.<port>` 直连，可同时采集本机文件系统容量证据：

```bash
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test status
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test check
echo $?
```
{{< /tab >}}
{{< tab label="远程 TCP" value="tcp" >}}
从跳板机或运维机远程连接时，传入服务端地址并用 `-W` 交互输入密码（脚本中使用 `KINGBASE_PASSWORD`）：

```bash
kbdiag -h 10.0.0.12 -p 54321 -U kbdiag_ro -d test -W status
kbdiag -h 10.0.0.12 -p 54321 -U kbdiag_ro -d test -W check --html ./patrol.html
echo $?
```

> [!NOTE] 远程 TCP 会跳过本机磁盘采集
> 只要走 TCP（包括 `localhost`、`127.0.0.1`、`::1`），`kbdiag` 均无法读取目标主机文件系统，`check` 的 `disk` 域将诚实判为 `UNKNOWN`。
{{< /tab >}}
{{< /tabs >}}

先核对首行的角色、连接端点、数据库与时间戳，再看 `DOMAIN MATRIX` 中的告警与采集缺口。

### 读懂退出码并沿 `NEXT` 追查 {#exit-codes}

`kbdiag` 遵循 Nagios 退出码约定，便于巡检脚本与定时任务直接判断结果：

| 退出码 | 结论 / 状态 | 含义 |
|---|---|---|
| `0` | `OK` | 已采集探针全部正常，无告警且无覆盖缺口（`--help` / `--version` 也返回 `0`）。 |
| `1` | `WARN` | 至少确认 1 项警告级问题（且无 `FAIL`）。 |
| `2` | `FAIL` | 至少确认 1 项严重/致命问题。 |
| `3` | `UNKNOWN` | 无 `WARN`/`FAIL`，但存在证据缺失、权限遮蔽、超时、信号取消或 `--html` 落盘失败。 |
| `64` | 用法错误 | 未知命令/参数、数值越界，或在无 TTY 环境下使用了 `-W`。 |
| `69` | 连接失败 | 无法建连或认证失败（网络不通、端口/密码错误或遇到不支持的 `SCRAM-SM3`）。 |

执行 `NEXT` 列出的任何命令或 SQL 前务必先核对目标——`kbdiag` 绝不自动执行修复。例如发现锁等待告警时，先展开阻塞树再钻取根阻塞者：

```bash
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test lock --tree
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test session <pid>
```

> [!WARNING] 终端输出与离线 HTML 的隐私区别
> 终端文本可能包含活动 SQL 与字面量。`kbdiag check --html ./patrol.html` 默认对 SQL 脱敏并以 `0600` 权限生成零 JS 文件，对外分享前仍建议人工复核。

### 连接失败快速排查（退出码 `69` / `64`） {#troubleshoot-connect}

- **默认端口 `54321` 找不到套接字**：若未显式指定 `-p` 且未设置 `KINGBASE_PORT`/`PGPORT`，连接 `/tmp` 失败时最多会列出 5 个未验证的 `/tmp/.s.KINGBASE.<port>` 候选，但绝不自动连接，需手动加 `-p <port>` 重试。
- **脚本中用 `-W` 报退出码 `64`**：`-W` 需要交互式终端，非交互环境请改用 `KINGBASE_PASSWORD`、`PGPASSWORD` 或 `~/.pgpass`。
- **遇到 `SCRAM-SM3` 报错（退出码 `69`）**：当前版本不支持 `SCRAM-SM3`，请为只读诊断账号配置 `MD5` / `SCRAM-SHA-256` 或合规的本地 `peer`/`trust`。
- 完整环境变量优先级、`.pgpass` 套接字匹配规则与超时护栏见[连接与认证]({{< relref "/docs/connection" >}})。

{{% /steps %}}

## 下一步读什么 {#next-check}

- [读懂结果]({{< relref "/docs/get-started/reading-results" >}}) — 完整 JSON 结构、判定优先级、HTML 隐私保证、`--debug` 与全部 34 个 JSON 操作 ID。
- [连接与认证]({{< relref "/docs/connection" >}}) — `KINGBASE_*` / `PG*` 优先级、超时与只读护栏。
- [命令手册]({{< relref "/docs/reference" >}}) — 6 组 12 个规范命令完整手册、作用域说明与兼容迁移表。
- [排查场景]({{< relref "/docs/scenarios" >}}) — 锁等待与慢 SQL 端到端排查路径。
- [查询与权限清单](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md) · [安全与隐私](https://github.com/Kevin-wenyu/kbdiag/blob/main/SECURITY.md)

> [!TIP] 已实测版本矩阵
> 主备真机矩阵覆盖 KES V8R6（`V008R006C009B0014`）与 V9R2（`V009R002C016`），仅限 Oracle 兼容模式（`database_mode=oracle`）。
