package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// licenseView is the license text layout: the days left first, then what
// the license says, in the archive settings style.
type licenseView struct{ i facts.LicenseInfo }

func (r *Report) SetLicense(i facts.LicenseInfo) {
	v := &licenseView{i: i}
	r.layout = func(r *Report, w io.Writer) error { return v.write(w) }
}

func (v *licenseView) write(w io.Writer) error {
	if v.i.Status != facts.StatusOK || len(v.i.Rows) == 0 {
		writeNotOKAs(w, "license", v.i.Status, v.i.Reason)
		return nil
	}
	l := v.i.Rows[0]
	left := "-"
	switch {
	case l.ValidDays == nil:
		left = "- (get_license_validdays() returned NULL)"
	case *l.ValidDays == -2:
		left = "permanent"
	case *l.ValidDays < 0:
		left = fmt.Sprintf("expired (%d)", *l.ValidDays)
	default:
		left = fmt.Sprintf("%d days", *l.ValidDays)
	}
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
	fmt.Fprintln(w, "\nlicense")
	writeKV(w, 0, [][2]string{
		{"left", left},
		{"file", str(l.File)},
		{"product", str(l.Product)},
		{"edition", str(l.Edition)},
		{"version", str(l.ProductVersion)},
		{"produced on", str(l.ProducedOn)},
		{"validity", period},
		{"floating base", base},
		{"mac", mac},
		{"max connections", conns},
	})
	fmt.Fprintln(w, "  KES checks the license only when the instance starts")
	fmt.Fprintln(w, "  note: file path and MAC are shown verbatim (not redacted); scrub before sharing")
	return nil
}
