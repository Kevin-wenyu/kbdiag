package report

import (
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// seqView is the seq text layout (plan 2026-09-27 appendix B.15): the
// sequences that used the most of their range first.
type seqView struct {
	l          facts.SeqList
	limit      int
	target     string
	schemas    []string
	allSchemas bool
}

func (r *Report) SetSeq(l facts.SeqList, limit int) {
	r.SetSeqScope(l, limit, "")
}

func (r *Report) SetSeqScope(l facts.SeqList, limit int, target string) {
	r.SetSeqScoped(l, limit, target, nil, false)
}

func (r *Report) SetSeqScoped(l facts.SeqList, limit int, target string, schemas []string, allSchemas bool) {
	v := &seqView{l: l, limit: limit, target: target, schemas: append([]string(nil), schemas...), allSchemas: allSchemas}
	r.constitution = v.write
}

func (v *seqView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	if err := writeConstitutionHeader(w, r, "object seq", width, r.missingProbes()); err != nil {
		return err
	}
	if v.l.Status != facts.StatusOK {
		return nil
	}
	if err := viewSection(w, fmt.Sprintf("SEQUENCES (%d)", len(v.l.Rows))); err != nil {
		return err
	}
	scopeLabel := "non-system"
	if v.allSchemas {
		scopeLabel = "all"
	} else if len(v.schemas) > 0 {
		scopeLabel = escapeControl(strings.Join(v.schemas, ", "))
	}
	if err := sessionLine(w, "  Most used first  (schemas: "+scopeLabel+")"); err != nil {
		return err
	}
	if r.Context.Role == "standby" {
		if err := sessionLine(w, "  on a standby a sequence reads up to 32 values ahead of the primary (and is not judged): run on the primary"); err != nil {
			return err
		}
	}
	shown := v.l.Rows
	if v.limit > 0 && len(shown) > v.limit {
		shown = shown[:v.limit]
	}
	if len(shown) == 0 {
		if v.target != "" {
			return sessionLine(w, "  no matching sequence in the searched schema scope")
		}
		return nil
	}
	var rows [][]string
	var subLines []string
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
		rows = append(rows, []string{escapeControl(s.Schemaname + "." + s.Sequencename), escapeControl(s.DataType), last, fmt.Sprint(limit), used, left})
		subLines = append(subLines, fmt.Sprintf("    increment=%d  cache=%d  cycle=%t", s.IncrementBy, s.CacheSize, s.Cycle))
	}
	header := []string{"SEQUENCE", "TYPE", "LAST", "LIMIT", "USED", "LEFT"}
	if err := writeTableWithSublines(w, "  ", paletteFor(w), header, rows, subLines,
		AlignLeft, AlignLeft, AlignRight, AlignRight, AlignRight, AlignRight); err != nil {
		return err
	}
	writeTruncated(w, len(v.l.Rows)-len(shown))
	return writeConstitutionNext(w, r, nil, width, 4)
}
