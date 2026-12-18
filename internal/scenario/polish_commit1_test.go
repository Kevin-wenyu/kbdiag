package scenario

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestPolishPartitionTreeInheritsScope(t *testing.T) {
	t.Setenv("COLUMNS", "160")
	c := objContext()
	p := facts.Partitions{
		Status: facts.StatusOK,
		Rows: []facts.Partition{
			{OID: 1, Schema: "sys_catalog", Name: "events", Kind: "p", Strategy: "range", Keys: []string{"ts"}},
			{OID: 2, Schema: "sys_catalog", Name: "events_p1", Kind: "r", Parent: 1},
		},
	}
	for _, tc := range []struct {
		name string
		opts facts.PartitionOptions
		want string
	}{
		{"explicit schema", facts.PartitionOptions{Schemas: []string{"sys_catalog"}}, "--schema 'sys_catalog' --tree --bounds '\"sys_catalog\".\"events\"'"},
		{"all schemas", facts.PartitionOptions{AllSchemas: true}, "--all-schemas --tree --bounds '\"sys_catalog\".\"events\"'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Partition(c, p, tc.opts, nil)
			var b bytes.Buffer
			if err := r.WriteText(&b); err != nil {
				t.Fatal(err)
			}
			_, next, _ := strings.Cut(b.String(), "\nNEXT\n")
			if !strings.Contains(next, tc.want) {
				t.Fatalf("missing %q in NEXT:\n%s", tc.want, next)
			}
		})
	}
}

func TestPolishTableParentFindingsLockedAndSchemaDegrade(t *testing.T) {
	t.Setenv("COLUMNS", "160")
	schema, child := "sales", "orders_p1"
	old := int64(250_000_000)
	info := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{
		Schemaname: schema, Relname: "orders", Relkind: "p", ChildSchema: &schema, ChildName: &child, XIDAge: &old,
	}}}
	r, _ := Table(facts.Context{Role: "primary", Database: "shop"}, info,
		facts.TableSizes{Status: facts.StatusSkipped, Reason: "timeout 55P03: lock timeout"},
		facts.TableStats{Status: facts.StatusOK}, facts.TableIndexes{Status: facts.StatusOK},
		freezeLimitsLab(), vacuumSettingsLab())
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	_, next, _ := strings.Cut(b.String(), "\nNEXT\n")
	for _, want := range []string{
		`kbdiag object partition -d shop --tree --bounds '"sales"."orders"'`,
		`kbdiag object table -d shop '"sales"."orders_p1"'`,
		`kbdiag lock -d shop --tree --table 'sales.orders'`,
		"kbdiag txn",
	} {
		if !strings.Contains(next, want) {
			t.Fatalf("missing %q in parent NEXT:\n%s", want, next)
		}
	}

	// Non-ASCII schema explicitly explains degradation without emitting broken --schema.
	uInfo := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: "销售", Relname: "订单", Relkind: "r"}}}
	ur, _ := Table(facts.Context{Role: "primary"}, uInfo, facts.TableSizes{Status: facts.StatusOK}, facts.TableStats{Status: facts.StatusOK}, facts.TableIndexes{Status: facts.StatusOK}, freezeLimitsLab(), vacuumSettingsLab())
	b.Reset()
	if err := ur.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "cannot be safely quoted") || strings.Contains(b.String(), "--schema") {
		t.Fatalf("unexpected degradation output:\n%s", b.String())
	}
}

