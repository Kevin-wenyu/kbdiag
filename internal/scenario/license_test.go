package scenario

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// licenseNode1 is what the probe reads from the node1 capture
// (e2e/testdata/captures/v02/license_node1_sys_info.txt, redacted): a
// permanent SALES enterprise license, not bound to a MAC. The parsing
// itself is tested in internal/probe.
func licenseNode1(days int64) facts.LicenseInfo {
	s := func(v string) *string { return &v }
	f := false
	return facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{
		ValidDays: &days, File: s("/home/kingbase/cluster/install/kingbase/bin/../../license.dat"), Product: s("KingbaseES V8"),
		Edition: s("SALES-企业版 V8R6"), ProductVersion: s("V008R006C"), ProducedOn: s("2021-10-13"), ValidityPeriod: s("0"),
		FloatingBase: &f, MAC: s("00:00:00:00:00:00"), MaxConnections: s("0"),
	}}}
}

func TestLicenseText(t *testing.T) {
	cases := []struct {
		golden  string
		ctx     facts.Context
		in      facts.LicenseInfo
		verdict rule.Verdict
	}{
		{"license_primary", v02Context("primary", "system", "local"), licenseNode1(-2), rule.VerdictOK},
		{"license_standby_ro", v02Context("standby", "kbdiag_ro", "remote"), licenseNode1(-2), rule.VerdictOK},
		{"license_expiring", v02Context("primary", "system", "local"), func() facts.LicenseInfo {
			i := licenseNode1(12)
			e, d, m, b := "TEST-企业版 V9", "180", "52:54:00:12:34:56", true
			i.Rows[0].Edition, i.Rows[0].ValidityPeriod, i.Rows[0].MAC, i.Rows[0].FloatingBase = &e, &d, &m, &b
			return i
		}(), rule.VerdictWARN},
		{"license_expired", v02Context("standby", "system", "local"), licenseNode1(-1), rule.VerdictFAIL},
		{"license_error", v02Context("primary", "system", "local"), facts.LicenseInfo{Status: facts.StatusError, Reason: "undefined_function"}, rule.VerdictUNKNOWN},
		{"license_edges", v02Context("primary", "system", "local"), facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{
			ValidDays: nil, Product: func() *string { v := "KES\x1b[2J‮"; return &v }(),
		}}}, rule.VerdictUNKNOWN},
	}
	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			rep := License(c.ctx, c.in)
			assertGolden(t, c.golden, rep)
			if rep.Verdict != c.verdict {
				t.Errorf("verdict = %s, want %s", rep.Verdict, c.verdict)
			}
		})
	}
}

func TestLicenseTodayAndMissing(t *testing.T) {
	for want, in := range map[string]facts.LicenseInfo{"today": licenseNode1(0), "unavailable (no row returned)": {Status: facts.StatusOK}} {
		var b bytes.Buffer
		if err := License(v02Context("primary", "system", "local"), in).WriteText(&b); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), want) {
			t.Fatal(b.String())
		}
	}
}
