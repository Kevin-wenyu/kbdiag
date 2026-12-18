package scenario

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestMaintSummarySchemaScopeAndInstanceFreeze(t *testing.T) {
	c := v02Context("primary", "reader", "remote")
	d := CollectMaintSummary(context.Background(), MaintSummarySources{})
	d.VacuumTables = facts.VacuumTables{Status: facts.StatusOK, Rows: []facts.VacuumTable{
		{Schemaname: "public", Relname: "small"},
		{Schemaname: "sales", Relname: "overdue", NDeadTup: 10000, Reltuples: 100, Reloptions: []string{"autovacuum_enabled=off"}},
		{Schemaname: "private", Relname: "unselected", NDeadTup: 10000, Reltuples: 100},
	}}
	d.Settings = facts.VacuumSettings{Status: facts.StatusOK, Rows: []facts.VacuumSetting{{Autovacuum: "on", TrackCounts: "on", Threshold: 50, ScaleFactor: 0.2}}}
	d.Tables = facts.FreezeTables{Status: facts.StatusOK, Rows: []facts.FrozenTable{{Relation: "public.small"}, {Relation: "sales.overdue"}, {Relation: "private.unselected"}}}
	d.Databases = facts.FreezeDatabases{Status: facts.StatusOK, Rows: []facts.FrozenDatabase{{Datname: "unrelated_database", XIDAge: 300000000, AllowConn: true}}}
	d.Limits = facts.FreezeLimits{Status: facts.StatusOK, Rows: []facts.FreezeLimit{{FreezeMaxAge: 200000000, MultiFreezeMaxAge: 400000000}}}
	for _, tc := range []struct {
		name   string
		o      MaintSummaryOptions
		tables int
	}{
		{"default public", MaintSummaryOptions{}, 1},
		{"repeatable", MaintSummaryOptions{Schemas: []string{"public", "sales", "sales"}}, 2},
		{"all", MaintSummaryOptions{AllSchemas: true}, 3},
		{"display limit", MaintSummaryOptions{Schemas: []string{"public", "sales"}, Limit: 1}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := MaintSummary(c, d, tc.o)
			if r.Command != "maint.summary" {
				t.Fatal(r.Command)
			}
			if len(r.Data[facts.VacuumTablesID].Rows) != tc.tables || len(r.Data[facts.FreezeTablesID].Rows) != tc.tables {
				t.Fatal("table scope/limit incorrect", r.Data)
			}
			leaf := Freeze(c, d.Databases, d.Tables, d.Limits, FreezeOptions{})
			if !reflect.DeepEqual(r.Data[facts.FreezeDatabasesID], leaf.Data[facts.FreezeDatabasesID]) {
				t.Fatal("schema narrowed instance freeze")
			}
			var found bool
			for _, f := range r.Findings {
				if f.ID == "freeze.database_age" {
					found = true
					if !reflect.DeepEqual(f, leaf.Findings[0]) {
						t.Fatal("database finding changed")
					}
				}
			}
			if !found || r.Verdict != rule.VerdictWARN {
				t.Fatal("lost database freeze warning", r.Findings, r.Verdict)
			}
			if tc.name == "display limit" {
				if r.Data[facts.VacuumTablesID].Truncated != 1 {
					t.Fatal("limit applied before coverage")
				}
				found = false
				for _, f := range r.Findings {
					if f.ID == "vacuum.table_disabled" {
						found = true
					}
				}
				if !found {
					t.Fatal("hidden selected table was not judged", r.Findings)
				}
			}
		})
	}
}

func TestMaintInvalidScope(t *testing.T) {
	for _, o := range []MaintSummaryOptions{{Schemas: []string{"public"}, AllSchemas: true}, {Schemas: []string{""}}, {Schemas: []string{"  "}}} {
		if ValidateMaintSummaryOptions(o) == nil {
			t.Fatal("accepted invalid scope", o)
		}
		r := MaintSummary(facts.Context{}, MaintSummaryData{}, o)
		if r.Verdict != rule.VerdictUNKNOWN || len(r.Data) != 0 {
			t.Fatal("invalid scope was used", r)
		}
	}
}

