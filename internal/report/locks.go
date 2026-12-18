package report

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// LocksViewOptions affects presentation only; rules judge the whole snapshot.
// PID selects a connected blocking component. Table selects matching objects
// and their connected chains. Both filters intersect.
type LocksViewOptions struct {
	Limit         int
	Tree          bool
	FilterPID     int32
	FilterTable   string
	WaitEstimated bool
}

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

func sanitizeDiagnostic(text string, collapseSpaces bool) string {
	if collapseSpaces {
		text = strings.Join(strings.Fields(text), " ")
	}
	return escapeControl(text)
}

func writeWrappedLine(w io.Writer, pal palette, line, contIndent, style string) {
	width := max(20, termWidth(w))
	s := line
	curIndent := len(line) - len(strings.TrimLeft(line, " "))
	for len(s) > width {
		cut := strings.LastIndexByte(s[:width], ' ')
		if cut <= curIndent || cut < width/2 {
			cut = width
		}
		chunk := strings.TrimRight(s[:cut], " ")
		if style != "" {
			chunk = pal.wrap(style, chunk)
		}
		fmt.Fprintln(w, chunk)
		rest := strings.TrimLeft(s[cut:], " ")
		if rest == "" {
			return
		}
		s = contIndent + rest
		curIndent = len(contIndent)
	}
	if style != "" {
		s = pal.wrap(style, s)
	}
	fmt.Fprintln(w, s)
}

// diagnosticLine escapes control runes, collapses whitespace, and
// wraps long lines cleanly at termWidth without clipping lock modes or SQL.
func diagnosticLine(w io.Writer, pal palette, text, style string) {
	indentLen := len(text) - len(strings.TrimLeft(text, " "))
	indent := strings.Repeat(" ", indentLen)
	writeWrappedLine(w, pal, indent+domainASCII(sanitizeDiagnostic(text, true)), indent+"  ", style)
}
func diagnosticSection(w io.Writer, pal palette, title string) {
	_ = writeSection(w, pal, title)
}

func encodeKeyList(items []string) string {
	var b strings.Builder
	for _, s := range items {
		fmt.Fprintf(&b, "%d:%s;", len(s), s)
	}
	return b.String()
}

func decodeKeyList(encoded string) []string {
	var out []string
	for len(encoded) > 0 {
		colon := strings.IndexByte(encoded, ':')
		if colon <= 0 {
			return nil
		}
		n, err := strconv.Atoi(encoded[:colon])
		if err != nil || n < 0 || colon+1+n >= len(encoded) || encoded[colon+1+n] != ';' {
			return nil
		}
		out = append(out, encoded[colon+1:colon+1+n])
		encoded = encoded[colon+2+n:]
	}
	return out
}

// blockerNodeKey returns a graph key for a blocker of waiting lock l so two
// independent prepared transactions (2PC) are never conflated under node 0.
func (v *locksView) blockerNodeKey(l facts.Lock, b int32) string {
	if b != facts.PreparedBlocker {
		return fmt.Sprintf("pid:%d", b)
	}
	if l.GID != nil && *l.GID != "" {
		return "2pc:gid:" + encodeKeyList([]string{*l.GID})
	}
	obj := objectOf(l)
	var gids, xids []string
	for _, row := range v.rows {
		if !row.Granted || row.PID != nil || objectOf(row) != obj {
			continue
		}
		if row.GID != nil && *row.GID != "" && !slices.Contains(gids, *row.GID) {
			gids = append(gids, *row.GID)
		}
		if row.XID != nil && *row.XID != "" && !slices.Contains(xids, *row.XID) {
			xids = append(xids, *row.XID)
		}
	}
	if len(gids) > 0 {
		slices.Sort(gids)
		return "2pc:gid:" + encodeKeyList(gids)
	}
	if len(xids) > 0 {
		slices.Sort(xids)
		return "2pc:xid:" + encodeKeyList(xids)
	}
	if l.XID != nil && *l.XID != "" {
		return "2pc:xid:" + encodeKeyList([]string{*l.XID})
	}
	if lbl := obj.label(); lbl != "-" {
		return "2pc:obj:" + lbl
	}
	if l.PID != nil {
		return fmt.Sprintf("2pc:waiter:%d", *l.PID)
	}
	return "2pc:unknown"
}

