package report

import (
	"fmt"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// LocksViewOptions affects presentation only; rules judge the whole snapshot.
// PID selects a connected blocking component. Table selects matching objects
// and their connected chains. Both filters intersect.
type LocksViewOptions struct {
	Limit       int
	Tree        bool
	FilterPID   int32
	FilterTable string
}

const lockTreePIDBudget = 50

type locksView struct {
	rows []facts.Lock
	opts LocksViewOptions
}

func (r *Report) SetLocks(rows []facts.Lock, limit int) {
	r.SetLocksView(rows, LocksViewOptions{Limit: limit})
}
func (r *Report) SetLocksView(rows []facts.Lock, opts LocksViewOptions) {
	r.locks = &locksView{rows: rows, opts: opts}
}

type lockObject struct{ locktype, relation, xid string }

func objectOf(l facts.Lock) lockObject {
	return lockObject{l.Locktype, deref(l.Relation), deref(l.XID)}
}
func (o lockObject) label() string {
	switch {
	case o.relation == "":
		if o.xid != "" {
			return o.locktype + " xid=" + o.xid
		}
		return o.locktype
	case o.locktype != "relation":
		return o.relation + " (" + o.locktype + ")"
	default:
		return o.relation
	}
}
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
func blockerName(pid int32) string {
	if pid == facts.PreparedBlocker {
		return "2PC"
	}
	return fmt.Sprint(pid)
}

// diagnosticLine fits before applying standard ANSI codes. Dynamic data is
// collapsed to one line and escaped to ASCII, including terminal controls.
func diagnosticLine(w io.Writer, pal palette, text, style string) {
	var b strings.Builder
	for _, r := range strings.Join(strings.Fields(text), " ") {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		} else {
			q := strconv.QuoteRuneToASCII(r)
			b.WriteString(q[1 : len(q)-1])
		}
	}
	indent := len(text) - len(strings.TrimLeft(text, " "))
	line := fitWidthSafe(strings.Repeat(" ", indent)+b.String(), termWidth(w))
	if style != "" {
		line = pal.wrap(style, line)
	}
	fmt.Fprintln(w, line)
}
func diagnosticSection(w io.Writer, pal palette, title string) {
	fmt.Fprintln(w)
	diagnosticLine(w, pal, "["+title+"]", "1;36")
}