func TestPolishSeqBigintBoundNoIllegalSQL(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	maxV := int64(math.MaxInt64)
	minV := int64(math.MinInt64)
	for _, tc := range []struct {
		name      string
		seq       facts.Sequence
		wantBound string
	}{
		{
			name: "ascending_max_int64",
			seq: facts.Sequence{
				Schemaname: "public", Sequencename: "big_up", DataType: "bigint",
				StartValue: 1, MinValue: 1, MaxValue: math.MaxInt64, IncrementBy: 1,
				LastValue: &maxV, Readable: true,
			},
			wantBound: "int64 max (9223372036854775807)",
		},
		{
			name: "descending_min_int64",
			seq: facts.Sequence{
				Schemaname: "public", Sequencename: "big_dn", DataType: "bigint",
				StartValue: -1, MinValue: math.MinInt64, MaxValue: -1, IncrementBy: -1,
				LastValue: &minV, Readable: true,
			},
			wantBound: "int64 min (-9223372036854775808)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Seq(v02Context("primary", "system", "local"), facts.SeqList{
				Status: facts.StatusOK,
				Rows:   []facts.Sequence{tc.seq},
			}, SeqOptions{Limit: 10})
			if r.Verdict != rule.VerdictFAIL || len(r.Findings) != 1 {
				t.Fatalf("unexpected finding: %+v", r.Findings)
			}
			var jb bytes.Buffer
			if err := r.WriteJSON(&jb); err != nil {
				t.Fatal(err)
			}
			var parsed struct {
				Findings []struct {
					ID    string  `json:"id"`
					Cause *string `json:"cause"`
					Next  []struct {
						Kind    string `json:"kind"`
						Command string `json:"command"`
						SQL     string `json:"sql"`
						Note    string `json:"note"`
					} `json:"next"`
				} `json:"findings"`
			}
			if err := json.Unmarshal(jb.Bytes(), &parsed); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, jb.String())
			}
			if len(parsed.Findings) != 1 || parsed.Findings[0].Cause == nil || !strings.Contains(*parsed.Findings[0].Cause, tc.wantBound) {
				t.Fatalf("expected bigint bound in JSON cause, got: %s", jb.String())
			}
			for _, n := range parsed.Findings[0].Next {
				if n.Command == "" && n.SQL == "" {
					t.Fatalf("PRD violation: JSON findings[].next[] has neither command nor sql: %s", jb.String())
				}
			}
			if strings.Contains(jb.String(), "ALTER SEQUENCE") {
				t.Fatalf("illegal ALTER SEQUENCE in JSON:\n%s", jb.String())
			}
			var tb bytes.Buffer
			if err := r.WriteText(&tb); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(tb.String(), "ALTER SEQUENCE") || !strings.Contains(tb.String(), tc.wantBound) {
				t.Fatalf("unexpected bigint seq text:\n%s", tb.String())
			}
		})
	}
}

func TestPolishMaintSummaryDefaultPublicAndDottedSchema(t *testing.T) {
	if got := MaintSummarySchemas(nil, false); len(got) != 1 || got[0] != "public" {
		t.Fatalf("default schemas = %v", got)
	}
	if got := MaintSummarySchemas(nil, true); got != nil {
		t.Fatalf("all schemas = %v", got)
	}
	c := v02Context("primary", "system", "local")
	d := CollectMaintSummary(t.Context(), MaintSummarySources{})
	d.VacuumTables = facts.VacuumTables{Status: facts.StatusOK, Rows: []facts.VacuumTable{
		{Schemaname: "public", Relname: "good"},
		{Schemaname: "public.foo", Relname: "dotted"},
	}}
	d.Tables = facts.FreezeTables{Status: facts.StatusOK, Rows: []facts.FrozenTable{
		{Relation: "public.good"},
		{Relation: "public.foo.dotted"},
	}}
	r := MaintSummary(c, d, MaintSummaryOptions{})
	if len(r.Data[facts.FreezeTablesID].Rows) != 1 || r.Data[facts.FreezeTablesID].Rows[0][0] != "public.good" {
		t.Fatalf("dotted schema leaked into public: %+v", r.Data[facts.FreezeTablesID].Rows)
	}
	rDotted := MaintSummary(c, d, MaintSummaryOptions{Schemas: []string{"public.foo"}})
	if len(rDotted.Data[facts.FreezeTablesID].Rows) != 1 || rDotted.Data[facts.FreezeTablesID].Rows[0][0] != "public.foo.dotted" {
		t.Fatalf("dotted schema missed: %+v", rDotted.Data[facts.FreezeTablesID].Rows)
	}
	// Pre-filtered catalog rows (including a dotted table name in public) are retained verbatim.
	dPre := d
	dPre.Tables.Rows = []facts.FrozenTable{{Relation: "public.a.b"}}
	rPre := MaintSummary(c, dPre, MaintSummaryOptions{TablesPreFiltered: true})
	if len(rPre.Data[facts.FreezeTablesID].Rows) != 1 || rPre.Data[facts.FreezeTablesID].Rows[0][0] != "public.a.b" {
		t.Fatalf("pre-filtered catalog row dropped: %+v", rPre.Data[facts.FreezeTablesID].Rows)
	}
}

