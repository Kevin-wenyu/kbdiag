---
title: "读懂结果"
description: "判定优先级、6 个退出码、完整 JSON 结构、HTML 隐私边界、--debug 白名单、NEXT 区分与全部 34 个 JSON 操作 ID。"
weight: 10
---

每条 `kbdiag` 命令在终端文本、`--json` 以及（`check` 的）`--html` 离线报告中共享同一套证据模型。阅读报告时先核对首行目标身份与采集时间，再看 `verdict`、`findings` 与覆盖缺口。

## 判定优先级与 6 个退出码 {#verdict-exit}

对已确认的业务/运行告警，结论遵循 **`FAIL > WARN > UNKNOWN > OK`**；但**自动化脚本必须直接读取顶层 `verdict` 与进程退出码**，不能按 `findings[].level` 的最大值反推总体结论。

- 同一份报告中，已确认的 `FAIL` 或 `WARN` 告警**绝不会**被局部采集缺口掩盖。
- 部分覆盖降级场景会附带说明性的 `WARN` finding，同时将顶层 `verdict` 设为 `UNKNOWN`（例如 `object` 精确测量不完整在无其他已确认告警如 `obj.index_invalid` 时保持 `UNKNOWN`，而备库执行 `object index --unused` 顶层 `verdict` 恒为 `UNKNOWN`）。
- 当没有已确认告警覆盖时，只要存在任意 `skipped`/`error` 探针、权限遮蔽或预算截断，结论就会降级为 `UNKNOWN`，绝不假装 `OK`。
- `not_applicable` 表示探针不适用于当前角色或连接方式（如主库查 `sys_stat_wal_receiver`），本身不触发 `UNKNOWN`；但如果某域因此缺少必需证据（如远程 TCP 执行 `check` 缺少本机 `disk`），该域仍会判为 `UNKNOWN`。

| 退出码 | 状态 | 触发条件 |
|---|---|---|
| `0` | `OK` | 结论为 `OK`，或正常输出 `--help` / `--version`。 |
| `1` | `WARN` | 顶层 `verdict` 为 `WARN`（存在已确认 `WARN` 且无 `FAIL`；注意部分覆盖降级类 `WARN` finding 仍对应顶层 `UNKNOWN` -> 退出码 `3`）。 |
| `2` | `FAIL` | 结论为 `FAIL`（至少 1 项 `FAIL`）。 |
| `3` | `UNKNOWN` | 结论为 `UNKNOWN`、`conn.Identify` 失败、标准输出写入失败、`--html` 落盘失败，或密码提示被取消/超时。 |
| `64` | 用法错误 | 未知命令或参数、参数值越界、环境变量端口非法、配置校验失败，或在非 TTY 环境使用 `-W`。 |
| `69` | 连接失败 | 数据库建连或认证失败（`conn.Open`），包括遇到不支持的 `SCRAM-SM3`。 |

## JSON 契约（`--json`） {#json-contract}

```bash
kbdiag check --json
```

`kbdiag` 输出 2 空格缩进的 UTF-8 JSON（关闭 HTML 转义 `SetEscapeHTML(false)`）。顶层严格包含 **6 个字段**：

