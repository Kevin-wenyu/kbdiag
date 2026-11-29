# kbdiag 2.0+ 生产级诊断引擎开发计划与路线图

状态: active | 更新日期: 2026-11-29 | 审查状态: 战略蓝图经 Codex 只读对抗审查（`task_f78d78c2d6d8`）并吸收全部 6 High + 4 Medium 完成修订

> **一句话定位**：面向 KingbaseES（V8R6 + V9，单二进制自适应）的**运维 + 内核级只读诊断工具**——在 2.0 夯实安全生产底座、核心「面 + 钻」与轻量离线 HTML 巡检报告，在 2.1/2.2 渐进扩展免开关实时采样、`perf`/eBPF 无暂停内核观测与取证包。

---

## 1. 四条不可动摇的铁律

1. **设计原则：绝不对生产带来二次伤害；可验收目标：默认低干扰、有预算、可观测、可取消、超限主动降级**
   - **Tier 0（默认只读 SQL）**：单诊断连接、`default_transaction_read_only = on`、`lock_timeout = 500ms`（受剩余总预算约束）、整命令总超时 + `signal.NotifyContext` 取消闭环、禁默认全库逐对象加锁（`top-objects` 默认无锁估算）、阻塞采边有界预算（50 PID）、禁把 `--limit` 盲目下推到判定 SQL、不用长事务包住整套巡检或采样。
   - **Tier 1（2.1 本机 `/proc` 轻量观测）**：免 sudo，**绝不暂停目标进程**。
   - **Tier 2（2.2 `perf`/eBPF/`wchan` 无暂停内核观测）**：**永不默认触发**，必须显式子命令 + 预算与超时；按能力探测优雅降级（`perf`/eBPF → `/proc/wchan` → DB 等待事件 → `unavailable`），**首版明确排除会 `ptrace` 暂停目标后端的 `pstack`/`gdb`**。
2. **双版本单二进制、按能力自适应**
   - 一个 `kbdiag` 二进制同时支持 KES V8R6 和 V9；Identify 探测完整 build、`server_version_num`、`database_mode`、`xid` 字节宽（4/8）、实际视图列与函数存在性，未知能力安全降级。
3. **分证据等级诚实验收（基于 `barn` 2c4g 双集群真实边界）**
   - 每条命令须覆盖**可注入的真实生产场景 + 阴性对照 + 诱饵 + 主备角色 + 权限矩阵（普通账号 / `sys_monitor` / 超级用户）**；
   - 2c4g 实验室不可安全造出的分支（如填满共享根盘/WAL 盘、64-bit xid 回卷、临期/过期授权、万会话锁风暴/x86_64 PMU 透传）**逐项诚实标注为 `L1/L2_only` 或 `not_run` 及剩余风险**，绝不假绿。
4. **全透明流程：SQL 透明 + 证据可追溯 + 实战卡不欠账**
   - **`--debug` 全透明**：在 stderr 输出每条 probe（含 Identify）的 `probe_id`、`variant`、`SQL hash`、脱敏 SQL 模板、耗时、行数、SQLSTATE、跳过原因与剩余预算；**绝不输出绑定参数、DSN、结果行或可能含秘密的原始报错 detail**。
   - **单一 SQL 源 + 实战卡同步**：每打磨完一个命令，必须同步交付 `kbdiag-docs` 的「一命令一 5 节实战卡」，绑定代码 commit + SQL hash + 完整 KES build + 权限/角色验证矩阵（区分 `passed` / `failed` / `not_run` / `not_applicable` / `L1/L2_only`）。
   - **审查证据分层**：异构审查（Codex/Copilot/Grok）与主控兜底在记录中明确标明 reviewer、commit 与结论，不把主控自审等价为异构终审。

---

## 2. 2.0 功能冻结线与三阶段路线

### 阶段一：kbdiag 2.0（功能已冻结，聚焦生产底座 + 核心「面 + 钻」+ 轻量离线 HTML）

- **2.0 必须交付**：`sessions`/`session <pid>` 成对标杆、`status`/`check`（有界白名单，致命摘要优先，显式列出覆盖/缺失域）、`locks --tree`/`txn`/`waits`、`repl`/`slots`/`cluster`、`table <name>`（元数据/统计/有效性/低 HOT/顺扫/`xmin` 线索与下一步，不下自动 `DROP INDEX` 定论）、`top` + `sql <queryid>`（**仅只读累计画像与可靠活跃会话关联，不做在线自动 `EXPLAIN`**）、现有全部命令的 V8/V9 安全兼容与降级、以及 **`check --html <file>` 轻量离线静态 HTML 巡检报告**（与 `check` 复用同一份采集结果，纯静态无 JS + CSP + `html/template` 上下文转义 + 默认隐私白名单脱敏 + Unix `0600` 原子落盘）。
- **明确切出 2.0（归入 2.1）**：自动缺索引建议、膨胀定量、等价/冗余索引判定、`xmin` 致页复用因果推断、SQL 依赖对象自动解析、在线自动 `EXPLAIN`。

