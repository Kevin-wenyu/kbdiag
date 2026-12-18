package report

import (
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"golang.org/x/text/width"
)

// writeTable prints an aligned table: every line starts with indent, columns
// are two spaces apart, and no line ends in spaces. Widths are
// terminal columns, so Chinese text stays aligned (tabwriter counts runes).
// A nil header prints rows only; rows may be shorter than the widest.
func writeTable(w io.Writer, indent string, header []string, rows [][]string) error {
	all := rows
	if header != nil {
		all = append([][]string{header}, rows...)
	}
	n := 0
	for _, r := range all {
		n = max(n, len(r))
	}
	widths := make([]int, n)
	for _, r := range all {
		for i, c := range r {
			widths[i] = max(widths[i], displayWidth(c))
		}
	}
	for _, r := range all {
		var b strings.Builder
		b.WriteString(indent)
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-displayWidth(c)+2))
			}
		}
		if _, err := fmt.Fprintln(w, strings.TrimRight(b.String(), " ")); err != nil {
			return err
		}
	}
	return nil
}

// maxName caps names (user, database, application) in tables, in terminal
// columns: one long application name must not push every other column off
// the screen. --json has the full value.
const maxName = 30

// name is cell cut to maxName terminal columns.
func name(v any) string { return fitWidth(cell(v), maxName) }

// fitWidth cuts s to at most w terminal columns, marking the cut with "...".
func fitWidth(s string, w int) string {
	if displayWidth(s) <= w {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		rw := displayWidth(string(r))
		if n+rw > w-3 {
			break
		}
		b.WriteRune(r)
		n += rw
	}
	return b.String() + "..."
}

// displayWidth counts terminal columns: East Asian wide and fullwidth
// characters take two.
func displayWidth(s string) int {
	n := 0
	for _, r := range s {
		switch width.LookupRune(r).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			n += 2
		default:
			n++
		}
	}
	return n
}

// diagnosticWriter shares ASCII hierarchy, terminal width and 16-color styling
// between table, top and SQL profiles. Values are escaped before wrapping.
type diagnosticWriter struct {
	w     io.Writer
	width int
	pal   palette
	err   error
}

func newDiagnosticWriter(w io.Writer) *diagnosticWriter {
	return &diagnosticWriter{w: w, width: termWidth(w), pal: paletteFor(w)}
}

func (h *diagnosticWriter) line(prefix, text string) {
	text = domainASCII(text)
	if prefix == "+- " || prefix == "|  " || prefix == "  " {
		prefix = ""
	}
	if strings.HasPrefix(prefix, "|  ") {
		prefix = strings.TrimPrefix(prefix, "|  ")
	}
	available := max(1, h.width-len(prefix)-2)
	for {
		part := text
		if len(part) > available {
			cut := strings.LastIndexByte(part[:available+1], ' ')
			if cut <= 0 {
				cut = available
			}
			part, text = part[:cut], strings.TrimLeft(part[cut:], " ")
		} else {
			text = ""
		}
		if h.err == nil {
			_, h.err = fmt.Fprintln(h.w, "  "+prefix+part)
		}
		if text == "" {
			break
		}
		prefix = strings.Repeat(" ", len(prefix))
	}
}

func (h *diagnosticWriter) section(label, detail string) {
	if h.err == nil {
		h.err = writeSection(h.w, h.pal, label)
	}
	if detail != "" {
		h.line("", detail)
	}
}

