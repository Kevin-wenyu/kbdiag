package scenario

import (
	"bytes"
	"math"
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
	r := Seq(v02Context("primary", "system", "local"), facts.SeqList{
		Status: facts.StatusOK,
		Rows: []facts.Sequence{{
			Schemaname: "public", Sequencename: "big_id", DataType: "bigint",
			StartValue: 1, MinValue: 1, MaxValue: math.MaxInt64, IncrementBy: 1,
			LastValue: &maxV, Readable: true,
		}},
	}, SeqOptions{Limit: 10})
	if r.Verdict != rule.VerdictFAIL || len(r.Findings) != 1 || r.Findings[0].Next[0].SQL != "" {
		t.Fatalf("bigint bound must not emit SQL: %+v", r.Findings)
	}
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "ALTER SEQUENCE") || !strings.Contains(b.String(), "int64 max") {
		t.Fatalf("unexpected bigint seq text:\n%s", b.String())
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

	// 6. freeze text rewrites legacy alias while JSON keeps original finding.
	fRep := Freeze(v02Context("primary", "system", "local"), facts.FreezeDatabases{
		Status: facts.StatusOK,
		Rows:   []facts.FrozenDatabase{{Datname: "app", XIDAge: 210_000_000, AllowConn: true}},
	}, facts.FreezeTables{Status: facts.StatusOK}, freezeLimitsLab(), FreezeOptions{})
	var jf, tf bytes.Buffer
	_ = fRep.WriteJSON(&jf)
	_ = fRep.WriteText(&tf)
	if !strings.Contains(tf.String(), "kbdiag -d app maint freeze") || !strings.Contains(jf.String(), `"kbdiag -d app freeze"`) {
		t.Fatalf("freeze text/JSON rewrite mismatch:\ntext:\n%s\njson:\n%s", tf.String(), jf.String())
	}
	_ = report.ExitCode(fRep.Verdict)
}
