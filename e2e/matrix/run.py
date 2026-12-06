#!/usr/bin/env python3
"""Run the MECE command matrix (e2e/matrix/cases.json) locally and across V8/V9 barn nodes."""

import json
import os
import shlex
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CASES_PATH = ROOT / "e2e" / "matrix" / "cases.json"
DEFAULT_REPORT = ROOT / "e2e" / "matrix" / "last-report.md"

CLUSTERS = [
    ("v8", "kes8-node1", "kes8-node2", "10.10.10.12"),
    ("v9", "kes9-node1", "kes9-node2", "10.10.10.22"),
]


def sh(cmd, **kw):
    return subprocess.run(cmd, text=True, capture_output=True, **kw)


def barn_bash(node, script):
    p = sh(["barn", "exec", node, "--", "sudo", "-iu", "kingbase", "bash", "-s"], input=script)
    if p.returncode != 0:
        raise RuntimeError(f"barn exec {node} failed ({p.returncode}): {p.stderr}\n{p.stdout}")
    return p.stdout


def ensure_lab_running(primary_node, standby_ip):
    out = barn_bash(
        primary_node,
        f"""set -e
SLOT_OK=$(ksql "host=/tmp port=54321 dbname=test user=system" -Atc "SELECT count(*) FROM sys_replication_slots WHERE slot_name='kbdiag_lab_standby_slot';" 2>/dev/null || echo 0)
if ! pgrep -f 'kbdiag-lab run' >/dev/null 2>&1 || [ "$SLOT_OK" != "1" ]; then
  pkill -f 'kbdiag-lab run' >/dev/null 2>&1 || true
  sleep 1
  setsid ./kbdiag-lab run --mode=incident --standby-host={shlex.quote(standby_ip)} --duration=30m </dev/null >/tmp/kbdiag-lab.log 2>&1 &
  sleep 14
fi
./kbdiag-lab status
""",
    )
    return out.strip()


def resolve_tokens(primary_node):
    script = r"""
set -u
WAIT_PID=$(ksql "host=/tmp port=54321 dbname=kbdiag_lab_shop user=system" -Atc "SELECT pid FROM sys_locks WHERE NOT granted ORDER BY pid LIMIT 1;")
BLOCKER_PID=$(ksql "host=/tmp port=54321 dbname=kbdiag_lab_shop user=system" -Atc "SELECT b FROM sys_locks l, unnest(sys_blocking_pids(l.pid)) b JOIN sys_stat_activity a ON a.pid = b WHERE NOT l.granted AND b > 0 AND a.usename IS DISTINCT FROM 'kbdiag_lab_order' LIMIT 1;")
if [ -z "$BLOCKER_PID" ]; then
  BLOCKER_PID=$(ksql "host=/tmp port=54321 dbname=kbdiag_lab_shop user=system" -Atc "SELECT pid FROM sys_stat_activity WHERE pid <> sys_backend_pid() AND usename IS NOT NULL AND usename <> 'kbdiag_lab_order' ORDER BY (usename = 'system') DESC, pid LIMIT 1;")
fi
SLOT_XMIN=$(ksql "host=/tmp port=54321 dbname=kbdiag_lab_shop user=system" -Atc "SELECT xmin::text FROM sys_replication_slots WHERE xmin IS NOT NULL ORDER BY slot_name LIMIT 1;")
TOP_QUERYID=$(./kbdiag sql top --sql-db=kbdiag_lab_shop --limit=1 --json 2>/dev/null | python3 -c 'import json,sys; d=json.load(sys.stdin); rows=d["data"]["sql.top"]["rows"]; print(rows[0][0] if rows else "")' || true)
echo "WAIT_PID=$WAIT_PID"
echo "BLOCKER_PID=$BLOCKER_PID"
echo "SLOT_XMIN=$SLOT_XMIN"
echo "TOP_QUERYID=$TOP_QUERYID"
"""
    out = barn_bash(primary_node, script)
    tokens = {}
    for line in out.splitlines():
        if "=" in line:
            k, v = line.split("=", 1)
            tokens[k.strip()] = v.strip()
    return tokens


def build_argv(case, tokens, is_host=False):
    cmd_toks = case["command_path"].split()[1:]
    raw_args = []
    for a in case["args"]:
        for k, v in tokens.items():
            a = a.replace("{{" + k + "}}", v or "0")
        raw_args.append(a)

    if is_host:
        # Preserve explicit connection flags if given; default non-monitor host tests if needed.
        env = {}
        if case["db_user"] not in ("system", "none", ""):
            env["PGPASSWORD"] = "KbLab_T3st9"
        return cmd_toks + raw_args, env

    conn_flags = []
    env = {}
    has_host = any(a == "-h" or a.startswith("--host") for a in raw_args)
    has_user = any(a == "-U" or a.startswith("--user") for a in raw_args)
    has_db = any(a == "-d" or a.startswith("--dbname") for a in raw_args)

    if case["db_user"] not in ("system", "none", "") and not has_user:
        env["PGPASSWORD"] = "KbLab_T3st9"
        if not has_host:
            conn_flags.extend(["-h", "127.0.0.1"])
        conn_flags.extend(["-U", case["db_user"]])
    elif case["db_user"] == "system" and not has_user:
        conn_flags.extend(["-U", "system"])

    if case["db_name"] not in ("default", "") and not has_db:
        conn_flags.extend(["-d", case["db_name"]])

    # Global flags live before subcommands or anywhere; put conn_flags right before raw_args.
    return cmd_toks + conn_flags + raw_args, env