func TestPolishStatusWrapAndCrossNodeNext(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	c, i, d, _, _, _ := statusFacts("standby")
	c.Host = "very-long-standby-hostname.internal.example.com"
	c.Port = 54322
	c.User = "kbdiag_readonly_monitor"
	c.Database = "production_reporting"
	c.Endpoint = c.Host + ":54322"
	c.SSLMode = "verify-full"
	rep := Status(c, i, d, facts.ReplDownstreams{Status: facts.StatusOK}, facts.InstUpstream{Status: facts.StatusOK}, quietSignals(facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "remote"}), facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusOK}, facts.WaitSummary{Status: facts.StatusOK})
	// inst.upstream cross-node command must stay unbound in JSON.
	for _, f := range rep.Findings {
		for _, n := range f.Next {
			if strings.HasPrefix(n.Note, "run on ") && strings.Contains(n.Command, c.Host) {
				t.Fatalf("cross-node finding bound to current host: %+v", n)
			}
		}
	}
	var out bytes.Buffer
	if err := rep.WriteText(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "ha repl") || strings.Contains(out.String(), "Preserve the original connection flags") {
		t.Fatalf("status dropped wide NEXT instead of wrapping:\n%s", out.String())
	}
}

func TestPolishClosedNextLinks(t *testing.T) {
	t.Setenv("COLUMNS", "160")
	// 1. slot detail clamps negative retained_wal_bytes.
	sd := SlotDetail(v02Context("standby", "system", "local"), "s1", facts.SlotList{Status: facts.StatusOK}, facts.SlotDetail{
		Status: facts.StatusOK, Target: "s1", Rows: []facts.SlotDetailRow{{Name: "s1", Type: "physical", RetainedWALBytes: i64(-4096)}},
	})
	var b bytes.Buffer
	if err := sd.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(strings.Fields(b.String()), " "), "retained_wal_bytes : 0 bytes") {
		t.Fatalf("negative retained_wal_bytes not clamped:\n%s", b.String())
	}

	// 2. wal retention includes kbdiag ha slots '<largest>'.
	p, w, s, a := walFacts(t)
	s.Rows[0].RetainedWALBytes = i64(2 << 20)
	walRep := WAL(v02Context("primary", "system", "local"), p, w, s, a)
	walRep.Command = "wal.retention"
	b.Reset()
	if err := walRep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "kbdiag ha slots 'repmgr_slot_2'") {
		t.Fatalf("wal retention missing slot drilldown:\n%s", b.String())
	}

	// 3. session <pid> queryid int64 check, overflow guard, and BackendXID vs BackendXmin.
	qidOK := "-42"
	qidOverflow := "9223372036854775808"
	xidVal := uint64(700)
	xminVal := uint64(650)
	c := v02Context("primary", "system", "local")
	sOK, _ := Session(c, facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{
		PID: 10, State: str("idle in transaction"), BackendXID: &xidVal, BackendXmin: &xminVal, QueryID: &qidOK,
	}}}, facts.LockList{Status: facts.StatusOK}, SessionOptions{PID: 10, Thresholds: rule.Defaults})
	b.Reset()
	_ = sOK.WriteText(&b)
	for _, want := range []string{"kbdiag sql show --id=-42", "kbdiag txn --xid 700"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("session missing %q:\n%s", want, b.String())
		}
	}
	sOverflow, _ := Session(c, facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{
		PID: 11, State: str("idle in transaction"), BackendXmin: &xminVal, QueryID: &qidOverflow,
	}}}, facts.LockList{Status: facts.StatusOK}, SessionOptions{PID: 11, Thresholds: rule.Defaults})
	b.Reset()
	_ = sOverflow.WriteText(&b)
	if strings.Contains(b.String(), "sql show") || strings.Contains(b.String(), "txn --xid") {
		t.Fatalf("overflow queryid or BackendXmin leaked into session NEXT:\n%s", b.String())
	}

	// 4. lock unique 2PC GID vs ambiguous 2PC GIDs.
	gid1, gid2 := "tx-alpha", "tx-beta"
	lUniq := Locks(c, facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{Granted: true, GID: &gid1, Locktype: "transactionid"},
		{PID: i32(20), Locktype: "transactionid", BlockedBy: []int32{0}, WaitS: f64(30)},
	}}, LocksOptions{Thresholds: rule.Defaults})
	b.Reset()
	_ = lUniq.WriteText(&b)
	if !strings.Contains(b.String(), "kbdiag txn --gid 'tx-alpha'") {
		t.Fatalf("unique 2PC missing --gid:\n%s", b.String())
	}
	lAmb := Locks(c, facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{Granted: true, GID: &gid1, Locktype: "relation", Relation: str("public.t")},
		{Granted: true, GID: &gid2, Locktype: "relation", Relation: str("public.t")},
		{PID: i32(20), Locktype: "relation", Relation: str("public.t"), BlockedBy: []int32{0}, WaitS: f64(30)},
	}}, LocksOptions{Thresholds: rule.Defaults})
	b.Reset()
	_ = lAmb.WriteText(&b)
	if strings.Contains(b.String(), "--gid") || !strings.Contains(b.String(), "kbdiag txn\n") {
		t.Fatalf("ambiguous 2PC should fall back to bare kbdiag txn:\n%s", b.String())
	}

	// 5. space db <name> visible vs hidden target.
	n := int64(4096)
	dbs := facts.InstDatabases{Status: facts.StatusOK, Rows: []facts.Database{{Datname: "app", SizeBytes: &n}, {Datname: "secret"}}}
	vis := SpaceDatabases(c, dbs, "app", 0)
	b.Reset()
	_ = vis.WriteText(&b)
	if !strings.Contains(b.String(), "kbdiag -d 'app' object table") {
		t.Fatalf("space db visible missing object table NEXT:\n%s", b.String())
	}
	hid := SpaceDatabases(c, dbs, "secret", 0)
	b.Reset()
	_ = hid.WriteText(&b)
	if strings.Contains(b.String(), "object table") {
		t.Fatalf("space db hidden should not suggest object table:\n%s", b.String())
	}

	// 6. freeze & maint summary rewrite legacy alias (including db named "maint") while JSON keeps original finding.
	for _, dbName := range []string{"app", "maint"} {
		fRep := Freeze(v02Context("primary", "system", "local"), facts.FreezeDatabases{
			Status: facts.StatusOK,
			Rows:   []facts.FrozenDatabase{{Datname: dbName, XIDAge: 210_000_000, AllowConn: true}},
		}, facts.FreezeTables{Status: facts.StatusOK}, freezeLimitsLab(), FreezeOptions{})
		var jf, tf bytes.Buffer
		_ = fRep.WriteJSON(&jf)
		_ = fRep.WriteText(&tf)
		wantText := "kbdiag -d " + dbName + " maint freeze"
		wantJSON := `"kbdiag -d ` + dbName + ` freeze"`
		if !strings.Contains(tf.String(), wantText) || !strings.Contains(jf.String(), wantJSON) {
			t.Fatalf("freeze (%s) text/JSON rewrite mismatch:\ntext:\n%s\njson:\n%s", dbName, tf.String(), jf.String())
		}
		dSum := CollectMaintSummary(t.Context(), MaintSummarySources{})
		dSum.Limits = freezeLimitsLab()
		dSum.Databases = facts.FreezeDatabases{Status: facts.StatusOK, Rows: []facts.FrozenDatabase{{Datname: dbName, XIDAge: 210_000_000, AllowConn: true}}}
		dSum.Tables = facts.FreezeTables{Status: facts.StatusOK}
		mRep := MaintSummary(v02Context("primary", "system", "local"), dSum, MaintSummaryOptions{})
		var jm, tm bytes.Buffer
		_ = mRep.WriteJSON(&jm)
		_ = mRep.WriteText(&tm)
		if !strings.Contains(tm.String(), wantText) || !strings.Contains(jm.String(), wantJSON) {
			t.Fatalf("maint summary (%s) text/JSON rewrite mismatch:\ntext:\n%s\njson:\n%s", dbName, tm.String(), jm.String())
		}
	}
	_ = report.ExitCode(vis.Verdict)
}

