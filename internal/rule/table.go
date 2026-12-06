package rule

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// Table judges one table with the freeze and vacuum rules, no rule of its
// own: its age against the freeze and stop limits (freeze.table_age), and
// autovacuum turned off for it while past its threshold
// (vacuum.table_disabled, primary only: statistics are local), or turned
// off for the whole server (vacuum.disabled).
func Table(i facts.TableInfos, s facts.TableStats, l facts.FreezeLimits, v facts.VacuumSettings, role, db string) Result {
	return TableWithCaps(i, s, l, v, role, db, false)
}

func TableWithCaps(i facts.TableInfos, s facts.TableStats, l facts.FreezeLimits, v facts.VacuumSettings, role, db string, is64BitXID bool) Result {
	judge, unknown := collected(i.Status)
	if !judge || len(i.Rows) == 0 {
		return Result{Verdict: verdictOf(nil, true)}
	}
	t := i.Rows[0]
	rel := t.Schemaname + "." + t.Relname
	var fs []Finding
	if t.XIDAge != nil {
		mxid := int64(0)
		if t.MXIDAge != nil {
			mxid = *t.MXIDAge
		}
		lim, limOK := freezeLimit(l)
		f, ok, blind := ageFinding("freeze.table_age", "table "+rel, *t.XIDAge, mxid, lim, limOK, is64BitXID)
		unknown = unknown || blind
		if ok {
			f.Evidence = []Evidence{{ProbeID: facts.TableInfoID, Fields: map[string]any{"schemaname": t.Schemaname, "relname": t.Relname, "xid_age": *t.XIDAge, "mxid_age": t.MXIDAge}}}
			f.Next = []Next{{Kind: "verify", Command: "kbdiag txn", Note: "the oldest transaction or 2PC holding back freezing"},
				{Kind: "verify", Command: "kbdiag slots", Note: "a replication slot's xmin holds it back too"},
				tableFix("VACUUM (FREEZE, VERBOSE)", t, "on the primary, connected to database "+db)}
			fs = append(fs, f)
		}
	}
	if role == "standby" {
		return Result{Verdict: verdictOf(fs, unknown), Findings: fs}
	}
	sj, su := collected(s.Status)
	set, setOK := vacuumSetting(v)
	unknown = unknown || su || !setOK
	off := setOK && (set.Autovacuum != "on" || set.TrackCounts != "on")
	if off {
		fs = append(fs, vacuumDisabled(set))
	}
	if sj && setOK && !off && len(s.Rows) > 0 {
		vt := facts.VacuumTable{Schemaname: t.Schemaname, Relname: t.Relname, NDeadTup: s.Rows[0].NDeadTup, Reltuples: t.Reltuples, Reloptions: t.Reloptions}
		threshold, on := VacuumThreshold(vt, set)
		if !on && float32(vt.NDeadTup) > threshold {
			fs = append(fs, Finding{
				ID:    "vacuum.table_disabled",
				Level: LevelWARN,
				Symptom: fmt.Sprintf("table %s has %d dead tuples, past its autovacuum threshold %s, but autovacuum is off for it (autovacuum_enabled=off): nothing will clean it",
					rel, vt.NDeadTup, strconv.FormatFloat(float64(threshold), 'f', -1, 32)),
				Evidence: []Evidence{{ProbeID: facts.TableStatsID, Fields: map[string]any{
					"schemaname": t.Schemaname, "relname": t.Relname, "n_dead_tup": vt.NDeadTup, "reltuples": t.Reltuples, "threshold": float64(threshold),
				}}},
				Next: []Next{tableFix("VACUUM", t, "connected to database "+db+"; turn autovacuum back on with ALTER TABLE ... RESET (autovacuum_enabled) unless it was turned off on purpose")},
			})
		}
	}
	return Result{Verdict: verdictOf(fs, unknown), Findings: fs}
}

// TableClue is a diagnostic hint, not a finding or a root-cause judgment.
type TableClue struct{ Title, Detail, Next string }

