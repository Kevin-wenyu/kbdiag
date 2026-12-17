package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// RenderInstSummary reads only the merged, redacted probes.
func RenderInstSummary(r *Report, w io.Writer) error {
	if err := writeConstitutionHeader(w, r, "server", termWidth(w), r.missingProbes()); err != nil {
		return err
	}
	if err := viewSection(w, "INSTANCE"); err != nil {
		return err
	}
	id := r.Data["inst.identity"].firstRow()
	info := r.Data[facts.InstInfoID].firstRow()
	started := fullCell(info["start_time"])
	uptime := "-"
	if started == "" || started == "0001-01-01T00:00:00Z" {
		started = "-"
	} else if s, ok := number(info["uptime_s"]); ok && started != "-" {
		uptime = duration(s)
	}
	connections := "-"
	if info != nil {
		connections = fullCell(info["connections"]) + "/" + fullCell(info["max_connections"])
	}
	if err := writeViewKV(w, []viewKVItem{
		{"version", fullCell(id["full_version"])},
		{"mode", fullCell(id["database_mode"])},
		{"role", r.Context.Role},
		{"started", started}, {"uptime", uptime},
		{"connections", connections}, {"data_dir", fullCell(info["data_directory"])},
	}); err != nil {
		return err
	}
	if err := viewSection(w, "LICENSE"); err != nil {
		return err
	}
	p := r.Data[facts.LicenseInfoID]
	if row := p.firstRow(); row != nil {
		days, _ := row["valid_days"].(*int64)
		if err := writeViewKV(w, []viewKVItem{
			{"left", licenseLeft(days)}, {"edition", fullCell(row["edition"])},
			{"file", fullCell(row["file"])}, {"max connections", fullCell(row["max_connections"])},
		}); err != nil {
			return err
		}
	} else if err := serverUnavailable(w, p); err != nil {
		return err
	}
	if err := writeParamSummary(w, r.Data[facts.ParamsChangedID]); err != nil {
		return err
	}
	return writeNextSteps(w, r, []Next{{Command: "kbdiag server params"}, {Command: "kbdiag server license"}}, termWidth(w), 0)
}

func writeParamSummary(w io.Writer, p Probe) error {
	if p.Status != facts.StatusOK {
		if err := viewSection(w, "PARAMETERS"); err != nil {
			return err
		}
		return serverUnavailable(w, p)
	}
	rows := p.rows()
	pending := 0
	for _, x := range rows {
		if x["pending_restart"] == true {
			pending++
		}
	}
	if err := viewSection(w, fmt.Sprintf("PARAMETERS  changed=%d  pending_restart=%d", len(rows), pending)); err != nil {
		return err
	}
	var shown [][]string
	for _, priority := range []bool{true, false} {
		for _, x := range rows {
			if len(shown) == 5 {
				break
			}
			if x["pending_restart"] == priority {
				shown = append(shown, []string{fullCell(x["name"]), fullCell(x["setting"]), fullCell(x["unit"]), fullCell(x["pending_restart"])})
			}
		}
	}
	if len(shown) == 0 {
		return nil
	}
	if err := writeTableWithSublines(w, "  ", paletteFor(w), []string{"NAME", "SETTING", "UNIT", "PENDING"}, shown, nil, AlignLeft, AlignLeft, AlignLeft, AlignLeft); err != nil {
		return err
	}
	if n := len(rows) - len(shown); n > 0 {
		return sessionLine(w, fmt.Sprintf("  %d omitted", n))
	}
	return nil
}
