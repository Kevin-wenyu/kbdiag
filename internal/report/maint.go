package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// RenderMaintSummary only uses the merged evidence, never a second collection.
func RenderMaintSummary(r *Report, w io.Writer) error {
	width := max(20, termWidth(w))
	if err := writeConstitutionHeader(w, r, "maint", width, r.missingProbes()); err != nil {
		return err
	}
	if err := viewSection(w, "VACUUM"); err != nil {
		return err
	}
	vacuum, due := maintVacuum(r)
	if err := writeKVRows(w, vacuum, true); err != nil {
		return err
	}
	if err := viewSection(w, "FREEZE"); err != nil {
		return err
	}
	if err := sessionLine(w, "  db-level freeze is instance-wide"); err != nil {
		return err
	}
	limits := r.Data[facts.FreezeLimitsID].firstRow()
	maxAge, _ := limits["autovacuum_freeze_max_age"].(int64)
	mxMax, _ := limits["autovacuum_multixact_freeze_max_age"].(int64)
	freeze := freezeLimitItems(limits, r.freezeBits(limits))
	highAge := false
	for _, src := range []struct{ id, key, name string }{
		{facts.FreezeDatabasesID, "oldest_db", "datname"},
		{facts.FreezeTablesID, "oldest_table", "relation"},
	} {
		p := r.Data[src.id]
		if p.Status != facts.StatusOK {
			continue
		}
		var oldest string
		var age int64
		for _, row := range p.rows() {
			x, _ := row["xid_age"].(int64)
			m, _ := row["mxid_age"].(int64)
			if maxAge > 0 && x >= maxAge || mxMax > 0 && m >= mxMax {
				highAge = true
			}
			if oldest == "" || max(x, m) > age {
				age = max(x, m)
				oldest = fmt.Sprintf("%s  xid_age=%d  mxid_age=%d", identifierCell(row[src.name]), x, m)
			}
		}
		if p.Truncated > 0 {
			oldest += " (shown rows only)"
		}
		freeze = append(freeze, viewKVItem{src.key, oldest})
	}
	if err := writeKVRows(w, freeze, true); err != nil {
		return err
	}
	if err := maintCheckpoint(w, r); err != nil {
		return err
	}
	var steps []Next
	if scope, safe := scopeArgs(r.maintScope.schemas, r.maintScope.allSchemas, func(s string) bool {
		return s != "" && escapeControl(s) == s
	}); safe {
		args := r.viewDBArg() + scope
		steps = append(steps, Next{Command: "kbdiag maint vacuum" + args}, Next{Command: "kbdiag maint freeze" + args})
	}
	steps = append(steps, Next{Command: "kbdiag wal checkpoint"})

	// Findings are FAIL-first. Reserve the first actionable database pair and
	// one vacuum action before shared checks or repeated table warnings.
	var freezePair []Next
	var vacuumAction *Next
	for _, f := range r.Findings {
		if f.ID == "freeze.database_age" && freezePair == nil {
			for i, n := range f.Next {
				if n.SQL != "" && i > 0 {
					freezePair = f.Next[i-1 : i+1]
					break
				}
			}
		}
		if strings.HasPrefix(f.ID, "vacuum.") && vacuumAction == nil && len(f.Next) > 0 {
			vacuumAction = &f.Next[0]
		}
	}
	steps = append(steps, freezePair...)
	if vacuumAction != nil {
		steps = append(steps, *vacuumAction)
	}
	for _, f := range r.Findings {
		steps = append(steps, f.Next...)
	}
	if due || highAge {
		steps = append(steps, Next{Command: "kbdiag txn"})
	}
	return writeNextSteps(w, r, steps, width, 6)
}

func (p Probe) firstRow() map[string]any {
	if p.Status != facts.StatusOK || len(p.Rows) == 0 {
		return nil
	}
	return p.rows()[0]
}

