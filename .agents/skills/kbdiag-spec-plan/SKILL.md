---
name: kbdiag-spec-plan
description: >-
  Specifying and planning workflow tailored for the kbdiag Go CLI repository.
  Use in this repo when clarifying ambiguous requirements, scoping a multi-module
  feature, writing a delta spec or implementation plan, or checking whether docs
  drifted from code. Routes only to docs/PRD.md, docs/PLAN.md, and docs/engineering.md;
  never creates SPEC.md, tasks/, docs/adr/, docs/decisions/, or docs/agents/.
---

# kbdiag Spec & Plan Workflow

Tailored specification, clarification, and task-breakdown workflow for `kbdiag` (KingbaseES V8R6 + V9 read-only diagnostic Go CLI).

> **Precedence**: `AGENTS.md` hard rules, user approval gates, and CI workflows (`ci.yml`, `pr-gate.yml`, `release.yml`) always override this skill. If any guidance here appears to conflict with CI or `AGENTS.md`, report the conflict instead of relaxing constraints.

## When to Use

- Requirements for a `kbdiag` feature, probe, rule, CLI command, or contract change are ambiguous or incomplete.
- A change spans multiple packages (`internal/conn`, `internal/probe`, `internal/rule`, `internal/report`, `cmd/kbdiag`) or updates `site/`.
- Updating `docs/PRD.md` or the single active plan `docs/PLAN.md`.
- Checking whether `docs/` or `README.md` prose has drifted behind Go/SQL code.

**When NOT to use:** Single-file bug fixes with clear specs (use `kbdiag-tdd` or `kbdiag-debugging`). Do **not** run global `brainstorming` alongside this skill on the same turn — use Mode A below instead.

---

## Live-Document & CI Boundaries (Hard Constraints)

1. **Doc hygiene (`ci.yml`)**: `docs/` MUST contain **only** the 4 canonical files:
   `docs/PLAN.md`, `docs/PRD.md`, `docs/engineering.md`, `docs/queries.md`.
   - **NEVER create** `SPEC.md`, `SPEC-*.md`, `spec/`, `tasks/`, `docs/adr/`, `docs/decisions/`, `docs/agents/`, or `GLOSSARY.md`.
   - Write active phase tasks and acceptance gates ONLY into `docs/PLAN.md` (there is only **one** active plan).
   - Write product/CLI/output contracts ONLY into `docs/PRD.md`.
   - Record query catalog changes ONLY in `docs/queries.md`, architecture/testing rules in `docs/engineering.md`, and session handoffs/archived plan summaries in `docs/chronicle/YYYY-MM-DD.md`.
2. **Generated README blocks**: Never hand-edit auto-generated CLI reference blocks in `README.md`; regenerate via `scripts/sync-cli-docs.py` (checked by CI `--check-main`).
3. **Output-First & User Gates**: Preserve `kbdiag`'s Output-First 4-state contract samples (e.g., `OK`, `WARN`, `FAIL`, `UNKNOWN` / `not_applicable` / `redacted`) and respect all user approval gates before entering implementation.
4. **Docs site coordination**: Flag whether `site/` requires synced updates; remember `scripts/release_check.py` enforces single-source manifest parity and `docs/chronicle/` entries on release tags.

---

## Mode A: Optional Design-Tree Clarification (from `grilling`)

Use when architectural boundaries, UX/CLI flags, failure verdicts, or KES V8/V9 trade-offs have open design branches:

1. **Explore facts first**: Read `AGENTS.md`, `docs/PRD.md`, `docs/PLAN.md`, and the relevant Go/SQL files yourself before asking the user. Do **not** spawn subagents just for trivial lookups, and do **not** ask the user for repo facts you can read.
2. **Work the design tree frontier in rounds**:
   - Group only currently unblocked decisions (`Q1`, `Q2`, ...) into one concise round.
   - Give a recommended default answer (`-> <recommended>`) so "yes" settles it.
   - Skip trivial or obvious branches; stop once the load-bearing decisions are settled.
3. Wait for user confirmation on those decisions before locking the spec or coding.

---

## Mode B: Specify (`spec-driven-development` adapted)

### Step 0: Scope Check (Only for multi-capability work)

If a request spans multiple independent capabilities (e.g., a new probe family + new report renderer + new matrix case), draft a brief **Capability Map** table directly in chat (or `docs/PLAN.md`) showing `Module / Package | Responsibility | Depends on` and check package boundaries (`internal/rule` MUST remain pure — never import `internal/conn`, `internal/probe`, or DB drivers).

