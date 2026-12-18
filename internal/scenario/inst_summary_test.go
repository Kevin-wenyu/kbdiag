package scenario

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestInstSummaryIdentityAndHighlights(t *testing.T) {
	c := v02Context("primary", "reader", "remote")
	c.Caps = facts.Capabilities{FullVersion: "KingbaseES V009R002C016B0014 full server build, compiled for x86_64", DatabaseMode: "oracle", ServerVersionNum: 120001, XIDBytes: 8}
	d := InstSummaryData{
		Info:    facts.InstInfo{Status: facts.StatusOK, Rows: []facts.Info{{Version: c.Version, MaxConnections: 100, Connections: 5}}},
		Params:  facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{{Name: "shared_buffers", PendingRestart: true}}},
		License: facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(5)}}},
	}
	r := InstSummary(c, d)
	if r.Command != "inst.summary" || r.Verdict != rule.VerdictWARN {
		t.Fatal(r.Command, r.Verdict)
	}
	if r.Data["inst.identity"].Rows[0][0] != c.Caps.FullVersion || r.Data["inst.identity"].Rows[0][2] != "oracle" {
		t.Fatal("lost full identity", r.Data["inst.identity"])
	}
	var out bytes.Buffer
	if err := report.RenderInstSummary(r, &out); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"INSTANCE", "oracle", "shared_buffers", "changed=1", "pending_restart=1", "5 days", "NEXT\n", "kbdiag server params", "kbdiag server license"} {
		if !strings.Contains(out.String(), s) {
			t.Fatalf("missing %q: %s", s, out.String())
		}
	}
}

func TestDomainSummaryGoldens(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "reader", "remote")
	for name, r := range map[string]*report.Report{
		"ha_summary_missing":    HASummary(c, CollectHASummary(context.Background(), HASummarySources{})),
		"maint_summary_primary": maintFixture(t, false, 0),
		"maint_summary_warn":    maintFixture(t, true, 0),
		"maint_summary_missing": MaintSummary(c, CollectMaintSummary(context.Background(), MaintSummarySources{}), MaintSummaryOptions{Schemas: []string{"public", "sales"}}),
		"inst_summary_missing":  InstSummary(c, CollectInstSummary(context.Background(), InstSummarySources{})),
	} {
		var out bytes.Buffer
		if err := r.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join("testdata", name+".txt.golden")
		if *update {
			if err := os.WriteFile(path, out.Bytes(), 0644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(want, out.Bytes()) {
			t.Errorf("text differs from %s", path)
		}
	}
}

func TestInstSummary80ColsLicenseAndParams(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	c := v02Context("primary", "system", "local")
	c.Caps = facts.Capabilities{FullVersion: "KingbaseES V009R002C016", DatabaseMode: "oracle", ServerVersionNum: 120001, XIDBytes: 8}
	longPath := "/opt/kingbase/KESRealPro/V009R002C016/Server/license_dir/enterprise_prod_license.dat"
	longLibs := "plugin_alpha, plugin_beta, plugin_gamma, plugin_delta, plugin_epsilon_tail_marker"
	d := InstSummaryData{
		Info:    facts.InstInfo{Status: facts.StatusOK, Rows: []facts.Info{{Version: "V009R002C016", MaxConnections: 100, Connections: 2}}},
		Params:  facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{{Name: "shared_preload_libraries", Setting: &longLibs, Source: "configuration file", PendingRestart: false}}},
		License: facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(171), File: &longPath, Edition: str("Enterprise"), MAC: str("52:54:00:12:34:56")}}},
	}
	r := InstSummary(c, d)
	var out bytes.Buffer
	if err := r.WriteText(&out); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	var joinedParts []string
	for _, l := range strings.Split(text, "\n") {
		joinedParts = append(joinedParts, strings.TrimSpace(l))
	}
	joined := strings.Join(joinedParts, "")
	if !strings.Contains(joined, "enterprise_prod_license.dat") {
		t.Errorf("license path clipped in:\n%s", text)
	}
	if !strings.Contains(joined, "plugin_epsilon_tail_marker") {
		t.Errorf("long param tail clipped in:\n%s", text)
	}
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if len(line) > 80 {
			t.Errorf("line exceeds 80 cols (%d): %q", len(line), line)
		}
	}
}

func TestInstSummaryPrimaryGolden(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "system", "local")
	c.Caps = facts.Capabilities{FullVersion: "KingbaseES V009R002C016", DatabaseMode: "pg", ServerVersionNum: 120001, XIDBytes: 8}
	d := InstSummaryData{
		Info:    facts.InstInfo{Status: facts.StatusOK, Rows: []facts.Info{{Version: "V009R002C016", MaxConnections: 100, Connections: 8}}},
		Params:  facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{{Name: "work_mem", Setting: str("64MB"), Source: "configuration file"}}},
		License: facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2), Edition: str("Enterprise")}}},
	}
	assertGolden(t, "inst_summary_primary", InstSummary(c, d))
}

func TestServerWidthsAndPendingPriority(t *testing.T) {
	c := v02Context("primary", "system", "local")
	p := facts.ParamsChanged{Status: facts.StatusOK}
	for i := 0; i < 5; i++ {
		p.Rows = append(p.Rows, facts.Param{Name: fmt.Sprintf("ordinary%d", i)})
	}
	p.Rows = append(p.Rows, facts.Param{Name: "pending_last", PendingRestart: true, Setting: str("密码\x1b[2J")})
	d := InstSummaryData{Info: facts.InstInfo{Status: facts.StatusOK, Rows: []facts.Info{{StartTime: time.Unix(100, 0)}}}, License: licenseNode1(0), Params: p}
	for _, width := range []int{40, 60, 80, 100, 120, 160} {
		t.Setenv("COLUMNS", fmt.Sprint(width))
		for _, r := range []*report.Report{InstSummary(c, d), Params(c, p), License(c, d.License)} {
			var out bytes.Buffer
			if err := r.WriteText(&out); err != nil {
				t.Fatal(err)
			}
			s := out.String()
			if strings.Contains(s, "\x1b") {
				t.Fatal(s)
			}
			for _, line := range strings.Split(s, "\n") {
				if textWidth(line) > width {
					t.Errorf("%s at %d: %s", r.Command, width, line)
				}
			}
			if r.Command == "inst.summary" && (!strings.Contains(s, "uptime      : 0s") || !strings.Contains(s, "1 omitted") || !strings.Contains(s, "pending_last") || strings.Contains(s, "ordinary4")) {
				t.Fatal(s)
			}
		}
	}
}
