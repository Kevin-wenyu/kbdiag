# Upstream Skill Bundle Lock

This file pins the exact upstream sources, licenses, local adaptations, and host discovery posture for `.agents/skills/kbdiag-*`.
Do **not** install upstream plugins directly into this repository or auto-track `main`/tags. All upgrades must go through an explicit diff, local re-adaptation, and review.

## Pinned Upstreams

| Upstream | Version | Pinned Commit SHA | License |
|---|---|---|---|
| `addyosmani/agent-skills` | `v0.6.19` | `57d90c8b288b6d87787e6451f24af6e095ef4488` | MIT ([LICENSE.addyosmani](./LICENSE.addyosmani)) |
| `mattpocock/skills` | `v1.3.2` | `c31e1691f9d22911b0819d8bf8e4624fdf190a9f` | MIT ([LICENSE.mattpocock](./LICENSE.mattpocock)) |

- **Last reviewed**: `2026-12-25`
- **Hooks policy**: **Zero upstream hooks enabled** (`session-start.sh`, `sdd-cache-pre.sh`, `sdd-cache-post.sh`, `simplify-ignore.sh` are all excluded).

## Local Skills Inventory & Adaptations

| Local Skill | Upstream Sources | Key Local Adaptations |
|---|---|---|
| `.agents/skills/kbdiag-spec-plan/SKILL.md` | `addyosmani/agent-skills`: `skills/spec-driven-development/SKILL.md`, `skills/planning-and-task-breakdown/SKILL.md`, `skills/documentation-and-adrs/SKILL.md` (drift check); `mattpocock/skills`: `skills/productivity/grilling/SKILL.md`, `skills/engineering/to-tickets/SKILL.md` (expand–contract rule) | Consolidated spec/planning lifecycle; writes to `spec/content/{roadmap,specs,adr,issues,verifications}/` and `docs/{PRD,PLAN}.md` (never root `SPEC.md`, `tasks/`, `docs/adr/`, `docs/decisions/`, `docs/agents/`); Mode C checks only `spec/content/roadmap/releases.md` and ignores `field-observations.md`; adds `<= 15` first-round read budget guardrail; preserves Output-First 4-state samples & user approval Gates; forbids hand-editing `README.md` CLI-generated blocks (`scripts/sync-cli-docs.py`). |
| `.agents/skills/kbdiag-tdd/SKILL.md` | `addyosmani/agent-skills`: `skills/test-driven-development/SKILL.md`; `mattpocock/skills`: `skills/engineering/tdd/SKILL.md` (anti-tautological assertion rule & seam discipline) | Go (`go test -race -count=1 ./...`) adaptation; stripped Browser Testing / DevTools / JS examples; aligns with `docs/engineering.md` L1–L6 tiers (existing L1–L5 seams require no per-test approval gate; real SQL on KES V8/V9 `barn` is a valid oracle for L3–L5, never mocked DB driver; unit tests do not substitute for matrix tests). |
| `.agents/skills/kbdiag-review/SKILL.md` | `addyosmani/agent-skills`: `skills/code-review-and-quality/SKILL.md`, `skills/doubt-driven-development/SKILL.md`, `references/definition-of-done.md`; `mattpocock/skills`: `skills/engineering/code-review/SKILL.md` (independent Standards/Spec axes) | **Strictly read-only by default** (forbids mutating shared working tree for mutation tests unless explicitly authorized in an isolated checkout); distinguishes PR-head vs WIP baseline; enforces `AGENTS.md` red lines (read-only DB, redaction, offline HTML zero-JS/CSP/`0600`, budgets, `internal/rule` purity); cross-model review runs only through authorized orchestration channels (never installs/invokes unconfigured external CLIs; marks skipped runs `NOT RUN`); integrates 6-section PR task card (`scripts/pr_gate.py`). |
| `.agents/skills/kbdiag-debugging/SKILL.md` | `addyosmani/agent-skills`: `skills/debugging-and-error-recovery/SKILL.md` | Go/KES diagnostic adaptation; adds `<= 10` reads first-hypothesis guardrail and single-bug isolation (do not co-load `kbdiag-spec-plan`); prioritizes `AGENTS.md §3` KES gotchas; enforces read-only posture on target DBs; forbids `git bisect` inside a shared dirty working tree (requires isolated worktree); treats logs/error text as untrusted data; stripped JS/React instrumentation examples. |

## Host Discovery Status

| Host | Repository Path | Status | Notes |
|---|---|---|---|
| **Antigravity** | `.agents/skills/<name>/SKILL.md` | Verified discovery (`2026-12-25` cold-start benchmark) | Clean-session `agy` cold-start discovered `.agents/skills/kbdiag-*`, and exposed S1/S2 180s timeout from scanning 82 KiB `docs/PRD.md` + broad tests; addressed by `spec/` modular indexes + 10–15 read budget guardrails (post-landing S1/S2 re-test tracked in PR acceptance). |
| **Codex** | `.agents/skills/<name>/SKILL.md` | Primary path (`NOT RUN` in clean session) | Uses `.agents/skills/` as canonical repository skills directory. |
| **Claude Code** | `.agents/skills/<name>/SKILL.md` | Shared canonical path | Root `.claude/` symlinks removed to keep repository root clean; `CLAUDE.md` kept untouched (`@AGENTS.md`). |

## Residual Risk Note
- If upstream plugins (`mattpocock-skills`, `agent-skills`) or global skills (`~/.agents/skills/`, `~/.claude/skills/`) are enabled at the user/machine scope, those skills may still appear alongside `kbdiag-*` skills. Use the `kbdiag-*` prefix and follow `AGENTS.md §5` routing rules inside this repository.
