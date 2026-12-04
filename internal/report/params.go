package report

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// paramsView is the params text layout (plan 2026-09-27 appendix B.5): the
// parameters waiting for a restart first, then everything someone set.
type paramsView struct{ p facts.ParamsChanged }

func (r *Report) SetParams(p facts.ParamsChanged) {
	p = facts.RedactParams(p)
	v := &paramsView{p: p}
	r.layout = func(r *Report, w io.Writer) error { return v.write(w) }
}

func (v *paramsView) write(w io.Writer) error {
	if v.p.Status != facts.StatusOK {
		writeNotOKAs(w, "changed", v.p.Status, v.p.Reason)
		return nil
	}
	var pending [][]string
	for _, x := range v.p.Rows {
		if x.PendingRestart {
			pending = append(pending, []string{escapeControl(x.Name), paramDisplay(x), paramFile(x)})
		}
	}
	fmt.Fprintf(w, "\npending restart: %d\n", len(pending))
	if len(pending) > 0 {
		headers := []string{"name", "running", "file"}
		if tableFitsWidth("  ", headers, pending, layoutWidth(w)) {
			if err := domainTable(w, "  ", headers, pending); err != nil {
				return err
			}
		} else {
			for _, row := range pending {
				fmt.Fprintf(w, "  %s = %s\n", row[0], row[1])
				fmt.Fprintf(w, "    file=%s\n", row[2])
			}
		}
	}
	fmt.Fprintf(w, "\nchanged: %d parameters not at their default (sources other than default, override and this connection)\n", len(v.p.Rows))
	fmt.Fprintln(w, "  this connection sets application_name, default_transaction_read_only, lock_timeout and statement_timeout itself, so their configured values are not shown; per-role and per-database settings show only for this role and database")
	if len(v.p.Rows) == 0 {
		return nil
	}
	var rows [][]string
	for _, x := range v.p.Rows {
		rows = append(rows, []string{escapeControl(x.Name), paramDisplay(x), escapeControl(x.Source), paramFile(x)})
	}
	headers := []string{"name", "setting", "source", "file"}
	if tableFitsWidth("  ", headers, rows, layoutWidth(w)) {
		if err := domainTable(w, "  ", headers, rows); err != nil {
			return err
		}
	} else {
		for _, row := range rows {
			fmt.Fprintf(w, "  %s = %s\n", row[0], row[1])
			fmt.Fprintf(w, "    source=%s  file=%s\n", row[2], row[3])
		}
	}
	if len(v.p.Redacted()) > 0 {
		fmt.Fprintln(w, "  only the parameters this account may read: superuser-only ones are not listed")
	}
	return nil
}

// paramFile is file:line, the file's base name (they sit in data_directory);
// "?" when this account may not read it, "-" when the value is not from a file.
func paramFile(x facts.Param) string {
	switch {
	case x.Sourcefile != nil:
		f := escapeControl(filepath.Base(*x.Sourcefile))
		if x.Sourceline != nil {
			f += fmt.Sprintf(":%d", *x.Sourceline)
		}
		return f
	case x.Source == "configuration file":
		return "?"
	}
	return "-"
}

// paramValue shows an empty setting as ” so it is not read as a gap,
// without clipping values > 60 runes before outer 80-col wrapping.
func paramValue(s *string) string {
	if s == nil {
		return "-"
	}
	if *s == "" {
		return "''"
	}
	return escapeControl(*s)
}

// Parameter storage units are multipliers (e.g. 32768 * 8kB), not bytes.
func paramDisplay(x facts.Param) string {
	value := paramValue(x.Setting)
	if x.Unit == nil || x.Setting == nil {
		return value
	}
	unit := *x.Unit
	for _, suffix := range []struct {
		name  string
		bytes float64
	}{{"kB", 1024}, {"MB", 1 << 20}, {"GB", 1 << 30}, {"B", 1}} {
		if !strings.HasSuffix(unit, suffix.name) {
			continue
		}
		prefix := strings.TrimSuffix(unit, suffix.name)
		mult := 1.0
		if prefix != "" {
			v, err := strconv.ParseFloat(prefix, 64)
			if err != nil {
				break
			}
			mult = v
		}
		n, err := strconv.ParseFloat(*x.Setting, 64)
		if err == nil {
			return size(n * mult * suffix.bytes)
		}
		break
	}
	if unit != "" {
		return value + " " + escapeControl(unit)
	}
	return value
}
