package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// clusterView is the ha cluster text layout (v2.5 constitution): repmgr's
// nodes with this node's identification folded underneath, the synchronous
// mode comparison, then repmgr's latest events as a compact table.
type clusterView struct {
	n           facts.ClusterNodes
	e           facts.ClusterEvents
	d           facts.InstDownstreams
	s           facts.ClusterSyncs
	eventsLimit int
}

func (r *Report) SetCluster(n facts.ClusterNodes, e facts.ClusterEvents, d facts.InstDownstreams, s facts.ClusterSyncs) {
	v := &clusterView{n: n, e: e, d: d, s: s, eventsLimit: 5}
	r.constitution = v.write
}

func (v *clusterView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	if err := writeConstitutionHeader(w, r, "ha cluster", width, r.missingProbes()); err != nil {
		return err
	}
	if err := v.writeBody(r, w); err != nil {
		return err
	}
	commands := findingsNextCommands(r)
	commands = append(commands, v.nextHints(r)...)
	return writeConstitutionNext(w, r, commands, width, 4)
}

// writeBody renders NODES / SYNCHRONOUS / EVENTS.
func (v *clusterView) writeBody(r *Report, w io.Writer) error {
	names := map[int32]string{}
	for _, x := range v.n.Rows {
		names[x.NodeID] = x.NodeName
	}
	if v.n.Status != facts.StatusOK {
		if err := viewSection(w, "NODES"); err != nil {
			return err
		}
		if err := sessionLine(w, "  cluster.nodes: "+statusReasonLine(v.n.Status, v.n.Reason)); err != nil {
			return err
		}
		if err := sessionLine(w, "  Topology unavailable; node reachability is unknown."); err != nil {
			return err
		}
	} else if err := v.writeNodes(r, w, names); err != nil {
		return err
	}
	if err := v.writeSync(w); err != nil {
		return err
	}
	return v.writeEvents(r, w, names)
}

// nextHints preserves the old layout's remediation hints for a cluster.nodes
// probe that could not run at all.
func (v *clusterView) nextHints(r *Report) []string {
	if len(r.Findings) > 0 || v.n.Status == facts.StatusOK {
		return nil
	}
	if strings.Contains(v.n.Reason, "no repmgr schema") && r.Context.Database != "esrep" {
		return []string{"kbdiag ha cluster -d esrep"}
	}
	if v.n.Status == facts.StatusSkipped && strings.Contains(v.n.Reason, "insufficient_privilege") {
		return []string{"kbdiag ha cluster -U system"}
	}
	return nil
}

func (v *clusterView) writeNodes(r *Report, w io.Writer, names map[int32]string) error {
	if err := viewSection(w, "NODES"); err != nil {
		return err
	}
	if err := sessionLine(w, fmt.Sprintf("  %d nodes in repmgr metadata (database %s)", len(v.n.Rows), r.Context.Database)); err != nil {
		return err
	}
	if v.n.Reason != "" {
		if err := sessionLine(w, "  "+v.n.Reason); err != nil {
			return err
		}
	}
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
				up = fullCell(n)
			}
		}
		if x.IsLocal {
			local = &v.n.Rows[i]
		}
		rows = append(rows, []string{fmt.Sprint(x.NodeID), fullCell(x.NodeName), fullCell(x.Type), up, map[bool]string{true: "yes", false: "no"}[x.Active],
			fullCell(x.Priority), fullCell(x.Location), fullCell(x.SlotName)})
	}
	if err := writeTableWithSublines(w, "  ", paletteFor(w),
		[]string{"ID", "NAME", "TYPE", "UPSTREAM", "ACTIVE", "PRIORITY", "LOCATION", "SLOT"}, rows, nil); err != nil {
		return err
	}
	if local == nil {
		return sessionLine(w, "  this node: not identified (no unambiguous repmgr ID, primary_slot_name or recovery-role match)")
	}
	if err := sessionLine(w, fmt.Sprintf("  this node is %s: repmgr says %s, the database is a %s", local.NodeName, local.Type, r.Context.Role)); err != nil {
		return err
	}
	if r.Context.Role != "primary" || local.Type != "primary" || v.d.Status != facts.StatusOK {
		return nil
	}
	var in, out []string
	for _, x := range rule.Followers(v.n, local.NodeID) {
		if rule.Attached(v.d, x.NodeName) {
			in = append(in, fullCell(x.NodeName))
		} else {
			out = append(out, fullCell(x.NodeName))
		}
	}
	if len(in) > 0 {
		if err := sessionLine(w, "  attached here: "+strings.Join(in, ", ")); err != nil {
			return err
		}
	}
	if len(out) > 0 {
		if err := sessionLine(w, "  not attached here: "+strings.Join(out, ", ")); err != nil {
			return err
		}
	}
	return nil
}

