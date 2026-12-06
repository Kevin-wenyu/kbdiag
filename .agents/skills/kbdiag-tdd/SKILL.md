---
name: kbdiag-tdd
description: >-
  Go and KingbaseES test-driven development workflow for kbdiag. Use in this
  repository when implementing new probes, rules, CLI flags, output renderers,
  or fixing bugs test-first. Enforces Red-Green-Refactor, non-tautological
  assertions, and alignment with docs/engineering.md L1-L6 testing tiers without
  mocking database drivers or adding extra seam-approval gates.
---

# kbdiag Test-Driven Development (Go + KES)

Red-Green-Refactor workflow adapted specifically for the `kbdiag` Go codebase and `docs/engineering.md` L1–L6 testing pyramid.

> **Precedence**: `AGENTS.md`, `docs/engineering.md`, `docs/PLAN.md`, and CI (`ci.yml`, `pr-gate.yml`) override this skill. Passing local Go tests never substitutes for KES V8/V9 `barn` matrix verification when database behavior changed.

## When to Use

- Adding or changing logic in `cmd/kbdiag`, `internal/conn`, `internal/facts`, `internal/probe`, `internal/rule`, `internal/report`, `internal/scenario`, `internal/units`, or Python CI/matrix scripts (`scripts/*.py`).
- Fixing a bug (always start with a failing regression test — Prove-It pattern).
- Updating CLI golden fixtures or output contracts (must explain rationale under PR template `### Golden 变更原因摘要`).

**When NOT to use:** Pure documentation updates, comment edits, or `.agents/` metadata edits with zero behavioral impact.

---

## Alignment with `kbdiag` L1–L6 Tiers (`docs/engineering.md`)

Respect the repository's established test boundaries instead of inventing extra bureaucracy:

- **Pre-established seams (L1–L5) need NO extra approval**: Existing package boundaries (`internal/rule` pure functions, `internal/probe` SQL templates/parsing, `internal/report` formatters, CLI command flags/exit codes) are already approved seams. **Only ask the user to confirm seams** when introducing a brand-new public interface or choosing between competing package boundaries.
- **L1 Unit / Pure Rules (`internal/rule`, `internal/units`, `scripts/test_*.py`)**: Fast, deterministic, zero DB/network I/O. Remember `internal/rule` is forbidden from importing `internal/conn`, `internal/probe`, or DB drivers (enforced by `cmd/kbdiag/guardrails_test.go`).
- **L2 Connection / Protocol (`internal/conn`)**: Test custom Unix socket (`/tmp/.s.KINGBASE.<port>`) dialing, `default_transaction_read_only = on`, `lock_timeout = 500ms`, error path rewriting, and cancellation budgets.
- **L3–L5 Real KES / Contract / Golden / `vm` (`e2e/`, `barn`)**:
  - **NEVER mock the database driver** to fake KES behavior (`docs/engineering.md`).
  - Independent `ksql` / SQL oracle checks against real KES V8R6 & V9 nodes on `barn` are **valid and required ground truth** for L3–L5 — never classify "checking real DB state independently" as an anti-pattern.
  - Keep unit vs VM (`-tags vm`) separation intact; note `barn` E2E as `NOT RUN` in the PR card if the remote 4-node cluster was not executed.

---

## Stack Commands

- **Focused Go test (during Red-Green loop)**:
  ```bash
  go test -race -count=1 -run <TestNameRegex> ./internal/<pkg>/...
  ```
- **Compile `vm` E2E tag (without running remote VM)**:
  ```bash
  go test -tags vm -c ./e2e -o /dev/null
  ```
- **Full local verification (at task end)**:
  ```bash
  go vet ./... && GOOS=linux GOARCH=amd64 go vet ./...
  go test -race -count=1 ./...
  python3 -m unittest discover -s scripts -p 'test_*.py'
  ```

After a clean run, do **not** re-run the exact same command on unchanged code.

---

## The Cycle: Red -> Green -> Refactor

Work in **vertical slices**: one behavior -> one failing test -> minimal code to pass -> clean up -> repeat. Do not write all tests up front for imagined behavior.

### 1. RED — Write a Failing Test First

- Confirm the test **actually fails** before implementing the fix/feature, for the expected reason (not a compile typo).
- **Prove-It Pattern (Bug Fixes)**: When a bug arrives, first write a minimal failing test reproducing the exact trigger (e.g., KES oracle-mode `""` treated as `NULL`, weird `interval` text format `+000000002 17:10:03.47`, standby `sys_current_wal_lsn()` error, V9 8-byte XID parsing, cross-DB `sys_locks.relation`). Confirm RED before touching production code.

### 2. GREEN — Minimal Implementation

- Write only enough code to make the failing test pass while upholding `AGENTS.md` red lines:
  - Read-only / zero-remediation guarantee (`cmd/kbdiag`, `internal/conn`, `internal/probe`).
  - `skipped` / `error` never silently reported as `OK`; role mismatch uses `not_applicable`; privilege gaps use `redacted[]`.
  - No `--debug` leakage of passwords, DSNs, bind args, or result rows.

### 3. REFACTOR — Clean Without Changing Behavior

- With green tests, remove duplication and clarify naming/structure while keeping `go test -race` green.
- Prefer real structs/fakes/fixtures over interaction mocks; use **DAMP** (self-contained, readable table-driven subtests in Go `t.Run(...)`) over over-DRY test helpers that obscure what is tested.

---

## Non-Tautological Assertion Rule (Anti-Patterns)

Every test assertion MUST derive its expected value from an **independent source of truth** (worked SQL/KES example, `docs/PRD.md` contract literal, RFC/Nagios exit code table) — **never** by recomputing the production formula in test setup.

Avoid:
- **Tautological assertions**: Comparing output against helper logic copied from the implementation under test (`got == computeSameWay(in)`).
- **Empty/weak passes**: Swallowing errors with `_ = err`, leaving skipped tests (`t.Skip`) without an explicit role/environment build-tag guard, or ignoring `--race`.
- **Silent golden rewrites**: Updating `*.txt.golden` or `contract-baseline.json` without verifying whether the diff reflects an intentional contract change (always document why in the PR card).

---

## Verification Checklist

- [ ] Every behavioral change or bug fix has a test that failed before the fix and passed after.
- [ ] Expected values come from independent domain facts/contracts, not copied implementation logic.
- [ ] Existing package guardrails (`cmd/kbdiag/guardrails_test.go`) remain untouched unless explicitly scoped, and `internal/rule` stays pure.
- [ ] `go vet ./...`, `GOOS=linux GOARCH=amd64 go vet ./...`, `go test -race -count=1 ./...`, and `go test -tags vm -c ./e2e -o /dev/null` pass after the final edit.
- [ ] Any unexecuted `barn` KES V8/V9 verification is explicitly recorded under `NOT RUN` (never claimed as verified).