func TestPolishCommit1FiveWidthsAndLongHostSlot(t *testing.T) {
	host63 := strings.Repeat("h", 47) + ".db.example.com" // 63-char valid hostname
	slot63 := "slot_" + strings.Repeat("s", 58)            // 63-char valid slot name
	c, i, d, _, _, _ := statusFacts("standby")
	c.Host = host63
	c.Port = 54322
	c.User = "kbdiag_ro"
	c.Database = "prod"
	c.Endpoint = host63 + ":54322"
	c.SSLMode = "verify-full"

	statusRep := Status(c, i, d, facts.ReplDownstreams{Status: facts.StatusOK}, facts.InstUpstream{Status: facts.StatusOK},
		quietSignals(facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "remote"}),
		facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}},
		facts.ReplReplay{Status: facts.StatusOK}, facts.WaitSummary{Status: facts.StatusOK})

	slotsRep := Slots(c, facts.SlotList{
		Status: facts.StatusOK,
		Rows:   []facts.Slot{{Name: slot63, Type: "physical", Active: false, RetainedWALBytes: i64(2 << 20)}},
	})

	for _, w := range []int{40, 60, 80, 100, 120} {
		t.Run(fmt.Sprintf("width_%d", w), func(t *testing.T) {
			t.Setenv("COLUMNS", fmt.Sprint(w))
			for _, tc := range []struct {
				name       string
				rep        *report.Report
				mustTokens []string
			}{
				{"status", statusRep, []string{host63}},
				{"slots", slotsRep, []string{host63, slot63}},
			} {
				var b bytes.Buffer
				if err := tc.rep.WriteTextAt(&b, c.Endpoint); err != nil {
					t.Fatal(err)
				}
				out := b.String()
				head, nextSec, hasNext := strings.Cut(out, "\nNEXT\n")
				if !hasNext {
					t.Fatalf("%s@%d missing NEXT:\n%s", tc.name, w, out)
				}
				// All status header/alert lines (before blank separator to KV body) must fit <= w,
				// and abnormal status overview must never exceed its 22-line physical cap.
				if tc.name == "status" {
					allLines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
					if len(allLines) > 22 {
						t.Errorf("status@%d exceeded 22-line cap (%d lines):\n%s", w, len(allLines), out)
					}
					headerAndAlerts, _, _ := strings.Cut(head, "\n\n")
					for _, ln := range strings.Split(headerAndAlerts, "\n") {
						if textWidth(ln) > w {
							t.Errorf("status@%d header/alert line exceeds width (%d > %d): %q", w, textWidth(ln), w, ln)
						}
					}
				}
				// Indivisible 63-char tokens in NEXT must stay completely intact and copy-paste valid in sh.
				for _, tok := range tc.mustTokens {
					if !strings.Contains(nextSec, "'"+tok+"'") {
						t.Errorf("%s@%d truncated or missing token %q in NEXT:\n%s", tc.name, w, tok, nextSec)
					}
				}
				var cmdBlock []string
				for _, ln := range strings.Split(strings.TrimSuffix(nextSec, "\n"), "\n") {
					if strings.HasPrefix(strings.TrimSpace(ln), "#") || strings.TrimSpace(ln) == "" {
						continue
					}
					if !strings.Contains(ln, host63) && !strings.Contains(ln, slot63) && textWidth(ln) > w {
						t.Errorf("%s@%d wrappable NEXT line exceeds width (%d > %d): %q", tc.name, w, textWidth(ln), w, ln)
					}
					cmdBlock = append(cmdBlock, ln)
					if !strings.HasSuffix(ln, " \\") {
						script := "set -- " + strings.TrimPrefix(strings.Join(cmdBlock, "\n"), "  ") + "\nprintf '%s\\n' \"$@\""
						if err := exec.Command("sh", "-n", "-c", script).Run(); err != nil {
							t.Errorf("%s@%d NEXT failed sh -n (%v):\n%s", tc.name, w, err, strings.Join(cmdBlock, "\n"))
						}
						cmdBlock = nil
					}
				}
				if len(cmdBlock) > 0 {
					t.Errorf("%s@%d dangling trailing continuation backslash:\n%s", tc.name, w, strings.Join(cmdBlock, "\n"))
				}
			}
		})
	}

	// Extreme narrow 40-col status with 63-char host + 36-char user/db + verify-full + 2 warnings
	// must still stay <= 22 physical lines and never split a NEXT command in half.
	t.Run("status_40col_22line_cap_two_warnings", func(t *testing.T) {
		t.Setenv("COLUMNS", "40")
		longUser := strings.Repeat("u", 36)
		longDB := strings.Repeat("d", 36)
		c40, i40, d40, _, _, _ := statusFacts("primary")
		c40.Host = host63
		c40.Port = 54322
		c40.User = longUser
		c40.Database = longDB
		c40.Endpoint = host63 + ":54322"
		c40.SSLMode = "verify-full"
		syncShort := facts.ReplSync{Status: facts.StatusOK, Rows: []facts.SyncSetting{{StandbyNames: str("ANY 2 (node2, node3)"), Commit: "on"}}}
		oldXact := facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{
			{WaitEventType: str("Lock"), WaitEvent: str("relation"), State: str("active"), Sessions: 1, Clients: 1, OldestXactS: f64(7200), PIDs: []int32{42}},
		}}
		sig := quietSignals(facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "remote"})
		sig.Sync = syncShort
		rep40 := Status(c40, i40, d40, facts.ReplDownstreams{Status: facts.StatusOK}, facts.InstUpstream{Status: facts.StatusNotApplicable}, sig,
			facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusNotApplicable}, oldXact)
		var b bytes.Buffer
		if err := rep40.WriteTextAt(&b, c40.Endpoint); err != nil {
			t.Fatal(err)
		}
		out := b.String()
		allLines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(allLines) > 22 {
			t.Fatalf("status@40 exceeded 22 physical lines (%d):\n%s", len(allLines), out)
		}
		if !strings.Contains(out, "WARN") {
			t.Fatalf("status@40 dropped highest-priority warning:\n%s", out)
		}
		if !strings.Contains(out, "More  ") {
			t.Fatalf("status@40 silently hid omitted alert or body without More notice:\n%s", out)
		}
		// Never spend the final line before NEXT on a blank separator when body was omitted.
		if idx := strings.Index(out, "\n\n\nNEXT\n"); idx != -1 {
			t.Fatalf("status@40 wasted line on dangling blank separator before NEXT:\n%s", out)
		}
		if _, nextSec, ok := strings.Cut(out, "\nNEXT\n"); ok {
			var cmdBlock []string
			for _, ln := range strings.Split(strings.TrimSuffix(nextSec, "\n"), "\n") {
				if strings.HasPrefix(strings.TrimSpace(ln), "#") || strings.TrimSpace(ln) == "" {
					continue
				}
				cmdBlock = append(cmdBlock, ln)
				if !strings.HasSuffix(ln, " \\") {
					script := "set -- " + strings.TrimPrefix(strings.Join(cmdBlock, "\n"), "  ")
					if err := exec.Command("sh", "-n", "-c", script).Run(); err != nil {
						t.Fatalf("status@40 cut NEXT command in half (%v):\n%s", err, strings.Join(cmdBlock, "\n"))
					}
					cmdBlock = nil
				}
			}
			if len(cmdBlock) > 0 {
				t.Fatalf("status@40 left dangling continuation backslash:\n%s", strings.Join(cmdBlock, "\n"))
			}
		}
	})

	// When a long first warning fills the alert allowance in a narrow 40-col terminal,
	// a subsequent warning must still be visible or signaled via a "More  ... WARN" notice.
	t.Run("status_40col_long_first_warning_preserves_overflow_notice", func(t *testing.T) {
		t.Setenv("COLUMNS", "40")
		c40, i40, d40, _, _, _ := statusFacts("primary")
		c40.Host = host63
		c40.Port = 54322
		c40.User = strings.Repeat("u", 36)
		c40.Database = strings.Repeat("d", 36)
		c40.Endpoint = host63 + ":54322"
		c40.SSLMode = "verify-full"
		sig := quietSignals(facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "remote"})
		xmin := uint64(999999)
		sig.Slots = facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{
			{Name: slot63, Type: "physical", Active: false, Xmin: &xmin, RetainedWALBytes: i64(10 << 20)},
		}}
		failAt := c40.CollectedAt
		sig.Archive = facts.ArchiveStatus{Status: facts.StatusOK, Rows: []facts.Archiver{
			{Mode: "on", Command: str("cp %p /arch/%f"), FailedCount: 5, LastFailedWAL: str("000000010000000000000001"), LastFailedTime: &failAt, LastFailedAgeS: f64(30)},
		}}
		rep40 := Status(c40, i40, d40, facts.ReplDownstreams{Status: facts.StatusOK}, facts.InstUpstream{Status: facts.StatusNotApplicable}, sig,
			facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusNotApplicable}, facts.WaitSummary{Status: facts.StatusOK})
		var b bytes.Buffer
		if err := rep40.WriteTextAt(&b, c40.Endpoint); err != nil {
			t.Fatal(err)
		}
		out := b.String()
		allLines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(allLines) > 22 {
			t.Fatalf("status@40 exceeded 22 physical lines (%d):\n%s", len(allLines), out)
		}
		if !strings.Contains(out, "archive failing") && !strings.Contains(out, "More  1 WARN") {
			t.Fatalf("status@40 silently hid second warning without More notice:\n%s", out)
		}
		if !strings.Contains(out, "\nNEXT\n") {
			t.Fatalf("status@40 dropped NEXT even when it fits within 22 lines:\n%s", out)
		}
	})
}
