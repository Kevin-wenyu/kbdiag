package scenario

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func adversarialText(t *testing.T, r *report.Report) string {
	t.Helper()
	var b bytes.Buffer
	if err := r.WriteTextAt(&b, "/tmp/.s.KINGBASE.54321"); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestAdversarialConcreteNextAndEmptyTargets(t *testing.T) {
	t.Setenv("COLUMNS", "200")
	c := objContext()
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprintf("empty=%v", empty), func(t *testing.T) {
			tables := facts.ObjTables{Status: facts.StatusOK}
			indexes := facts.ObjIndexes{Status: facts.StatusOK}
			top := facts.SQLTop{Status: facts.StatusOK}
			show := facts.SQLShow{Status: facts.StatusOK, ActiveStatus: facts.StatusOK}
			if !empty {
				tables.Rows = []facts.ObjTable{{Schema: "KbAdv-Mix", Name: "Ord-Item 1"}}
				indexes.Rows = []facts.ObjIndex{{TableSchema: "KbAdv-Mix", TableName: "Ord-Item 1", IsValid: true, IsReady: true}}
				top.Rows = []facts.Statement{{QueryID: i64(-42), Username: str("system"), Datname: str("test")}}
				show.Active = []facts.SQLActive{{PID: 123, QueryID: -42}}
			}
			c.Caps.HasActivityQueryID = true
			for _, tc := range []struct {
				r    *report.Report
				want string
			}{
				{ObjTables(c, tables, ObjTablesOptions{}), `kbdiag -h '/tmp' -U 'system' -d 'test' object table '"KbAdv-Mix"."Ord-Item 1"'`},
				{ObjIndexes(c, indexes, ObjIndexesOptions{}), `kbdiag -h '/tmp' -U 'system' -d 'test' object table '"KbAdv-Mix"."Ord-Item 1"'`},
				{Top(c, top, TopOptions{By: "time"}), "kbdiag -h '/tmp' -U 'system' -d 'test' sql show --id=-42 --sql-db='test' --sql-user='system'"},
				{SQLShow(c, show, SQLShowOptions{QueryID: -42}), "kbdiag -h '/tmp' -U 'system' -d 'test' session 123"},
			} {
				text := adversarialText(t, tc.r)
				for _, bad := range []string{"<name>", "<pid>", "<queryid>"} {
					if strings.Contains(text, bad) {
						t.Fatalf("placeholder %s: %s", bad, text)
					}
				}
				if strings.Contains(text, tc.want) == empty {
					t.Fatalf("concrete target mismatch empty=%v: %s", empty, text)
				}
			}
		})
	}
	text := adversarialText(t, Top(c, facts.SQLTop{Status: facts.StatusOK, Rows: []facts.Statement{{}}}, TopOptions{}))
	if strings.Contains(text, "sql show --id=") {
		t.Fatal("NULL queryid offered as target")
	}
}

func TestAdversarialTxnSlotCoverage(t *testing.T) {
	for _, st := range []facts.Status{"", facts.StatusOK, facts.StatusSkipped, facts.StatusError, facts.StatusNotApplicable} {
		for _, long := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/long=%v", st, long), func(t *testing.T) {
				a := facts.SessionActivity{Status: facts.StatusOK}
				if long {
					a.Rows = []facts.Session{{PID: 7, State: str("active"), XactAgeS: f64(600)}}
				}
				o := TxnOptions{Thresholds: rule.Defaults, Feedback: &facts.TxnFeedback{Status: facts.StatusOK}}
				if st != "" {
					o.Slots = &facts.SlotList{Status: st, Reason: "test coverage"}
				}
				r := Txn(objContext(), a, facts.TxnPrepared{Status: facts.StatusOK}, o)
				want := rule.VerdictUNKNOWN
				if st == facts.StatusOK {
					want = rule.VerdictOK
				}
				if long {
					want = rule.VerdictWARN
				}
				if r.Verdict != want {
					t.Fatalf("verdict=%s want=%s", r.Verdict, want)
				}
				if _, ok := r.Data[facts.SlotListID]; !ok {
					t.Fatal("slot coverage missing from JSON")
				}
			})
		}
	}
}

