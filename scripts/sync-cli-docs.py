#!/usr/bin/env python3
"""Sync and verify CLI commands, groups, and flags from cli-manifest.json."""

from __future__ import annotations

import argparse
import difflib
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
DEFAULT_MANIFEST = ROOT / "cmd" / "kbdiag" / "testdata" / "cli-manifest.json"
DEFAULT_README = ROOT / "README.md"
DEFAULT_README_ZH = ROOT / "README.zh-CN.md"
DEFAULT_DOCS_REPO = ROOT / "site"
DOCS_BASE_URL = "https://kevin-wenyu.github.io/kbdiag"

GROUP_ZH = {
    "entry": "总入口",
    "runtime": "运行与并发",
    "workload": "工作负载",
    "storage": "存储、对象与维护",
    "durability": "持久化与刷盘",
    "server": "复制与实例",
}

GROUP_ICONS = {
    "entry": "fa-solid fa-gauge-high",
    "runtime": "fa-solid fa-wave-square",
    "workload": "fa-solid fa-bolt",
    "storage": "fa-solid fa-hard-drive",
    "durability": "fa-solid fa-database",
    "server": "fa-solid fa-server",
}

GROUP_NOTE_EN = {
    "entry": "Instance first look and 10-domain patrol",
    "runtime": "Sessions, lock blockers, and XID horizon",
    "workload": "Cumulative costly SQL and statement details",
    "storage": "Disk usage, objects/partitions, vacuum and freeze",
    "durability": "WAL retention, archiving, and checkpoints",
    "server": "Replication, slots, repmgr cluster, settings and license",
}

GROUP_NOTE_ZH = {
    "entry": "实例首屏与十域巡检",
    "runtime": "会话、锁阻塞与事务地平线",
    "workload": "累计高开销 SQL 与单条语句详情",
    "storage": "磁盘空间、对象与分区、清理与冻结",
    "durability": "WAL 积压、归档与检查点",
    "server": "主备复制、槽位、repmgr 集群、参数与授权",
}

MODE_LABELS = {
    "triage": ("Triage", "排障"),
    "inventory": ("Inventory", "盘点"),
    "both": ("Both", "两者兼有"),
}

COMMAND_SHORT_ZH = {
    "kbdiag status": "查看实例身份与基础健康状态：角色、复制、连接数、库容量与磁盘",
    "kbdiag status sample": "在短时有界窗口内采样分库计数增量、WAL 速率（主库生成、备库回放）与等待事件分布",
    "kbdiag check": "有界十域巡检：致命问题置顶，并显式报告各域覆盖情况",
    "kbdiag session": "列出活动会话或钻取单个 PID；展示等待摘要",
    "kbdiag session waits": "汇总当前所有会话的等待事件分布",
    "kbdiag session progress": "查看运行中的 VACUUM、CREATE INDEX、CLUSTER / VACUUM FULL 与 CHECKPOINT 进度",
    "kbdiag lock": "列出锁等待会话及其直接阻塞源",
    "kbdiag txn": "排查长事务、两阶段提交（2PC）与 XID 地平线",
    "kbdiag sql": "累计高开销 SQL 统计；默认等价于 sql top",
    "kbdiag sql top": "基于 sys_stat_statements 展示累计高开销 SQL；未开启采集时明确提示",
    "kbdiag sql show": "按有符号 queryid 钻取单条累计 SQL 画像",
    "kbdiag space": "查看空间占用去向：文件系统、WAL、数据库与表空间",
    "kbdiag space db": "按数据库容量排行或钻取单个数据库",
    "kbdiag space tablespace": "按表空间容量排行并展示存储路径",
    "kbdiag object": "盘点与诊断数据库对象",
    "kbdiag object summary": "按 schema 汇总对象数量与估算容量",
    "kbdiag object table": "按条件排行表或钻取单张表详情",
    "kbdiag object partition": "查看分区表拓扑、层级结构与叶子表容量估算",
    "kbdiag object index": "排行索引或钻取单个索引详情",
    "kbdiag object seq": "检查序列余量与耗尽风险",
    "kbdiag maint": "自动清理、事务冻结与维护健康状态",
    "kbdiag maint summary": "维护域健康总览（自动清理积压与冻结年龄）",
    "kbdiag maint vacuum": "定位死元组最多的表、评估 autovacuum 清理与当前运行中的 VACUUM",
    "kbdiag maint freeze": "评估各数据库距离事务 ID 回卷的余量，以及当前库最老的表",
    "kbdiag wal": "定位 WAL 位置、sys_wal 占用与积压滞留原因：参数、复制槽与归档",
    "kbdiag wal archive": "检查 WAL 归档健康：配置、最近成功/失败记录与待归档文件",
    "kbdiag wal checkpoint": "查看最近检查点、定时与请求检查点比例、脏页刷盘来源与相关参数",
    "kbdiag wal retention": "对比复制槽重启 LSN、归档积压与 WAL 保留参数",
    "kbdiag ha": "主备复制与 repmgr 集群状态",
    "kbdiag ha summary": "主备复制与 repmgr 集群健康总览",
    "kbdiag ha repl": "从当前节点视角看复制：主库展示备库延迟与同步配置，备库展示接收与回放状态",
    "kbdiag ha slots": "列出复制槽或钻取单个槽位详情；标记非活跃或已丢 WAL 的槽位",
    "kbdiag ha cluster": "从 repmgr 视角核对集群节点、角色、上游与近期事件（未传 -d 时默认连 esrep 库）",
    "kbdiag server": "实例配置参数与授权许可状态",
    "kbdiag server params": "列出非默认参数及其生效来源，标记需重启才生效的变更",
    "kbdiag server license": "查看授权剩余天数与许可详情；30 天内 WARN，过期 FAIL（下次启动将失败）",
}

