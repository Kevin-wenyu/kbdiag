#!/usr/bin/env python3
"""Run the MECE command matrix (e2e/matrix/cases.json) locally and across V8/V9 barn nodes."""

import argparse
import datetime
import hashlib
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
    return subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, universal_newlines=True, **kw)


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(65536), b""):
            h.update(chunk)
    return h.hexdigest()


def barn_bash(node, script):
    p = sh(["barn", "exec", node, "--", "sudo", "-iu", "kingbase", "bash", "-s"], input=script)
    if p.returncode != 0:
        raise RuntimeError(f"barn exec {node} failed ({p.returncode}): {p.stderr}\n{p.stdout}")
    return p.stdout


def ensure_remote_binary(node, local_bin, local_sha):
    current = barn_bash(node, "sha256sum /home/kingbase/kbdiag 2>/dev/null | awk '{print $1}' || true").strip()
    if current == local_sha:
        return False
    with open(local_bin, "rb") as f:
        p = subprocess.run(
            ["barn", "exec", node, "--", "sh", "-c", "cat > /tmp/kbdiag-matrix-new"],
            stdin=f,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )
    if p.returncode != 0:
        raise RuntimeError(f"upload kbdiag to {node} failed: {p.stderr.decode(errors='replace')}")
    verified = barn_bash(
        node,
        "set -e; install -m 0755 /tmp/kbdiag-matrix-new /home/kingbase/kbdiag; sha256sum /home/kingbase/kbdiag | awk '{print $1}'",
    ).strip()
    sh(["barn", "exec", node, "--", "rm", "-f", "/tmp/kbdiag-matrix-new"])
    if verified != local_sha:
        raise RuntimeError(f"binary sha256 mismatch on {node}: got {verified}, want {local_sha}")
    return True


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
    missing = [k for k in ("WAIT_PID", "BLOCKER_PID", "SLOT_XMIN", "TOP_QUERYID") if not tokens.get(k)]
    if missing:
        raise RuntimeError(f"{primary_node}: missing required live lab tokens {missing} (got {tokens})")
    return tokens


def build_argv(case, tokens, is_host=False):
    cmd_toks = case["command_path"].split()[1:]
    raw_args = []
    for a in case["args"]:
        for k, v in tokens.items():
            a = a.replace("{{" + k + "}}", v)
        raw_args.append(a)

    if is_host:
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

    return cmd_toks + conn_flags + raw_args, env


def check_result(case, argv, rc, stdout, stderr, html_check=None, timed_out=False):
    failures = []
    if timed_out:
        failures.append("timeout")
        return failures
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
    if html_check is not None and not html_check.get("ok"):
        failures.append(f"html check failed: {html_check.get('error', 'unknown')}")
    return failures


def run_remote_batch_clean(node, batch_cases, tokens):
    import base64

    payload = []
    for c in batch_cases:
        argv, env = build_argv(c, tokens, is_host=False)
        payload.append({"id": c["id"], "argv": argv, "env": env, "timeout_s": c.get("timeout_s", 35)})
    b64 = base64.b64encode(json.dumps(payload).encode()).decode()
    script = f"""cat <<'PYEOF' | python3
import base64, json, os, stat, subprocess
items = json.loads(base64.b64decode("{b64}").decode())
out = []
html_path = "/tmp/kbdiag-matrix-check.html"
for it in items:
    is_html = any(a.startswith("--html=") for a in it["argv"])
    if is_html and os.path.exists(html_path):
        os.remove(html_path)
    env = os.environ.copy()
    env.update(it["env"])
    html_check = None
    try:
        p = subprocess.run(["./kbdiag"] + it["argv"], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE, universal_newlines=True, env=env, timeout=it.get("timeout_s", 35))
        rc, out_s, err_s, timed_out = p.returncode, p.stdout, p.stderr, False
    except subprocess.TimeoutExpired as exc:
        rc, out_s, err_s, timed_out = -1, (exc.stdout or ""), (exc.stderr or ""), True
    if is_html:
        if not os.path.exists(html_path):
            html_check = {{"ok": False, "error": "html file not created"}}
        else:
            mode = stat.S_IMODE(os.stat(html_path).st_mode)
            content = open(html_path, "r", encoding="utf-8", errors="replace").read()
            os.remove(html_path)
            if mode != 0o600:
                html_check = {{"ok": False, "error": f"mode={{oct(mode)}}, want 0o600"}}
            elif "<title>kbdiag check report</title>" not in content or "Content-Security-Policy" not in content:
                html_check = {{"ok": False, "error": "missing title or CSP header"}}
            else:
                html_check = {{"ok": True}}
    out.append({{"id": it["id"], "argv": it["argv"], "rc": rc, "stdout": out_s, "stderr": err_s, "timed_out": timed_out, "html_check": html_check}})
print(json.dumps(out))
PYEOF"""
    return json.loads(barn_bash(node, script))