// TableClues keeps heuristic interpretation pure and out of the collection layer.
// These hints do not alter table's established JSON verdict/findings contract.
func TableClues(i facts.TableInfos, s facts.TableStats, x facts.TableIndexes, l facts.FreezeLimits) []TableClue {
	cs := []TableClue{
		{"2 VACUUM / ANALYZE", "unavailable: table statistics were not collected or have no row", "Review kbdiag vacuum and table statistics on the primary; check collection and last maintenance times"},
		{"3 INDEX HEALTH", "unavailable: index metadata was not collected", "Inspect validity and constraints; zero scans alone never justify removal; verify reset window and standby role"},
		{"4 HOT UPDATES", "unavailable: no collected update counters", "Review indexed columns and page free space/fillfactor against the actual update workload"},
		{"5 SEQUENTIAL SCANS", "unavailable: no collected scan counters", "Review kbdiag sql top and workload selectivity; sequential scans can be appropriate for bulk reads"},
		{"6 FREEZE / XMIN HORIZON", "unavailable: no frozen XID age", "kbdiag freeze; kbdiag txn  # inspect old transactions, prepared transactions and slot xmin before remediation"},
	}
	if x.Status == facts.StatusOK {
		var details []string
		for _, idx := range x.Rows {
			if !idx.IsValid {
				details = append(details, idx.Name+": INVALID (!indisvalid), investigate interrupted build or validation")
			}
			if idx.IdxScan != nil && *idx.IdxScan == 0 {
				guard := "candidate for workload review only"
				if idx.IsPrimary || idx.IsUnique {
					guard = "PK/UNIQUE constraint guard: may enforce integrity despite zero reads"
				}
				details = append(details, idx.Name+": idx_scan=0; "+guard)
			}
		}
		if len(details) == 0 {
			details = append(details, "no invalid/zero-scan clue in collected indexes; this does not establish index health")
		}
		cs[1].Detail = strings.Join(details, "; ") + "; counts since unknown reset, node-local (standby counters are unavailable)"
	}
	if s.Status == facts.StatusOK && len(s.Rows) > 0 {
		v := s.Rows[0]
		dead := "undefined (no estimated tuples)"
		if total := float64(v.NLiveTup) + float64(v.NDeadTup); total > 0 {
			dead = fmt.Sprintf("%.1f%%", float64(v.NDeadTup)*100/total)
		}
		age := func(p *float64) string {
			if p == nil {
				return "unknown/never recorded"
			}
			return fmt.Sprintf("%.0fs ago", *p)
		}
		cs[0].Detail = fmt.Sprintf("dead=%d live=%d dead ratio=%s; modified since analyze=%d; vacuum=%s auto=%s analyze=%s auto=%s; estimates and lag alone do not prove bloat", v.NDeadTup, v.NLiveTup, dead, v.NModSinceAnalyze, age(v.LastVacuumAgeS), age(v.LastAutovacuumAgeS), age(v.LastAnalyzeAgeS), age(v.LastAutoanalyzeAgeS))
		if v.NTupUpd > 0 {
			ratio := float64(v.NTupHotUpd) * 100 / float64(v.NTupUpd)
			cs[2].Detail = fmt.Sprintf("HOT=%d / updates=%d = %.1f%%", v.NTupHotUpd, v.NTupUpd, ratio)
			if ratio < 50 {
				cs[2].Detail += "; low HOT ratio clue (<50%), workload-dependent"
			}
		} else {
			cs[2].Detail = "no updates recorded; HOT ratio is undefined (not 0%)"
		}
		idx := "unavailable"
		if v.IdxScan != nil {
			idx = fmt.Sprint(*v.IdxScan)
		}
		cs[3].Detail = fmt.Sprintf("seq_scan=%d idx_scan=%s; cumulative since unknown reset", v.SeqScan, idx)
		if len(i.Rows) > 0 && i.Rows[0].Reltuples >= 10000 && v.SeqScan >= 100 && (v.IdxScan == nil || v.SeqScan > *v.IdxScan) {
			cs[3].Detail += "; high sequential-scan clue (estimated rows >=10000, seq_scan >=100 and exceeds index scans); inspect workload before adding indexes"
		}
	}
	if i.Status == facts.StatusOK && len(i.Rows) > 0 && i.Rows[0].XIDAge != nil {
		cs[4].Detail = fmt.Sprintf("frozen XID age=%d; age alone does not identify the xmin holder", *i.Rows[0].XIDAge)
		if l.Status == facts.StatusOK && len(l.Rows) > 0 {
			cs[4].Detail += fmt.Sprintf("; autovacuum_freeze_max_age=%d", l.Rows[0].FreezeMaxAge)
		}
	}
	return cs
}

// tableFix is a fix SQL on the table. A name the text shows escaped is left
// out of the SQL: the reader typed it, and pasting the escaped one would
// not match.
func tableFix(sql string, t facts.TableInfo, note string) Next {
	if hasControl(t.Schemaname + t.Relname) {
		return Next{Kind: "fix", SQL: sql + " <table>", Note: "the name has control characters and is shown escaped: use it as you gave it; " + note}
	}
	return Next{Kind: "fix", SQL: sql + " " + qualified(t.Schemaname, t.Relname), Note: note}
}