func TestAdversarialInvalidIndexWarnBeforeLimit(t *testing.T) {
	for _, validReady := range [][2]bool{{false, true}, {true, false}, {false, false}, {true, true}} {
		t.Run(fmt.Sprint(validReady), func(t *testing.T) {
			i := facts.ObjIndexes{Status: facts.StatusOK, Rows: []facts.ObjIndex{
				{OID: 1, Schema: "public", Name: "good", IsValid: true, IsReady: true, EstimatedBytes: 100},
				{OID: 2, Schema: "public", Name: "bad", IsValid: validReady[0], IsReady: validReady[1]},
			}}
			r := ObjIndexes(objContext(), i, ObjIndexesOptions{Limit: 1})
			want := rule.VerdictWARN
			if validReady[0] && validReady[1] {
				want = rule.VerdictOK
			}
			if r.Verdict != want {
				t.Fatal(r.Verdict, want)
			}
			if want == rule.VerdictWARN && (len(r.Findings) != 1 || r.Findings[0].ID != "obj.index_invalid" || r.Findings[0].Evidence[0].ProbeID != facts.ObjIndexesID) {
				t.Fatal(r.Findings)
			}
		})
	}
}

func TestAdversarialFocusedLocksLabelGlobalFindings(t *testing.T) {
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{batch2Lock(2, "public.other", "AccessExclusiveLock", 1)}}
	for _, o := range []LocksOptions{{FilterPID: 999}, {FilterTable: "public.unblocked"}} {
		o.Thresholds = rule.Defaults
		r := Locks(objContext(), l, o)
		text := adversarialText(t, r)
		for _, want := range []string{"GLOBAL FINDINGS", "Verdict and findings cover all collected locks", "global waiting sessions=1", "0 sessions, 0 lock requests"} {
			if !strings.Contains(text, want) {
				t.Fatalf("missing %s: %s", want, text)
			}
		}
		if r.Verdict != rule.VerdictWARN || len(r.Findings) != 1 || r.Findings[0].ID != "lock.waiting" {
			t.Fatal("global judgment changed", r)
		}
	}
}

func TestAdversarialSchemaScopedNext(t *testing.T) {
	t.Setenv("COLUMNS", "200")
	c := objContext()
	r := ObjSummary(c, facts.ObjSummary{Status: facts.StatusOK}, ObjSummaryOptions{Schemas: []string{"KbAdv-Mix", "second"}})
	text := adversarialText(t, r)
	for _, cmd := range []string{"kbdiag -h '/tmp' -U 'system' -d 'test' object table", "kbdiag -h '/tmp' -U 'system' -d 'test' object index"} {
		if !strings.Contains(text, cmd+" --schema 'KbAdv-Mix' --schema 'second'") {
			t.Fatal(text)
		}
	}
	r = ObjSummary(c, facts.ObjSummary{Status: facts.StatusOK}, ObjSummaryOptions{AllSchemas: true})
	if !strings.Contains(adversarialText(t, r), "kbdiag -h '/tmp' -U 'system' -d 'test' object table --all-schemas") {
		t.Fatal("all-schema scope lost")
	}
	r = report.New("table", c, rule.Result{Verdict: rule.VerdictOK})
	r.SetTableDiagnostics(facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: "KbAdv-Mix", Relname: "Ord-Item 1"}}}, facts.TableSizes{}, facts.TableStats{}, facts.TableIndexes{}, facts.FreezeLimits{}, true)
	text = adversarialText(t, r)
	if strings.Contains(text, "inspect partition leaves") {
		t.Fatal(text)
	}
	for _, cmd := range []string{"kbdiag -h '/tmp' -U 'system' -d 'test' maint vacuum --schema 'KbAdv-Mix'"} {
		if !strings.Contains(text, cmd) {
			t.Fatal(text)
		}
	}
}

func TestAdversarialHAClusterDatabaseNext(t *testing.T) {
	for _, tc := range []struct{ db, reason, want string }{
		{"test", "no repmgr schema in database test", "kbdiag ha cluster -d esrep"},
		{"esrep", "no repmgr schema in database esrep", "kbdiag ha cluster  #"},
		{"test", "insufficient_privilege", "kbdiag ha cluster  #"},
	} {
		c := objContext()
		c.Database = tc.db
		r := report.New("ha.summary", c, rule.Result{Verdict: rule.VerdictUNKNOWN})
		r.AddProbe(facts.ClusterNodesID, facts.StatusSkipped, tc.reason, facts.ClusterNodeColumns, nil, 0)
		if text := adversarialText(t, r); !strings.Contains(text, tc.want) {
			t.Fatal(text)
		}
	}
}

func TestAdversarialSQLShowUnavailableOnce(t *testing.T) {
	r := SQLShow(objContext(), facts.SQLShow{Status: facts.StatusOK}, SQLShowOptions{})
	text := adversarialText(t, r)
	if !strings.Contains(text, "unavailable: sys_stat_activity.queryid") || strings.Contains(text, "unavailable: unavailable:") {
		t.Fatal(text)
	}
	if strings.Contains(text, "kbdiag session ") {
		t.Fatal("uncollected active PID suggested")
	}
}