GLOBAL_FLAG_USAGE_ZH = {
    "dbname": "要连接的数据库名",
    "debug": "向 stderr 输出探针 SQL 模板、耗时与行数（不打印密码、DSN 或结果行）",
    "host": "数据库主机地址，或本地 Unix socket 目录（默认 `/tmp`）",
    "json": "以 JSON 格式输出诊断报告",
    "password": "交互式终端无回显提示输入密码",
    "port": "数据库监听端口",
    "sslmode": "SSL 模式（读 `PGSSLMODE` 环境变量，默认 `prefer`）",
    "timeout": "单条查询的语句超时时间",
    "total-timeout": "整条命令的总超时预算",
    "user": "数据库登录用户（`KINGBASE_*` 环境变量优先于 `PG*`；密码取自 `-W`、`KINGBASE_PASSWORD`、`PGPASSWORD` 或 `~/.pgpass`）",
}

LOCAL_FLAG_USAGE_ZH = {
    ("all", "text-only: list every session, including idle ones and background processes"): "仅文本输出：列出全部会话，包含空闲会话与后台进程",
    ("all-schemas", "include all schemas"): "包含当前库全部用户 schema",
    ("app", "text-only: filter displayed sessions by exact application_name"): "仅文本输出：按精确 `application_name` 过滤展示会话",
    ("bounds", "show partition bound expressions from system catalogs (no per-relation size locks; subject to catalog locks and timeouts)"): "从系统目录读取并展示分区边界表达式（不触发逐表大小测量锁，仍受目录锁与超时约束）",
    ("by", "order roots by leaves or size"): "按 `leaves`（叶子数）或 `size`（估算容量）排序分区根表",
    ("by", "order by size or scans"): "按 `size`（容量）或 `scans`（扫描次数）排序",
    ("by", "order by size, rows, dead or seq_scan"): "按 `size`、`rows`、`dead` 或 `seq_scan` 排序",
    ("by", "order: time (total), mean, calls, io (blocks read), temp (temp blocks written)"): "排序维度：`time`（总耗时）、`mean`（均值）、`calls`（调用次数）、`io`（读块数）或 `temp`（临时块写入）",
    ("catalog-only", "skip AccessShareLock size/indexdef probes on single-table lookup and use catalog estimates"): "单表钻取时跳过可能获取 `AccessShareLock` 的精确大小与索引定义探针，改用系统目录估算",
    ("duration", "sampling window length between 1s and 60s"): "采样窗口时长（范围 `1s` 至 `60s`）",
    ("events-limit", "maximum collected historical events to display (0 shows all collected events)"): "最多展示的已采集历史事件条数（`0` 表示展示全部已采集事件）",
    ("exact", "compute exact bytes within bounded budget"): "在有界预算内计算精确字节大小",
    ("exact", "compute exact sizes"): "计算精确大小（受 `--exact-budget` 预算约束）",
    ("exact-budget", "exact-size budget"): "精确大小测量的对象数量硬预算",
    ("exact-budget", "maximum objects for exact sizes"): "精确大小测量的最大对象数硬预算",
    ("gid", "drill down into one prepared (2PC) transaction by exact GID"): "按精确 GID 钻取单个两阶段提交（2PC）事务",
    ("group-by", "group leaf capacity by schema"): "按 `schema` 分组汇总分区叶子容量",
    ("html", "write an offline static HTML report"): "导出零 JS、内置 meta CSP、`0600` 权限的静态离线 HTML 报告",
    ("html-raw-sql", "include raw SQL in HTML report"): "在离线 HTML 报告中包含原始 SQL 文本",
    ("id", "signed decimal int64 query ID (including 0)"): "有符号十进制 int64 `queryid`（允许 `0`）",
    ("idle-in-txn-warn", "seconds idle in transaction before WARN"): "`idle in transaction` 持续秒数告警阈值（WARN）",
    ("invalid", "show invalid/not-ready indexes"): "仅展示失效或未就绪索引",
    ("limit", "max rows to show, 0 for all (findings still cover every row)"): "最多展示行数，`0` 为不限制（告警判定仍覆盖全量已采行）",
    ("limit", "rows to display"): "列表最多展示行数",
    ("lock-wait-warn", "seconds waiting for a lock before WARN"): "锁等待持续秒数告警阈值（WARN）",
    ("min-xact-age", "text-only: filter displayed sessions with transaction age >= N seconds"): "仅文本输出：仅展示事务持续时间 `>= N` 秒的会话",
    ("name", "Exact parameter name, including defaults (effective in this diagnostic session)"): "按精确参数名查询（包含默认值，反映当前诊断会话生效值）",
    ("partitioned", "show partition parents and leaves"): "展示分区父表与叶子表",
    ("prepared-warn", "prepared transaction age in seconds before WARN"): "两阶段预备事务存续秒数告警阈值（WARN）",
    ("schema", "filter table schemas (repeatable)"): "按表所属 schema 过滤（可重复传入）",
    ("schema", "include schema (repeatable)"): "指定纳入的 schema（可重复传入）",
    ("session-db", "text-only: filter displayed sessions by database name (summary/findings/JSON remain unfiltered)"): "按数据库名仅筛选文本展示行；摘要、告警与 JSON 不受该筛选影响，JSON 返回行数仍受 `--limit` 约束",
    ("session-user", "text-only: filter displayed sessions by database user (summary/findings/JSON remain unfiltered)"): "按数据库用户仅筛选文本展示行；摘要、告警与 JSON 不受该筛选影响，JSON 返回行数仍受 `--limit` 约束",
    ("sort", "text-only: sort displayed sessions by xact (transaction age) or query (current/last statement start age)"): "仅文本输出：按 `xact`（事务时长）或 `query`（当前/最近语句时长）排序展示会话",
    ("sql-db", "filter by statement database"): "按语句所属数据库过滤",
    ("sql-db", "filter statement statistics by database name"): "按数据库名过滤语句统计",
    ("sql-len", "text-only: max SQL width (default auto-fits terminal width; 0 for unlimited, bounded by track_activity_query_size)"): "仅文本输出：SQL 最大显示宽度（默认 `auto` 自动适配终端宽度；内部哨兵值为 `-1`，显式传入 `--sql-len=-1` 会被拒绝，`--sql-len=0` 不主动限制宽度，仍受 `track_activity_query_size` 约束）",
    ("sql-user", "filter by statement user"): "按语句所属用户过滤",
    ("sql-user", "filter statement statistics by user name"): "按用户名过滤语句统计",
    ("state", "text-only: filter displayed sessions: active, idle, idle-in-txn, waiting (any non-idle wait event)"): "仅文本输出：按会话状态过滤（`active`、`idle`、`idle-in-txn` 或 `waiting` 任意非空闲等待）",
    ("table", "filter locks by relation name"): "按关系名过滤锁等待",
    ("tree", "show blocking tree and queued predecessors"): "展示锁阻塞树与队列前驱会话",
    ("tree", "show full partition hierarchy tree"): "展示完整分区层级树",
    ("unused", "show zero-scan indexes (review only)"): "展示零扫描索引（仅作复核参考）",
    ("wait-type", "text-only: filter displayed sessions by wait_event_type (e.g. Lock, IO, LWLock)"): "仅文本输出：按 `wait_event_type` 过滤展示会话（如 `Lock`、`IO`、`LWLock`）",
    ("wide", "text-only: show client:port, backend age, and queryid columns"): "仅文本输出：额外展示 `client:port`、后端存续时长与 `queryid` 列",
    ("xact-warn", "transaction age in seconds before WARN"): "事务存续秒数告警阈值（WARN）",
    ("xid", "drill down into a transaction or horizon reference by positive uint64 XID"): "按正整数 uint64 XID 钻取指定事务或地平线引用",
}

