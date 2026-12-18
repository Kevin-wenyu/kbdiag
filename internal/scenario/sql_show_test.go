package scenario

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func sqlProfile(id int64, dbid, uid uint32, db, user string) facts.SQLProfile {
	query := "select * from orders where id = $1"
	return facts.SQLProfile{DBID: dbid, UserID: uid, Statement: facts.Statement{QueryID: &id, Datname: &db, Username: &user, Query: &query, Calls: 9, TotalExecS: 3}}
}

func TestSQLShowSignedIdentity(t *testing.T) {
	for _, id := range []int64{math.MinInt64, -9007199254740993, 0, math.MaxInt64} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			c := facts.Context{Caps: facts.Capabilities{HasActivityQueryID: true}}
			s := facts.SQLShow{Status: facts.StatusOK, ActiveStatus: facts.StatusOK, Rows: []facts.SQLProfile{sqlProfile(id, 2, 8, "b", "u"), sqlProfile(id, 1, 9, "a", "v"), sqlProfile(id, 1, 8, "a", "u")}}
			r := SQLShow(c, s, SQLShowOptions{QueryID: id})
			for _, probe := range r.Data {
				for _, row := range probe.Rows {
					if len(row) != len(probe.Columns) {
						t.Fatalf("column contract mismatch: %+v", probe)
					}
				}
			}
			if r.Command != "sql.show" || len(r.Data[facts.SQLShowID].Rows) != 3 {
				t.Fatal(r)
			}
			var b bytes.Buffer
			if err := r.WriteJSON(&b); err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(b.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			p := doc["data"].(map[string]any)[facts.SQLShowID].(map[string]any)
			for _, row := range p["rows"].([]any) {
				vals := row.([]any)
				if vals[len(vals)-1] != fmt.Sprint(id) {
					t.Fatalf("queryid_str lost precision: %v", vals)
				}
			}
			b.Reset()
			if err := report.RenderSQLShow(&b, r); err != nil {
				t.Fatal(err)
			}
			for _, identity := range []string{"dbid=1 userid=8", "dbid=1 userid=9", "dbid=2 userid=8"} {
				if !strings.Contains(b.String(), identity) {
					t.Fatal(b.String())
				}
			}
			if strings.Contains(b.String(), "calls=27") {
				t.Fatal("identities were merged")
			}
		})
	}
}

