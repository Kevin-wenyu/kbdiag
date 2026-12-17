package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestAdversarialCLIEndpointRoutingPreservesJSON(t *testing.T) {
	for _, command := range []string{"obj.summary", "obj.tables", "obj.indexes", "sql.show", "maint.summary", "ha.summary", "inst.summary"} {
		t.Run(command, func(t *testing.T) {
			r := report.New(command, facts.Context{Role: "primary", Location: "local", User: "system", Database: "test"}, rule.Result{Verdict: rule.VerdictOK})
			var before, after, text bytes.Buffer
			if err := write(r, true, &before); err != nil {
				t.Fatal(err)
			}
			if err := write(r, false, &text, "/tmp/.s.KINGBASE.54322"); err != nil {
				t.Fatal(err)
			}
			target := "endpoint=/tmp/.s.KINGBASE.54322"
			if command == "inst.summary" {
				target = "system@local:54322"
			}
			if !strings.Contains(text.String(), target) {
				t.Fatalf("endpoint lost for %s: %s", command, text.String())
			}
			if err := write(r, true, &after); err != nil {
				t.Fatal(err)
			}
			if before.String() != after.String() {
				t.Fatal("text rendering mutated JSON")
			}
		})
	}
}
