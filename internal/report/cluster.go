package report

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// clusterView is the cluster text layout (plan 2026-09-27 appendix B.7):
// repmgr's nodes, how this node compares with them, then repmgr's latest
// events.
type clusterView struct {
	n           facts.ClusterNodes
	e           facts.ClusterEvents
	d           facts.InstDownstreams
	s           facts.ClusterSyncs
	eventsLimit int
}

func (r *Report) SetCluster(n facts.ClusterNodes, e facts.ClusterEvents, d facts.InstDownstreams, s facts.ClusterSyncs) {
	v := &clusterView{n: n, e: e, d: d, s: s, eventsLimit: 5}
	r.layout = func(r *Report, w io.Writer) error { return v.write(r, w) }
}

func (v *clusterView) write(r *Report, w io.Writer) error {
	if v.n.Reason != "" {
		fmt.Fprintf(w, "\nidentification: %s\n", escapeControl(v.n.Reason))
	}
	names := map[int32]string{}
	for _, x := range v.n.Rows {
		names[x.NodeID] = x.NodeName
	}
	if v.n.Status != facts.StatusOK {
		writeNotOKAs(w, "nodes", v.n.Status, v.n.Reason)
		fmt.Fprintln(w, "  Topology unavailable; node reachability is unknown.")
	} else if err := v.writeNodes(r, w, names); err != nil {
		return err
	}
	v.writeSync(w)
	if v.e.Status != facts.StatusOK {
		writeNotOKAs(w, "events", v.e.Status, v.e.Reason)
		v.writeNextHint(r, w)
		return nil
	}
	if len(v.e.Rows) == 0 {
		fmt.Fprintln(w, "\nNo historical events observed")
		v.writeNextHint(r, w)
		return nil
	}
	events := v.e.Rows
	limit := v.eventsLimit
	if r.clusterEventsLimit != nil {
		limit = *r.clusterEventsLimit
	}
	if limit > 0 && len(events) > limit {
		events = events[:limit]
	}
	fmt.Fprintln(w, "\nevents")
	writeKV(w, 0, [][2]string{{"showing", fmt.Sprintf("%d of %d collected (latest first; --events-limit 0 shows all collected)", len(events), len(v.e.Rows))}})
	var rows [][]string
	for _, x := range events {
		node, ok := names[x.NodeID]
		if !ok {
			node = fmt.Sprint(x.NodeID)
		}
		details := "-"
		if x.Details != nil {
			if clean := strings.Join(strings.Fields(*x.Details), " "); clean != "" {
				details = fitWidth(escapeControl(clean), 100)
			}
		}
		rows = append(rows, []string{x.Time.Format(time.RFC3339), escapeControl(node), escapeControl(x.Event), map[bool]string{true: "yes", false: "no"}[x.Successful], details})
	}
	cols := []TableCol{
		{Title: "time", Align: AlignLeft},
		{Title: "node", Align: AlignLeft},
		{Title: "event", Align: AlignLeft},
		{Title: "ok", Align: AlignLeft},
		{Title: "details", Align: AlignLeft},
	}
	if err := writeAlignedTable(w, "  ", cols, rows, layoutWidth(w)); err != nil {
		return err
	}
	v.writeNextHint(r, w)
	return nil
}

func (v *clusterView) writeNextHint(r *Report, w io.Writer) {
	if len(r.Findings) > 0 || v.n.Status == facts.StatusOK {
		return
	}
	if strings.Contains(v.n.Reason, "no repmgr schema") && r.Context.Database != "esrep" {
		cmd, _ := r.formatNextCommand("kbdiag ha cluster -d esrep")
		fmt.Fprintf(w, "\nnext: %s  # connect to the repmgr metadata database\n", cmd)
		return
	}
	if v.n.Status == facts.StatusSkipped && strings.Contains(v.n.Reason, "insufficient_privilege") {
		if cmd, ok := r.formatNextCommand("kbdiag ha cluster -U system"); ok {
			fmt.Fprintf(w, "\nnext: %s  # or grant USAGE/SELECT on schema repmgr\n", cmd)
		} else {
			fmt.Fprintln(w, "\nnext: # target database name contains unsupported characters; inspect raw identifiers with --json")
		}
	}
}