def git_provenance():
    rev = sh(["git", "rev-parse", "HEAD"], cwd=str(ROOT)).stdout.strip() or "unknown"
    dirty = sh(["git", "status", "--porcelain"], cwd=str(ROOT)).stdout.strip()
    return rev, bool(dirty)


def inspect_node_info(node):
    try:
        out = barn_bash(
            node,
            "uname -m; ksql 'host=/tmp port=54321 dbname=test user=system' -Atc "
            "\"select split_part(version(), ' on ', 1), case when sys_is_in_recovery() then 'standby' else 'primary' end\" 2>/dev/null || echo 'unknown|unknown'",
        ).strip().splitlines()
        arch = out[0].strip() if len(out) >= 1 else "unknown"
        db_line = out[1].strip() if len(out) >= 2 else "unknown|unknown"
        ver, role = (db_line.split("|", 1) + ["unknown"])[:2]
        return {"arch": arch, "version": ver, "role": role}
    except Exception as exc:
        return {"arch": "unknown", "version": f"error: {exc}", "role": "unknown"}


def verify_completeness(cases, results):
    expected = set()
    for c in cases:
        if c["target_role"] == "host":
            expected.add(("host", c["id"]))
        elif c["target_role"] == "primary":
            for label, _, _, _ in CLUSTERS:
                expected.add((f"{label}-primary", c["id"]))
        elif c["target_role"] == "standby":
            for label, _, _, _ in CLUSTERS:
                expected.add((f"{label}-standby", c["id"]))

    seen = {}
    duplicates = []
    for r in results:
        key = (r[0], r[1]["id"])
        if key in seen:
            duplicates.append(key)
        seen[key] = r
    missing = sorted(expected - set(seen))
    unexpected = sorted(set(seen) - expected)
    return missing, duplicates, unexpected


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("legacy_out", nargs="?", help="Optional positional report path (backward-compatible)")
    parser.add_argument("--out", type=Path, default=None, help="Output report Markdown path")
    parser.add_argument("--binary", type=Path, default=None, help="Prebuilt linux/arm64 binary (e.g. Draft Release artifact) to deploy and test")
    parser.add_argument("--expected-sha256", default="", help="Required full 64-char SHA-256 for --binary")
    args = parser.parse_args()

    cases = json.loads(CASES_PATH.read_text())
    report_path = args.out or (Path(args.legacy_out) if args.legacy_out else DEFAULT_REPORT)

    git_sha, is_dirty = git_provenance()
    git_display = f"{git_sha} (dirty)" if is_dirty else git_sha
    cases_sha = sha256_file(CASES_PATH)
    host_bin = "/tmp/kbdiag-matrix-host"
    temp_arm64 = "/tmp/kbdiag-matrix-arm64"
    arm64_bin = str(args.binary) if args.binary else temp_arm64

    b = sh(["go", "build", "-o", host_bin, "./cmd/kbdiag"], cwd=str(ROOT))
    if b.returncode != 0:
        print("Build host binary failed:", b.stderr, file=sys.stderr)
        return 1

    if args.binary is not None:
        if not args.binary.is_file():
            print(f"--binary not found: {args.binary}", file=sys.stderr)
            return 1
        arm64_sha = sha256_file(args.binary)
        if args.expected_sha256 and arm64_sha != args.expected_sha256.lower():
            print(f"Prebuilt --binary sha256 mismatch: got {arm64_sha}, want {args.expected_sha256}", file=sys.stderr)
            return 1
    else:
        env_arm64 = os.environ.copy()
        env_arm64.update({"GOOS": "linux", "GOARCH": "arm64", "CGO_ENABLED": "0"})
        b_arm = sh(["go", "build", "-trimpath", "-ldflags", f"-s -w -X main.version={git_sha[:7]}", "-o", arm64_bin, "./cmd/kbdiag"], cwd=str(ROOT), env=env_arm64)
        if b_arm.returncode != 0:
            print("Build arm64 binary failed:", b_arm.stderr, file=sys.stderr)
            return 1
        arm64_sha = sha256_file(arm64_bin)

    results = []
    node_meta = {}
    run_error = None
    t0 = time.monotonic()

    try:
        host_cases = [c for c in cases if c["target_role"] == "host"]
        for c in host_cases:
            argv, env_over = build_argv(c, {}, is_host=True)
            env = os.environ.copy()
            env.update(env_over)
            try:
                p = sh([host_bin] + argv, stdin=subprocess.DEVNULL, env=env, timeout=15)
                fails = check_result(c, argv, p.returncode, p.stdout, p.stderr)
                results.append(("host", c, argv, p.returncode, fails, p.stdout, p.stderr))
            except subprocess.TimeoutExpired as exc:
                fails = check_result(c, argv, -1, exc.stdout or "", exc.stderr or "", timed_out=True)
                results.append(("host", c, argv, -1, fails, exc.stdout or "", exc.stderr or ""))

        for label, primary, standby, standby_ip in CLUSTERS:
            for node in (primary, standby):
                deployed = ensure_remote_binary(node, arm64_bin, arm64_sha)
                if deployed:
                    print(f"[{node}] deployed updated arm64 kbdiag (sha256={arm64_sha[:12]})")
                node_meta[node] = inspect_node_info(node)
            ensure_lab_running(primary, standby_ip)
            tokens = resolve_tokens(primary)
            print(f"[{label}] lab active; tokens={tokens}")
            p_cases = [c for c in cases if c["target_role"] == "primary"]
            s_cases = [c for c in cases if c["target_role"] == "standby"]

            for target_label, node, sub in [(f"{label}-primary", primary, p_cases), (f"{label}-standby", standby, s_cases)]:
                by_id = {c["id"]: c for c in sub}
                for row in run_remote_batch_clean(node, sub, tokens):
                    c = by_id[row["id"]]
                    fails = check_result(c, row["argv"], row["rc"], row["stdout"], row["stderr"], html_check=row.get("html_check"), timed_out=row.get("timed_out", False))
                    results.append((target_label, c, row["argv"], row["rc"], fails, row["stdout"], row["stderr"]))
    except Exception as exc:
        run_error = str(exc)
    finally:
        for tmp in (host_bin, temp_arm64):
            if os.path.exists(tmp):
                os.remove(tmp)

        elapsed = time.monotonic() - t0
        missing, duplicates, unexpected = verify_completeness(cases, results)
        passed = [r for r in results if not r[4]]
        failed = [r for r in results if r[4]]
        ts = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")

        lines = [
            f"# kbdiag MECE Full Regression Report ({elapsed:.1f}s)",
            "",
            f"- Generated at (UTC): `{ts}`",
            f"- Git revision: `{git_display}`",
            f"- Remote binary (`linux/arm64` SHA-256): `{arm64_sha}`",
            f"- Cases fingerprint (`cases.json` SHA-256): `{cases_sha}`",
            f"- Total executions: **{len(results)}** (host={len([r for r in results if r[0]=='host'])}, v8={len([r for r in results if r[0].startswith('v8')])}, v9={len([r for r in results if r[0].startswith('v9')])})",
            f"- Passed: **{len(passed)}**",
            f"- Failed: **{len(failed)}**",
            f"- Missing expected pairs: **{len(missing)}** | Duplicates: **{len(duplicates)}** | Unexpected: **{len(unexpected)}**",
            "",
        ]
        if run_error:
            lines.extend(["## Runner Error", "", f"```text\n{run_error}\n```", ""])

        if node_meta:
            lines.extend(["## Environment Matrix", "", "| Node | Role | Arch | KES Version |", "|---|---|---|---|"])
            for n in sorted(node_meta):
                m = node_meta[n]
                lines.append(f"| `{n}` | `{m['role']}` | `{m['arch']}` | `{m['version']}` |")
            lines.append("")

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
        lines.extend(["## Target Summary", "", "| Target | Passed | Failed |", "|---|---|---|"])
        for t, (ok_n, fail_n) in summary_targets.items():
            lines.append(f"| `{t}` | {ok_n} | {fail_n} |")
        lines.append("")

        lines.extend(["## Case Execution Detail", "", "| Target | Case ID | Command | Expected Exits | Actual Exit | Status |", "|---|---|---|---|---|---|"])
        for target, c, argv, rc, fails, _, _ in results:
            cmd_str = f"`kbdiag {' '.join(argv)}`" if argv else "`kbdiag`"
            status = "PASS" if not fails else "FAIL"
            lines.append(f"| `{target}` | `{c['id']}` | {cmd_str} | `{c['expected_exits']}` | `{rc}` | {status} |")
        lines.append("")

        lines.extend([
            "## NOT RUN",
            "",
            "- `linux/amd64` binary runtime execution (the 4 `barn` VMs are `aarch64` / `linux/arm64` only; `amd64` is verified via `GOOS=linux GOARCH=amd64 go vet` and unit tests).",
            "- Destructive cluster stop-line branches (`space.disk_full` real disk exhaustion, `freeze` 2^31 XID wraparound stop line) remain `L1/L2_only` per `docs/PLAN.md` safety rules.",
        ])
        for target, cid in missing:
            lines.append(f"- Missing expected matrix execution: `{target}` / `{cid}`")
        lines.append("")

        report_path.parent.mkdir(parents=True, exist_ok=True)
        report_path.write_text("\n".join(lines) + "\n")

    print(f"Executed {len(results)} cases in {elapsed:.1f}s (git={git_display}, sha256={arm64_sha[:12]}): passed={len(passed)}, failed={len(failed)}, missing={len(missing)}")
    for t, (ok_n, fail_n) in summary_targets.items():
        print(f"  {t:12s}: passed={ok_n} failed={fail_n}")
    if run_error or failed or missing or duplicates or unexpected:
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