func TestSQLShowFiltersAndCorrelation(t *testing.T) {
	c := facts.Context{Caps: facts.Capabilities{HasActivityQueryID: true}}
	s := facts.SQLShow{Status: facts.StatusOK, ActiveStatus: facts.StatusOK,
		Rows:   []facts.SQLProfile{sqlProfile(-42, 1, 2, "app", "reader"), sqlProfile(-42, 2, 2, "other", "reader"), sqlProfile(-42, 1, 3, "app", "writer"), sqlProfile(55, 1, 2, "app", "reader")},
		Active: []facts.SQLActive{{DBID: 1, UserID: 2, QueryID: -42, PID: 10}, {DBID: 1, UserID: 2, QueryID: 55, PID: 11}}}
	r := SQLShow(c, s, SQLShowOptions{QueryID: -42, SQLDB: "app", SQLUser: "reader"})
	if len(r.Data[facts.SQLShowID].Rows) != 1 || len(r.Data[facts.SQLShowActiveID].Rows) != 1 {
		t.Fatal(r.Data)
	}
	c.Caps.HasActivityQueryID = false
	r = SQLShow(c, s, SQLShowOptions{QueryID: -42})
	if r.Verdict != rule.VerdictUNKNOWN {
		t.Fatalf("missing active capability should produce UNKNOWN, got %s", r.Verdict)
	}
	p := r.Data[facts.SQLShowActiveID]
	if p.Status != facts.StatusSkipped || len(p.Rows) != 0 || p.Reason == nil || !strings.Contains(*p.Reason, "unavailable") {
		t.Fatal(p)
	}
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "unavailable") || strings.Contains(b.String(), "pid=10") {
		t.Fatal(b.String())
	}

	// Masked profiles/active rows must produce UNKNOWN + [REDACTED] instead of false OK.
	c.Caps.HasActivityQueryID = true
	maskedRep := SQLShow(c, facts.SQLShow{Status: facts.StatusOK, ActiveStatus: facts.StatusOK, MaskedProfiles: 4, MaskedActive: 2}, SQLShowOptions{QueryID: -42, SQLDB: "app", SQLUser: "system"})
	if maskedRep.Verdict != rule.VerdictUNKNOWN || len(maskedRep.Redacted) < 4 {
		t.Fatalf("masked sql.show must be UNKNOWN with redactions, got verdict=%s redacted=%+v", maskedRep.Verdict, maskedRep.Redacted)
	}
	b.Reset()
	_ = maskedRep.WriteText(&b)
	for _, want := range []string{"scope filter: sql_db=app sql_user=system", "4 profiles have hidden queryid/query", "2 sessions have hidden query/queryid"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q in:\n%s", want, b.String())
		}
	}

	// Active QueryAgeS must use readable duration units.
	qAge := 125.0
	actRep := SQLShow(c, facts.SQLShow{Status: facts.StatusOK, ActiveStatus: facts.StatusOK, Active: []facts.SQLActive{{DBID: 1, UserID: 2, QueryID: -42, PID: 88, QueryAgeS: &qAge}}}, SQLShowOptions{QueryID: -42})
	b.Reset()
	_ = actRep.WriteText(&b)
	if !strings.Contains(b.String(), "2m 5s") {
		t.Fatalf("expected formatted duration 2m 5s in:\n%s", b.String())
	}

	// Failure or timeout on either probe (e.g. active masked-check failure) must yield UNKNOWN.
	for _, failSt := range []facts.Status{facts.StatusSkipped, facts.StatusError} {
		rFail := SQLShow(c, facts.SQLShow{Status: facts.StatusOK, ActiveStatus: failSt, ActiveReason: "timeout: masked-check exceeded deadline"}, SQLShowOptions{QueryID: -42})
		if rFail.Verdict != rule.VerdictUNKNOWN {
			t.Fatalf("active status %s with OK cumulative must return UNKNOWN, got %s", failSt, rFail.Verdict)
		}
		rCumFail := SQLShow(c, facts.SQLShow{Status: failSt, Reason: "timeout", ActiveStatus: facts.StatusOK}, SQLShowOptions{QueryID: -42})
		if rCumFail.Verdict != rule.VerdictUNKNOWN {
			t.Fatalf("cumulative status %s with OK active must return UNKNOWN, got %s", failSt, rCumFail.Verdict)
		}
	}
}

func TestSQLShowUnavailableAndEmpty(t *testing.T) {
	for _, st := range []facts.Status{facts.StatusOK, facts.StatusSkipped, facts.StatusError} {
		t.Run(string(st), func(t *testing.T) {
			r := SQLShow(facts.Context{}, facts.SQLShow{Status: st, Reason: "collection unavailable"}, SQLShowOptions{QueryID: 1})
			if st != facts.StatusOK && r.Verdict != rule.VerdictUNKNOWN {
				t.Fatal(r.Verdict)
			}
			if len(r.Data[facts.SQLShowID].Rows) != 0 {
				t.Fatal(r.Data)
			}
			var b bytes.Buffer
			if err := r.WriteText(&b); err != nil {
				t.Fatal(err)
			}
			if st == facts.StatusOK && !strings.Contains(b.String(), "no matching profile") {
				t.Fatal(b.String())
			}
		})
	}
}

func TestSQLDiagnosticWidthAndUTF8(t *testing.T) {
	p := sqlProfile(-1, 1, 2, "app", "reader")
	p.Query = str("select '甲  乙'\x1b" + strings.Repeat("长", 100))
	p.SharedBlksHit, p.SharedBlksRead = math.MaxInt64, math.MaxInt64
	p.Rows = 18
	r := SQLShow(facts.Context{Caps: facts.Capabilities{HasActivityQueryID: true}}, facts.SQLShow{Status: facts.StatusError, Reason: "timeout", Rows: []facts.SQLProfile{p}, ActiveStatus: facts.StatusOK, Active: []facts.SQLActive{{PID: 9, QueryID: -1, QueryAgeS: f64(-1)}}}, SQLShowOptions{QueryID: -1})
	for _, width := range []int{40, 60, 80, 100, 120, 160} {
		t.Setenv("COLUMNS", fmt.Sprint(width))
		text := adversarialText(t, r)
		for _, want := range []string{"partial", "甲  乙", `\x1b`, "50.0%", "rows/call=2", "clock skew", "no_wait"} {
			if !strings.Contains(text, want) {
				t.Fatal(want, text)
			}
		}
		for _, line := range strings.Split(text, "\n") {
			if textWidth(line) > width || strings.Contains(line, "\x1b") {
				t.Fatal(width, line)
			}
		}
	}
	r = SQLShow(facts.Context{}, facts.SQLShow{Status: facts.StatusOK, Rows: []facts.SQLProfile{p}}, SQLShowOptions{QueryID: -1})
	var b bytes.Buffer
	if err := r.WriteJSON(&b); err != nil {
		t.Fatal(err)
	}
	before := b.String()
	_ = adversarialText(t, r)
	b.Reset()
	if err := r.WriteJSON(&b); err != nil || before != b.String() || !strings.Contains(b.String(), "长") {
		t.Fatal(err, b.String())
	}
}