// writeSync shows repmgr's configured synchronous mode against the
// primary's list; on a standby, outside repmgr, or when nodes could not be
// read (which the text already says) there is nothing to show.
func (v *clusterView) writeSync(w io.Writer) error {
	switch {
	case v.s.Status == facts.StatusNotApplicable, v.n.Status != facts.StatusOK:
		return nil
	case v.s.Status != facts.StatusOK || len(v.s.Rows) != 1:
		if err := viewSection(w, "SYNCHRONOUS"); err != nil {
			return err
		}
		return sessionLine(w, "  synchronous: "+statusReasonLine(v.s.Status, v.s.Reason))
	}
	s := v.s.Rows[0]
	mode := "(not set)"
	if s.Synchronous != nil {
		mode = fullCell(*s.Synchronous)
	}
	names := "(empty: asynchronous)"
	if s.StandbyNames != nil && strings.TrimSpace(*s.StandbyNames) != "" {
		names = fullCell(*s.StandbyNames)
	}
	if err := viewSection(w, "SYNCHRONOUS"); err != nil {
		return err
	}
	return writeViewKV(w, []viewKVItem{
		{Key: "repmgr.conf", Value: mode + "  (" + fullCell(s.ConfPath) + ")"},
		{Key: "synchronous_standby_names", Value: names},
	})
}

func (v *clusterView) writeEvents(r *Report, w io.Writer, names map[int32]string) error {
	if v.e.Status != facts.StatusOK {
		if err := viewSection(w, "EVENTS"); err != nil {
			return err
		}
		return sessionLine(w, "  events: "+statusReasonLine(v.e.Status, v.e.Reason))
	}
	if len(v.e.Rows) == 0 {
		if err := viewSection(w, "EVENTS"); err != nil {
			return err
		}
		return sessionLine(w, "  No historical events observed")
	}
	events := v.e.Rows
	limit := v.eventsLimit
	if r.clusterEventsLimit != nil {
		limit = *r.clusterEventsLimit
	}
	if limit > 0 && len(events) > limit {
		events = events[:limit]
	}
	if err := viewSection(w, fmt.Sprintf("EVENTS (%d of %d)", len(events), len(v.e.Rows))); err != nil {
		return err
	}
	if err := sessionLine(w, "  latest first; --events-limit 0 shows all collected"); err != nil {
		return err
	}
	var rows [][]string
	var subLines []string
	for _, x := range events {
		node, ok := names[x.NodeID]
		if !ok {
			node = fmt.Sprint(x.NodeID)
		}
		// DETAILS rides on a wrapped subline: event text is free-form and a
		// fixed-width column would either truncate it or force the whole
		// table into key=value rows.
		details := ""
		if x.Details != nil {
			details = strings.Join(strings.Fields(*x.Details), " ")
		}
		if details != "" {
			subLines = append(subLines, "    "+details)
		} else {
			subLines = append(subLines, "")
		}
		rows = append(rows, []string{x.Time.Format("2006-01-02 15:04:05-07:00"), fullCell(node), fullCell(x.Event),
			map[bool]string{true: "yes", false: "no"}[x.Successful]})
	}
	return writeTableWithSublines(w, "  ", paletteFor(w),
		[]string{"TIME", "NODE", "EVENT", "OK"}, rows, subLines)
}

// SetClusterEventsLimit changes text presentation only, preserving JSON evidence.
func (r *Report) SetClusterEventsLimit(limit int) { r.clusterEventsLimit = &limit }
