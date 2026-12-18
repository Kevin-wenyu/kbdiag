package report

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// vacuumView is the vacuum text layout (plan 2026-09-27 appendix B.3): the
// switches, what is vacuuming now, then the tables with the most dead
// tuples and where autovacuum's line is for each.
type vacuumView struct {
	tables     facts.VacuumTables
	set        facts.VacuumSetting
	limit      int
	schemas    []string
	allSchemas bool
}

func (r *Report) SetVacuum(t facts.VacuumTables, s facts.VacuumSetting, limit int, schemas []string, allSchemas bool) {
	v := &vacuumView{tables: t, set: s, limit: limit, schemas: append([]string(nil), schemas...), allSchemas: allSchemas}
	r.constitution = v.write
}

func (v *vacuumView) write(r *Report, w io.Writer) error {
	scope := "schemas=non-system (current database; pass --schema or --all-schemas)"
	if v.allSchemas {
		scope = "schemas=all (current database)"
	} else if len(v.schemas) > 0 {
		scope = "schemas=" + escapeControl(strings.Join(v.schemas, ", ")) + " (current database)"
	}
	width := termWidth(w)
	missing := r.missingProbes()
	settings := r.Data[facts.VacuumSettingsID]
	setOK := settings.Status == facts.StatusOK && len(settings.Rows) > 0
	if err := writeConstitutionHeader(w, r, "maint vacuum", width, missing); err != nil {
		return err
	}
	items := []viewKVItem{{"Scope", scope}}
	if setOK {
		s := v.set
		items = append(items, viewKVItem{"Settings", fmt.Sprintf("autovacuum=%s  track_counts=%s  workers=%d  naptime=%s", escapeControl(s.Autovacuum), escapeControl(s.TrackCounts), s.MaxWorkers, duration(float64(s.NaptimeS)))},
			viewKVItem{"Threshold", fmt.Sprintf("%d + %g x reltuples", s.Threshold, s.ScaleFactor)})
	}
	if err := writeKVRows(w, items, true); err != nil {
		return err
	}
	if r.Context.Role == "standby" {
		return sessionLine(w, "  Not applicable on standby. Table statistics are local and autovacuum does not run here. Run on the primary.")
	}
	if err := writeVacuumRuns(w, r.Data[facts.VacuumProgressID]); err != nil {
		return err
	}
	if v.tables.Status != facts.StatusOK {
		return writeConstitutionNext(w, r, nil, width, 4)
	}
	if err := viewSection(w, fmt.Sprintf("TABLES (%d)  most dead tuples first", len(v.tables.Rows))); err != nil {
		return err
	}
	if len(v.tables.Rows) == 0 {
		return writeConstitutionNext(w, r, nil, width, 4)
	}
	note := "  Live is estimated. Zero does not prove an empty table. Analysis includes autoanalyze. never = no record."
	countsOff := setOK && v.set.TrackCounts == "off"
	if countsOff {
		note = "  track_counts=off. Tuple counts, due status and maintenance ages are unreliable."
	}
	if err := sessionLine(w, note); err != nil {
		return err
	}
	disabled := 0
	for _, t := range v.tables.Rows {
		if _, on := rule.VacuumThreshold(t, v.set); !on {
			disabled++
		}
	}
	if disabled > 0 {
		if err := sessionLine(w, fmt.Sprintf("  Table-level autovacuum disabled: %d (entire selection)", disabled)); err != nil {
			return err
		}
	}
	shown := v.tables.Rows
	if v.limit > 0 && len(shown) > v.limit {
		shown = shown[:v.limit]
	}

	var rows [][]string
	var subs []string
	for _, x := range shown {
		threshold, due, auto := "?", "?", "?"
		if setOK {
			th, on := rule.VacuumThreshold(x, v.set)
			threshold, due = strconv.FormatFloat(float64(th), 'f', -1, 32), "-"
			if float32(x.NDeadTup) > th {
				due = "yes"
			}
			switch {
			case !on:
				auto = "table-off"
			case v.set.Autovacuum != "on":
				auto = "global-off"
			case v.set.TrackCounts != "on":
				auto = "no-counts"
			default:
				auto = "on"
			}
		}
		dead, live, pct := fmt.Sprint(x.NDeadTup), fmt.Sprint(x.NLiveTup), deadPercent(&x.NLiveTup, &x.NDeadTup)
		lastAuto, lastVac, lastAnalyze := ago(x.LastAutovacuumAgeS), ago(x.LastVacuumAgeS), ago(x.LastAnalyzeAgeS)
		sub := fmt.Sprintf("    vacuum_count=%d  autovacuum_count=%d", x.VacuumCount, x.AutovacuumCount)
		if countsOff {
			dead, live, pct, due = "?", "?", "?", "?"
			lastAuto, lastVac, lastAnalyze = "?", "?", "?"
			sub = "    vacuum_count=?  autovacuum_count=?"
		}
		rows = append(rows, []string{escapeControl(x.Schemaname + "." + x.Relname), dead, live, pct, threshold, due, auto, lastAuto, lastVac, lastAnalyze})
		subs = append(subs, sub)
	}
	if err := writeTableWithSublines(w, "  ", paletteFor(w), []string{"TABLE", "DEAD", "LIVE", "DEAD%", "THRESHOLD", "DUE", "AUTO", "LAST AUTO", "LAST VAC", "ANALYZE"}, rows, subs, AlignLeft, AlignRight, AlignRight, AlignRight, AlignRight, AlignLeft, AlignLeft, AlignRight, AlignRight, AlignRight); err != nil {
		return err
	}
	writeTruncated(w, len(v.tables.Rows)-len(shown))
	return writeConstitutionNext(w, r, nil, width, 4)
}