func (v *locksView) waiting() []facts.Lock {
	var waiting []facts.Lock
	for _, l := range v.rows {
		if !l.Granted && l.PID != nil {
			waiting = append(waiting, l)
		}
	}
	component := func(seeds map[string]bool) map[string]bool {
		adj := map[string][]string{}
		for _, l := range waiting {
			wk := fmt.Sprintf("pid:%d", *l.PID)
			for _, b := range l.Blockers() {
				bk := v.blockerNodeKey(l, b)
				adj[wk] = append(adj[wk], bk)
				adj[bk] = append(adj[bk], wk)
			}
		}
		queue := make([]string, 0, len(seeds))
		for k := range seeds {
			queue = append(queue, k)
		}
		for i := 0; i < len(queue); i++ {
			for _, nk := range adj[queue[i]] {
				if !seeds[nk] {
					seeds[nk] = true
					queue = append(queue, nk)
				}
			}
		}
		return seeds
	}
	var byPID, byTable map[string]bool
	if v.opts.FilterPID != 0 {
		byPID = component(map[string]bool{fmt.Sprintf("pid:%d", v.opts.FilterPID): true})
	}
	if v.opts.FilterTable != "" {
		seeds := map[string]bool{}
		matchRel := func(rel string) bool {
			return rel == v.opts.FilterTable || (!strings.Contains(v.opts.FilterTable, ".") && strings.HasSuffix(rel, "."+v.opts.FilterTable))
		}
		for _, l := range v.rows {
			rel := deref(l.Relation)
			if !matchRel(rel) {
				continue
			}
			if l.PID != nil {
				seeds[fmt.Sprintf("pid:%d", *l.PID)] = true
			} else {
				// 2PC holding/waiting on matching table: seed waiters on this relation blocked by 0.
				for _, wl := range waiting {
					if deref(wl.Relation) == rel && slices.Contains(wl.Blockers(), facts.PreparedBlocker) {
						seeds[v.blockerNodeKey(wl, facts.PreparedBlocker)] = true
					}
				}
			}
		}
		byTable = component(seeds)
	}
	return slices.DeleteFunc(waiting, func(l facts.Lock) bool {
		k := fmt.Sprintf("pid:%d", *l.PID)
		return (byPID != nil && !byPID[k]) || (byTable != nil && !byTable[k])
	})
}

func isDDLPredecessor(waiting []facts.Lock, l facts.Lock) bool {
	if l.Mode != "AccessExclusiveLock" {
		return false
	}
	for _, child := range waiting {
		if objectOf(child) == objectOf(l) && slices.Contains(child.BlockedBy, *l.PID) {
			return true
		}
	}
	return false
}

type lockNode struct {
	key               string
	pid               int32
	requests, holds   []facts.Lock
	parents, children []*lockNode
	impact            int
	warnedDownstream  bool
	longest           *facts.Lock
	ddl               *facts.Lock
}

// Count each reachable waiter once, including descendants shared by multiple parents.
func (n *lockNode) measure(warned map[int32]bool) {
	seen := map[*lockNode]bool{n: true}
	var visit func(*lockNode)
	visit = func(p *lockNode) {
		for _, child := range p.children {
			if seen[child] {
				continue
			}
			seen[child] = true
			n.warnedDownstream = n.warnedDownstream || warned[child.pid]
			for i, x := range child.requests {
				if x.WaitS != nil && (n.longest == nil || *x.WaitS > *n.longest.WaitS) {
					n.longest = &child.requests[i]
				}
			}
			visit(child)
		}
	}
	visit(n)
	n.impact = len(seen) - 1
}