func (v *locksView) waiting() []facts.Lock {
	var waiting []facts.Lock
	for _, l := range v.rows {
		if !l.Granted && l.PID != nil {
			waiting = append(waiting, l)
		}
	}
	component := func(seeds map[int32]bool) map[int32]bool {
		adj := map[int32][]int32{}
		for _, l := range waiting {
			for _, b := range l.Blockers() {
				adj[*l.PID] = append(adj[*l.PID], b)
				adj[b] = append(adj[b], *l.PID)
			}
		}
		queue := make([]int32, 0, len(seeds))
		for pid := range seeds {
			queue = append(queue, pid)
		}
		for i := 0; i < len(queue); i++ {
			for _, pid := range adj[queue[i]] {
				if !seeds[pid] {
					seeds[pid] = true
					queue = append(queue, pid)
				}
			}
		}
		return seeds
	}
	var byPID, byTable map[int32]bool
	if v.opts.FilterPID != 0 {
		byPID = component(map[int32]bool{v.opts.FilterPID: true})
	}
	if v.opts.FilterTable != "" {
		seeds := map[int32]bool{}
		for _, l := range v.rows {
			rel := deref(l.Relation)
			if rel == v.opts.FilterTable || (!strings.Contains(v.opts.FilterTable, ".") && strings.HasSuffix(rel, "."+v.opts.FilterTable)) {
				if l.PID != nil {
					seeds[*l.PID] = true
				} else {
					seeds[facts.PreparedBlocker] = true
				}
			}
		}
		byTable = component(seeds)
	}
	return slices.DeleteFunc(waiting, func(l facts.Lock) bool {
		return (byPID != nil && !byPID[*l.PID]) || (byTable != nil && !byTable[*l.PID])
	})
}
func (v *locksView) write(w io.Writer, p Probe) error {
	pal := paletteFor(w)
	diagnosticSection(w, pal, "OVERVIEW")
	if p.Status != facts.StatusOK {
		writeNotOK(w, facts.LockListID, p)
		return nil
	}
	waiting := v.waiting()
	waiters := map[int32]bool{}
	for _, l := range waiting {
		waiters[*l.PID] = true
	}
	allWaiters := map[int32]bool{}
	for _, l := range v.rows {
		if !l.Granted && l.PID != nil {
			allWaiters[*l.PID] = true
		}
	}
	if len(allWaiters) > lockTreePIDBudget {
		diagnosticLine(w, pal, "  [partial] blocker lookup PID budget=50", "1;33")
		diagnosticLine(w, pal, "  > missing edges may hide root holders/cycles", "2")
	}
	if v.opts.FilterPID != 0 {
		diagnosticLine(w, pal, fmt.Sprintf("  focus PID : %d (connected chain)", v.opts.FilterPID), "")
	}
	if v.opts.FilterTable != "" {
		diagnosticLine(w, pal, "  focus table : "+v.opts.FilterTable+" (connected chain)", "")
	}
	if v.opts.FilterPID != 0 || v.opts.FilterTable != "" {
		diagnosticLine(w, pal, fmt.Sprintf("  scope : focused chain; global waiting sessions=%d", len(allWaiters)), "")
		diagnosticLine(w, pal, "  verdict/findings : global snapshot (may include unrelated waits)", "")
	}
	if len(waiting) == 0 {
		if v.opts.FilterPID != 0 || v.opts.FilterTable != "" {
			diagnosticLine(w, pal, "  waiting : 0 sessions, 0 lock requests", "")
		}
		diagnosticLine(w, pal, "  No lock waits observed", "")
		return nil
	}
	diagnosticLine(w, pal, fmt.Sprintf("  waiting : %d sessions, %d lock requests", len(waiters), len(waiting)), "")
	if v.opts.Tree {
		v.writeTree(w, pal, waiting)
	} else {
		v.writeBlockers(w, pal, waiting)
	}
	v.writeWaiting(w, pal, waiting)
	diagnosticSection(w, pal, "NEXT")
	var pids []int32
	prepared := false
	for _, l := range waiting {
		for _, b := range l.Blockers() {
			if b == facts.PreparedBlocker {
				prepared = true
			} else if !slices.Contains(pids, b) {
				pids = append(pids, b)
			}
		}
	}
	slices.Sort(pids)
	if len(pids) > 0 {
		diagnosticLine(w, pal, fmt.Sprintf("  - inspect blocker: kbdiag session %d", pids[0]), "")
	}
	if prepared {
		diagnosticLine(w, pal, "  - inspect prepared blocker: kbdiag txn", "")
	}
	diagnosticLine(w, pal, "  - inspect full chain: kbdiag lock --tree", "")
	return nil
}
func (v *locksView) writeBlockers(w io.Writer, pal palette, waiting []facts.Lock) {
	diagnosticSection(w, pal, "BLOCKERS")
	wanted := map[int32]map[lockObject]bool{}
	victims := map[int32]map[int32]bool{}
	for _, l := range waiting {
		for _, b := range l.Blockers() {
			if wanted[b] == nil {
				wanted[b] = map[lockObject]bool{}
				victims[b] = map[int32]bool{}
			}
			wanted[b][objectOf(l)] = true
			victims[b][*l.PID] = true
		}
	}
	pids := make([]int32, 0, len(wanted))
	for pid := range wanted {
		pids = append(pids, pid)
	}
	sort.Slice(pids, func(i, j int) bool {
		if len(victims[pids[i]]) != len(victims[pids[j]]) {
			return len(victims[pids[i]]) > len(victims[pids[j]])
		}
		return pids[i] < pids[j]
	})
	for _, pid := range pids {
		diagnosticLine(w, pal, fmt.Sprintf("  +- PID %s | blocks %d sessions", blockerName(pid), len(victims[pid])), "1;33")
		diagnosticLine(w, pal, "     > "+v.holds(pid, wanted[pid]), "")
		v.writeIdentity(w, pal, pid)
	}
	if len(pids) == 0 {
		diagnosticLine(w, pal, "  (none observed)", "2")
	}
}
func (v *locksView) holds(b int32, wanted map[lockObject]bool) string {
	var held, queued []string
	for _, l := range v.rows {
		mine := (b == facts.PreparedBlocker && l.PID == nil) || (l.PID != nil && *l.PID == b)
		if !mine || !wanted[objectOf(l)] {
			continue
		}
		s := objectOf(l).label() + " " + l.Mode
		if l.GID != nil {
			s += " gid=" + cell(l.GID)
		}
		if l.Granted {
			if !slices.Contains(held, s) {
				held = append(held, s)
			}
		} else {
			if l.Mode == "AccessExclusiveLock" {
				s = "[DDL queue predecessor] " + s
			}
			if !slices.Contains(queued, s) {
				queued = append(queued, s)
			}
		}
	}
	if len(held)+len(queued) == 0 {
		return "(holder details unavailable)"
	}
	parts := held
	if len(queued) > 0 {
		parts = append(parts, "queued ahead for "+strings.Join(queued, ", "))
	}
	return strings.Join(parts, ", ")
}
func (v *locksView) writeWaiting(w io.Writer, pal palette, waiting []facts.Lock) {
	diagnosticSection(w, pal, "WAITING")
	sort.SliceStable(waiting, func(i, j int) bool {
		a, b := waiting[i].WaitS, waiting[j].WaitS
		if (a == nil) != (b == nil) {
			return a != nil
		}
		if a != nil && *a != *b {
			return *a > *b
		}
		return *waiting[i].PID < *waiting[j].PID
	})
	shown := waiting
	if v.opts.Limit > 0 && len(shown) > v.opts.Limit {
		shown = shown[:v.opts.Limit]
	}
	for _, l := range shown {
		diagnosticLine(w, pal, fmt.Sprintf("  +- PID %d | waited %s | by %s", *l.PID, waited(l), formatBlockerPIDs(l.Blockers())), "1;33")
		diagnosticLine(w, pal, "     > "+l.Mode+" | "+objectOf(l).label(), "")
	}
	if len(shown) < len(waiting) {
		diagnosticLine(w, pal, fmt.Sprintf("  ... %d more requests (--limit 0)", len(waiting)-len(shown)), "2")
	}

}
func (v *locksView) writeTree(w io.Writer, pal palette, waiting []facts.Lock) {
	diagnosticSection(w, pal, "BLOCKING TREE")
	children := map[int32][]int32{}
	parents := map[int32]bool{}
	nodes := map[int32]bool{}
	for _, l := range waiting {
		nodes[*l.PID] = true
		for _, b := range l.Blockers() {
			nodes[b] = true
			parents[*l.PID] = true
			if !slices.Contains(children[b], *l.PID) {
				children[b] = append(children[b], *l.PID)
			}
		}
	}
	var pids []int32
	for pid := range nodes {
		pids = append(pids, pid)
		slices.Sort(children[pid])
	}
	slices.Sort(pids)
	seen, path := map[int32]bool{}, map[int32]bool{}
	truncated := false
	var visit func(int32, int)
	visit = func(pid int32, depth int) {
		prefix := "  " + strings.Repeat("|  ", min(depth, 6)) + "+- PID " + blockerName(pid)
		if path[pid] {
			diagnosticLine(w, pal, prefix+" [cycle]", "1;31")
			return
		}
		if seen[pid] {
			diagnosticLine(w, pal, prefix+" [seen above]", "2")
			return
		}
		if len(seen) >= lockTreePIDBudget {
			truncated = true
			return
		}
		seen[pid] = true
		path[pid] = true
		label := ""
		if !parents[pid] {
			if len(children[pid]) > 0 {
				label = " [root holder]"
			} else {
				label = " [blocker unknown]"
			}
		}
		for _, l := range waiting {
			if *l.PID != pid || l.Mode != "AccessExclusiveLock" {
				continue
			}
			for _, child := range waiting {
				// A waiting DDL is a queue predecessor only for a direct
				// dependent on the same object, not an unrelated lock it holds.
				if objectOf(child) == objectOf(l) && slices.Contains(child.Blockers(), pid) {
					label += " [DDL queue predecessor]"
					break
				}
			}
			if strings.Contains(label, "[DDL queue predecessor]") {
				break
			}
		}
		diagnosticLine(w, pal, prefix+label, "1;33")
		wanted := map[lockObject]bool{}
		for _, l := range waiting {
			if slices.Contains(l.Blockers(), pid) {
				wanted[objectOf(l)] = true
			}
		}
		if len(wanted) > 0 {
			diagnosticLine(w, pal, "     > "+v.holds(pid, wanted), "")
			v.writeIdentity(w, pal, pid)
		}
		for _, child := range children[pid] {
			visit(child, depth+1)
		}
		delete(path, pid)
	}
	for _, pid := range pids {
		if !parents[pid] {
			visit(pid, 0)
		}
	}
	// Rootless components are cycles; start at the lowest unvisited PID.
	for _, pid := range pids {
		if !seen[pid] {
			visit(pid, 0)
		}
	}
	if truncated {
		diagnosticLine(w, pal, "  [truncated] blocking tree PID budget=50", "1;33")
	}
	if len(nodes) == 0 {
		diagnosticLine(w, pal, "  (none observed)", "2")
	}
}

func (v *locksView) writeIdentity(w io.Writer, pal palette, pid int32) {
	if pid == facts.PreparedBlocker {
		return
	}
	for _, l := range v.rows {
		if l.PID == nil || *l.PID != pid {
			continue
		}
		if l.Masked {
			diagnosticLine(w, pal, "     > user/app/SQL: redacted (insufficient privilege)", "")
			return
		}
		diagnosticLine(w, pal, "     > user="+cell(l.User)+" app="+cell(l.App), "")
		diagnosticLine(w, pal, "     > SQL: "+cell(l.Query), "2")
		return
	}
}
