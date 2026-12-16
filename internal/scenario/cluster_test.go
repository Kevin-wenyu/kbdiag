package scenario

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// clusterFacts rebuilds cluster.nodes and cluster.events from the stage 0
// captures (repmgr.nodes and the latest events, read from database esrep).
// is_local compares slot_name with the node's primary_slot_name
// (params_<node>_sys_nondefault).
func clusterFacts(t *testing.T, node string) (facts.ClusterNodes, facts.ClusterEvents) {
	t.Helper()
	slot := ""
	for _, m := range loadKsql(t, "params_"+node+"_sys_nondefault").rows {
		if *m["name"] == "primary_slot_name" {
			slot = *m["setting"]
		}
	}
	n := facts.ClusterNodes{Status: facts.StatusOK}
	for _, m := range loadKsql(t, "cluster_"+node+"_sys_nodes").rows {
		var up *int32
		if v := kI64(t, m["upstream_node_id"]); v != nil {
			x := int32(*v)
			up = &x
		}
		prio := int32(*kI64(t, m["priority"]))
		n.Rows = append(n.Rows, facts.ClusterNode{NodeID: int32(*kI64(t, m["node_id"])), NodeName: *m["node_name"], Type: *m["type"], UpstreamNodeID: up,
			Active: kBool(m["active"]), Priority: &prio, Location: m["location"], SlotName: m["slot_name"], IsLocal: *m["slot_name"] == slot})
	}
	e := facts.ClusterEvents{Status: facts.StatusOK}
	at := v02Context("primary", "system", "local").CollectedAt
	for i, m := range loadKsql(t, "cluster_"+node+"_sys_events").rows {
		if i == facts.ClusterEventLimit {
			break
		}
		ts := *kTime(t, m["event_timestamp"])
		e.Rows = append(e.Rows, facts.ClusterEvent{NodeID: int32(*kI64(t, m["node_id"])), Event: *m["event"], Successful: kBool(m["successful"]),
			Time: ts, AgeS: at.Sub(ts).Seconds(), Details: m["details"]})
	}
	return n, e
}

// labSync is node1's repmgr.conf (synchronous='quorum', 2026-10-07) with
// the given synchronous_standby_names.
func labSync(names *string) facts.ClusterSyncs {
	return facts.ClusterSyncs{Status: facts.StatusOK, Rows: []facts.ClusterSync{{
		ConfPath: "/home/kingbase/cluster/install/kingbase/etc/repmgr.conf", Synchronous: str("quorum"), StandbyNames: names}}}
}

var syncStandby = facts.ClusterSyncs{Status: facts.StatusNotApplicable, Reason: "standby: synchronous_standby_names takes effect on the primary"}

func esrep(role, user, location string) facts.Context {
	c := v02Context(role, user, location)
	c.Database = "esrep"
	return c
}

func TestClusterText(t *testing.T) {
	n1, e1 := clusterFacts(t, "node1")
	n2, e2 := clusterFacts(t, "node2")
	na := facts.InstDownstreams{Status: facts.StatusNotApplicable, Reason: "standby"}
	node2 := str("node2")
	attached := facts.InstDownstreams{Status: facts.StatusOK, Rows: []facts.Downstream{{ApplicationName: node2, State: str("streaming"), SyncState: str("quorum")}}}
	for _, x := range []struct {
		golden  string
		c       facts.Context
		n       facts.ClusterNodes
		e       facts.ClusterEvents
		d       facts.InstDownstreams
		s       facts.ClusterSyncs
		verdict rule.Verdict
	}{
		{"cluster_primary", esrep("primary", "system", "local"), n1, e1, attached, labSync(str("ANY 1( node2)")), rule.VerdictOK},
		{"cluster_standby", esrep("standby", "system", "local"), n2, e2, na, syncStandby, rule.VerdictOK},
		// repl_node1_sys_stat_paused: no walsender while node2's walreceiver
		// is paused, and repmgrd has emptied the list (hamgr.log 2026-10-07)
		{"cluster_primary_paused", esrep("primary", "system", "local"), n1, e1, facts.InstDownstreams{Status: facts.StatusOK}, labSync(nil), rule.VerdictWARN},
		// node2 is back but the list stayed empty: repmgrd did not restore it
		{"cluster_primary_not_restored", esrep("primary", "system", "local"), n1, e1, attached, labSync(str("")), rule.VerdictWARN},
		{"cluster_primary_remote", esrep("primary", "system", "remote"), n1, e1, attached,
			facts.ClusterSyncs{Status: facts.StatusSkipped, Reason: "remote connection: repmgr.conf is read on the database host only"}, rule.VerdictUNKNOWN},
		{"cluster_ro", esrep("primary", "kbdiag_ro", "remote"),
			facts.ClusterNodes{Status: facts.StatusSkipped, Reason: "insufficient_privilege 42501: permission denied for schema repmgr (grant USAGE on schema repmgr and SELECT on its tables)"},
			facts.ClusterEvents{Status: facts.StatusSkipped, Reason: "insufficient_privilege 42501: permission denied for schema repmgr (grant USAGE on schema repmgr and SELECT on its tables)"}, attached,
			facts.ClusterSyncs{Status: facts.StatusSkipped, Reason: "cluster.nodes was not collected"}, rule.VerdictUNKNOWN},
	} {
		t.Run(x.golden, func(t *testing.T) {
			rep := Cluster(x.c, x.n, x.e, x.d, x.s)
			assertGolden(t, x.golden, rep)
			if rep.Verdict != x.verdict {
				t.Errorf("verdict = %s", rep.Verdict)
			}
		})
	}
}