SQL_LEN_USAGE_EN = (
    "text-only: max SQL width (default `auto` fits terminal width; internal sentinel `-1` — "
    "explicit `--sql-len=-1` is rejected, `--sql-len=0` does not actively cap width, "
    "bounded by `track_activity_query_size`)"
)

ENGLISH_MODE_TAG_RE = re.compile(r"\[(?:both|triage|inventory)\]")


def format_command_short(entry: dict, zh: bool) -> str:
    if not zh:
        return escape_md_placeholders(entry.get("short") or "")
    path = entry["path"]
    if path not in COMMAND_SHORT_ZH or not COMMAND_SHORT_ZH[path].strip():
        raise ValueError(f"missing ZH command summary for {path!r}")
    text = COMMAND_SHORT_ZH[path].strip()
    mode = entry.get("mode")
    if mode:
        if mode not in MODE_LABELS:
            raise ValueError(f"unknown mode {mode!r} for {path!r}")
        text = f"{text}（{MODE_LABELS[mode][1]}）"
    if ENGLISH_MODE_TAG_RE.search(text):
        raise ValueError(f"ZH command summary for {path!r} contains English mode tag: {text!r}")
    return escape_md_placeholders(text)


def format_global_flag_usage(gf: dict, zh: bool) -> str:
    if not zh:
        return escape_md_placeholders(gf.get("usage") or "")
    name = gf["name"]
    if name not in GLOBAL_FLAG_USAGE_ZH or not GLOBAL_FLAG_USAGE_ZH[name].strip():
        raise ValueError(f"missing ZH global flag usage for --{name}")
    return escape_md_placeholders(GLOBAL_FLAG_USAGE_ZH[name].strip())


