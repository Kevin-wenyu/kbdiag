# AGENTS.md

本文件是所有开发 Agent 与维护者共用的唯一项目规则来源（`CLAUDE.md` 仅作 `@AGENTS.md` 兼容导入入口）。

## 1. 项目定位与活文档

- **kbdiag**：KingbaseES（V8R6 + V9，单机与 repmgr 主备集群）命令行只读诊断工具（Go 单静态二进制，直连线协议）。

### 定位与盘点准入标准

- **产品定位**：`kbdiag` 是面向 KingbaseES（V8R6/V9）的只读命令行诊断与基线摸底工具：出事时沿证据链快速定位瓶颈与根因，平时以低锁（默认目录估算）、有界方式摸清容量、配置与结构风险。
- **盘点类功能准入标准**（须同时满足以下 4 条）：
  1. **问题导向与陌生库首次摸底边界**：输出须回答明确的容量、风险、配置漂移或排障前置问题，不为“打印系统表”新增薄包装；接管陌生库首次摸底（如对象分布与规模概览）允许存在。
  2. **相对手写 SQL 的工程增益**：至少两项——V8/V9 能力自适应、低锁/低风险采集护栏（默认不触全库 `AccessShareLock`，显示有界、采集受超时与 `--exact` 预算约束）、非超管权限遮蔽诚实降级（`redacted[]`/`UNKNOWN`）、跨视图或跨 OS 聚合。
  3. **三层边界分离与有界降级（对齐 §2）**：严格分离采集预算（`--timeout`/`--total-timeout`、`--exact-budget` 与 `lock_timeout`）、显示上限（`--limit` + `truncated`）与判定范围（`rule` 层不得靠 `--limit` 下推假装无事）。高开销精确测量默认关闭并设硬预算；当预算、锁超时或语句超时导致无法覆盖全判定域时，保留已采事实并将 verdict 强制降级为 `UNKNOWN`，禁止静默缺漏并判 `OK`（当前暂不设全库清单行数采集上限，未来若引入需先完成方案评估）。
  4. **入口清晰**：归入已有盘点或兼有入口，并在 `--help`、`README.md` 与文档站显式标注模式，不与排障命令混淆。
- 活文档唯一权威表：

| 文件 | 唯一职责 |
|---|---|
| `README.md` | 使用者：安装、命令清单、快速上手、指向 `kbdiag-docs` 实战卡 |
| `AGENTS.md` | 项目规则、红线约束、KES 实测坑与共享协作纪律（本文件） |
| `docs/PLAN.md` | 当前唯一活跃计划与阶段门禁（完成后归档摘要进 `chronicle/` 并清空或删除） |
| `docs/PRD.md` | 产品边界、输出契约、列与 evidence 契约表、DS 场景表 |
| `docs/queries.md` | 查询清单、数据源开关、风险级别、V8/V9 验证状态总表 |
| `docs/engineering.md` | Go 选型、包架构、测试分层与 `barn` 验证约定 |

- `docs/` 仅保留上表 4 份长期文档（受 CI `Doc hygiene` 约束），不使用 `.omc/`、`.omx/` 等工具私有目录。
- 过程记录、阶段结论与交接快照一律追加到 `chronicle/YYYY-MM-DD.md`（不新建同日文件）；面向 DBA 的实战卡在配套仓库 `kbdiag-docs`。

## 2. 不可妥协红线（详规见 `docs/PLAN.md §1`）

- **只读与零修复**：强制 `default_transaction_read_only = on`、`lock_timeout = 500ms`、单并发诊断连接、全生命周期 `--total-timeout` + 信号取消；诊断路径（`cmd/kbdiag`、`internal/conn`、`internal/probe`）禁止写/修复操作（含 `pg_terminate_backend`、`pg_cancel_backend`、`EXPLAIN ANALYZE`）。
- **不假装 OK**：`skipped`/`error` 绝不判 OK；角色不适用用 `not_applicable`（不参与 verdict）；权限遮蔽记 `redacted[]`；局部缺失不得掩盖同报告已确认的 `FAIL`/`WARN`。
- **预算与能力降级**：分离采集预算 / 显示上限 / 判定范围（禁 `--limit` 下推判定 SQL；默认禁全库 `AccessShareLock` 测量）；按 Identify 探测能力选 SQL 变体，不靠猜版本号，未知能力安全降级。
- **契约稳定**：统一英文输出、无 `--lang`；JSON 字段只增不改；已发布的 `finding.id`、`probe_id` 与 operation ID 保持稳定；退出码遵循 Nagios 约定（`0` OK / `1` WARN / `2` FAIL / `3` UNKNOWN / `64` 用法错误 / `69` 连不上）。
- **凭据与敏感信息边界**：区分 `redacted`（权限遮蔽）与隐私/SQL 默认脱敏；`--debug` 仅输出元信息白名单（SQL 模板/`probe_id`/变体/耗时/行数/SQLSTATE），绝不输出密码、DSN、绑定参数或结果行；离线 HTML 严格零 JS、CSP、`0600` 原子落盘。
- **包依赖边界**：`internal/rule` 必须为纯函数，**禁止 import `internal/conn`、`internal/probe` 或数据库驱动**（完整包架构见 `docs/engineering.md`）。

## 3. KingbaseES 实测坑（写 SQL 前必看）

