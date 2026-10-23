package rule

import (
	"math"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func licenseOf(days *int64) facts.LicenseInfo {
	file, ed := "/opt/license.dat", "SALES-企业版 V8R6"
	return facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: days, File: &file, Edition: &ed}}}
}

func TestLicense(t *testing.T) {
	d := func(n int64) *int64 { return &n }
	cases := []struct {
		name    string
		in      facts.LicenseInfo
		verdict Verdict
		id      string
		symptom string
	}{
		{"permanent", licenseOf(d(-2)), VerdictOK, "", ""},
		{"expired, as the FAQ gives it", licenseOf(d(-1)), VerdictFAIL, "license.expired", "has expired"},
		{"another negative value", licenseOf(d(-3)), VerdictFAIL, "license.expired", "has expired"},
		{"far past", licenseOf(d(math.MinInt64)), VerdictFAIL, "license.expired", "has expired"},
		{"expires today", licenseOf(d(0)), VerdictWARN, "license.expiring", "expires today"},
		{"one day", licenseOf(d(1)), VerdictWARN, "license.expiring", "expires in 1 day:"},
		{"at the server's line", licenseOf(d(30)), VerdictWARN, "license.expiring", "expires in 30 days"},
		{"one past the line", licenseOf(d(31)), VerdictOK, "", ""},
		{"years left", licenseOf(d(math.MaxInt64)), VerdictOK, "", ""},
		{"NULL days", licenseOf(nil), VerdictUNKNOWN, "", ""},
		{"collected but no row", facts.LicenseInfo{Status: facts.StatusOK}, VerdictUNKNOWN, "", ""},
		{"function missing (error)", facts.LicenseInfo{Status: facts.StatusError, Reason: "undefined_function"}, VerdictUNKNOWN, "", ""},
		{"skipped", facts.LicenseInfo{Status: facts.StatusSkipped}, VerdictUNKNOWN, "", ""},
		{"not applicable is not OK either", facts.LicenseInfo{Status: facts.StatusNotApplicable}, VerdictUNKNOWN, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := License(c.in)
			if r.Verdict != c.verdict {
				t.Fatalf("verdict = %s, want %s", r.Verdict, c.verdict)
			}
			if c.id == "" {
				if len(r.Findings) != 0 {
					t.Fatalf("findings = %+v", r.Findings)
				}
				return
			}
			if len(r.Findings) != 1 || r.Findings[0].ID != c.id || !strings.Contains(r.Findings[0].Symptom, c.symptom) {
				t.Fatalf("findings = %+v", r.Findings)
			}
			f := r.Findings[0]
			ev := f.Evidence[0]
			if ev.ProbeID != facts.LicenseInfoID || ev.Fields["valid_days"] != *c.in.Rows[0].ValidDays {
				t.Errorf("evidence = %+v", ev)
			}
			if len(f.Next) != 2 || f.Next[0].Kind != "fix" || !strings.Contains(f.Next[0].SQL, "sys_reload_license") || !strings.Contains(f.Next[0].Note, "not tried by kbdiag") || f.Next[1].SQL != "SELECT get_license_validdays()" {
				t.Errorf("next = %+v", f.Next)
			}
		})
	}
}