{{< fields label="顶层 Report 字段" >}}
{{< field name="command" type="string" required=true >}}
稳定的机器可读操作 ID（见文末 34 项命令与 JSON 对照表）。
{{< /field >}}
{{< field name="verdict" type="string" required=true >}}
取值为 `"OK"`、`"WARN"`、`"FAIL"` 或 `"UNKNOWN"`。
{{< /field >}}
{{< field name="context" type="object" required=true >}}
目标上下文：`version`、`database_mode`（可选）、`role`（`"primary"` | `"standby"`）、`location`（`"local"` | `"remote"`）、`user`、`database`（可选）、`endpoint`（可选）与 `collected_at`（RFC3339，精确到秒）。
{{< /field >}}
{{< field name="data" type="map<string, Probe>" required=true >}}
按 `probe_id` 组织的原始证据。每个 `Probe` 含 `status`（`"ok"` | `"skipped"` | `"error"` | `"not_applicable"`）、`reason`（`string | null`）、`columns`（始终为 `string[]` 数组，可为空 `[]`，不返回 `null`）、`rows`（始终为 `any[][]` 数组，可为空 `[]`，不返回 `null`，且 `status != "ok"` 时恒为 `[]`）、`truncated`（因 `--limit` 省略的行数）与可选 `meta`（`object`）。
{{< /field >}}
{{< field name="findings" type="Finding[]" required=true >}}
告警列表，始终为数组（可为空 `[]`，不返回 `null`）。每项 `Finding` 含 `id`、`level`（`"OK"` | `"WARN"` | `"FAIL"`）、`symptom`、`evidence`（`{probe_id, fields}[]`）、`cause`（`string | null`）与 `next`（`{kind, command?, sql?, note}[]`）。
{{< /field >}}
{{< field name="redacted" type="Redacted[]" required=true >}}
遮蔽记录列表，始终为数组（可为空 `[]`，不返回 `null`；字段为 `probe_id`、`field`、`reason`、`rows_affected`），记录权限遮蔽或跟踪关闭导致的字段缺失，与 HTML 的 SQL 脱敏彼此独立。
{{< /field >}}
{{< /fields >}}

## `NEXT` 建议：人工修复与只读核验 {#next-actions}

> [!IMPORTANT] `kbdiag` 绝不自动执行 `NEXT` 中的任何操作
> 每条 `next` 均带明确的 `kind` 字段：
> - **`"verify"`**：只读排查命令（`kbdiag ...`）或只读核验 SQL（`SELECT ...`）。
> - **`"fix"`**：人工修复建议 SQL（例如 `VACUUM`、`ALTER SYSTEM SET`、`ALTER SEQUENCE`、`SELECT sys_wal_replay_resume()`、`SELECT sys_reload_license(...)`）。
>
> 文本输出中，`kbdiag` 会自动为本机节点的 `kbdiag` 命令补齐当前连接参数（`-h`/`-p`/`-U`/`-d`/`--sslmode`；若备注指向其他节点则不补齐）。执行任何 `fix` 语句前务必人工确认目标节点与影响面。

## HTML 离线报告与隐私边界（`check --html`） {#html-report}

- **零 JS 与严格 CSP**：纯静态单文件 HTML，CSP 为 `default-src 'none'; style-src 'unsafe-inline'; img-src 'none'; script-src 'none'`。
- **原子 `0600` 落盘**：CLI 传入空 `--html=""` 时会跳过写文件；底层 HTML 写入函数会拒绝空路径、已存在的符号链接和目录（创建前与重命名前均执行 `lstat`），先在目标目录写临时文件并设为 `0600`，再原子重命名。
- **默认 SQL 脱敏**：探针与告警证据中的 SQL 列（`query`、`sql`、`query_text`、`sql_text`、`query_string`、`sql_statement`、`statement`、`statement_text`）默认替换为 `<redacted>`。
- **`--html-raw-sql`**：在 HTML 中保留原始 SQL 文本，但**仍然强制脱敏**凭据、URI 密码、敏感查询参数、`password`/`secret`/`token`/`api_key` 键值以及敏感 GUC 参数值。
- **单独传 `--html-raw-sql` 不写 HTML**：未同时提供 `--html <file>` 时不会生成任何 HTML 文件。
- **`--json --html <file>` 联用**：基于同一次采集结果，同时向 stdout 输出 JSON 并落盘 HTML 文件。
- **HTML 写失败返回退出码 `3`**：先输出标准输出报告，再向 stderr 打印写入错误并以退出码 `3`（`UNKNOWN`）退出。

## `--debug` 元信息白名单 {#debug-output}

传入 `--debug` 后，仅向 **stderr** 输出严格白名单内的诊断元信息，绝不打印密码、DSN、绑定参数或结果行：