def check_result(case, argv, rc, stdout, stderr):
    failures = []
    if rc not in case["expected_exits"]:
        failures.append(f"exit={rc}, expected {case['expected_exits']}")
    combined = stdout + "\n" + stderr
    if "--json" in argv:
        try:
            json.loads(stdout)
        except Exception as e:
            failures.append(f"invalid --json stdout: {e}")
    for sub in case.get("assert_contains") or []:
        if sub not in combined:
            failures.append(f"missing substring {sub!r}")
    return failures


def run_remote_batch_clean(node, batch_cases, tokens):
    import base64

    payload = []
    for c in batch_cases:
        argv, env = build_argv(c, tokens, is_host=False)
        payload.append({"id": c["id"], "argv": argv, "env": env})
    b64 = base64.b64encode(json.dumps(payload).encode()).decode()
    script = f"""cat <<'PYEOF' | python3
import base64, json, os, subprocess
items = json.loads(base64.b64decode("{b64}").decode())
out = []
for it in items:
    env = os.environ.copy()
    env.update(it["env"])
    p = subprocess.run(["./kbdiag"] + it["argv"], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE, universal_newlines=True, env=env, timeout=35)
    out.append({{"id": it["id"], "argv": it["argv"], "rc": p.returncode, "stdout": p.stdout, "stderr": p.stderr}})
subprocess.run(["rm", "-f", "/tmp/kbdiag-matrix-check.html"], check=False)
print(json.dumps(out))
PYEOF"""
    return json.loads(barn_bash(node, script))


def main():
    cases = json.loads(CASES_PATH.read_text())
    report_path = Path(sys.argv[1]) if len(sys.argv) > 1 else DEFAULT_REPORT

    host_bin = "/tmp/kbdiag-matrix-host"
    b = sh(["go", "build", "-o", host_bin, "./cmd/kbdiag"], cwd=str(ROOT))
    if b.returncode != 0:
        print("Build host binary failed:", b.stderr, file=sys.stderr)
        return 1

    results = []
    t0 = time.monotonic()

    try:
        host_cases = [c for c in cases if c["target_role"] == "host"]
        for c in host_cases:
            argv, env_over = build_argv(c, {}, is_host=True)
            env = os.environ.copy()
            env.update(env_over)
            p = sh([host_bin] + argv, stdin=subprocess.DEVNULL, env=env, timeout=15)
            fails = check_result(c, argv, p.returncode, p.stdout, p.stderr)
            results.append(("host", c, argv, p.returncode, fails, p.stdout, p.stderr))

        for label, primary, standby, standby_ip in CLUSTERS:
            lab_state = ensure_lab_running(primary, standby_ip)
            tokens = resolve_tokens(primary)
            print(f"[{label}] lab active; tokens={tokens}")
            p_cases = [c for c in cases if c["target_role"] == "primary"]
            s_cases = [c for c in cases if c["target_role"] == "standby"]

            for target_label, node, sub in [(f"{label}-primary", primary, p_cases), (f"{label}-standby", standby, s_cases)]:
                by_id = {c["id"]: c for c in sub}
                for row in run_remote_batch_clean(node, sub, tokens):
                    c = by_id[row["id"]]
                    fails = check_result(c, row["argv"], row["rc"], row["stdout"], row["stderr"])
                    results.append((target_label, c, row["argv"], row["rc"], fails, row["stdout"], row["stderr"]))
    finally:
        if os.path.exists(host_bin):
            os.remove(host_bin)

    elapsed = time.monotonic() - t0
    passed = [r for r in results if not r[4]]
    failed = [r for r in results if r[4]]

    lines = [
        f"# kbdiag v2.1.0 MECE Full Regression Report ({elapsed:.1f}s)",
        "",
        f"- Total executions: **{len(results)}** (host={len([r for r in results if r[0]=='host'])}, v8={len([r for r in results if r[0].startswith('v8')])}, v9={len([r for r in results if r[0].startswith('v9')])})",
        f"- Passed: **{len(passed)}**",
        f"- Failed: **{len(failed)}**",
        "",
    ]
    if failed:
        lines.append("## Failures")
        lines.append("")
        for target, c, argv, rc, fails, out, err in failed:
            lines.append(f"### [{target}] `{c['id']}` (`{c['command_path']}`)")
            lines.append(f"- argv: `{argv}`")
            lines.append(f"- failure: `{'; '.join(fails)}` (got exit `{rc}`, expected `{c['expected_exits']}`)")
            snippet = (out + "\n" + err).strip()[:500]
            lines.append("```text\n" + snippet + "\n```")
            lines.append("")

    summary_targets = {}
    for r in results:
        t = r[0]
        summary_targets.setdefault(t, [0, 0])
        if r[4]:
            summary_targets[t][1] += 1
        else:
            summary_targets[t][0] += 1
    lines.append("## Target Summary")
    lines.append("")
    lines.append("| Target | Passed | Failed |")
    lines.append("|---|---|---|")
    for t, (ok_n, fail_n) in summary_targets.items():
        lines.append(f"| `{t}` | {ok_n} | {fail_n} |")

    report_path.write_text("\n".join(lines) + "\n")
    print(f"Executed {len(results)} cases in {elapsed:.1f}s: passed={len(passed)}, failed={len(failed)}")
    for t, (ok_n, fail_n) in summary_targets.items():
        print(f"  {t:12s}: passed={ok_n} failed={fail_n}")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