def format_local_flag_default(lf: dict) -> str:
    if lf.get("name") == "sql-len" and lf.get("default") == "-1":
        return "`auto`"
    return f"`{lf['default']}`" if lf.get("default") else "—"


def format_local_flag_usage(fpath: str, lf: dict, zh: bool) -> str:
    name = lf["name"]
    raw_usage = lf.get("usage") or ""
    if not zh:
        if name == "sql-len" and lf.get("default") == "-1":
            return escape_md_placeholders(SQL_LEN_USAGE_EN)
        return escape_md_placeholders(raw_usage)
    key = (name, raw_usage)
    if key not in LOCAL_FLAG_USAGE_ZH or not LOCAL_FLAG_USAGE_ZH[key].strip():
        raise ValueError(f"missing ZH local flag usage for {fpath} --{name} ({raw_usage!r})")
    return escape_md_placeholders(LOCAL_FLAG_USAGE_ZH[key].strip())

PLACEHOLDER_RE = re.compile(r"<([a-zA-Z][a-zA-Z0-9_-]*)>")


def escape_md_placeholders(text: str) -> str:
    """Wrap <placeholder> tokens in backticks outside existing code spans."""
    parts = re.split(r"(`[^`\n]*`)", text)
    out = []
    for i, part in enumerate(parts):
        if i % 2 == 1:
            out.append(part)
        else:
            out.append(PLACEHOLDER_RE.sub(r"`<\1>`", part))
    return "".join(out).replace("|", "\\|")


def load_manifest(path: Path) -> dict:
    entries = json.loads(path.read_text(encoding="utf-8"))
    root = next((e for e in entries if e.get("path") == "kbdiag"), None)
    if root is None:
        raise ValueError(f"manifest missing root 'kbdiag' entry: {path}")
    groups = root.get("groups") or []
    if not groups:
        raise ValueError(f"manifest root missing 'groups': {path}")
    for g in groups:
        if g["id"] not in GROUP_ZH:
            raise ValueError(f"missing ZH title mapping for group id {g['id']!r}")

    global_flags = root.get("local_flags") or []
    visible = [e for e in entries[1:] if not e.get("hidden")]
    hidden = [e for e in entries[1:] if e.get("hidden")]

    top_cmds = {}
    top_order = []
    sub_cmds: dict[str, list[dict]] = {}
    for e in visible:
        parts = e["path"].split()
        if len(parts) == 2:
            name = parts[1]
            if e.get("mode") not in MODE_LABELS:
                raise ValueError(f"visible top-level command missing valid mode: {e['path']}")
            if name in top_cmds:
                raise ValueError(f"duplicate visible top-level command: {e['path']}")
            top_cmds[name] = e
            top_order.append(name)
            sub_cmds.setdefault(name, [])
        elif len(parts) >= 3:
            sub_cmds.setdefault(parts[1], []).append(e)

    grouped = []
    seen_in_groups = set()
    for idx, g in enumerate(groups):
        cmds = [top_cmds[name] for name in top_order if top_cmds[name].get("group") == g["id"]]
        for c in cmds:
            seen_in_groups.add(c["path"])
        grouped.append(
            {
                "index": idx,
                "id": g["id"],
                "title_en": g["title"],
                "title_zh": GROUP_ZH[g["id"]],
                "commands": cmds,
            }
        )

    unassigned = [top_cmds[n]["path"] for n in top_order if top_cmds[n]["path"] not in seen_in_groups]
    if unassigned:
        raise ValueError(f"visible top-level commands missing group assignment: {unassigned}")

    return {
        "raw": entries,
        "root": root,
        "global_flags": global_flags,
        "groups": grouped,
        "top_cmds": top_cmds,
        "top_order": top_order,
        "sub_cmds": sub_cmds,
        "visible": visible,
        "hidden": hidden,
    }