| 批次 | 交付内容 | 状态 |
|---|---|---|
| **Gate 0** | 总方案 + Codex 审查 + 文档精简去 OMC/OMX 化 | ✅ 已完成 (`5f645e8`) |
| **Gate 1A** | `barn` 双集群摸底 + 能力探测 + V9 64位 xid + 总超时/信号取消 + `--debug` + 3 项生产坑收敛（无锁 `top-objects`、跨库锁 OID、loopback 磁盘） | ✅ 已完成 (`33895b8`) |
| **Gate 1B** | **首个标杆样板 `sessions`（面）定稿**：完成 Codex 实操审查 3 项收口 + `--debug` `probe_id`/`variant`/`SQL hash` + 纯 7-bit ASCII 4 段式层级排版（`[OVERVIEW]`/`[BLOCKING FOCUS]`/`[SESSIONS]`/`[TOP SOURCES]`/`[NEXT]`）+ TTY 16 色语义配色 + 自适应终端宽度（`TIOCGWINSZ`/`COLUMNS`）+ 第一份 `kbdiag-docs` 5 节实战卡 | ✅ 已完成 |
| **Gate 2 · Batch 1** | **`session <pid>`（钻）**（零额外 SQL 补 `blocking`/`waiting` 对方 `app` + 紧凑 SQL 摘要、补 `client:port`/`backend`/V9 `queryid`、统一纯 ASCII 层级与自适应宽度、省略空段、补 `[NEXT]`；坚持只读且不塞 `/proc`）+ **`status` + `check` 有界健康骨架**（致命摘要优先：连接/主备/槽/盘/`freeze`/`archive`/`license`/长事务与锁，重复 probe 单次复用） | 代码与 L1/L2 完成（661 tests）；双集群实测、实战卡与异构审查待验收 |
| **Gate 2 · Batch 2** | **`locks --tree`**（防环有界阻塞树 + DDL 队列前驱识别）+ **`txn`** + **`waits`** + 实战卡 | ⏳ 待开始 |
| **Gate 2 · Batch 3** | **`repl` + `slots` + `cluster`**（边界清晰不重复报警 + 无 repmgrd 主库节点识别 + V8/V9 实测 + 实战卡） | ⏳ 待开始 |
| **Gate 2 · Batch 4** | **`table <name>`（6 类线索与下一步，不自动下根因定论）+ `top` + `sql <queryid>`（只读画像与可靠活跃关联，禁自动 EXPLAIN）** + 实战卡 | ⏳ 待开始 |
| **Gate 2 · Batch 5** | 其余已暴露命令 V8/V9 兼容、降级与实战卡补全 + **`kbdiag check --html <file>` 轻量离线静态 HTML 报告**（零 JS、CSP、默认隐私白名单、0600 落盘） | ⏳ 待开始 |
| **Gate 3** | 全量双集群回归 + 证据矩阵核对 + 异构总审 → **用户批准发布 `v2.0.0`** | ⏳ 待开始 |

### 阶段二：kbdiag 2.1（实时采样估计 + Tier 1 OS 融合 + 深度索引/SQL 关联）
- `kbdiag profile [10s]`：1Hz 轻量采样估计（显式报告样本数/覆盖时间/缺样，不宣称精确 Oracle Time Model），起止两点算速率，串行不重叠、Ctrl-C 保留有效样本。
- 本机 `/proc/<pid>`（带 `boot_id`/`starttime` 防 PID 复用）融入 `session <pid>`；新增 `host` 与 `pgkernel` 风格 OS 内核参数检查；跨维 `triage` 内存图关联。
- 深度索引分析（膨胀估算、冗余/未用判定）与受控 opt-in 计划分析评估。

### 阶段三：kbdiag 2.2（Tier 2 无暂停内核追踪 + 事后取证 + 脱敏取证包）
- 显式 `trace <pid>`：仅纳入不暂停进程的后端（`perf`/eBPF → `/proc/wchan` → DB 等待事件 → `unavailable`），按内核/权限/符号表自动降级。
- KES 原生 KWR/KSH 事后历史取证。
- `bundle`：时间对齐、主键打通、默认按隐私白名单脱敏的 DB + OS + 栈取证包。

---

## 3. 可把控的推进机制

- **Gate 1B 样板一次完整验收**：`sessions` 收口 + 场景/权限实测 + 实战卡全部交付后由你亲自验收样板标准。
- **Gate 2 按 Batch 推进**：每批完成“代码 + 生产场景实测 + 证据矩阵更新 + 异构审查（若额度不足则明示主控自审、待补异构终审）+ 实战卡”，由你按实战卡抽验通过后再进下一批；推远程与打 tag 一律等你批准。
