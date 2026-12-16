package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// writeTopObjects is the top-objects text layout (plan 2026-09-27 appendix
// B.8): the largest tables with what their size is made of, then the
// largest indexes.
func (r *Report) writeTopObjects(w io.Writer) error {
	pal := paletteFor(w)
	width := termWidth(w)
	in := ""
	if r.Context.Database != "" {
		in = " (" + escapeControl(r.Context.Database) + ")"
	}
	p := r.Data[facts.ObjectTablesID]
	if err := writeSection(w, pal, "TABLES"+strings.ToUpper(in)); err != nil {
		return err
	}
	if p.Status != facts.StatusOK {
		_ = writeKVBlock(w, "  ", []kvItem{{Key: "status", Value: string(p.Status)}, {Key: "reason", Value: reasonOf(p)}}, width)
		r.lockHint(w, p)
	} else {
		_ = writeKVBlock(w, "  ", []kvItem{{Key: "count", Value: fmt.Sprintf("%d (largest first, total = heap + indexes + TOAST)", len(p.Rows)+p.Truncated)}}, width)
		writeCandidateCoverage(w, p)
		var rows [][]string
		for _, row := range p.rows() {
			rows = append(rows, []string{fitWidth(escapeControl(cell(row["schemaname"])+"."+cell(row["relname"])), 2*maxName), relkind(cell(row["relkind"])),
				bytesCell(row["total_bytes"]), bytesCell(row["table_bytes"]), bytesCell(row["index_bytes"]), bytesCell(row["toast_bytes"]), cell(row["reltuples"])})
		}
		if len(rows) > 0 {
			cols := []TableCol{
				{Title: "table", Align: AlignLeft},
				{Title: "kind", Align: AlignLeft},
				{Title: "total", Align: AlignRight},
				{Title: "heap", Align: AlignRight},
				{Title: "indexes", Align: AlignRight},
				{Title: "toast", Align: AlignRight},
				{Title: "rows (est.)", Align: AlignRight},
			}
			if err := writeAlignedTable(w, "  ", cols, rows, width); err != nil {
				return err
			}
		}
		writeTruncated(w, p.Truncated)
		for _, row := range p.rows() {
			if cell(row["relkind"]) == "p" {
				fmt.Fprintln(w, "  note: a partitioned table holds no heap itself; its partitions are listed separately")
				break
			}
		}
	}
	p = r.Data[facts.ObjectIndexesID]
	if err := writeSection(w, pal, "INDEXES"+strings.ToUpper(in)); err != nil {
		return err
	}
	if p.Status != facts.StatusOK {
		_ = writeKVBlock(w, "  ", []kvItem{{Key: "status", Value: string(p.Status)}, {Key: "reason", Value: reasonOf(p)}}, width)
		r.lockHint(w, p)
		return nil
	}
	_ = writeKVBlock(w, "  ", []kvItem{{Key: "count", Value: fmt.Sprintf("%d (largest first)", len(p.Rows)+p.Truncated)}}, width)
	writeCandidateCoverage(w, p)
	var rows [][]string
	for _, row := range p.rows() {
		rows = append(rows, []string{fitWidth(escapeControl(cell(row["schemaname"])+"."+cell(row["relname"])), 2*maxName), name(row["table_name"]), bytesCell(row["bytes"])})
	}
	if len(rows) > 0 {
		cols := []TableCol{
			{Title: "index", Align: AlignLeft},
			{Title: "table", Align: AlignLeft},
			{Title: "size", Align: AlignRight},
		}
		if err := writeAlignedTable(w, "  ", cols, rows, width); err != nil {
			return err
		}
	}
	writeTruncated(w, p.Truncated)
	if err := writeCompactFindings(w, pal, r.Findings, width); err != nil {
		return err
	}
	var next []nextEntry
	for _, f := range r.Findings {
		for _, n := range f.Next {
			next = append(next, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
		}
	}
	return writeNextSection(w, pal, r, next, width)
}

// lockHint points at locks when a size function waited out lock_timeout:
// some relation is held under an exclusive lock.
func (r *Report) lockHint(w io.Writer, p Probe) {
	if strings.Contains(reasonOf(p), "55P03") {
		writeNextLine(w, paletteFor(w), r, "  ", "kbdiag lock", "inspect lock holders after 55P03", termWidth(w))
	}
}

func writeCandidateCoverage(w io.Writer, p Probe) {
	if missing, ok := p.Meta["missing"]; ok {
		mode := "estimate"
		if p.Meta["exact"] == true {
			mode = "exact"
		}
		fmt.Fprintf(w, "  %s candidates=%v missing=%v\n", mode, p.Meta["candidates"], missing)
	}
}