// Two active primaries, an inactive node, this node not identified, an
// event of an unknown node with long hostile details; then a database
// without repmgr's schema.
func TestClusterTextEdges(t *testing.T) {
	one := int32(1)
	n := facts.ClusterNodes{Status: facts.StatusOK, Rows: []facts.ClusterNode{
		{NodeID: 1, NodeName: "node1", Type: "primary", Active: true, SlotName: str("repmgr_slot_1")},
		{NodeID: 2, NodeName: "node2", Type: "primary", Active: true, SlotName: str("repmgr_slot_2")},
		{NodeID: 3, NodeName: "node\x1b[2J3", Type: "standby", UpstreamNodeID: &one, Active: false},
	}}
	at := v02Context("primary", "system", "local").CollectedAt
	e := facts.ClusterEvents{Status: facts.StatusOK, Rows: []facts.ClusterEvent{
		{NodeID: 9, Event: "standby_promote", Successful: false, Time: at.Add(-90e9), AgeS: 90, Details: str("promotion failed:\n" + strings.Repeat("x", 120))},
	}}
	rep := Cluster(esrep("primary", "system", "local"), n, e, facts.InstDownstreams{Status: facts.StatusOK},
		facts.ClusterSyncs{Status: facts.StatusSkipped, Reason: "this node is not identified in repmgr.nodes, so its repmgr.conf is unknown"})
	assertGolden(t, "cluster_edges", rep)
	if rep.Verdict != rule.VerdictWARN || len(rep.Findings) != 2 {
		t.Errorf("verdict=%s findings=%+v", rep.Verdict, rep.Findings)
	}
	c := esrep("primary", "system", "local")
	c.Database = "test"
	reason := "no repmgr schema in database test: not a repmgr cluster, or its metadata is in another database (use -d)"
	rep = Cluster(c, facts.ClusterNodes{Status: facts.StatusNotApplicable, Reason: reason}, facts.ClusterEvents{Status: facts.StatusNotApplicable, Reason: reason}, facts.InstDownstreams{Status: facts.StatusOK},
		facts.ClusterSyncs{Status: facts.StatusNotApplicable, Reason: "cluster.nodes was not collected"})
	assertGolden(t, "cluster_norepmgr", rep)
	if rep.Verdict != rule.VerdictOK {
		t.Errorf("verdict=%s", rep.Verdict)
	}
}

// The database is in recovery while repmgr still records this node as the
// primary (metadata not updated after a switchover).
func TestClusterRoleMismatch(t *testing.T) {
	one := int32(1)
	n := facts.ClusterNodes{Status: facts.StatusOK, Rows: []facts.ClusterNode{
		{NodeID: 1, NodeName: "node1", Type: "primary", Active: true, SlotName: str("repmgr_slot_1"), IsLocal: true},
		{NodeID: 2, NodeName: "node2", Type: "standby", UpstreamNodeID: &one, Active: true, SlotName: str("repmgr_slot_2")},
	}}
	rep := Cluster(esrep("standby", "system", "local"), n, facts.ClusterEvents{Status: facts.StatusOK}, facts.InstDownstreams{Status: facts.StatusOK}, syncStandby)
	assertGolden(t, "cluster_role_mismatch", rep)
	if rep.Verdict != rule.VerdictWARN || len(rep.Findings) != 1 || rep.Findings[0].ID != "cluster.role_mismatch" {
		t.Errorf("verdict=%s findings=%+v", rep.Verdict, rep.Findings)
	}
}