func maintVacuum(r *Report) ([]viewKVItem, bool) {
	var items []viewKVItem
	// The shared header abbreviates local sockets to the location.
	if strings.HasPrefix(r.Context.Endpoint, "/tmp/.s.KINGBASE.") {
		items = append(items, viewKVItem{"Target", "endpoint=" + escapeControl(r.Context.Endpoint)})
	}
	if scope := r.Data["maint.scope"].firstRow(); scope != nil {
		db := identifierCell(scope["table_database"])
		if db == "" {
			db = "current"
		}
		items = append(items, viewKVItem{"Scope", "db=" + db + "  schemas=" + identifierCell(scope["table_schemas"])})
	}
	s := r.Data[facts.VacuumSettingsID].firstRow()
	var set facts.VacuumSetting
	if s != nil {
		set.Threshold, _ = s["autovacuum_vacuum_threshold"].(int64)
		set.ScaleFactor, _ = s["autovacuum_vacuum_scale_factor"].(float64)
		items = append(items, viewKVItem{"Settings", fmt.Sprintf("autovacuum=%s  workers=%s  naptime=%s  track_counts=%s", cell(s["autovacuum"]), cell(s["autovacuum_max_workers"]), running(s["autovacuum_naptime_s"]), cell(s["track_counts"]))})
	}
	if r.Context.Role == "standby" {
		return append(items, viewKVItem{"Vacuum", "not applicable on standby, run on the primary"}), false
	}
	if p := r.Data[facts.VacuumProgressID]; p.Status == facts.StatusOK {
		items = append(items, viewKVItem{"Running", fmt.Sprint(len(p.Rows))})
	}
	p := r.Data[facts.VacuumTablesID]
	if p.Status != facts.StatusOK {
		return items, false
	}
	due, disabled := 0, 0
	var top string
	var dead int64
	for _, row := range p.rows() {
		n, _ := row["n_dead_tup"].(int64)
		reltuples, _ := row["reltuples"].(float32)
		options, _ := row["reloptions"].([]string)
		threshold, on := rule.VacuumThreshold(facts.VacuumTable{Reltuples: reltuples, Reloptions: options}, set)
		if !on {
			disabled++
		}
		if float32(n) > threshold {
			due++
		}
		if top == "" || n > dead {
			top = identifierCell(row["schemaname"]) + "." + identifierCell(row["relname"])
			dead = n
		}
	}
	tracked := s["track_counts"] == "on"
	dueText := "?"
	if tracked {
		dueText = fmt.Sprint(due)
	}
	totals := fmt.Sprintf("tables=%d", len(p.Rows)+p.Truncated)
	if p.Truncated > 0 {
		totals += fmt.Sprintf("  shown=%d (counts and top below use shown rows)", len(p.Rows))
	}
	items = append(items, viewKVItem{"Selection", totals}, viewKVItem{"Queue", fmt.Sprintf("due=%s  table_disabled=%d", dueText, disabled)})
	if top != "" && s["track_counts"] != "off" {
		items = append(items, viewKVItem{"top_dead", fmt.Sprintf("%s  dead=%d", top, dead)})
	}
	return items, tracked && due > 0
}

func maintCheckpoint(w io.Writer, r *Report) error {
	var items []viewKVItem
	if last := r.Data[facts.CheckpointLastID].firstRow(); last != nil {
		label := "Last checkpoint"
		if r.Context.Role == "standby" {
			label = "Last restartpoint"
		}
		at := cell(last["checkpoint_time"])
		if age, ok := number(last["checkpoint_age_s"]); ok {
			if age < 0 {
				at += " (clock skew)"
			} else {
				at += " (" + duration(age) + " ago)"
			}
		}
		timeline := "?"
		if n, ok := parseWALFileTLI(identifierCell(last["redo_wal_file"])); ok {
			timeline = fmt.Sprint(n)
		}
		items = append(items, viewKVItem{label, at + "  checkpoint_tli=" + timeline})
	}
	if stats := r.Data[facts.CheckpointStatsID].firstRow(); stats != nil {
		items = append(items, viewKVItem{"Since reset", fmt.Sprintf("timed=%s  requested=%s", cell(stats["checkpoints_timed"]), cell(stats["checkpoints_req"]))})
	}
	if cfg := r.Data[facts.CheckpointSettingsID].firstRow(); cfg != nil {
		items = append(items, viewKVItem{"max_wal_size", bytesCell(cfg["max_wal_size_bytes"])})
	}
	if len(items) == 0 {
		return nil
	}
	if err := viewSection(w, "CHECKPOINT"); err != nil {
		return err
	}
	return writeViewKV(w, items)
}