func byImpact(a, b *lockNode) int {
	if a.impact != b.impact {
		return b.impact - a.impact
	}
	if a.longest != nil && b.longest != nil && *a.longest.WaitS != *b.longest.WaitS {
		return cmp.Compare(*b.longest.WaitS, *a.longest.WaitS)
	}
	if (a.longest == nil) != (b.longest == nil) {
		if a.longest == nil {
			return 1
		}
		return -1
	}
	if a.pid != b.pid {
		return cmp.Compare(a.pid, b.pid)
	}
	return cmp.Compare(a.key, b.key)
}

func (v *locksView) graph(waiting []facts.Lock, warned map[int32]bool) (roots, waiters []*lockNode) {
	nodes := map[string]*lockNode{}
	node := func(key string, pid int32) *lockNode {
		if nodes[key] == nil {
			nodes[key] = &lockNode{key: key, pid: pid}
		}
		return nodes[key]
	}
	for _, x := range waiting {
		n := node(fmt.Sprintf("pid:%d", *x.PID), *x.PID)
		if len(n.requests) == 0 {
			waiters = append(waiters, n)
		}
		n.requests = append(n.requests, x)
		for _, pid := range x.Blockers() {
			p := node(v.blockerNodeKey(x, pid), pid)
			if !slices.Contains(n.parents, p) {
				n.parents = append(n.parents, p)
				p.children = append(p.children, n)
			}
		}
	}
	for _, n := range nodes {
		if len(n.children) == 0 {
			continue
		}
		n.measure(warned)
		if len(n.requests) > 0 {
			for i, x := range n.requests {
				if isDDLPredecessor(waiting, x) {
					n.ddl = &n.requests[i]
					break
				}
			}
			continue
		}
		roots = append(roots, n)
		wanted := map[lockObject]bool{}
		for _, child := range n.children {
			for _, x := range child.requests {
				if slices.Contains(x.BlockedBy, n.pid) {
					wanted[objectOf(x)] = true
				}
			}
		}
		var gids []string
		if strings.HasPrefix(n.key, "2pc:gid:") {
			gids = decodeKeyList(strings.TrimPrefix(n.key, "2pc:gid:"))
		}
		for _, x := range v.rows {
			if !x.Granted || !wanted[objectOf(x)] {
				continue
			}
			if n.pid == facts.PreparedBlocker {
				if x.PID != nil || len(gids) > 0 && !slices.Contains(gids, deref(x.GID)) {
					continue
				}
			} else if x.PID == nil || *x.PID != n.pid {
				continue
			}
			n.holds = append(n.holds, x)
		}
	}
	slices.SortFunc(roots, byImpact)
	for _, n := range waiters {
		slices.SortFunc(n.parents, byImpact)
	}
	return
}

func hasUpstreamCycle(start *lockNode) bool {
	state := map[*lockNode]uint8{} // 0=unvisited, 1=visiting, 2=done
	var dfs func(*lockNode) bool
	dfs = func(cur *lockNode) bool {
		state[cur] = 1
		for _, p := range cur.parents {
			switch state[p] {
			case 1:
				return true
			case 0:
				if dfs(p) {
					return true
				}
			}
		}
		state[cur] = 2
		return false
	}
	return dfs(start)
}

func (v *locksView) age(x *facts.Lock) string {
	if x == nil || x.WaitS == nil {
		if x != nil && x.Masked {
			return "? (masked)"
		}
		return "?"
	}
	s := shortAge(*x.WaitS)
	if v.opts.WaitEstimated || !x.WaitExact {
		return "<=" + s + " (est.)"
	}
	return s
}

func lockState(x facts.Lock) string {
	if x.Masked {
		return "state=masked"
	}
	state := deref(x.State)
	if state == "" {
		state = "?"
	}
	s := "state=" + state
	if x.XactAgeS != nil {
		s += "  xact=" + shortAge(*x.XactAgeS)
	}
	return s
}

