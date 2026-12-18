package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func (r *Report) SetLicense(i facts.LicenseInfo) {
	r.constitution = func(r *Report, w io.Writer) error {
		if err := writeConstitutionHeader(w, r, "server license", termWidth(w), r.missingProbes()); err != nil {
			return err
		}
		if err := viewSection(w, "LICENSE"); err != nil {
			return err
		}
		if i.Status != facts.StatusOK || len(i.Rows) == 0 {
			return serverUnavailable(w, r.Data[facts.LicenseInfoID])
		}
		if err := writeLicense(w, i.Rows[0]); err != nil {
			return err
		}
		return writeConstitutionNext(w, r, nil, termWidth(w), 0)
	}
}

func serverUnavailable(w io.Writer, p Probe) error {
	reason := "no row returned"
	if p.Status != facts.StatusOK && reasonOf(p) != "" {
		reason = reasonOf(p)
	}
	return sessionLine(w, "  unavailable ("+reason+")")
}

func licenseLeft(days *int64) string {
	switch {
	case days == nil:
		return "unknown"
	case *days == -2:
		return "permanent"
	case *days < 0:
		return fmt.Sprintf("expired (%d)", *days)
	case *days == 0:
		return "today"
	default:
		return fmt.Sprintf("%d days", *days)
	}
}

func writeLicense(w io.Writer, l facts.License) error {
	str := func(p *string) string {
		if p == nil {
			return "-"
		}
		return escapeControl(*p)
	}
	// 有效期间 0, an all-zero MAC and 最大连接数 0 are shown as they are:
	// what 0 means there is not documented (node1's permanent license has
	// all three).
	period := str(l.ValidityPeriod)
	// the two ways the period counts: KES FAQ 4.6
	base := "-"
	if l.FloatingBase != nil {
		base = "off (counts from the production date)"
		if *l.FloatingBase {
			base = "on (counts from the day it was loaded)"
		}
	}
	mac, conns := str(l.MAC), str(l.MaxConnections)
	if err := writeViewKV(w, []viewKVItem{
		{"left", licenseLeft(l.ValidDays)},
		{"file", str(l.File)},
		{"product", str(l.Product)},
		{"edition", str(l.Edition)},
		{"version", str(l.ProductVersion)},
		{"produced on", str(l.ProducedOn)},
		{"validity", period},
		{"floating base", base},
		{"mac", mac},
		{"max connections", conns},
	}); err != nil {
		return err
	}
	if err := sessionLine(w, "  KES checks the license only when the instance starts"); err != nil {
		return err
	}
	return sessionLine(w, "  File path and MAC are shown verbatim. Scrub before sharing.")
}