### Step 1: Surface Assumptions & Draft Spec / Delta

1. List explicit **ASSUMPTIONS I'M MAKING** (KES V8/V9 behavior, oracle vs pg mode, primary vs standby, `--limit` vs collection budget, backward JSON compatibility, Nagios exit codes).
2. Reframe vague goals ("make probes faster", "improve JSON output") into concrete, testable conditions (`--total-timeout`, `lock_timeout=500ms`, exact JSON keys/probe_ids/finding.ids, Output-First 4-state samples).
3. For v2 evolution of existing features, write a **Delta Spec** section (Current Behavior -> New Behavior -> What Must NOT Change -> KES V8/V9 Constraints -> Out of Scope / Deferred) inside `docs/PLAN.md` (or update `docs/PRD.md` after approval).
4. **STOP-FOR-APPROVAL GATE**: Present the spec summary + open questions and **end the turn for user approval** before writing implementation code. Do **not** start coding in the same turn unless the user explicitly pre-authorized end-to-end execution.

---

## Mode C: Plan & Task Breakdown (`planning-and-task-breakdown` adapted)

Operate strictly **read-only on source code** while planning:

1. **Protect active plans**: Before editing `docs/PLAN.md`, inspect existing unchecked items.
   - Revising the same initiative -> update in place.
   - Starting unrelated work while unchecked tasks exist -> **stop and ask the user** whether to finish, defer, or archive the prior plan summary into `docs/chronicle/YYYY-MM-DD.md`.
2. **Vertical tracer-bullet slices**: Slice end-to-end (`probe SQL -> parser/facts -> pure rule verdict -> text/json/html output + golden/contract test`), rather than horizontal all-SQL-then-all-rules batches.
3. **Wide-refactor exception (`expand–contract`)**: Only when a mechanical cross-package change has large blast radius (e.g., renaming a contract field or shared probe interface), sequence it as:
   - **Expand**: introduce new shape alongside the old so `go test ./...` stays green;
   - **Migrate**: switch callers in small per-package PRs (remember `pr_gate.py` warns above 20 substantive files / 800 lines);
   - **Contract**: delete the old form once zero callers remain.
4. **Task sizing & checkpoints**:
   - Target XS/S/M tasks (1–5 files per task; split L/XL tasks).
   - Every task must specify **Acceptance criteria**, **Verification command** (e.g., `go test -race ./internal/rule/...`, `go vet ./...`, `barn` matrix scope, or explicit `NOT RUN` condition), and **Rollback/Risk**.
   - Place verification checkpoints every 2–3 tasks and define PR task card expectations (`## 验收标准`, `## 用户批准`, `## 影响清单`, `## 验证证据`, `## NOT RUN 项`, `## 风险与回滚`, plus `### Golden 变更原因摘要` if touching `*.txt.golden` or `contract-baseline.json`).

---

## Mode D: Documentation Drift Check (from `documentation-and-adrs`)

When verifying whether docs (`docs/PRD.md`, `docs/queries.md`, `docs/engineering.md`, `README.md`) still match code, decide from git history — not prose confidence:

```bash
code=$(git log -1 --format=%H -- <code-path>)
doc=$(git log -1 --format=%H -- <doc-path>)
shallow=$(git rev-parse --git-path shallow)
if [ -z "$code" ] || [ -z "$doc" ]; then
  echo "can't tell: missing history for path"
elif [ -f "$shallow" ] && grep -qx -e "$code" -e "$doc" "$shallow"; then
  echo "can't tell: shallow clone boundary hit (fetch --unshallow first)"
elif [ "$code" = "$doc" ]; then
  echo "current: changed together"
elif git merge-base --is-ancestor "$doc" "$code"; then
  echo "stale: code changed after doc"
elif git merge-base --is-ancestor "$code" "$doc"; then
  echo "current: doc changed after code"
else
  echo "can't tell: divergent history"
fi
```

Never report `"can't tell"` as `"current"`.

---

## Verification Before Leaving Planning

- [ ] No files created outside canonical paths (`docs/PRD.md`, `docs/PLAN.md`, `docs/engineering.md`, `docs/queries.md`, `docs/chronicle/`, `site/`).
- [ ] Unchecked items in any pre-existing `docs/PLAN.md` were respected or archived with user consent.
- [ ] Every task has testable acceptance criteria, verification commands, and XS–M scope (`<=5` files).
- [ ] User reviewed and approved the spec/plan before implementation starts.