- **实例识别行**：`probe=identify`、`version`、`full_version`、`server_version_num`、`database_mode`、`xid_bytes`、`role` 与 `endpoint`。
- **探针执行行**：`probe_id`、SQL `variant`、规范化 SQL 模板的 12 位 SHA-256 `hash`、`status`、`rows`、`elapsed` 耗时、`rem` 剩余预算、`sqlstate`（或 `reason=deadline_exceeded` / `reason=canceled`）以及 SQL 模板本身。

## 特殊值与缺口标记 {#values-and-gaps}

| 值 | 含义 |
|---|---|
| `0` | 当前统计窗口内测得的零值，需结合统计重置时间与跟踪开关判断。 |
| `0 rows` | 零行；先核对采集状态与范围，再判断是否无匹配。 |
| `never` | 统计中无时间记录，历史事件可能早于统计重置。 |
| `?` | 未知或不可见，检查覆盖缺口与权限。 |
| `? (masked)` | 权限不足导致该字段被遮蔽。 |
| `-` | 按列表示无值、未观察到关系或不适用。 |
| `no_wait` | 采样瞬间未观察到等待，不能据此直接推断 CPU 使用率。 |
| `<=Ns (est.)` | KES V8R6 缺少 `sys_locks.waitstart`，以 `state_change` 估算的等待上界。 |
| `clock skew` | 出现负年龄，需排查节点时钟偏移或采样时序。 |
| `truncated` | 受 `--limit` 限制省略的展示行数；展示上限绝不缩小规则判定范围。 |
| `not_applicable` | 角色或环境不适用；若域仍缺少必需证据，仍可能判 `UNKNOWN`。 |
| `redacted[]` | 权限或活动跟踪受限的字段清单，与 HTML 的 SQL 脱敏独立。 |

`status` 按 `used_bytes / (used_bytes + avail_bytes)` 计算磁盘使用率；`space` 直接比较可用字节数与单个 WAL 段大小（`wal_segment_bytes`）。

## 命令与 JSON 操作 ID 对照（全部 34 个可见 ID） {#cli-to-json}

按命令路径查 JSON 顶层 `command`。传入位置参数（PID 或表名）可能改变操作 ID。

| CLI | JSON `command` |
|---|---|
| `status` | `status` |
| `status sample` | `profile` |
| `check` | `check` |
| `session` | `sessions` |
| `session <pid>` | `session` |
| `session waits` | `waits` |
| `session progress` | `progress` |
| `lock` | `locks` |
| `txn` | `txn` |
| `sql`, `sql top` | `top` |
| `sql show` | `sql.show` |
| `space` | `space` |
| `space db` | `space.db` |
| `space tablespace` | `space.tablespace` |
| `object`, `object summary` | `obj.summary` |
| `object table` | `obj.tables` |
| `object table <name>` | `table` |
| `object partition` | `obj.partition` |
| `object index` | `obj.indexes` |
| `object seq` | `seq` |
| `maint`, `maint summary` | `maint.summary` |
| `maint vacuum` | `vacuum` |
| `maint freeze` | `freeze` |
| `wal` | `wal` |
| `wal archive` | `archive` |
| `wal checkpoint` | `checkpoint` |
| `wal retention` | `wal.retention` |
| `ha`, `ha summary` | `ha.summary` |
| `ha repl` | `repl` |
| `ha slots` | `slots` |
| `ha cluster` | `cluster` |
| `server` | `inst.summary` |
| `server params` | `params` |
| `server license` | `license` |

## 下一步 {#next}

{{< cards >}}
{{< card title="连接与认证" link="/zh/docs/connection/" icon="fa-solid fa-plug" >}}
核对套接字与 TCP 边界、环境变量优先级、`.pgpass` 与只读安全护栏。
{{< /card >}}
{{< card title="命令手册" link="/zh/docs/reference/" icon="fa-solid fa-terminal" >}}
查阅全部 12 个规范命令的判定规则、阈值与权限边界。
{{< /card >}}
{{< card title="命令与参数速查" link="/zh/docs/cli-reference/" icon="fa-solid fa-list" >}}
快速检索所有全局参数、子命令与局部参数默认值。
{{< /card >}}
{{< /cards >}}