def command_name(entry: dict) -> str:
    return entry["path"].split()[1]


def command_routes_and_flags(entry: dict, subcommands: list[dict]) -> str:
    tokens: list[str] = []
    use = entry.get("use") or command_name(entry)
    use_parts = use.split()[1:]
    if use_parts:
        tokens.append(" ".join(use_parts))

    for sub in subcommands:
        sub_use = sub.get("use") or sub["path"].split()[-1]
        sub_rel = " ".join(sub["path"].split()[2:-1] + [sub_use])
        if sub.get("aliases"):
            sub_rel += f" (alias {', '.join(sub['aliases'])})"
        tokens.append(sub_rel)

    if entry.get("aliases"):
        tokens.append(f"alias {', '.join(entry['aliases'])}")

    flag_names: list[str] = []
    seen_flags = set()
    for src in [entry, *subcommands]:
        for lf in src.get("local_flags") or []:
            fname = lf["name"]
            if fname not in seen_flags:
                seen_flags.add(fname)
                flag_names.append(f"--{fname}")
    flag_names.sort()
    tokens.extend(flag_names)

    return "; ".join(tokens) if tokens else "—"


def command_subroutes_summary(entry: dict, subcommands: list[dict], zh: bool) -> str:
    tokens: list[str] = []
    use = entry.get("use") or command_name(entry)
    use_parts = use.split()[1:]
    if use_parts:
        tokens.append(f"`{' '.join(use_parts)}`")
    for sub in subcommands:
        sub_use = sub.get("use") or sub["path"].split()[-1]
        sub_rel = " ".join(sub["path"].split()[2:-1] + [sub_use])
        tokens.append(f"`{sub_rel}`")
    mode = MODE_LABELS[entry["mode"]][int(zh)]
    if tokens:
        return f"{', '.join(tokens)} · {mode}"
    return mode


GUIDE_LABELS = {
    "status": ("Instance health", "看实例状态"),
    "check": ("Health report", "做十域巡检"),
    "session": ("Active sessions", "查活动会话"),
    "lock": ("Blockers", "找阻塞源"),
    "txn": ("Long transactions", "查长事务"),
    "sql": ("Costly SQL", "找高开销 SQL"),
    "space": ("Disk usage", "看磁盘余量"),
    "object": ("Tables and indexes", "查表与索引"),
    "maint": ("Vacuum and freeze", "查清理与冻结"),
    "wal": ("WAL retention", "查 WAL 积压"),
    "ha": ("Replication", "看主备复制"),
    "server": ("Settings and license", "查参数与授权"),
}


def render_readme_table(manifest: dict, zh: bool) -> str:
    lang_prefix = "/zh" if zh else ""
    lines = [
        "| 命令 | 子命令与用途 | 手册 |" if zh else "| Command | Subcommands and mode | Guide |",
        "|---|---|---|",
    ]

    for g in manifest["groups"]:
        for cmd in g["commands"]:
            name = command_name(cmd)
            subs = manifest["sub_cmds"].get(name, [])
            summary = command_subroutes_summary(cmd, subs, zh)
            doc_url = f"{DOCS_BASE_URL}{lang_prefix}/docs/reference/{name}/"
            doc_label = GUIDE_LABELS[name][int(zh)]
            lines.append(f"| `{name}` | {summary} | [{doc_label}]({doc_url}) |")

    return "\n".join(lines)


GLOBAL_FLAG_ORDER = [
    "host",
    "port",
    "dbname",
    "user",
    "password",
    "sslmode",
    "timeout",
    "total-timeout",
    "json",
    "debug",
]