func TestClusterNarrow80ColsAndNextHints(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	n, e := clusterFacts(t, "node1")
	n.Rows[0].NodeName = "primary-db-node-01"
	node2 := str("node2")
	attached := facts.InstDownstreams{Status: facts.StatusOK, Rows: []facts.Downstream{{ApplicationName: node2, State: str("streaming"), SyncState: str("quorum")}}}
	rep := Cluster(esrep("primary", "system", "local"), n, e, attached, labSync(str("ANY 1( node2)")))
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	for _, want := range []string{
		"repmgr.conf               : quorum",
		"name     : primary-db-node-01",
		"event   : child_node_reconnect",
		"ok      : yes",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if len(line) > 80 {
			t.Errorf("line exceeds 80 cols (%d): %q", len(line), line)
		}
		if strings.TrimSpace(line) == "" && line != "" {
			t.Errorf("whitespace-only line: %q", line)
		}
	}

	// Regression: long details wrap rather than truncate in 80-col compact mode,
	// and blank/whitespace-only details emit no whitespace-only line.
	longDetail := strings.Repeat("d", 90)
	blankDetail := "   \t\n"
	edgeEvents := facts.ClusterEvents{Status: facts.StatusOK, Rows: []facts.ClusterEvent{
		{NodeID: 1, Event: "standby_promote", Successful: true, Time: e.Rows[0].Time, Details: &blankDetail},
		{NodeID: 1, Event: "child_node_reconnect", Successful: true, Time: e.Rows[0].Time, Details: &longDetail},
	}}
	edgeRep := Cluster(esrep("primary", "system", "local"), n, edgeEvents, attached, labSync(str("ANY 1( node2)")))
	buf.Reset()
	if err := edgeRep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	edgeText := buf.String()
	if strings.Contains(edgeText, longDetail[:80]) && !strings.Contains(edgeText, "dddddddddd") {
		t.Errorf("unexpected truncation in:\n%s", edgeText)
	}
	var joinedLines []string
	for _, l := range strings.Split(edgeText, "\n") {
		joinedLines = append(joinedLines, strings.TrimSpace(l))
	}
	compactJoin := strings.Join(joinedLines, "")
	if !strings.Contains(compactJoin, longDetail) {
		t.Errorf("long 90-char detail lost content in:\n%s", edgeText)
	}
	for _, line := range strings.Split(strings.TrimSuffix(edgeText, "\n"), "\n") {
		if len(line) > 80 {
			t.Errorf("edge line exceeds 80 cols (%d): %q", len(line), line)
		}
		if strings.TrimSpace(line) == "" && line != "" {
			t.Errorf("edge whitespace-only line: %q", line)
		}
	}

	cNoRepmgr := v02Context("primary", "system", "local")
	cNoRepmgr.Database = "test"
	noRepmgr := Cluster(cNoRepmgr, facts.ClusterNodes{Status: facts.StatusNotApplicable, Reason: "no repmgr schema in database test"}, facts.ClusterEvents{Status: facts.StatusNotApplicable, Reason: "no repmgr schema"}, facts.InstDownstreams{Status: facts.StatusOK}, facts.ClusterSyncs{Status: facts.StatusNotApplicable})
	buf.Reset()
	if err := noRepmgr.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "NEXT\n----\n  kbdiag ha cluster -d esrep  # connect to the repmgr metadata database") {
		t.Errorf("missing no-repmgr next hint in:\n%s", buf.String())
	}

	ro := Cluster(esrep("primary", "kbdiag_ro", "remote"),
		facts.ClusterNodes{Status: facts.StatusSkipped, Reason: "insufficient_privilege 42501"},
		facts.ClusterEvents{Status: facts.StatusSkipped, Reason: "insufficient_privilege 42501"},
		facts.InstDownstreams{Status: facts.StatusOK},
		facts.ClusterSyncs{Status: facts.StatusSkipped, Reason: "cluster.nodes was not collected"})
	buf.Reset()
	if err := ro.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "NEXT\n----\n  kbdiag ha cluster -U system  # or grant USAGE/SELECT on schema repmgr") {
		t.Errorf("missing ro next hint in:\n%s", buf.String())
	}
}

func TestClusterProbeCoverage(t *testing.T) {
	c := esrep("standby", "system", "local")
	n, _ := clusterFacts(t, "node2")
	e := facts.ClusterEvents{Status: facts.StatusError}
	d := facts.InstDownstreams{Status: facts.StatusNotApplicable}
	r := Cluster(c, n, e, d, syncStandby)
	if r.Verdict != rule.VerdictUNKNOWN || report.ExitCode(r.Verdict) != 3 {
		t.Errorf("events error: %s", r.Verdict)
	}
	n.Rows[0].Active = false
	if r := Cluster(c, n, e, d, syncStandby); r.Verdict != rule.VerdictWARN || report.ExitCode(r.Verdict) != 1 {
		t.Errorf("inactive node: %s", r.Verdict)
	}
	r = Cluster(v02Context("primary", "system", "local"), facts.ClusterNodes{Status: facts.StatusNotApplicable}, facts.ClusterEvents{Status: facts.StatusNotApplicable}, facts.InstDownstreams{Status: facts.StatusSkipped}, facts.ClusterSyncs{Status: facts.StatusNotApplicable})
	if r.Verdict != rule.VerdictUNKNOWN || report.ExitCode(r.Verdict) != 3 {
		t.Errorf("downstreams skipped without repmgr: %s", r.Verdict)
	}
}
