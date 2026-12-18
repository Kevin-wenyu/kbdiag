package scenario

import (
	"fmt"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

type MaintSummaryOptions struct {
	Limit             int
	Schemas           []string
	AllSchemas        bool
	TablesPreFiltered bool
}

// MaintSummarySchemas resolves the effective table schema list for collection
// so default maint summary queries only the public schema in the catalog.
func MaintSummarySchemas(schemas []string, allSchemas bool) []string {
	if allSchemas {
		return nil
	}
	if len(schemas) == 0 {
		return []string{"public"}
	}
	return schemas
}

type MaintSummaryData struct {
	VacuumTables       facts.VacuumTables
	Progress           facts.VacuumProgress
	Settings           facts.VacuumSettings
	Databases          facts.FreezeDatabases
	Tables             facts.FreezeTables
	Limits             facts.FreezeLimits
	CheckpointStats    facts.CheckpointStats
	CheckpointLast     facts.CheckpointLast
	CheckpointSettings facts.CheckpointSettings
}

// ValidateMaintSummaryOptions can be called by CLI wiring before collection.
func ValidateMaintSummaryOptions(o MaintSummaryOptions) error {
	if o.AllSchemas && len(o.Schemas) > 0 {
		return fmt.Errorf("--schema and --all-schemas are mutually exclusive")
	}
	for _, schema := range o.Schemas {
		if strings.TrimSpace(schema) == "" {
			return fmt.Errorf("--schema requires a non-empty SQL identifier")
		}
	}
	return nil
}

// MaintSummary filters table evidence only; database freeze is always evaluated
// across the instance. Empty Schemas selects public. Bind the table sources to
// probe.VacuumTablesInSchemas / probe.FreezeTablesInSchemas using these same
// options, so unusual quoted schema names are selected exactly in the catalog.
func MaintSummary(c facts.Context, d MaintSummaryData, o MaintSummaryOptions) *report.Report {
	if err := ValidateMaintSummaryOptions(o); err != nil {
		return report.New("maint.summary", c, rule.Result{Verdict: rule.VerdictUNKNOWN, Findings: []rule.Finding{{ID: "maint.scope.invalid", Level: rule.LevelWARN, Symptom: err.Error()}}})
	}
	schemas := MaintSummarySchemas(o.Schemas, o.AllSchemas)
	if !o.AllSchemas && !o.TablesPreFiltered {
		v := d.VacuumTables
		v.Rows = nil
		for _, t := range d.VacuumTables.Rows {
			for _, schema := range schemas {
				if t.Schemaname == schema {
					v.Rows = append(v.Rows, t)
					break
				}
			}
		}
		d.VacuumTables = v
		f := d.Tables
		f.Rows = nil
		for _, t := range d.Tables.Rows {
			for _, schema := range schemas {
				if rest, ok := strings.CutPrefix(t.Relation, schema+"."); ok && !strings.Contains(rest, ".") {
					f.Rows = append(f.Rows, t)
					break
				}
			}
		}
		d.Tables = f
	}
	out := mergeDomainSummary("maint.summary", c,
		Vacuum(c, d.VacuumTables, d.Progress, d.Settings, VacuumOptions{Limit: o.Limit}),
		Freeze(c, d.Databases, d.Tables, d.Limits, FreezeOptions{Limit: o.Limit}),
		Checkpoint(c, d.CheckpointStats, d.CheckpointLast, d.CheckpointSettings))
	out.SetMaintScope(schemas, o.AllSchemas)
	scope := strings.Join(schemas, ", ")
	if o.AllSchemas {
		scope = "all schemas"
	}
	out.AddProbe("maint.scope", facts.StatusOK, "", []string{"table_database", "table_schemas", "database_freeze_scope"}, [][]any{{c.Database, scope, "instance-wide: all databases; schema selection never narrows DB-level freeze"}}, 0)
	return out
}