func lockIdentity(x facts.Lock) string {
	if x.Masked {
		return ""
	}
	s := ""
	if b := deref(x.BackendType); b != "" && b != "client backend" {
		s += "  [" + b + "]"
	}
	if u := deref(x.User); u != "" {
		s += "  " + u
		if addr := deref(x.ClientAddr); addr != "" {
			s += "@" + addr
		}
	}
	if a := deref(x.App); a != "" {
		s += "  app=" + a
	}
	return s
}

func (n *lockNode) holder() (facts.Lock, string) {
	if len(n.holds) == 0 {
		return facts.Lock{}, "holder details unavailable"
	}
	h := n.holds[0]
	return h, "holds " + h.Mode + " on " + objectOf(h).label()
}

func (v *locksView) write(r *Report, w io.Writer, endpoint string) error {
	width := termWidth(w)
	var lines []string
	line := func(s string) {
		indent := len(s) - len(strings.TrimLeft(s, " "))
		lines = append(lines, wrapPlainText(sanitizeDiagnostic(s, false), strings.Repeat(" ", min(indent+2, width/2)), width)...)
	}
	finish := func() error { _, err := fmt.Fprintln(w, strings.Join(lines, "\n")); return err }
	var info map[string]any
	if port := r.targetContext().Port; port != 0 {
		info = map[string]any{"port": port}
	}
	line(r.commandHeader("lock", endpoint, info))
	p := r.Data[facts.LockListID]
	missing := map[string]string{}
	if p.Status != facts.StatusOK {
		missing[facts.LockListID] = string(p.Status) + " " + reasonOf(p)
	}
	for _, red := range r.Redacted {
		kind := "masked"
		if red.Field == "blocked_by" {
			kind = "unprobed"
		}
		missing[red.ProbeID+"."+red.Field] = fmt.Sprintf("%s %s (%s)", plural(red.RowsAffected, "waiting row", "waiting rows"), kind, red.Reason)
	}
	waiting := v.waiting()
	var alerts []outputAlert
	warn := func(msg string) { alerts = append(alerts, outputAlert{level: rule.LevelWARN, line: "WARN  " + msg}) }
	warned := map[int32]bool{}
	for _, f := range r.Findings {
		if f.ID == "lock.waiting" && len(f.Evidence) > 0 {
			if pid, ok := f.Evidence[0].Fields["waiter_pid"].(int32); ok {
				warned[pid] = true
			}
		}
	}
	roots, waiters := v.graph(waiting, warned)
	coveredWarned := map[int32]bool{}
	var markCovered func(*lockNode, map[*lockNode]bool)
	markCovered = func(n *lockNode, visited map[*lockNode]bool) {
		for _, child := range n.children {
			if visited[child] {
				continue
			}
			visited[child] = true
			if warned[child.pid] {
				coveredWarned[child.pid] = true
			}
			markCovered(child, visited)
		}
	}
	for _, n := range roots {
		if !n.warnedDownstream {
			continue
		}
		markCovered(n, map[*lockNode]bool{n: true})
		h, held := n.holder()
		if n.pid == facts.PreparedBlocker {
			gid := deref(h.GID)
			if gid == "" {
				gid = "?"
			}
			warn(fmt.Sprintf("2PC prepared transaction (gid=%s) %s, blocking %s", gid, held, plural(n.impact, "session", "sessions")))
		} else {
			msg := fmt.Sprintf("PID %d  %s  %s  blocks=%d", n.pid, lockState(h), held, n.impact)
			if n.longest != nil {
				msg += "  longest " + v.age(n.longest)
			}
			warn(msg)
		}
	}
	unprobed := 0
	for _, n := range waiters {
		if n.requests[0].BlockedBy == nil {
			unprobed++
		}
		if n.ddl != nil && n.warnedDownstream {
			warn(fmt.Sprintf("DDL queue pileup: PID %d waiting AccessExclusiveLock on %s blocks %s", n.pid, objectOf(*n.ddl).label(), plural(n.impact, "downstream session", "downstream sessions")))
		}
	}
	for _, n := range waiters {
		if !warned[n.pid] || coveredWarned[n.pid] {
			continue
		}
		longest := &n.requests[0]
		for i := range n.requests {
			if n.requests[i].WaitS != nil && (longest.WaitS == nil || *n.requests[i].WaitS > *longest.WaitS) {
				longest = &n.requests[i]
			}
		}
		reason := "no root blocker"
		switch {
		case longest.BlockedBy == nil:
			reason = "blocker unprobed"
		case hasUpstreamCycle(n):
			reason = "blocking cycle"
		case len(n.parents) > 0:
			reason = "incomplete blocking chain"
		}
		warn(fmt.Sprintf("PID %d waiting %s on %s  waited %s (%s)", n.pid, longest.Mode, objectOf(*longest).label(), v.age(longest), reason))
	}
	for _, s := range alertLines(alerts, r.coverageLines(missing), 6) {
		line(s)
	}
	if p.Status != facts.StatusOK {
		return finish()
	}
	focused := v.opts.FilterPID != 0 || v.opts.FilterTable != ""
	if focused {
		all := map[int32]bool{}
		for _, x := range v.rows {
			if !x.Granted && x.PID != nil {
				all[*x.PID] = true
			}
		}
		line(fmt.Sprintf("GLOBAL FINDINGS  Verdict and findings cover all collected locks (global waiting sessions=%d)", len(all)))
	}
	if len(waiting) == 0 {
		if focused {
			line("SUMMARY  0 sessions, 0 lock requests")
			line("No lock waits observed in this selection.")
		} else {
			line("No lock waits observed.")
		}
		return finish()
	}
	summary := fmt.Sprintf("SUMMARY  %s  %s  %s", plural(len(waiters), "waiting session", "waiting sessions"), plural(len(waiting), "lock request", "lock requests"), plural(len(roots), "root blocker", "root blockers"))
	if unprobed > 0 {
		summary += fmt.Sprintf("  %d unprobed", unprobed)
	}
	line(summary)
	commands := v.chains(roots, waiters, unprobed, width, line)
	commands = v.lockNext(commands, waiting, focused, r.Context.Database)
	if len(commands) > 0 {
		lines = append(lines, r.nextLines(commands, width, 0)...)
	}
	return finish()
}

