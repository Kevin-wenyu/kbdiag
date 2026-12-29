---
title: "架构与包边界"
description: "Go 单静态二进制包架构、internal/rule 纯函数红线、KES V8/V9 能力探测与 barn 验证环境（锚定 docs/engineering.md）。"
weight: 10
---

> 锚定数据源：`docs/engineering.md` 与 `AGENTS.md §2–§3`。改动包依赖或新增能力探测前先核对本页。

## 1. 运行时与依赖约束

- **语言与构建**：Go `1.27.1+`，`CGO_ENABLED=0` 静态交叉编译 `linux/amd64`、`linux/arm64`，零外部运行时/libpq 依赖。
- **最小依赖**：仅 `github.com/jackc/pgx/v5`、`github.com/spf13/cobra`、`golang.org/x/text/width`；测试仅用标准库 `testing`（禁止引入 ORM、mock 框架、配置库）。
- **直连线协议**：不调用 `ksql` 子进程；`internal/conn` 自定义 `DialFunc` 直连 `/tmp/.s.KINGBASE.<port>`，兼容 TCP + SCRAM。

## 2. 包架构与硬依赖边界

```text
cmd/
  kbdiag/             入口：cobra 命令定义、参数解析与组装，不含业务逻辑
  kbdiag-lab/         有界 V8/V9R2 真实负载与故障模拟器（init / run / status / clean）
e2e/
  commands_test.go    L3/L4/L5 VM 集成测试（vm build tag）与故障注入脚本 inject/
  matrix/             MECE 全量命令回归矩阵（cases.json + run.py + export_docs.py）
internal/
  conn/               连接：socket/TCP、只读、lock_timeout、总超时与信号取消、能力探测
  probe/              采集：按能力选 SQL 变体，只产出 facts，不做业务判定
  facts/              共享数据类型（ok / skipped / error / not_applicable / redacted）
  rule/               判定：纯函数 Facts + Thresholds -> []Finding（严禁 import conn/probe/DB 驱动）
  scenario/           组合：编排多组 facts 与 rule，产出 Report
  report/             输出契约（PRD §5）+ 文本/JSON/离线 HTML 渲染 + Nagios 退出码
  units/              人读大小与时长（pg_size_pretty 口径），rule/report 共用
```

> **核心红线**：`internal/rule` 必须保持纯函数，**绝对禁止** import `internal/conn`、`internal/probe` 或任何数据库驱动；判定逻辑必须可仅用内存 `facts` 跑表驱动单测与 fuzz。

## 3. KES V8R6 / V9R2 能力探测与实测坑

`internal/conn` 在连接初始化时通过 Identify 探测完整 build、`database_mode`、`xid` 字节宽（V8 4 字节 / V9 8 字节）、视图列与函数存在性，`internal/probe` 据此选择 SQL 变体，**绝不凭 PG 版本号猜测**。写/改 SQL 前必查以下实测差异：

1. **系统前缀**：视图用 `sys_` 前缀；函数 `sys_`/`pg_` 并存优先 `sys_`；大小函数仅 `pg_` 前缀（`pg_relation_size`、`pg_total_relation_size`、`pg_database_size`）。
2. **Oracle 兼容模式（`database_mode=oracle`）**：`''` 当 `NULL`（`ora_input_emptystr_isnull=on`）；`NULL || 'x'` 得 `'x'`；`greatest`/`least` 任一参数为 `NULL` 返回 `NULL`——一律用 `CASE` 显式处理。
3. **时间与 `interval`**：`interval` 返回 KES 文本格式（`+000000002 17:10:03.47`），SQL 一律用 `extract(epoch ...)` 转秒；时间用 `now()`/`timestamptz`（不用无时区 `sysdate`）；非内置 OID（如 `sys.date`）显式 cast。
4. **XID/MXID**：SQL 一律 cast 为 `text`，Go 侧经 `parseXID` 解析为 `uint64`（兼容 V8 4 字节与 V9 8 字节）。
5. **主备角色与锁**：备库 `sys_current_wal_lsn()` 会报错，改用 `sys_last_wal_replay_lsn()`；主库 2PC 备库不可见；`sys_locks.relation` 跨库解析必须过滤 `l.database`；WAL 目录为 `sys_wal`，无 `pg_is_wal_receiver_up()`。

## 4. `barn` 双版本验证环境

- **KES V8R6**（`V008R006C009B0014`，`aarch64`）：`kes8-node1` (`10.10.10.11`, primary)、`kes8-node2` (`10.10.10.12`, standby)
- **KES V9R2**（`V009R002C016`，`aarch64`）：`kes9-node1` (`10.10.10.21`, primary)、`kes9-node2` (`10.10.10.22`, standby)
- **本地必跑**：`go vet ./... && GOOS=linux GOARCH=amd64 go vet ./... && go test -race -count=1 ./...`
