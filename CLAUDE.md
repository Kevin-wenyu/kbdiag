# CLAUDE.md

本文件是所有开发 Agent（Claude / Codex / Copilot / Grok）与维护者共用的唯一项目规则来源。

## 1. 项目定位

**kbdiag 2.0** — KingbaseES 命令行只读诊断工具（Go 单静态二进制，直连线协议），替代 DBA 登机手工连 `ksql` 粘长 SQL/Shell，支持单机与 repmgr 主备集群，面向 **KES V8R6 + V9** 生产环境。

## 2. 活文档（唯一权威表）

| 文件 | 唯一职责 |
|---|---|
| `README.md` | 使用者：安装、命令清单、快速上手、指向 `kbdiag-docs` 实战卡 |
| `CLAUDE.md` | 项目规则、架构约束、KES 实测坑、`barn` 环境与多 Agent 协作（本文件） |
| `docs/PLAN.md` | 当前唯一活跃计划（完成后归档摘要进 `chronicle/` 并清空或删除） |
| `docs/PRD.md` | 产品边界、输出契约、列与 evidence 契约表、DS 场景表 |
| `docs/queries.md` | 查询清单、数据源开关、风险级别、V8/V9 验证状态总表 |
| `docs/engineering.md` | Go 选型、包架构、测试分层与 `barn` 验证约定 |

- 过程记录、阶段结论、交接快照一律追加到 `chronicle/YYYY-MM-DD.md`（不新建同日文件）。
- 面向 DBA 的“一命令一实战卡”（中英双语）在配套仓库 `kbdiag-docs`（`v2` 分支随代码同步，发版时合入 `main`）。
- 禁止在 `docs/` 下新增不在上表的长期文档；不再使用 `.omc/`、`.omx/` 等工具私有目录。

## 3. 架构与工程硬约定

- **单向职责边界**：`cmd/kbdiag`（cobra 参数解析与组装）调用 `internal/{conn,probe,scenario,report}`，`internal/facts` 为共享数据类型，`internal/rule` 为纯函数（**禁止 import `conn`/`probe`**，不碰数据库），`internal/units` 供 `rule`/`report` 共用。
- **默认只读 + 有预算可取消**：
  - 诊断连接强制 `default_transaction_read_only = on`、`lock_timeout = 500ms`、单连接；诊断路径代码里禁止出现 `pg_terminate_backend` 等写操作。
  - 区分**采集预算 / 显示上限 / 判定覆盖范围**：禁止把 `--limit` 盲目下推到判定 SQL；默认禁止对全库表调用加 `AccessShareLock` 的函数。
  - 不假装 OK：没采到（`skipped`/`error`）绝不判 OK；角色不适用用 `not_applicable`（不参与 verdict）；列被权限遮蔽记 `redacted[]`。
- **按能力选 SQL 变体**：通过 Identify 探测完整 KES build、`server_version_num`、`database_mode` 与实际视图列/函数存在性选择 SQL 变体，不靠猜测版本号；未知能力安全降级。
- **统一英文输出，无 `--lang`**；JSON 字段只增不改（新增列优先追加），退出码统一 Nagios 约定（`0` OK / `1` WARN / `2` FAIL / `3` UNKNOWN / `64` 用法错误 / `69` 连不上）。
- **敏感信息边界**：区分 `redacted`（权限遮蔽）与隐私脱敏；`--debug` 只打 SQL 模板/`probe_id`/变体/耗时/行数/SQLSTATE。

## 4. KingbaseES 实测坑（写 SQL 前必看）

- 系统视图用 `sys_` 前缀；函数 `sys_`/`pg_` 并存时优先 `sys_`；大小函数只有 `pg_` 前缀（`pg_relation_size`、`pg_total_relation_size`、`pg_database_size`）。
- 本地 Unix socket 是 `/tmp/.s.KINGBASE.<port>`（不是 `.s.PGSQL.<port>`）；`conn` 层用自定义 `DialFunc` 并改写 pgx 报错路径。
- `database_mode=oracle` 下：`''` 当 `NULL`（`ora_input_emptystr_isnull=on`）；`NULL || 'x'` 得 `'x'`；`greatest`/`least` 任一参数为 `NULL` 返回 `NULL`——一律用 `CASE` 显式处理。
- `interval` 返回 KES 自有文本格式（`+000000002 17:10:03.47`）：SQL 里一律用 `extract(epoch ...)` 转秒数；时间一律用 `now()` 或 `timestamptz`（不用不带时区的 `sysdate`）；非内置 OID（如 `sys.date`）显式 cast；xid 扫成 `uint32`。
- 备库上 `sys_current_wal_lsn()` 报错（recovery is progressing），按角色改用 `sys_last_wal_replay_lsn()`；主库 2PC 在备库 `sys_prepared_xacts` 查不到。
- 非监控账号看别人会话时 `query` 为 `<insufficient privilege>`，但 `backend_xid`/`backend_xmin` 仍可见；授予 `sys_monitor` 解除。
- WAL 目录是 `sys_wal`；`pg_is_wal_receiver_up()` 不存在，用 `sys_stat_wal_receiver.status`；`ksql -c "a; b"` 会放进同一事务块。
- 集群级 `sys_locks.relation` 跨库关联表名必须检查 `l.database`（仅当前库或共享对象解析名称）。

## 5. 验证环境（`barn` 双版本集群）

本机通过 `barn` 管理两套两节点 QEMU VM（`barn status` / `barn start` / `barn exec`）：

| 集群 | 节点 | IP | 用途 |
|---|---|---|---|
| KES V8 | `kes8-node1`、`kes8-node2` | `10.10.10.11` / `.12` | V8R6 主备实测 |
| KES V9 | `kes9-node1`、`kes9-node2` | `10.10.10.21` / `.22` | V9 主备实测 |

常用本地验证命令：
```bash
go vet ./... && go test ./...
```

## 6. 多 Agent 协作与交接纪律

- **分工与切换**：可用 `codex`、`copilot`、`grok` 协同开发与异构对抗审查；写手须在隔离 worktree 或互不重叠的仓库工作；单 Agent 额度耗尽按降级链无缝切换（编码/审查 `codex → copilot → grok → 主控`；文档/调研 `copilot/grok → codex → 主控`）。
- **无损交接**：压缩上下文、切换 Agent 或跨会话续做前，先把当前阶段、改动文件、实跑命令与结果、未验证项、下一步与待批门槛追加到当日 `chronicle/YYYY-MM-DD.md`；不得把摘要当作完成证据，不得跨过计划中的用户审批 Gate。
- **Git**：Remote `https://github.com/Kevin-wenyu/kbdiag.git`；旧 shell 版冻结在 tag `shell-final`（`v1.0.0` 已占用），Go 线 tag 从 `v2.0.0-alpha.1` 起。