func (v *locksView) chains(roots, waiters []*lockNode, unprobed, width int, line func(string)) []string {
	seen, active := map[*lockNode]bool{}, map[*lockNode]bool{}
	limitReached := func() bool { return v.opts.Limit > 0 && len(seen) >= v.opts.Limit }
	var walk func(*lockNode, string)
	walk = func(n *lockNode, indent string) {
		if active[n] {
			line(fmt.Sprintf("%s[cycle -> PID %d]", indent, n.pid))
			return
		}
		if seen[n] || limitReached() {
			return
		}
		active[n], seen[n] = true, true
		prefix := fmt.Sprintf("%s+- PID %d", indent, n.pid)
		if n.ddl != nil {
			prefix += " [DDL queue predecessor]"
		}
		if len(n.parents) == 0 {
			if n.requests[0].BlockedBy == nil {
				prefix += " [blocker unprobed]"
			} else {
				prefix += " [no visible blocker at snapshot]"
			}
		}
		for i, x := range n.requests {
			obj := objectOf(x).label()
			if x.Locktype == "tuple" && deref(x.Relation) != "" {
				obj = "tuple " + *x.Relation
			}
			if x.Locktype == "tuple" || x.Locktype == "transactionid" {
				obj += " (row/txn lock wait)"
			}
			s := prefix + "  " + x.Mode + " on " + obj + "  waited " + v.age(&x)
			if i == 0 {
				for j, p := range n.parents {
					if j > 0 {
						s += " (also blocked by PID " + blockerName(p.pid) + ")"
					}
				}
			}
			line(s)
			prefix = indent + "    "
			if v.opts.Tree && i == 0 {
				meta := lockState(x)
				if id := lockIdentity(x); id != "" {
					meta += id
				}
				line(prefix + strings.TrimSpace(meta))
				if !x.Masked && deref(x.Query) != "" {
					line(prefix + "sql    " + deref(x.Query))
				}
			}
		}
		for _, child := range n.children {
			if child.parents[0] == n || active[child] {
				next := indent + "  "
				if len(next) > width/3 {
					next = indent
				}
				walk(child, next)
			}
		}
		delete(active, n)
	}
	var commands []string
	if len(roots) > 0 {
		line("")
		line("ROOT BLOCKERS")
	}
	for _, n := range roots {
		h, held := n.holder()
		s := "  PID " + blockerName(n.pid)
		if n.pid == 0 {
			if h.GID != nil {
				s += "  gid=" + *h.GID
			}
			var gids []string
			if strings.HasPrefix(n.key, "2pc:gid:") {
				gids = decodeKeyList(strings.TrimPrefix(n.key, "2pc:gid:"))
			}
			for _, x := range n.holds {
				if x.GID != nil && *x.GID != "" && !slices.Contains(gids, *x.GID) {
					gids = append(gids, *x.GID)
				}
			}
			if len(gids) == 1 && escapeControl(gids[0]) == gids[0] {
				commands = append(commands, "kbdiag txn --gid "+shellQuote(gids[0]))
			} else {
				commands = append(commands, "kbdiag txn")
			}
		} else {
			s += "  " + lockState(h) + lockIdentity(h)
			if len(commands) < 2 {
				commands = append(commands, fmt.Sprintf("kbdiag session %d", n.pid))
			}
		}
		line(s + fmt.Sprintf("  blocks=%d", n.impact))
		if len(n.holds) == 0 {
			line("    " + held)
		}
		for _, x := range n.holds {
			line("    holds  " + objectOf(x).label() + " (" + x.Mode + ")")
		}
		if !h.Masked && strings.TrimSpace(deref(h.Query)) != "" {
			line("    sql    " + *h.Query)
		}
		for _, child := range n.children {
			if child.parents[0] == n {
				walk(child, "    ")
			}
		}
	}
	if unprobed > 0 && !limitReached() {
		line("")
		line(fmt.Sprintf("UNPROBED WAITERS (%d)", unprobed))
		for _, n := range waiters {
			if n.requests[0].BlockedBy == nil {
				walk(n, "  ")
			}
		}
	}
	// Prefer nodes with no visible parents before starting a rootless cycle.
	other := false
	for _, cyclePass := range []bool{false, true} {
		for _, n := range waiters {
			if seen[n] || (len(n.parents) > 0) != cyclePass || limitReached() {
				continue
			}
			if !other {
				line("")
				line("OTHER WAITERS")
				other = true
			}
			walk(n, "  ")
		}
	}
	if more := len(waiters) - len(seen); more > 0 {
		line("")
		line(fmt.Sprintf("  ... %d more waiters (--limit 0)", more))
	}
	return commands
}

func (v *locksView) lockNext(commands []string, waiting []facts.Lock, focused bool, currentDB string) []string {
	if !v.opts.Tree {
		cmd := "kbdiag lock"
		if v.opts.FilterPID != 0 {
			cmd += fmt.Sprintf(" %d", v.opts.FilterPID)
		}
		cmd += " --tree"
		if nextIdentifier(v.opts.FilterTable) {
			cmd += " --table " + shellQuote(v.opts.FilterTable)
		}
		if v.opts.FilterTable == "" || nextIdentifier(v.opts.FilterTable) {
			commands = append(commands, cmd)
		}
	}
	if focused {
		commands = append(commands, "kbdiag lock")
	}
	for _, x := range waiting {
		rel := deref(x.Relation)
		if i := strings.LastIndexByte(rel, '.'); i > 0 {
			db := rel[:i]
			if _, err := strconv.ParseUint(rel[i+1:], 10, 32); err == nil && db != currentDB && nextIdentifier(db) {
				if !isSimpleIdentifier(db) {
					db = shellQuote(db)
				}
				commands = append(commands, "kbdiag lock -d "+db)
			}
		}
	}
	return commands
}