func maintFixture(t *testing.T, warning bool, limit int) *report.Report {
	t.Helper()
	c, stats, last, settings := checkpointFacts(t, "node1")
	c.Database = "test"
	dbs, _, limits := freezeFacts(t, "node1")
	d := MaintSummaryData{
		CheckpointStats: stats, CheckpointLast: last, CheckpointSettings: settings,
		Settings: vacuumSettingsLab(), Progress: facts.VacuumProgress{Status: facts.StatusOK},
		VacuumTables: facts.VacuumTables{Status: facts.StatusOK, Rows: []facts.VacuumTable{
			{Schemaname: "public", Relname: "events", NLiveTup: 100, NDeadTup: 2, Reltuples: 100},
			{Schemaname: "public", Relname: "orders", NLiveTup: 500, NDeadTup: 30, Reltuples: 500},
		}},
		Databases: dbs, Limits: limits,
		Tables: facts.FreezeTables{Status: facts.StatusOK, Rows: []facts.FrozenTable{{Relation: "public.orders", XIDAge: 100}, {Relation: "public.events", XIDAge: 500}}},
	}
	if warning {
		d.VacuumTables.Rows[1].NDeadTup = 300
		d.VacuumTables.Rows[1].Reloptions = []string{"autovacuum_enabled=off"}
		d.Databases.Rows = append(d.Databases.Rows, facts.FrozenDatabase{Datname: "archive", XIDAge: 210000000, AllowConn: true})
	}
	return MaintSummary(c, d, MaintSummaryOptions{Limit: limit})
}

func TestMaintDashboard(t *testing.T) {
	t.Setenv("COLUMNS", "")
	for _, warning := range []bool{false, true} {
		r := maintFixture(t, warning, 0)
		var before, out, after bytes.Buffer
		if err := r.WriteJSON(&before); err != nil {
			t.Fatal(err)
		}
		if err := r.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		if err := r.WriteJSON(&after); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before.Bytes(), after.Bytes()) || len(r.Data) != 10 || len(r.Data["maint.scope"].Rows) != 1 {
			t.Fatal("changed summary contract")
		}
		var direct bytes.Buffer
		if err := report.RenderMaintSummary(r, &direct); err != nil || direct.String() != out.String() {
			t.Fatal(err, direct.String())
		}
		wants := []string{"\nVACUUM\n", "schemas=public", "top_dead", "public.orders", "\nFREEZE\n", "db-level freeze is instance-wide", "oldest_db", "oldest_table", "public.events", "\nCHECKPOINT\n", "checkpoint_tli=3", "timed=1309", "requested=0", "max_wal_size", "\nNEXT\n", "kbdiag maint vacuum"}
		if warning {
			wants = append(wants, "maint WARN", "archive", "due=1", "table_disabled=1", "VACUUM public.orders", "kbdiag -d archive maint freeze", "VACUUM (FREEZE, VERBOSE)", "More guidance in --json")
		} else {
			wants = append(wants, "kbdiag maint freeze", "kbdiag wal checkpoint", "maint OK", "due=0", "table_disabled=0")
		}
		for _, want := range wants {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("missing %q: %s", want, out.String())
			}
		}
	}
}

func TestMaintDashboardNarrow(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	c := v02Context("primary", "reader", "local")
	c.Caps.XIDBytes = 8
	d := CollectMaintSummary(context.Background(), MaintSummarySources{})
	for _, r := range []*report.Report{MaintSummary(c, d, MaintSummaryOptions{}), maintFixture(t, true, 1)} {
		var out bytes.Buffer
		if err := r.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		for _, line := range strings.Split(text, "\n") {
			if textWidth(line) > 60 {
				t.Fatal(line)
			}
		}
		if r.Verdict == rule.VerdictUNKNOWN {
			if strings.Count(text, "total budget") != 1 || strings.Contains(text, "vacuum.tables") || strings.Contains(text, "freeze.limits") || strings.Contains(text, "checkpoint.last") || !strings.Contains(text, "64-bit") {
				t.Fatal(text)
			}
		} else if !strings.Contains(text, "shown") || !strings.Contains(text, "kbdiag -d archive maint freeze") {
			t.Fatal(text)
		}
	}
}

