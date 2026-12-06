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
	v := &progressView{p: p, cp: cp}
	r.layout = func(r *Report, w io.Writer) error { return v.write(r, w) }
}

func (v *progressView) write(r *Report, w io.Writer) error {
	var ops []facts.Operation
	for _, p := range []struct {
		id string
		l  facts.ProgressList
	}{{"running", v.p}, {"checkpoint", v.cp}} {
		if p.l.Status != facts.StatusOK {
			writeNotOKAs(w, p.id, p.l.Status, p.l.Reason)
			continue
		}
		ops = append(ops, p.l.Rows...)
	}
	if len(ops) == 0 {
		switch {
		case v.p.Status == facts.StatusOK && v.cp.Status == facts.StatusOK:
			fmt.Fprintln(w, "\nNo running operations observed (collected progress views only)")
		case v.p.Status == facts.StatusOK || v.cp.Status == facts.StatusOK:
			fmt.Fprintln(w, "\nNo running operations observed in collected progress views (incomplete coverage)")
		}
		return nil
	}
	fmt.Fprintln(w, "\nrunning")
	writeKV(w, 0, [][2]string{{"count", fmt.Sprint(len(ops))}})
	var rows [][]string
	hasWaiting := false
	for _, o := range ops {
		phase := "?"
		if o.Phase != nil {
			phase = escapeControl(*o.Phase)
			if o.WaitingLockers != nil && *o.WaitingLockers > 0 {
				hasWaiting = true
				phase += fmt.Sprintf(" (%d waiting txns)", *o.WaitingLockers)
			}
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
			domainASCII(fmt.Sprint(o.PID)),
			domainASCII(escapeControl(o.Command)),
			domainASCII(cell(o.Datname)),
			domainASCII(cell(o.Relation)),
			domainASCII(phase),
			domainASCII(prog),
			domainASCII(running(o.RunningS)),
		})
	}
	cols := []TableCol{
		{Title: "pid", Align: AlignLeft},
		{Title: "command", Align: AlignLeft},
		{Title: "database", Align: AlignLeft},
		{Title: "relation", Align: AlignLeft},
		{Title: "phase", Align: AlignLeft},
		{Title: "progress", Align: AlignRight},
		{Title: "running", Align: AlignRight},
	}
	if err := writeAlignedTable(w, "  ", cols, rows, layoutWidth(w)); err != nil {
		return err
	}
	if hasWaiting {
		if cmd, ok := r.formatNextCommand("kbdiag lock"); ok {
			fmt.Fprintf(w, "next: %s  # inspect transactions holding back waiting index build\n", cmd)
		} else {
			fmt.Fprintln(w, "next: # target database name contains unsupported characters; inspect raw identifiers with --json")
		}
	}
	return nil
}