// SetTableDiagnostics preserves table's JSON contract and existing findings.
func (r *Report) SetTableDiagnostics(i facts.TableInfos, z facts.TableSizes, s facts.TableStats, x facts.TableIndexes, l facts.FreezeLimits, found bool) {
	r.constitution = func(r *Report, w io.Writer) error {
		width := termWidth(w)
		if err := writeConstitutionHeader(w, r, "object table", width, r.missingProbes()); err != nil {
			return err
		}
		if err := viewSection(w, "TABLE"); err != nil {
			return err
		}
		if i.Status != facts.StatusOK {
			return sessionLine(w, "  unavailable: "+string(i.Status)+" "+i.Reason)
		}
		if len(i.Rows) != 1 {
			return sessionLine(w, "  not found")
		}
		t := i.Rows[0]
		name := t.Schemaname + "." + t.Relname
		if !found {
			return sessionLine(w, "  "+name+" ("+relkind(t.Relkind)+") is not a table")
		}
		persist := map[string]string{"p": "permanent", "u": "unlogged", "t": "temporary"}[t.Relpersistence]
		if persist == "" {
			persist = cell(t.Relpersistence)
		}
		meta := r.Data[facts.TableSizeID].Meta
		catalog := meta["mode"] == "catalog-only"
		storage := strings.TrimSpace("unavailable: " + string(z.Status) + " " + z.Reason)
		locked := (z.Status != facts.StatusOK && strings.Contains(z.Reason, "55P03")) || (x.Status != facts.StatusOK && strings.Contains(x.Reason, "55P03"))
		switch {
		case catalog && t.Relkind == "p":
			storage = "catalog-only: partition parent has no local heap; storage lives in leaf partitions"
		case catalog:
			est := "unknown"
			if n, ok := meta["estimated_heap_bytes"].(int64); ok {
				est = size(float64(n))
			}
			storage = fmt.Sprintf("catalog-only (estimated): heap=%s (sys_class.relpages=%d); exact total/indexes/TOAST skipped to avoid AccessShareLock", est, t.Relpages)
		case z.Status == facts.StatusOK && len(z.Rows) > 0:
			v := z.Rows[0]
			storage = fmt.Sprintf("total=%s heap=%s indexes=%s TOAST=%s", size(float64(v.TotalBytes)), size(float64(v.TableBytes)), size(float64(v.IndexBytes)), sizeOf(v.ToastBytes))
		}
		if t.Relkind == "p" && !catalog {
			storage += "; partition parent has no local heap; sizes exclude child storage"
		}
		items := []viewKVItem{
			{"Relation", fmt.Sprintf("%s (%s, %s) oid=%d", name, relkind(t.Relkind), persist, t.OID)},
			{"Estimate", fmt.Sprintf("rows=%s pages=%d", formatTableRows(t.Reltuples), t.Relpages)},
			{"Storage", storage},
		}
		if len(t.Reloptions) > 0 {
			items = append(items, viewKVItem{"Options", strings.Join(t.Reloptions, ", ")})
		}
		var next []string
		dbArg := r.viewDBArg()
		if t.Relkind == "p" {
			if target := tableTarget(t.Schemaname, t.Relname); target != "" {
				next = append(next, "kbdiag object partition"+dbArg+" --tree --bounds "+target)
			}
			child := ""
			if t.ChildSchema != nil && t.ChildName != nil {
				child = tableTarget(*t.ChildSchema, *t.ChildName)
			}
			if child != "" {
				mode := ""
				if catalog {
					mode = " --catalog-only"
				}
				next = append(next, "kbdiag object table"+dbArg+mode+" "+child)
			} else {
				items = append(items, viewKVItem{"Partition", "No directly addressable partition; check schema access and partition names."})
			}
		}
		if err := writeViewKV(w, items); err != nil {
			return err
		}
		if err := viewSection(w, "HEALTH"); err != nil {
			return err
		}
		var health []viewKVItem
		if locked {
			health = append(health, viewKVItem{"Lock", "55P03: check blockers with kbdiag lock"})
		}
		if s.Status != facts.StatusOK {
			health = append(health, viewKVItem{"Statistics", strings.TrimSpace(string(s.Status) + " " + s.Reason)})
		} else if len(s.Rows) == 0 {
			health = append(health, viewKVItem{"Statistics", "unavailable: no row returned"})
		} else {
			v := s.Rows[0]
			health = append(health,
				viewKVItem{"Tuples", fmt.Sprintf("live=%d dead=%d dead ratio=%s modified since analyze=%d", v.NLiveTup, v.NDeadTup, deadPercent(&v.NLiveTup, &v.NDeadTup), v.NModSinceAnalyze)},
				viewKVItem{"Last run", fmt.Sprintf("vacuum=%s auto=%s analyze=%s auto=%s", ago(v.LastVacuumAgeS), ago(v.LastAutovacuumAgeS), ago(v.LastAnalyzeAgeS), ago(v.LastAutoanalyzeAgeS))},
				viewKVItem{"Runs", fmt.Sprintf("vacuum=%d auto=%d analyze=%d auto=%d", v.VacuumCount, v.AutovacuumCount, v.AnalyzeCount, v.AutoanalyzeN)},
				viewKVItem{"Block I/O", fmt.Sprintf("heap %s; index %s", blockIOSummary(v.HeapBlksHit, v.HeapBlksRead), blockIOSummary(v.IdxBlksHit, v.IdxBlksRead))})
			// Keep workload-dependent heuristics in rule.TableClues.
			for _, c := range rule.TableClues(i, s, x, l) {
				switch c.Title {
				case "4 HOT UPDATES":
					health = append(health, viewKVItem{"Updates", c.Detail})
				case "5 SEQUENTIAL SCANS":
					health = append(health, viewKVItem{"Scans", c.Detail})
				}
			}
		}
		freeze := fmt.Sprintf("frozen XID age=%s MXID age=%s", int64Ptr(t.XIDAge), int64Ptr(t.MXIDAge))
		if l.Status == facts.StatusOK && len(l.Rows) > 0 {
			freeze += fmt.Sprintf(" (autovacuum_freeze_max_age=%d, autovacuum_multixact_freeze_max_age=%d)", l.Rows[0].FreezeMaxAge, l.Rows[0].MultiFreezeMaxAge)
		}
		health = append(health, viewKVItem{"Freeze", freeze})
		if err := writeViewKV(w, health); err != nil {
			return err
		}
		if err := writeTableIndexes(w, x, catalog); err != nil {
			return err
		}
		lockCmd := "kbdiag lock" + dbArg + " --tree"
		if nextIdentifier(t.Schemaname) && nextIdentifier(t.Relname) {
			lockCmd += " --table " + shellQuote(t.Schemaname+"."+t.Relname)
		}
		var maintSteps []Next
		if scope, ok := objScopeArgs([]string{t.Schemaname}, false); ok {
			maintSteps = append(maintSteps,
				Next{Command: "kbdiag maint vacuum" + dbArg + scope},
				Next{Command: "kbdiag maint freeze" + dbArg + scope},
			)
		} else {
			maintSteps = append(maintSteps, Next{
				Command: "kbdiag maint freeze" + dbArg,
				Note:    "schema name cannot be safely quoted in shell; inspect --json before narrowing scope",
			})
		}
		var steps []Next
		if t.Relkind == "p" {
			for _, cmd := range next {
				steps = append(steps, Next{Command: cmd})
			}
			if locked {
				steps = append(steps, Next{Command: lockCmd})
			}
			for _, f := range r.Findings {
				for _, n := range f.Next {
					if n.Command != "" || n.SQL != "" || n.Note != "" {
						steps = append(steps, n)
					}
				}
			}
			steps = append(steps, maintSteps...)
			return writeNextSteps(w, r, steps, width, 4)
		}
		if locked {
			steps = append(steps, Next{Command: lockCmd})
		}
		for _, f := range r.Findings {
			for _, n := range f.Next {
				if n.Command != "" || n.SQL != "" || n.Note != "" {
					steps = append(steps, n)
				}
			}
		}
		for _, cmd := range next {
			steps = append(steps, Next{Command: cmd})
		}
		steps = append(steps, maintSteps...)
		return writeNextSteps(w, r, steps, width, 4)
	}
}

