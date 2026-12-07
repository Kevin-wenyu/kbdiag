# PR-A P0 Verification Evidence (`perf/object-point-lookup-pushdown`)

This directory records the P0 verification artifacts requested before merging PR-A into `main`:

- **Base commit (`main`)**: `fcb06c6be801e844c71e4b5cd8c78aba083b0d1a`
- **PR-A commit before P0 additions**: `9f06fa3444124a5ab422a48f7985e65ec73cef03`

## Files

1. [`p0_1_v8_seq_repeat.txt`](./p0_1_v8_seq_repeat.txt) — **P0 #1**:
   - Interleaved 7x runs of `kbdiag object seq --json` on `kes8-node1` (V8, 3,000+ sequences) comparing BEFORE (`fcb06c6`, SHA `408cd2769f737f0525e5f4e71591469bd5956b6b013cab110328056f9d818170`) vs AFTER (`9f06fa3`, SHA `907cb18d36bc7d0a56f00a7b74def08ada010482774543702cea9b56c6a4e47d`):
     - BEFORE median `0.611s` (range `0.579s..0.816s`, RSS median `17536 KB`)
     - AFTER median `0.599s` (range `0.564s..0.758s`, RSS median `17984 KB`)
   - Read-only `EXPLAIN` confirms `SeqListInScope` adds only a 2-row `unnest(p)` anti-join over `_nsp` (total cost `171.92` vs BEFORE `179.74`), confirming the earlier `0.546s -> 0.701s` delta was single-run jitter.

2. [`p0_3_4_unauth_edge_v8_v9.txt`](./p0_3_4_unauth_edge_v8_v9.txt) — **P0 #3 & P0 #4**:
   - **P0 #3 (Unauthorized `kbdiag_ro`, V8 & V9)**: BEFORE and AFTER match identically across both nodes:
     - `object seq scale_s01.seq_0001 --json` -> `exit_code=3`, `verdict=UNKNOWN`, `rows_len=1`, `last_value=null`, `readable=false`, `redacted=[{"probe_id": "seq.list", "field": "last_value", "reason": "insufficient_privilege", "rows_affected": 1}]`.
     - `object seq --schema scale_s01 --json` -> `exit_code=3`, `verdict=UNKNOWN`, `rows_len=20`, `truncated=280`, `redacted=[{"probe_id": "seq.list", "field": "last_value", "reason": "insufficient_privilege", "rows_affected": 300}]`.
     - `object index scale_s01.t_0001_pkey --json` -> `exit_code=0`, `verdict=OK`, `rows_len=1`, `redacted=[]`.
   - **P0 #4 (Live edge-case identifiers, V8 & V9)**: Verified `"MixedSchema"."Mixed_Idx"`, `"MixedSchema"."Mixed_Seq"`, `"a.b".idx_dot`, `"a.b".seq_dot`, `"pct%schema"."under_score%idx"`, `"pct%schema"."under_score%seq"`, `"中文模式"."中文_索引"`, `"中文模式"."中文_序列"` (all `exit_code=0`, `verdict=OK`, `rows_len=1`). Also observed that KES V8/V9 allows `.` in quoted schema names (`CREATE SCHEMA "a.b"`) while rejecting `.` in relation names (`CREATE TABLE public."c.d"` -> `ERROR: object name can not include '.'`).

3. [`p0_5_matrix_report.md`](./p0_5_matrix_report.md) — **P0 #5**:
   - Full `python3 e2e/matrix/run.py --out e2e/testdata/captures/pr_a_p0_evidence/p0_5_matrix_report.md` across all 4 `barn` nodes (`kes8-node1`, `kes8-node2`, `kes9-node1`, `kes9-node2`) + host:
   - Remote `linux/arm64` binary SHA-256: `7d3df08b272586c8bdecd83e5bffb7e66ac1c9befa2cd8f7ca9c53d74c7817ea`
   - **226 / 226 passed** (`host=22`, `v8-primary=86`, `v8-standby=16`, `v9-primary=86`, `v9-standby=16`), `failed=0`, `missing=0`.