func TestMaintNextScope(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	c := facts.Context{Endpoint: "localhost:54321", Database: "test", Port: 54321}
	for _, tc := range []struct {
		o    MaintSummaryOptions
		want string
	}{
		{MaintSummaryOptions{Schemas: []string{"sales, east", "ops"}}, " --schema 'sales, east' --schema 'ops'"},
		{MaintSummaryOptions{Schemas: []string{"销售", "équipe"}}, " --schema '销售' --schema 'équipe'"},
		{MaintSummaryOptions{}, " --schema 'public'"},
		{MaintSummaryOptions{AllSchemas: true}, " --all-schemas"},
		{MaintSummaryOptions{Schemas: []string{"unsafe\nname"}}, ""},
	} {
		var out bytes.Buffer
		if err := MaintSummary(c, MaintSummaryData{}, tc.o).WriteText(&out); err != nil {
			t.Fatal(err)
		}
		for _, leaf := range []string{"vacuum", "freeze"} {
			cmd := "maint " + leaf
			if tc.want == "" {
				if strings.Contains(out.String(), cmd) {
					t.Error(out.String())
				}
				continue
			}
			if !strings.Contains(out.String(), "-d 'test' "+cmd+tc.want) {
				t.Error(out.String())
			}
		}
	}
}

func TestMaintStopLimit(t *testing.T) {
	for _, tc := range []struct {
		size int
		age  int64
		want string
	}{
		{0, 0, "?"}, {4, 0, "32-bit XID"}, {8, 0, "64-bit XID"}, {0, facts.XIDStopAge, "32-bit XID"}, {4, facts.XIDStopAge + 1, "64-bit XID"},
	} {
		c := facts.Context{Caps: facts.Capabilities{XIDBytes: tc.size}}
		d := MaintSummaryData{Limits: facts.FreezeLimits{Status: facts.StatusSkipped}}
		if tc.age > 0 {
			d.Limits = facts.FreezeLimits{Status: facts.StatusOK, Rows: []facts.FreezeLimit{{FreezeMaxAge: tc.age}}}
		}
		for _, r := range []*report.Report{MaintSummary(c, d, MaintSummaryOptions{}), Freeze(c, d.Databases, d.Tables, d.Limits, FreezeOptions{})} {
			var out bytes.Buffer
			if err := r.WriteText(&out); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(strings.Fields(out.String()), " "), "stop_limit : "+tc.want) {
				t.Errorf("%s size=%d age=%d: %s", r.Command, tc.size, tc.age, out.String())
			}
		}
	}
}

func TestMaintNextMixedWarnings(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	d := MaintSummaryData{
		Settings:     vacuumSettingsLab(),
		VacuumTables: facts.VacuumTables{Status: facts.StatusOK},
		Limits:       facts.FreezeLimits{Status: facts.StatusOK, Rows: []facts.FreezeLimit{{FreezeMaxAge: 200000000, MultiFreezeMaxAge: 400000000}}},
		Databases:    facts.FreezeDatabases{Status: facts.StatusOK, Rows: []facts.FrozenDatabase{{Datname: "archive", XIDAge: 210000000, AllowConn: true}}},
	}
	for _, name := range []string{"orders", "items", "events", "accounts"} {
		d.VacuumTables.Rows = append(d.VacuumTables.Rows, facts.VacuumTable{Schemaname: "销售", Relname: name, NDeadTup: 10000, Reltuples: 100, Reloptions: []string{"autovacuum_enabled=off"}})
	}
	c := v02Context("primary", "reader", "local")
	opts := MaintSummaryOptions{Schemas: []string{"销售"}}
	single := d
	single.Databases.Rows = nil
	single.VacuumTables.Rows = d.VacuumTables.Rows[:1]
	var out bytes.Buffer
	if err := MaintSummary(c, single, opts).WriteText(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "kbdiag txn") || !strings.Contains(out.String(), "kbdiag ha slots") || strings.Contains(out.String(), "More guidance") {
		t.Fatal(out.String())
	}

	for _, fail := range []bool{false, true} {
		target := "archive"
		if fail {
			target = "urgent"
			d.Databases.Rows = append(d.Databases.Rows, facts.FrozenDatabase{Datname: target, XIDAge: facts.XIDStopAge, AllowConn: true})
		}
		r := MaintSummary(c, d, opts)
		var out bytes.Buffer
		if err := r.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		_, next, _ := strings.Cut(out.String(), "\nNEXT\n")
		for _, want := range []string{"kbdiag maint vacuum --schema '销售'", "kbdiag maint freeze --schema '销售'", "kbdiag wal checkpoint", "kbdiag -d " + target + " maint freeze", "VACUUM (FREEZE, VERBOSE) <table>", `VACUUM "销售".orders`, "More guidance in --json"} {
			if !strings.Contains(next, want) {
				t.Errorf("missing %q in NEXT:\n%s", want, next)
			}
		}
		if strings.Count(next, "kbdiag ")+strings.Count(next, "VACUUM ") != 6 {
			t.Fatal(next)
		}
	}
}
