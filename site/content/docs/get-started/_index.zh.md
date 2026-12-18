---
title: "第一次检查"
description: "连接 KingbaseES，读懂巡检结论并追查告警。"
weight: 30
---

先用 `status` 确认实例，再用 `check` 找出十个域中需要排查的项目。

## 准备工作 {#install}

从 [Releases](https://github.com/Kevin-wenyu/kbdiag/releases) 下载 Linux amd64 或 arm64 文件，改名为 `kbdiag`，赋予执行权限后放入 PATH。Linux 或 macOS 也可用 Go 1.27.1+ 在仓库根目录执行 `CGO_ENABLED=0 go install ./cmd/kbdiag`，并将 Go 的可执行文件目录加入 PATH。

使用对目标库有 `CONNECT` 权限的只读账号。把下面的 `kbdiag_ro` 和 `test` 换成你的账号和库名。

## 第一步 · 连库巡检 {#connection}

在数据库主机上用本地套接字连接。远程连接时把 `/tmp` 换成主机名，加 `-W` 交互输入密码。

### 执行检查 {#run-check}

```bash
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test status
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test check
echo $?
```

先核对首行的角色和连接目标，再看 `DOMAIN MATRIX` 里的告警与缺口。TCP 连接跳过本机磁盘检查。

## 第二步 · 按结论追查 {#exit-codes}

`echo $?` 显示上一条命令的退出码。`0` 正常，`1` 告警，`2` 严重故障，`3` 证据不足，`64` 用法错误，`69` 连接失败。

核对 `NEXT` 建议的目标后再执行。遇到锁告警，先展开阻塞树，再用 `session <pid>` 查看阻塞者。

```bash
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test lock --tree
```

树中每条分支从阻塞者指向下游等待者。

终端可能显示 SQL 和字面量。`check --html ./patrol.html` 默认隐藏 SQL，分享前仍请检查文件。

## 下一步读什么 {#next-check}

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [全部 12 张实战卡]({{< relref "/docs/reference" >}}) · [连接参数]({{< relref "/docs/cli-reference" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md) · [安全与隐私](https://github.com/Kevin-wenyu/kbdiag/blob/main/SECURITY.md)

主备矩阵实测 KES V8R6（V008R006C009B0014）和 V9R2（V009R002C016），仅限 Oracle 兼容模式（database_mode=oracle）。