- 系统视图用 `sys_` 前缀；函数 `sys_`/`pg_` 并存时优先 `sys_`；大小函数只有 `pg_` 前缀（`pg_relation_size`、`pg_total_relation_size`、`pg_database_size`）。
- 本地 Unix socket 是 `/tmp/.s.KINGBASE.<port>`（不是 `.s.PGSQL.<port>`）；`conn` 层用自定义 `DialFunc` 并改写 pgx 报错路径。
- `database_mode=oracle` 下：`''` 当 `NULL`（`ora_input_emptystr_isnull=on`）；`NULL || 'x'` 得 `'x'`；`greatest`/`least` 任一参数为 `NULL` 返回 `NULL`——一律用 `CASE` 显式处理。
- `interval` 返回 KES 自有文本格式（`+000000002 17:10:03.47`）：SQL 里一律用 `extract(epoch ...)` 转秒数；时间一律用 `now()` 或 `timestamptz`（不用不带时区的 `sysdate`）；非内置 OID（如 `sys.date`）显式 cast；xid/mxid 在 SQL 中 cast 为 `text`，Go 侧经 `parseXID` 解析为 `uint64`（统一兼容 V8 4 字节与 V9 8 字节 xid）。
- 备库上 `sys_current_wal_lsn()` 报错（recovery is progressing），按角色改用 `sys_last_wal_replay_lsn()`；主库 2PC 在备库 `sys_prepared_xacts` 查不到。
- 非监控账号看别人会话时 `query` 为 `<insufficient privilege>`，但 `backend_xid`/`backend_xmin` 仍可见；授予 `sys_monitor` 解除。
- WAL 目录是 `sys_wal`；`pg_is_wal_receiver_up()` 不存在，用 `sys_stat_wal_receiver.status`；`ksql -c "a; b"` 会放进同一事务块。
- 集群级 `sys_locks.relation` 跨库关联表名必须检查 `l.database`（仅当前库或共享对象解析名称）。

## 4. 验证与共享协作纪律

- 本地必跑：`go vet ./... && go test -race -count=1 ./...`；`barn` 双版本 4 节点验证环境与 `e2e/matrix` 流程见 `docs/engineering.md`；Output-First 评审与 L6 用户验收要求见 `docs/PLAN.md`。
- 多 Agent 安全：写手须在隔离 worktree 或互不重叠的仓库工作。
- 批准留痕纪律：
  - **两类批准分开留痕**：严格区分「批准设计/范围」与「批准合入/发布」，各自记录被批准的提交 SHA 与时间戳（使用用户实际所在时区或统一 UTC，不写死固定时区）；若批准后新增提交，须就最新 SHA 重新取得合入/发布批准。
  - **以 GitHub 原始留言链接为准**：PR 相关批准以用户在 GitHub 上的原始留言/评审链接为唯一权威凭证；Agent 在用户留言后将该链接与对应提交 SHA 补入 PR 描述的 `## 用户批准`（及当日 `chronicle/YYYY-MM-DD.md`），不得代写或转述用户原话，不得事后凭记忆补写。
  - **非 PR 操作同样须 GitHub 留痕**：对公开发布、直接合入等不经 PR 评审触发的操作，须在最近的关联 PR 或对应 Release 页面留下含被批准提交 SHA 的原始 GitHub 留言，并将链接补入当日 chronicle；批准留言的 SHA 须为被批准的最终提交，不得仅凭对话留痕。
- 无损交接：压缩上下文、切换 Agent 或跨会话续做前，先把当前阶段、改动文件、实跑命令与结果、未验证项、下一步与待批门槛追加到当日 `chronicle/YYYY-MM-DD.md`；不得把摘要当作完成证据，不得越过计划中的用户审批 Gate。

## 5. 项目技能路由与职责边界

- 本仓库维护 4 项精简本地技能（位于 `.agents/skills/kbdiag-*`，`.claude/skills/kbdiag-*` 为其相对软链，来源与裁剪清单见 `.agents/skill-bundle/UPSTREAM.lock.md`）：
  - 需求澄清、规格与计划：`kbdiag-spec-plan`（仅写 `docs/PRD.md`、`docs/PLAN.md`，严禁新建 `docs/adr/`、`docs/decisions/`、`docs/agents/`、`SPEC.md` 或 `tasks/`）
  - 测试驱动开发：`kbdiag-tdd`（对齐 `docs/engineering.md` L1–L6 分层；既有 L1–L5 边界无需重复审批；真实 KES SQL 核验合法且不可用 mock 驱动替代）
  - 只读代码审查与高风险红队：`kbdiag-review`（默认严格只读，禁止共享工作树改源码突变测试；跨模型复审仅经已授权编排通道，未执行标 `NOT RUN`）
  - Go / KES 故障排查：`kbdiag-debugging`（只读诊断目标库，禁止共享工作树 `git bisect`）
- **职责边界**：本地技能仅补充执行路由与检查清单，**不得覆盖 `AGENTS.md` 硬约束、用户审批 Gate、CI 门禁（`ci.yml` / `pr-gate.yml` / `release.yml`）或外部写操作授权边界**；若技能条款与仓库规则或 CI 冲突，须先向用户报告冲突，不得自行放宽。
- 本仓不启用任何上游 hooks，不引入 `CONSTRAINTS.md` 或 `floor_guard.py`；若宿主环境同时存在全局同名/语义相近技能（如 `brainstorming`、未加前缀的上游插件），在本仓内优先使用上述 `kbdiag-*` 路由，避免重复或越界写 tracker/文档。
