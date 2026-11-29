package scenario

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	for _, s := range []string{"database_mode=oracle", "shared_buffers", "pending_restart=true", "valid_days=5", "[NEXT]"} {
		if !strings.Contains(out.String(), s) {
			t.Fatalf("missing %q: %s", s, out.String())
		}
	}
}

func TestDomainSummaryGoldens(t *testing.T) {
	c := v02Context("primary", "reader", "remote")
	for name, r := range map[string]*report.Report{
		"ha_summary_missing":    HASummary(c, CollectHASummary(context.Background(), HASummarySources{})),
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
