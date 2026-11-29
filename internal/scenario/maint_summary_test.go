package scenario

import (
	"context"
	"reflect"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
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