def render_readme_connection_table(manifest: dict, zh: bool) -> str:
    by_name = {gf["name"]: gf for gf in manifest["global_flags"]}
    if set(by_name) != set(GLOBAL_FLAG_ORDER):
        raise ValueError(
            f"global flags drift: manifest={sorted(by_name)} vs expected={sorted(GLOBAL_FLAG_ORDER)}"
        )

    notes_en = {
        "host": "socket dir `/tmp` (local `/tmp/.s.KINGBASE.54321`) or TCP host/IP (`KINGBASE_HOST` / `PGHOST`)",
        "port": "`{default}` (`KINGBASE_PORT` / `PGPORT`)",
        "dbname": "`{default}` (`KINGBASE_DATABASE` / `PGDATABASE`)",
        "user": "`{default}` (`KINGBASE_USER` / `PGUSER`)",
        "password": "prompt without echo on TTY (`KINGBASE_PASSWORD` / `PGPASSWORD` / `~/.pgpass`)",
        "sslmode": "`prefer` (`PGSSLMODE`, e.g. `disable`, `require`)",
        "timeout": "`{default}` per query",
        "total-timeout": "`{default}` overall deadline for the whole command",
        "json": "print the report as JSON",
        "debug": "log probe SQL templates, timings and row counts to stderr",
    }
    notes_zh = {
        "host": "socket 目录 `/tmp`（本地 `/tmp/.s.KINGBASE.54321`）；写主机名或 IP 走 TCP（`KINGBASE_HOST` / `PGHOST`）",
        "port": "`{default}`（`KINGBASE_PORT` / `PGPORT`）",
        "dbname": "`{default}`（`KINGBASE_DATABASE` / `PGDATABASE`）",
        "user": "`{default}`（`KINGBASE_USER` / `PGUSER`）",
        "password": "交互式终端无回显输密（或用 `KINGBASE_PASSWORD` / `PGPASSWORD` / `~/.pgpass`）",
        "sslmode": "`prefer`（`PGSSLMODE`，如 `disable`、`require`）",
        "timeout": "每条查询 `{default}`",
        "total-timeout": "整条命令总预算 `{default}`",
        "json": "输出 JSON",
        "debug": "向 stderr 输出探针 SQL 模板、耗时与行数（不打印密码、DSN 或结果行）",
    }

    if zh:
        lines = ["| 参数 | 默认值 / 说明 |", "|---|---|"]
        notes = notes_zh
    else:
        lines = ["| Flag | Default / behavior |", "|---|---|"]
        notes = notes_en

    for fname in GLOBAL_FLAG_ORDER:
        gf = by_name[fname]
        flag_col = f"`-{gf['shorthand']}, --{fname}`" if gf.get("shorthand") else f"`--{fname}`"
        desc = notes[fname].format(default=gf.get("default", ""))
        lines.append(f"| {flag_col} | {desc} |")

    if zh:
        lines.append("| `-v, --version` | 仅根命令可用：打印构建版本 |")
    else:
        lines.append("| `-v, --version` | root command only: print build version |")
    return "\n".join(lines)


def render_groups_overview(manifest: dict, zh: bool) -> str:
    sections: list[str] = []
    for g in manifest["groups"]:
        heading = g["title_zh"] if zh else g["title_en"]
        sections.append(f"## {heading} {{#group-{g['index']}}}")
        sections.append("")
        if zh:
            sections.append("| 命令 | 入口与说明 |")
        else:
            sections.append("| Command | Routes and summary |")
        sections.append("|---|---|")
        for cmd in g["commands"]:
            name = command_name(cmd)
            subs = manifest["sub_cmds"].get(name, [])
            short = format_command_short(cmd, zh)
            sub_bits = []
            for s in subs:
                s_use = s.get("use") or s["path"].split()[-1]
                s_prefix = " ".join(s["path"].split()[1:-1])
                sub_bits.append(f"`{s_prefix} {s_use}`")
            detail = f"{'; '.join(sub_bits)} — {short}" if sub_bits else short
            sections.append(f'| [`{name}`]({{{{< relref "/docs/reference/{name}" >}}}}) | {detail} |')
        sections.append("")
    return "\n".join(sections).rstrip()


