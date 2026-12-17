package report

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

type paramsView struct{ p facts.ParamsChanged }

func (r *Report) SetParams(p facts.ParamsChanged) {
	v := paramsView{p: facts.RedactParams(p)}
	r.constitution = func(r *Report, w io.Writer) error {
		if err := writeConstitutionHeader(w, r, "server params", termWidth(w), r.missingProbes()); err != nil {
			return err
		}
		if err := v.write(w); err != nil {
			return err
		}
		if len(v.p.Redacted()) > 0 {
			if err := sessionLine(w, "  Limited privileges. Superuser-only parameters or source locations may be hidden."); err != nil {
				return err
			}
		}
		var steps []Next
		for _, f := range r.Findings {
			for _, n := range f.Next {
				if n.Kind == "verify" && n.SQL != "" {
					steps = append(steps, n)
				}
			}
		}
		if len(steps) == 0 {
			return nil
		}
		return writeNextSteps(w, r, steps, termWidth(w), 0)
	}
}

func (v *paramsView) write(w io.Writer) error {
	p := v.p
	if p.Status != facts.StatusOK {
		return viewSection(w, "PARAMETERS  unavailable")
	}
	if p.Named && len(p.Rows) == 1 {
		x := p.Rows[0]
		if err := viewSection(w, "PARAMETER (diagnostic session)"); err != nil {
			return err
		}
		if err := writeViewKV(w, []viewKVItem{
			{"name", x.Name}, {"unit", fullCell(x.Unit)},
			{"source", x.Source}, {"file", paramFile(x)}, {"context", x.Context},
			{"boot_val", paramValue(x.BootVal)}, {"reset_val", paramValue(x.ResetVal)},
			{"pending_restart", strconv.FormatBool(x.PendingRestart)},
		}); err != nil {
			return err
		}
		// Keep quoted fragments intact, including significant spaces.
		_, err := fmt.Fprintf(w, "  %-15s : %s\n", "setting", namedSetting(x.Setting, termWidth(w)))
		return err
	}
	var rows [][]string
	var notes []string
	pending := 0
	for _, x := range p.Rows {
		if x.PendingRestart {
			pending++
		}
		rows = append(rows, []string{escapeControl(x.Name), paramDisplay(x), escapeControl(x.Source), paramFile(x), strconv.FormatBool(x.PendingRestart)})
		notes = append(notes, fmt.Sprintf("    context=%s  boot_val=%s  reset_val=%s", escapeControl(x.Context), paramValue(x.BootVal), paramValue(x.ResetVal)))
	}
	if err := viewSection(w, fmt.Sprintf("PARAMETERS  changed=%d  pending_restart=%d", len(rows), pending)); err != nil {
		return err
	}
	if err := sessionLine(w, "  Non-default settings visible to this role and database. Session overrides hide configured application_name, default_transaction_read_only, lock_timeout and statement_timeout."); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	headers := []string{"NAME", "SETTING", "SOURCE", "FILE", "PENDING"}
	if !tableFitsWidth("  ", headers, rows, termWidth(w)) {
		headers = []string{"NAME", "SOURCE", "FILE", "PENDING"}
		for i, row := range rows {
			notes[i] = "    setting=" + row[1] + "  " + strings.TrimSpace(notes[i])
			rows[i] = []string{row[0], row[2], row[3], row[4]}
		}
	}
	return writeTableWithSublines(w, "  ", paletteFor(w), headers, rows, notes)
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

// Quote each segment before the domain renderer wraps prose, so it
// cannot trim significant spaces. Adjacent quoted segments concatenate.
func namedSetting(value *string, width int) string {
	if value == nil {
		return "-"
	}
	if *value == "" {
		return `""`
	}
	indent := strings.Repeat(" ", len("  pending_restart : "))
	limit := max(10, width-len(indent)-2)
	if len(*value) <= limit && isSimpleIdentifier(*value) && *value != "-" {
		return *value
	}
	var lines []string
	var part strings.Builder
	for _, r := range *value {
		q := strconv.QuoteToASCII(string(r))
		if part.Len() > 0 && part.Len()+len(q)-2 > limit {
			lines = append(lines, "\""+part.String()+"\"")
			part.Reset()
		}
		part.WriteString(q[1 : len(q)-1])
	}
	lines = append(lines, "\""+part.String()+"\"")
	return strings.Join(lines, "\n"+indent)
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