func (v *clusterView) writeNodes(r *Report, w io.Writer, names map[int32]string) error {
	fmt.Fprintln(w, "\nnodes")
	writeKV(w, 0, [][2]string{{"count", fmt.Sprintf("%d  (repmgr metadata in database %s)", len(v.n.Rows), escapeControl(r.Context.Database))}})
	if len(v.n.Rows) == 0 {
		return nil
	}
	var rows [][]string
	var local *facts.ClusterNode
	for i, x := range v.n.Rows {
		up := "-"
		if x.UpstreamNodeID != nil {
			up = fmt.Sprint(*x.UpstreamNodeID)
			if n, ok := names[*x.UpstreamNodeID]; ok {
				up = escapeControl(n)
			}
		}
		if x.IsLocal {
			local = &v.n.Rows[i]
		}
		rows = append(rows, []string{fmt.Sprint(x.NodeID), escapeControl(x.NodeName), escapeControl(x.Type), up, map[bool]string{true: "yes", false: "no"}[x.Active],
			cell(x.Priority), cell(x.Location), cell(x.SlotName)})
	}
	cols := []TableCol{
		{Title: "id", Align: AlignLeft},
		{Title: "name", Align: AlignLeft},
		{Title: "type", Align: AlignLeft},
		{Title: "upstream", Align: AlignLeft},
		{Title: "active", Align: AlignLeft},
		{Title: "priority", Align: AlignRight},
		{Title: "location", Align: AlignLeft},
		{Title: "slot", Align: AlignLeft},
	}
	if err := writeAlignedTable(w, "  ", cols, rows, layoutWidth(w)); err != nil {
		return err
	}
	if local == nil {
		fmt.Fprintln(w, "  this node: not identified (no unambiguous repmgr ID, primary_slot_name or recovery-role match)")
		return nil
	}
	fmt.Fprintf(w, "  this node is %s: repmgr says %s, the database is a %s\n", escapeControl(local.NodeName), escapeControl(local.Type), r.Context.Role)
	if r.Context.Role != "primary" || local.Type != "primary" || v.d.Status != facts.StatusOK {
		return nil
	}
	var in, out []string
	for _, x := range rule.Followers(v.n, local.NodeID) {
		if rule.Attached(v.d, x.NodeName) {
			in = append(in, escapeControl(x.NodeName))
		} else {
			out = append(out, escapeControl(x.NodeName))
		}
	}
	if len(in) > 0 {
		fmt.Fprintf(w, "  attached here: %s\n", strings.Join(in, ", "))
	}
	if len(out) > 0 {
		fmt.Fprintf(w, "  not attached here: %s\n", strings.Join(out, ", "))
	}
	return nil
}

// writeSync shows repmgr's configured synchronous mode against the
// primary's list; on a standby, outside repmgr, or when nodes could not be
// read (which the text already says) there is nothing to show.
func (v *clusterView) writeSync(w io.Writer) {
	switch {
	case v.s.Status == facts.StatusNotApplicable, v.n.Status != facts.StatusOK: // nodes already said why
		return
	case v.s.Status != facts.StatusOK || len(v.s.Rows) != 1:
		writeNotOKAs(w, "synchronous", v.s.Status, v.s.Reason)
		return
	}
	s := v.s.Rows[0]
	mode := "(not set)"
	if s.Synchronous != nil {
		mode = escapeControl(*s.Synchronous)
	}
	names := "(empty: asynchronous)"
	if s.StandbyNames != nil && strings.TrimSpace(*s.StandbyNames) != "" {
		names = escapeControl(*s.StandbyNames)
	}
	fmt.Fprintln(w, "\nsynchronous")
	writeKV(w, 0, [][2]string{
		{"repmgr.conf", mode + "  (" + escapeControl(s.ConfPath) + ")"},
		{"synchronous_standby_names", names},
	})
}

// SetClusterEventsLimit changes text presentation only, preserving JSON evidence.
func (r *Report) SetClusterEventsLimit(limit int) { r.clusterEventsLimit = &limit }