func TestSQLShowGoldens(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "system", "local")
	c.Caps.HasActivityQueryID = true
	t.Run("found", func(t *testing.T) {
		s := facts.SQLShow{
			Status:       facts.StatusOK,
			ActiveStatus: facts.StatusOK,
			Rows:         []facts.SQLProfile{sqlProfile(-42, 1, 8, "app", "system")},
			Active:       []facts.SQLActive{{DBID: 1, UserID: 8, QueryID: -42, PID: 101, QueryAgeS: f64(2.5)}},
		}
		assertGolden(t, "sql_show", SQLShow(c, s, SQLShowOptions{QueryID: -42}))
	})
	t.Run("missing", func(t *testing.T) {
		s := facts.SQLShow{Status: facts.StatusOK, ActiveStatus: facts.StatusOK}
		assertGolden(t, "sql_show_missing", SQLShow(c, s, SQLShowOptions{QueryID: -999}))
	})
}

func TestSQLShowMaskedAndScopedFallback(t *testing.T) {
	t.Setenv("COLUMNS", "")
	p := sqlProfile(3, 5, 7, "app", "reader")
	p.Query = str("<insufficient privilege>")
	s := facts.SQLShow{Status: facts.StatusOK, Rows: []facts.SQLProfile{p}, ActiveStatus: facts.StatusOK}
	r := SQLShow(facts.Context{Caps: facts.Capabilities{HasActivityQueryID: true}}, s, SQLShowOptions{QueryID: 3, SQLDB: "app", SQLUser: "reader"})
	text := adversarialText(t, r)
	if strings.Contains(text, "<insufficient privilege>") || !strings.Contains(text, "sql        : ?") || !strings.Contains(text, "sql top --sql-db='app' --sql-user='reader'") {
		t.Fatal(text)
	}
}

func TestSQLScopeSpacingAndAlignment(t *testing.T) {
	p := sqlProfile(42, 1, 2, "app  db", "sales  reader")
	p.Query = str("select " + strings.Repeat("long_column, ", 12) + "id from orders")
	q := sqlProfile(42, 2, 3, "app db", "sales reader")
	show := SQLShow(facts.Context{}, facts.SQLShow{Status: facts.StatusOK, Rows: []facts.SQLProfile{p, q}}, SQLShowOptions{QueryID: 42})
	top := Top(facts.Context{}, facts.SQLTop{Status: facts.StatusOK, Rows: []facts.Statement{p.Statement, q.Statement}}, TopOptions{By: "time"})
	for _, width := range []int{40, 60, 80, 100, 120, 160} {
		t.Setenv("COLUMNS", fmt.Sprint(width))
		for _, r := range []*report.Report{show, top} {
			text, _, _ := strings.Cut(adversarialText(t, r), "\nNEXT\n")
			for _, line := range strings.Split(text, "\n") {
				if textWidth(line) > width {
					t.Fatal(width, line)
				}
			}
			if r == show && !strings.Contains(text, "  sql        : select") {
				t.Errorf("SQL alignment at %d: %s", width, text)
			}
			joined := strings.ReplaceAll(text, "\n    ", "")
			for _, want := range []string{"app  db", "sales  reader", "app db", "sales reader"} {
				if !strings.Contains(joined, want) {
					t.Errorf("%s at %d missing %q: %s", r.Command, width, want, text)
					break
				}
			}
		}
	}
}