def render_cli_reference(manifest: dict, zh: bool) -> str:
    total = len(manifest["top_order"])
    group_count = len(manifest["groups"])
    if zh:
        lines = [
            "---",
            'title: "命令与参数速查"',
            'linkTitle: "命令参数速查"',
            f'description: "由 Cobra 命令注册表自动生成的 kbdiag 全量 {total} 个命令、子命令与参数参考。"',
            "weight: 45",
            "---",
            "",
            f"> 本页由 `cli-manifest.json` 自动生成，覆盖全部 **{total}** 个规范顶层命令（{group_count} 组）、全部可见子命令及参数；请勿手工修改。",
            "",
            "## 全局参数",
            "",
            "所有命令均继承以下全局连接与控制参数（优先级：命令行参数 > `KINGBASE_*` > `PG*` > 默认值；所有命令均提供 `--help`，`--version` 仅限根命令 `kbdiag --version`）：",
            "",
            "| 参数 | 短参数 | 默认值 | 说明 |",
            "|---|---|---|---|",
        ]
    else:
        lines = [
            "---",
            'title: "CLI reference"',
            'linkTitle: "CLI reference"',
            f'description: "Auto-generated command, subcommand, and flag reference for all {total} canonical kbdiag commands."',
            "weight: 45",
            "---",
            "",
            f"> Auto-generated from `cli-manifest.json` covering all **{total}** canonical top-level commands ({group_count} groups), visible subcommands, and flags. Do not edit manually.",
            "",
            "## Global flags",
            "",
            "All commands inherit these connection and budget flags (precedence: explicit CLI flag > `KINGBASE_*` > `PG*` > default; `--help` is available on all commands, while `--version` is root-only via `kbdiag --version`):",
            "",
            "| Flag | Short | Default | Description |",
            "|---|---|---|---|",
        ]

    for gf in manifest["global_flags"]:
        flag_str = f"`--{gf['name']}`"
        short_str = f"`-{gf['shorthand']}`" if gf.get("shorthand") else "—"
        default_str = f"`{gf['default']}`" if gf.get("default") else "—"
        usage = format_global_flag_usage(gf, zh)
        lines.append(f"| {flag_str} | {short_str} | {default_str} | {usage} |")
    lines.append("")

    for g in manifest["groups"]:
        gtitle = g["title_zh"] if zh else g["title_en"]
        lines.append(f"## {gtitle} {{#group-{g['index']}}}")
        lines.append("")
        for cmd in g["commands"]:
            name = command_name(cmd)
            subs = manifest["sub_cmds"].get(name, [])
            use = cmd.get("use") or name
            short = format_command_short(cmd, zh)
            aliases = cmd.get("aliases") or []
            alias_note = ""
            if aliases:
                alias_note = (
                    f"（别名：`{', '.join(aliases)}`）"
                    if zh
                    else f" (aliases: `{', '.join(aliases)}`)"
                )
            lines.append(f"### `{name}`{alias_note}")
            lines.append("")
            card_link = f'[`{name}`]({{{{< relref "/docs/reference/{name}" >}}}})'
            if zh:
                lines.append(f"- 用法：`kbdiag {use}` · 实战卡：{card_link}")
                lines.append(f"- 说明：{short}")
            else:
                lines.append(f"- Usage: `kbdiag {use}` · Field guide: {card_link}")
                lines.append(f"- Summary: {short}")

            if subs:
                lines.append("")
                if zh:
                    lines.append("| 路径 | 别名 | 说明 |")
                else:
                    lines.append("| Route | Aliases | Summary |")
                lines.append("|---|---|---|")
                for sub in subs:
                    sub_use = sub.get("use") or sub["path"].split()[-1]
                    sub_prefix = " ".join(sub["path"].split()[:-1])
                    sub_aliases = f"`{', '.join(sub['aliases'])}`" if sub.get("aliases") else "—"
                    sub_short = format_command_short(sub, zh)
                    lines.append(f"| `{sub_prefix} {sub_use}` | {sub_aliases} | {sub_short} |")

            flag_rows: list[tuple[str, dict]] = []
            for lf in cmd.get("local_flags") or []:
                flag_rows.append((cmd["path"], lf))
            for sub in subs:
                for lf in sub.get("local_flags") or []:
                    flag_rows.append((sub["path"], lf))

            if flag_rows:
                lines.append("")
                if zh:
                    lines.append("| 作用域路径 | 本地参数 | 默认值 | 说明 |")
                else:
                    lines.append("| Command path | Local flag | Default | Description |")
                lines.append("|---|---|---|---|")
                for fpath, lf in flag_rows:
                    fdefault = format_local_flag_default(lf)
                    fusage = format_local_flag_usage(fpath, lf, zh)
                    lines.append(f"| `{fpath}` | `--{lf['name']}` | {fdefault} | {fusage} |")
            lines.append("")

    return "\n".join(lines).rstrip() + "\n"