func layoutWidth(w io.Writer) int {
	if b, ok := w.(*domainLayoutBuffer); ok {
		return b.width
	}
	return termWidth(w)
}

func tableFitsWidth(indent string, headers []string, rows [][]string, width int) bool {
	if len(rows) == 0 {
		return true
	}
	widths := make([]int, len(headers))
	for _, row := range append([][]string{headers}, rows...) {
		for i, s := range row {
			for len(widths) <= i {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], displayWidth(escapeControl(s)))
		}
	}
	total := displayWidth(escapeControl(indent)) + max(0, len(widths)-1)*2
	for _, n := range widths {
		total += n
	}
	return total <= width
}

func writeVacuumRuns(w io.Writer, p Probe) error {
	if p.Status != facts.StatusOK {
		return nil
	}
	if len(p.Rows) == 0 {
		return sessionLine(w, "  No running vacuum operations observed")
	}
	if err := viewSection(w, fmt.Sprintf("RUNNING (%d)", len(p.Rows))); err != nil {
		return err
	}
	var rows [][]string
	for _, row := range p.rows() {
		kind := "?"
		if b, ok := row["is_autovacuum"].(*bool); ok && b != nil {
			kind = map[bool]string{true: "autovacuum", false: "manual"}[*b]
		}
		scanned := "?"
		if n, ok := number(row["heap_blks_scanned"]); ok {
			scanned = fmt.Sprintf("%.0f", n)
			if tot, ok := number(row["heap_blks_total"]); ok && tot > 0 {
				scanned += fmt.Sprintf(" / %.0f blocks (%.0f%%)", tot, n*100/tot)
			}
		}
		phase := "?"
		if !isNil(row["phase"]) {
			phase = identifierCell(row["phase"])
		}
		rows = append(rows, []string{cell(row["pid"]), kind, identifierCell(row["datname"]), identifierCell(row["relation"]), phase, scanned, running(row["xact_age_s"])})
	}
	return writeTableWithSublines(w, "  ", paletteFor(w), []string{"PID", "KIND", "DATABASE", "RELATION", "PHASE", "SCANNED", "RUNNING"}, rows, nil, AlignLeft, AlignLeft, AlignLeft, AlignLeft, AlignLeft, AlignRight, AlignRight)
}
