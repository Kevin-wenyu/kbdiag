package report

import (
	"fmt"
	"io"
	"math"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// progressView is the progress text layout (plan 2026-09-27 appendix
// B.12): one line per operation, longest running first.
type progressView struct{ p, cp facts.ProgressList }

func (r *Report) SetProgress(p, cp facts.ProgressList) {
	r.constitution = (&progressView{p: p, cp: cp}).write
}

func (v *progressView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	if err := writeConstitutionHeader(w, r, "session progress", width, r.missingProbes()); err != nil {
		return err
	}
	if err := viewSection(w, "RUNNING"); err != nil {
		return err
	}
	var ops []facts.Operation
	for _, p := range []facts.ProgressList{v.p, v.cp} {
		if p.Status == facts.StatusOK {
			ops = append(ops, p.Rows...)
		}
	}
	if v.p.Status != facts.StatusOK || v.cp.Status != facts.StatusOK {
		if err := writeViewKV(w, []viewKVItem{{"coverage", "incomplete coverage"}}); err != nil {
			return err
		}
	}
	if len(ops) == 0 {
		if v.p.Status == facts.StatusOK || v.cp.Status == facts.StatusOK {
			if err := sessionLine(w, "  No running operations observed (collected progress views only)"); err != nil {
				return err
			}
		}
		return writeConstitutionNext(w, r, nil, width, 4)
	}
	if err := writeViewKV(w, []viewKVItem{{"count", fmt.Sprint(len(ops))}}); err != nil {
		return err
	}
	var rows [][]string
	hasWaiting := false
	for _, o := range ops {
		phase := "?"
		if o.Phase != nil {
			phase = escapeControl(*o.Phase)
		}
		if o.WaitingLockers != nil && *o.WaitingLockers > 0 {
			hasWaiting = true
			phase += fmt.Sprintf(" (%d waiting txns)", *o.WaitingLockers)
		}
		prog := "-"
		switch {
		case o.Phase == nil:
			prog = "?"
		case o.Done != nil && o.Total != nil:
			prog = fmt.Sprintf("%d / %d %s", *o.Done, *o.Total, escapeControl(o.Unit))
			if *o.Total > 0 {
				prog += fmt.Sprintf(" (%.0f%%)", math.Floor(float64(*o.Done)*100/float64(*o.Total)))
			}
		case o.Done != nil:
			prog = fmt.Sprintf("%d %s", *o.Done, escapeControl(o.Unit))
		}
		rows = append(rows, []string{
			fmt.Sprint(o.PID),
			escapeControl(o.Command),
			identifierCell(o.Datname),
			identifierCell(o.Relation),
			phase,
			prog,
			running(o.RunningS),
		})
	}

	header := []string{"PID", "COMMAND", "DATABASE", "RELATION", "PHASE", "PROGRESS", "RUNNING"}
	align := []Align{AlignLeft, AlignLeft, AlignLeft, AlignLeft, AlignLeft, AlignRight, AlignRight}
	var phases []string
	if !tableFitsWidth("  ", header, rows, width) {
		header = append(header[:4], header[5:]...)
		align = append(align[:4], align[5:]...)
		for i, row := range rows {
			phases = append(phases, "    Phase: "+row[4])
			rows[i] = append(row[:4], row[5:]...)
		}
	}
	if err := writeTableWithSublines(w, "  ", paletteFor(w), header, rows, phases, align...); err != nil {
		return err
	}
	var next []string
	if hasWaiting {
		next = append(next, "kbdiag lock --tree")
	}
	for _, o := range ops {
		if o.PID > 0 {
			next = append(next, fmt.Sprintf("kbdiag session %d", o.PID))
			break
		}
	}
	return writeConstitutionNext(w, r, next, width, 4)
}