func writeTableIndexes(w io.Writer, x facts.TableIndexes, catalog bool) error {
	title := "INDEXES"
	if x.Status == facts.StatusOK {
		title += fmt.Sprintf("  (%d, cumulative node-local counters)", len(x.Rows))
	}
	if err := viewSection(w, title); err != nil {
		return err
	}
	if x.Status != facts.StatusOK {
		return sessionLine(w, "  unavailable: "+string(x.Status)+" "+x.Reason)
	}
	if catalog {
		if err := sessionLine(w, "  catalog-only: sizes estimated from relpages; definitions skipped to avoid AccessShareLock"); err != nil {
			return err
		}
	}
	if len(x.Rows) == 0 {
		return sessionLine(w, "  none")
	}
	var rows [][]string
	var invalid, protected, unused bool
	nameWidth := 0
	for _, idx := range x.Rows {
		if idx.IdxScan != nil && *idx.IdxScan == 0 {
			if idx.IsPrimary || idx.IsUnique {
				protected = true
			} else {
				unused = true
			}
		}
		var flags []string
		if idx.IsPrimary {
			flags = append(flags, "PK")
		}
		if idx.IsUnique {
			flags = append(flags, "UNIQUE")
		}
		if !idx.IsValid {
			invalid = true
			flags = append(flags, "INVALID")
		}
		if len(flags) == 0 {
			flags = append(flags, "-")
		}
		name := escapeControl(idx.Name)
		if idx.Definition != "" {
			nameWidth = max(nameWidth, displayWidth(name))
		}
		rows = append(rows, []string{name, sizeOf(idx.Bytes), cell(idx.IdxScan), fmt.Sprint(idx.IsValid), strings.Join(flags, ",")})
	}
	if err := writeTableWithSublines(w, "  ", paletteFor(w), []string{"INDEX", "SIZE", "SCANS", "VALID", "FLAGS"}, rows, nil,
		AlignLeft, AlignRight, AlignRight, AlignLeft, AlignLeft); err != nil {
		return err
	}
	if !catalog && nameWidth > 0 {
		if err := sessionLine(w, "  definitions:"); err != nil {
			return err
		}
		width := termWidth(w)
		for i, idx := range x.Rows {
			if idx.Definition == "" {
				continue
			}
			label := padAligned(rows[i][0], nameWidth, AlignLeft)
			if err := writeDefinition(w, "    ", label+" : "+idx.Definition, width); err != nil {
				return err
			}
		}
	}
	if invalid {
		if err := sessionLine(w, "  INVALID (!indisvalid): check for interrupted build or validation."); err != nil {
			return err
		}
	}
	if protected {
		if err := sessionLine(w, "  PK/UNIQUE may enforce integrity even at zero scans."); err != nil {
			return err
		}
	}
	if unused {
		if err := sessionLine(w, "  Other zero-scan index: candidate for workload review only."); err != nil {
			return err
		}
	}
	if protected || unused {
		return sessionLine(w, "  Node-local counts since unknown reset. No standby counters.")
	}
	return nil
}

func formatTableRows(v float32) string {
	f := float64(v)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "-"
	}
	return fmt.Sprintf("%.0f", math.Round(f))
}

func blockIOSummary(hit, read *int64) string {
	if hit == nil && read == nil {
		return "-"
	}
	if hit != nil && read != nil && *hit >= 0 && *read >= 0 {
		total := float64(*hit) + float64(*read)
		if total > 0 {
			return fmt.Sprintf("hit=%d read=%d (%.1f%%)", *hit, *read, float64(*hit)*100/total)
		}
		return fmt.Sprintf("hit=%d read=%d (-)", *hit, *read)
	}
	return fmt.Sprintf("hit=%s read=%s", int64Ptr(hit), int64Ptr(read))
}
