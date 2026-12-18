# kbdiag v2.5 工程方案

状态: active | 发布前文档核对 2026-12-18

**职责**：技术选型、包架构、工程约定、测试分层与 `barn` 双版本验证方式。

---

## 1. 选型与依赖：Go + pgx/v5

主模块使用 Go 1.27.1+。未注入 main.version 时，`--version` 显示 `dev`。

- **单一静态二进制**：`CGO_ENABLED=0` 交叉编译 `linux/amd64`、`linux/arm64`，零运行时依赖，目标机拷过去即跑。
- **直连线协议**：不调 `ksql` 子进程；自定义 `DialFunc` 直连 `/tmp/.s.KINGBASE.<port>`，兼容 TCP + SCRAM。
- **最小依赖**：`github.com/jackc/pgx/v5`、`github.com/spf13/cobra`、`golang.org/x/text/width`；测试只用标准库 `testing`（不引入 ORM、mock 框架、配置库）。

---

## 2. 包架构与职责边界

```text
cmd/
  kbdiag/             入口：cobra 命令定义、参数解析与组装，不含业务逻辑
  kbdiag-lab/         有界 V8/V9R2 真实负载与故障模拟器（init / run / status / clean）
e2e/
  commands_test.go    L3/L4/L5 VM 集成测试（`vm` build tag）与故障注入脚本 `inject/`
  matrix/             MECE 全量命令回归矩阵（`cases.json` + `run.py` + `export_docs.py`）
internal/
  conn/               连接：socket/TCP、只读、lock_timeout、总超时与信号取消、能力探测
  probe/              采集：只负责采集数据并按能力选择 SQL 变体，不做业务判定
  facts/              共享数据类型（probe 输出、rule 输入），含 ok/skipped/error/not_applicable
  rule/               判定：纯函数 Facts + Thresholds → []Finding，禁止 import conn/probe
  scenario/           组合：编排多组 facts 与 rule，产出 Report
  report/             输出契约（PRD §5）+ 文本/JSON 渲染 + Nagios 退出码
  units/              人读大小和时长（pg_size_pretty 口径），rule/report 共用
```

---

## 3. 测试分层与防假绿

| 层级 | 测什么 | 运行位置 |
|---|---|---|
| **L1 规则单测** | `rule` 纯函数表驱动测试（正常、边界、零/空、极值、采集失败必 UNKNOWN）+ 原生 fuzz | 本机 / CI（秒级） |
| **L2 渲染与契约** | JSON 契约、退出码、stdout/stderr 分离、命令/flag/MECE 矩阵覆盖（`TestMECECommandMatrixCoverage`）/文档一致性、代表性文本 golden | 本机 / CI（秒级） |
| **L3 Probe 契约** | SQL 在真实 KES 上可运行、类型正确 Scan、在已知夹具上取值准确、能力降级正确 | `barn` (`kes8` + `kes9`) |
| **L4 场景与故障注入** | `e2e/inject/*.sh` 注入真实故障 + 诱饵，以及 `cmd/kbdiag-lab` 真实负载 + `e2e/matrix/run.py`（SHA-256 校验证明远端版本） | `barn` (`kes8` + `kes9`) |
| **L5 权限与角色矩阵** | 主库 / 备库 / 远程 TCP / 普通账号 / `sys_monitor` / 超级用户 | `barn` (`kes8` + `kes9`) |
| **L6 用户验收** | 用户按 `site/` 实战卡实操抽验 | 用户 |

`e2e/matrix/cases.json` 目前定义 175 个用例。主机用例与按目标版本、节点展开的执行次数分别统计，实际执行数以对应提交的矩阵报告为准。

不使用 mock 数据库驱动：判定靠 L1，SQL 与 KES 语义靠 L3/L4/L5 真实集群验证。`e2e/matrix/run.py` 默认假设 4 台 VM 已启动、已执行 `kbdiag-lab init`，并会自动校验/同步最新 `linux/arm64` 二进制 SHA-256 后执行全量回归。

---

## 4. `barn` 双版本验证环境

当前 barn 四节点为 linux/arm64。主备矩阵实测 KES V8R6（`V008R006C009B0014`）和 V9R2（`V009R002C016`），均为 Oracle 兼容模式（`database_mode=oracle`）。其他兼容模式尚未完成同等级矩阵验证。

- **KES V8 集群**：`kes8-node1` (`10.10.10.11`)、`kes8-node2` (`10.10.10.12`)
- **KES V9R2 集群**：`kes9-node1` (`10.10.10.21`)、`kes9-node2` (`10.10.10.22`)

常用命令：
```bash
go vet ./... && go test -race -count=1 ./...
barn status
barn start kes8-node1 kes8-node2
barn start kes9-node1 kes9-node2
```
