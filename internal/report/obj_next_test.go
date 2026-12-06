package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestObjNextCommandsIncludeExecutable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write func(*bytes.Buffer, *Report) error
	}{
		{"summary", func(b *bytes.Buffer, r *Report) error {
			return writeObjSummary(b, r, facts.ObjSummary{Status: facts.StatusOK}, facts.ObjSummaryOptions{})
		}},
		{"tables", func(b *bytes.Buffer, r *Report) error {
			return writeObjTables(b, r, facts.ObjTables{Status: facts.StatusOK}, facts.ObjTablesOptions{})
		}},
		{"indexes", func(b *bytes.Buffer, r *Report) error {
			return writeObjIndexes(b, r, facts.ObjIndexes{Status: facts.StatusOK}, facts.ObjIndexesOptions{})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := tc.write(&b, &Report{}); err != nil {
				t.Fatal(err)
			}
			_, next, ok := strings.Cut(b.String(), "[NEXT]\n")
			if !ok {
				t.Fatal("missing NEXT section")
			}
			for _, line := range strings.Split(strings.TrimSpace(next), "\n") {
				if !strings.HasPrefix(strings.TrimSpace(line), "kbdiag object ") {
					t.Errorf("not an executable kbdiag command: %q", line)
				}
			}
		})
	}
}

func TestObjNextPreservesNonDefaultDatabase(t *testing.T) {
	for _, db := range []string{"", "test", "kbdiag_lab_shop"} {
		var b bytes.Buffer
		r := &Report{Context: Context{Database: db}}
		if err := writeObjSummary(&b, r, facts.ObjSummary{Status: facts.StatusOK}, facts.ObjSummaryOptions{Schemas: []string{"public"}}); err != nil {
			t.Fatal(err)
		}
		_, next, ok := strings.Cut(b.String(), "[NEXT]\n")
		if !ok {
			t.Fatalf("db=%q: missing NEXT section", db)
		}
		wantFlag := db == "kbdiag_lab_shop"
		if strings.Contains(next, "-d kbdiag_lab_shop") != wantFlag {
			t.Fatalf("db=%q: unexpected NEXT:\n%s", db, next)
		}
		if (db == "" || db == "test") && strings.Contains(next, " -d ") {
			t.Fatalf("db=%q: unexpected -d flag in NEXT:\n%s", db, next)
		}
	}
}