def render_home_yaml(existing_text: str, manifest: dict, zh: bool) -> str:
    data = json.loads(existing_text)
    total = len(manifest["top_order"])
    group_count = len(manifest["groups"])
    if zh:
        data["hero"]["lead"] = f"{total} 个规范命令按排障顺序分为 {group_count} 组：给结论、给证据、给下一步。"
        data["cards"]["title"] = f"{total} 个命令，{group_count} 组入口"
    else:
        data["hero"]["lead"] = (
            f"{total} canonical commands in {group_count} troubleshooting groups: verdict, evidence, and next step."
        )
        data["cards"]["title"] = f"{total} commands, {group_count} groups"

    notes = GROUP_NOTE_ZH if zh else GROUP_NOTE_EN
    items = []
    for g in manifest["groups"]:
        cmds = ", ".join(command_name(c) for c in g["commands"])
        note = notes.get(g["id"], "")
        desc = f"{cmds} — {note}" if note else cmds
        items.append(
            {
                "title": g["title_zh"] if zh else g["title_en"],
                "desc": desc,
                "url": f"docs/reference/#group-{g['index']}",
                "icon": GROUP_ICONS.get(g["id"], "fa-solid fa-terminal"),
            }
        )
    data["cards"]["items"] = items
    return json.dumps(data, indent=2, ensure_ascii=False) + "\n"


def replace_marker_block(text: str, marker: str, replacement: str, path: Path) -> str:
    start_tag = f"<!-- GENERATED:{marker}:START -->"
    end_tag = f"<!-- GENERATED:{marker}:END -->"
    pattern = re.compile(
        re.escape(start_tag) + r"\n.*?\n" + re.escape(end_tag),
        re.DOTALL,
    )
    if not pattern.search(text):
        raise ValueError(f"{path}: missing marker block {start_tag} ... {end_tag}")
    new_block = f"{start_tag}\n{replacement}\n{end_tag}"
    return pattern.sub(lambda _: new_block, text, count=1)


def apply_or_check(targets: list[tuple[Path, str]], write: bool) -> int:
    diffs: list[str] = []
    for path, expected in targets:
        current = path.read_text(encoding="utf-8") if path.exists() else ""
        if current == expected:
            continue
        if write:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(expected, encoding="utf-8")
            print(f"updated {path}")
        else:
            diff = "".join(
                difflib.unified_diff(
                    current.splitlines(keepends=True),
                    expected.splitlines(keepends=True),
                    fromfile=f"{path} (actual)",
                    tofile=f"{path} (expected)",
                )
            )
            diffs.append(diff or f"{path}: content mismatch")
    if diffs:
        for d in diffs:
            sys.stderr.write(d)
            if not d.endswith("\n"):
                sys.stderr.write("\n")
        return 1
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", type=Path, default=DEFAULT_MANIFEST)
    parser.add_argument("--readme", type=Path, default=DEFAULT_README)
    parser.add_argument("--readme-zh", type=Path, default=DEFAULT_README_ZH)
    parser.add_argument("--docs-repo", type=Path, default=DEFAULT_DOCS_REPO)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true", help="Write generated blocks/files")
    mode.add_argument("--check", action="store_true", help="Verify parity without editing")
    mode.add_argument("--check-main", action="store_true", help="Verify main-repo README parity only")
    args = parser.parse_args()

    manifest = load_manifest(args.manifest)

    readme_text = args.readme.read_text(encoding="utf-8")
    readme_text = replace_marker_block(readme_text, "CLI-COMMANDS-EN", render_readme_table(manifest, zh=False), args.readme)

    readme_zh_text = args.readme_zh.read_text(encoding="utf-8")
    readme_zh_text = replace_marker_block(readme_zh_text, "CLI-COMMANDS-ZH", render_readme_table(manifest, zh=True), args.readme_zh)

    targets: list[tuple[Path, str]] = [
        (args.readme, readme_text),
        (args.readme_zh, readme_zh_text),
    ]

    if args.docs_repo is not None and not args.check_main:
        docs_root = args.docs_repo
        targets.append((docs_root / "content" / "docs" / "cli-reference.md", render_cli_reference(manifest, zh=False)))
        targets.append((docs_root / "content" / "docs" / "cli-reference.zh.md", render_cli_reference(manifest, zh=True)))

        for rel, marker, zh in [
            ("content/docs/reference/_index.md", "CLI-GROUPS-EN", False),
            ("content/docs/reference/_index.zh.md", "CLI-GROUPS-ZH", True),
            ("content/docs/features/_index.md", "CLI-GROUPS-EN", False),
            ("content/docs/features/_index.zh.md", "CLI-GROUPS-ZH", True),
        ]:
            fpath = docs_root / rel
            updated = replace_marker_block(
                fpath.read_text(encoding="utf-8"),
                marker,
                render_groups_overview(manifest, zh=zh),
                fpath,
            )
            targets.append((fpath, updated))

        for rel, zh in [("data/home/en.yaml", False), ("data/home/zh.yaml", True)]:
            fpath = docs_root / rel
            targets.append((fpath, render_home_yaml(fpath.read_text(encoding="utf-8"), manifest, zh=zh)))

    return apply_or_check(targets, write=args.write)


if __name__ == "__main__":
    raise SystemExit(main())
