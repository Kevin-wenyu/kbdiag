package report

import (
	"fmt"
	"io"
	"math"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// seqView is the seq text layout (plan 2026-09-27 appendix B.15): the
// sequences that used the most of their range first.
type seqView struct {
	l      facts.SeqList
	limit  int
	target string
}

func (r *Report) SetSeq(l facts.SeqList, limit int) {
	r.SetSeqScope(l, limit, "")
}

func (r *Report) SetSeqScope(l facts.SeqList, limit int, target string) {
	v := &seqView{l: l, limit: limit, target: target}
	r.layout = func(r *Report, w io.Writer) error { return v.write(r, w) }
}

func (v *seqView) write(r *Report, w io.Writer) error {
	title := "sequences in " + escapeControl(r.Context.Database)
	if r.Context.Database == "" {
		title = "sequences"
	}
	if v.l.Status != facts.StatusOK {
		writeNotOKAs(w, title, v.l.Status, v.l.Reason)
		return nil
	}
	width := max(20, termWidth(w))
	fmt.Fprintf(w, "\n%s: %d, most used first\n", title, len(v.l.Rows))
	if r.Context.Role == "standby" {
		if err := domainLine(w, "  on a standby a sequence reads up to 32 values ahead of the primary (and is not judged): run on the primary", width); err != nil {
			return err
		}
	}
	shown := v.l.Rows
	if v.limit > 0 && len(shown) > v.limit {
		shown = shown[:v.limit]
	}
	if len(shown) == 0 {
		if v.target != "" {
			return domainLine(w, "  no matching sequence in the searched schema scope", width)
		}
		return nil
	}
	var rows [][]string
	for _, s := range shown {
		last, used, left := "-", "-", "no value yet"
		switch l, u, ok := rule.SeqLeft(s); {
		case !s.Readable:
			last, used, left = "?", "?", "?"
		case ok:
			last = fmt.Sprint(*s.LastValue)
			used = fmt.Sprintf("%.2f%%", math.Floor(u*10000)/100)
			left = count(l)
			if s.Cycle {
				left += " (cycles)"
			}
		}
		limit := s.MaxValue
		if s.IncrementBy < 0 {
			limit = s.MinValue
		}
		rows = append(rows, []string{
			domainASCII(escapeControl(s.Schemaname + "." + s.Sequencename)),
			domainASCII(escapeControl(s.DataType)),
			domainASCII(last),
			domainASCII(fmt.Sprint(limit)),
			domainASCII(used),
			domainASCII(left),
		})
	}
	cols := []TableCol{
		{Title: "sequence", Align: AlignLeft},
		{Title: "type", Align: AlignLeft},
		{Title: "last", Align: AlignRight},
		{Title: "limit", Align: AlignRight},
		{Title: "used", Align: AlignRight},
		{Title: "left", Align: AlignRight},
	}
	if err := writeAlignedTable(w, "  ", cols, rows, layoutWidth(w)); err != nil {
		return err
	}
	writeTruncated(w, len(v.l.Rows)-len(shown))
	return nil
}
