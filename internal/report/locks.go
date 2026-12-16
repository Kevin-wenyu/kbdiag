package report

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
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

func sanitizeDiagnostic(text string, collapseSpaces bool) string {
	src := text
	if collapseSpaces {
		src = strings.Join(strings.Fields(text), " ")
	}
	var b strings.Builder
	for _, r := range src {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		} else {
			q := strconv.QuoteRuneToASCII(r)
			b.WriteString(q[1 : len(q)-1])
		}
	}
	return b.String()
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

// diagnosticLine escapes control/non-ASCII runes, collapses whitespace, and
// wraps long lines cleanly at termWidth without clipping lock modes or SQL.
func diagnosticLine(w io.Writer, pal palette, text, style string) {
	indentLen := len(text) - len(strings.TrimLeft(text, " "))
	indent := strings.Repeat(" ", indentLen)
	writeWrappedLine(w, pal, indent+sanitizeDiagnostic(text, true), indent+"  ", style)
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

func (v *locksView) write(r *Report, w io.Writer, p Probe) error {
	pal := paletteFor(w)
	width := termWidth(w)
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
	unprobedWaiters := map[int32]bool{}
	for _, l := range v.rows {
		if !l.Granted && l.PID != nil {
			allWaiters[*l.PID] = true
			if l.BlockedBy == nil {
				unprobedWaiters[*l.PID] = true
			}
		}
	}
	overview := []kvItem{{Key: "chains", Value: "ungranted requests (non-lock waits excluded)"}}
	if len(allWaiters) > lockTreePIDBudget || len(unprobedWaiters) > 0 {
		overview = append(overview, kvItem{
			Key:   "partial",
			Value: fmt.Sprintf("blocker lookup PID budget=%d (%d unprobed; missing edges may hide root holders/cycles)", lockTreePIDBudget, len(unprobedWaiters)),
		})
	}
	if v.opts.WaitEstimated {
		overview = append(overview, kvItem{Key: "wait_s", Value: "estimated upper bound from state_change (no waitstart)"})
	}
	if v.opts.FilterPID != 0 {
		overview = append(overview, kvItem{Key: "focus_pid", Value: fmt.Sprintf("%d (connected chain)", v.opts.FilterPID)})
	}
	if v.opts.FilterTable != "" {
		overview = append(overview, kvItem{Key: "focus_table", Value: v.opts.FilterTable + " (connected chain)"})
	}
	if v.opts.FilterPID != 0 || v.opts.FilterTable != "" {
		overview = append(overview, kvItem{Key: "scope", Value: fmt.Sprintf("focused chain; global waiting sessions=%d", len(allWaiters))})
	}
	if len(waiting) == 0 {
		if v.opts.FilterPID != 0 || v.opts.FilterTable != "" {
			overview = append(overview, kvItem{Key: "waiting", Value: "0 sessions, 0 lock requests"})
		}
		_ = writeKVBlock(w, "  ", overview, width)
		diagnosticLine(w, pal, "  No lock waits observed", "")
		_ = writeCompactFindings(w, pal, r.Findings, width)
		return nil
	}
	overview = append(overview, kvItem{Key: "waiting", Value: fmt.Sprintf("%d sessions, %d lock requests", len(waiters), len(waiting))})
	_ = writeKVBlock(w, "  ", overview, width)
	if v.opts.Tree {
		v.writeTree(w, pal, waiting)
	} else {
		v.writeBlockers(w, pal, waiting)
	}
	v.writeWaiting(w, pal, waiting)
	_ = writeCompactFindings(w, pal, r.Findings, width)
	v.writeNext(r, w, pal, waiting, waiters)
	return nil
}

func (v *locksView) writeNext(r *Report, w io.Writer, pal palette, waiting []facts.Lock, waiters map[int32]bool) {
	victims := map[int32]map[int32]bool{}
	prepared := false
	for _, l := range waiting {
		for _, b := range l.Blockers() {
			if b == facts.PreparedBlocker {
				prepared = true
				continue
			}
			if victims[b] == nil {
				victims[b] = map[int32]bool{}
			}
			victims[b][*l.PID] = true
		}
	}
	var roots, intermediates []int32
	for pid := range victims {
		if waiters[pid] {
			intermediates = append(intermediates, pid)
		} else {
			roots = append(roots, pid)
		}
	}
	sortByImpact := func(s []int32) {
		sort.Slice(s, func(i, j int) bool {
			if len(victims[s[i]]) != len(victims[s[j]]) {
				return len(victims[s[i]]) > len(victims[s[j]])
			}
			return s[i] < s[j]
		})
	}
	sortByImpact(roots)
	sortByImpact(intermediates)
	ordered := append(roots, intermediates...)
	var entries []nextEntry
	shown := 0
	for _, pid := range ordered {
		if shown >= 1 && !v.opts.Tree || shown >= 2 {
			break
		}
		entries = append(entries, nextEntry{
			Command: fmt.Sprintf("kbdiag session %d", pid),
			Note:    fmt.Sprintf("inspect blocker (%s)", plural(len(victims[pid]), "waiter", "waiters")),
		})
		shown++
	}
	if prepared {
		entries = append(entries, nextEntry{Command: "kbdiag txn", Note: "inspect prepared blocker (2PC)"})
	}
	if !v.opts.Tree {
		if v.opts.FilterPID != 0 && v.opts.FilterTable != "" {
			entries = append(entries, nextEntry{
				Command: fmt.Sprintf("kbdiag lock %d --table %s --tree", v.opts.FilterPID, shellQuote(v.opts.FilterTable)),
				Note:    "inspect full blocking chain",
			})
		} else if v.opts.FilterPID != 0 {
			entries = append(entries, nextEntry{
				Command: fmt.Sprintf("kbdiag lock %d --tree", v.opts.FilterPID),
				Note:    "inspect full blocking chain",
			})
		} else if v.opts.FilterTable != "" {
			entries = append(entries, nextEntry{
				Command: "kbdiag lock --tree --table " + shellQuote(v.opts.FilterTable),
				Note:    "inspect full blocking chain",
			})
		} else {
			entries = append(entries, nextEntry{Command: "kbdiag lock --tree", Note: "inspect full blocking chain"})
		}
	}
	if v.opts.FilterPID != 0 || v.opts.FilterTable != "" {
		entries = append(entries, nextEntry{Command: "kbdiag lock", Note: "clear focus for global chains"})
	}
	for _, f := range r.Findings {
		for _, n := range f.Next {
			entries = append(entries, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
		}
	}
	width := termWidth(w)
	_ = writeNextSection(w, pal, r, entries, width)
	if len(ordered) > 3 {
		diagnosticLine(w, pal, fmt.Sprintf("  note: %d more blockers omitted; inspect BLOCKERS above or run kbdiag session", len(ordered)-3), "2")
	}
}

func isDDLPredecessor(waiting []facts.Lock, pid int32) bool {
	for _, l := range waiting {
		if l.PID == nil || *l.PID != pid || l.Mode != "AccessExclusiveLock" {
			continue
		}
		for _, child := range waiting {
			if objectOf(child) == objectOf(l) && slices.Contains(child.Blockers(), pid) {
				return true
			}
		}
	}
	return false
}

func (v *locksView) writeBlockers(w io.Writer, pal palette, waiting []facts.Lock) {
	diagnosticSection(w, pal, "BLOCKERS")
	wanted := map[string]map[lockObject]bool{}
	victims := map[string]map[int32]bool{}
	keyPID := map[string]int32{}
	waiters := map[int32]bool{}
	for _, l := range waiting {
		waiters[*l.PID] = true
		for _, b := range l.Blockers() {
			k := v.blockerNodeKey(l, b)
			keyPID[k] = b
			if wanted[k] == nil {
				wanted[k] = map[lockObject]bool{}
				victims[k] = map[int32]bool{}
			}
			wanted[k][objectOf(l)] = true
			victims[k][*l.PID] = true
		}
	}
	keys := make([]string, 0, len(wanted))
	for k := range wanted {
		keys = append(keys, k)
	}
	isWaiterKey := func(k string) bool {
		pid := keyPID[k]
		return pid != facts.PreparedBlocker && waiters[pid]
	}
	sort.Slice(keys, func(i, j int) bool {
		wi, wj := isWaiterKey(keys[i]), isWaiterKey(keys[j])
		if wi != wj {
			return !wi
		}
		if len(victims[keys[i]]) != len(victims[keys[j]]) {
			return len(victims[keys[i]]) > len(victims[keys[j]])
		}
		if keyPID[keys[i]] != keyPID[keys[j]] {
			return keyPID[keys[i]] < keyPID[keys[j]]
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		pid := keyPID[k]
		role := "root holder"
		if isWaiterKey(k) {
			role = "waiting blocker"
		}
		ddl := ""
		if isDDLPredecessor(waiting, pid) {
			ddl = " [DDL queue predecessor]"
		}
		diagnosticLine(w, pal, fmt.Sprintf("  PID %s [%s]%s  (blocks %d sessions)", blockerName(pid), role, ddl, len(victims[k])), "1;33")
		diagnosticLine(w, pal, "    holds : "+v.holdsForKey(k, pid, wanted[k]), "")
		v.writeIdentity(w, pal, pid, "    ")
	}
	if len(keys) == 0 {
		diagnosticLine(w, pal, "  (none observed)", "2")
	}
}
func (v *locksView) holdsForKey(key string, b int32, wanted map[lockObject]bool) string {
	var gids, xids []string
	if b == facts.PreparedBlocker {
		switch {
		case strings.HasPrefix(key, "2pc:gid:"):
			gids = decodeKeyList(strings.TrimPrefix(key, "2pc:gid:"))
		case strings.HasPrefix(key, "2pc:xid:"):
			xids = decodeKeyList(strings.TrimPrefix(key, "2pc:xid:"))
		}
	}
	has2PCMeta := false
	if len(gids) > 0 || len(xids) > 0 {
		for _, l := range v.rows {
			if l.PID == nil && ((len(gids) > 0 && l.GID != nil && *l.GID != "") || (len(xids) > 0 && l.XID != nil && *l.XID != "")) {
				has2PCMeta = true
				break
			}
		}
	}
	var held, queued []string
	for _, l := range v.rows {
		mine := (b == facts.PreparedBlocker && l.PID == nil) || (l.PID != nil && *l.PID == b)
		if !mine || !wanted[objectOf(l)] {
			continue
		}
		if has2PCMeta && b == facts.PreparedBlocker {
			if len(gids) > 0 && (l.GID == nil || !slices.Contains(gids, *l.GID)) {
				continue
			}
			if len(xids) > 0 && (l.XID == nil || !slices.Contains(xids, *l.XID)) {
				continue
			}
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
	blockers := map[int32]bool{}
	for _, l := range waiting {
		for _, b := range l.Blockers() {
			blockers[b] = true
		}
	}
	for _, l := range shown {
		wStr := waited(l)
		if v.opts.WaitEstimated && l.WaitS != nil {
			wStr = "<=" + wStr + " (est.)"
		}
		byStr := "by " + formatBlockerPIDs(l.Blockers())
		if l.BlockedBy == nil {
			byStr = "by ? (unprobed)"
		} else if len(l.Blockers()) == 0 {
			byStr = "by -"
		}
		diagnosticLine(w, pal, fmt.Sprintf("  PID %d  waited %s  %s", *l.PID, wStr, byStr), "1;33")
		diagnosticLine(w, pal, "    lock  : "+l.Mode+"  "+objectOf(l).label(), "")
		if !blockers[*l.PID] {
			v.writeIdentity(w, pal, *l.PID, "    ")
		}
	}
	if len(shown) < len(waiting) {
		diagnosticLine(w, pal, fmt.Sprintf("  ... %d more requests (--limit 0)", len(waiting)-len(shown)), "2")
	}

}
func (v *locksView) writeTree(w io.Writer, pal palette, waiting []facts.Lock) {
	diagnosticSection(w, pal, "BLOCKING TREE")
	children := map[string][]string{}
	parents := map[string]bool{}
	nodes := map[string]bool{}
	nodePID := map[string]int32{}
	keyWanted := map[string]map[lockObject]bool{}
	hasWaiting := map[string]bool{}
	allWaitingUnprobed := map[string]bool{}
	anyWaitingUnprobed := map[string]bool{}
	for _, l := range waiting {
		wk := fmt.Sprintf("pid:%d", *l.PID)
		nodes[wk] = true
		nodePID[wk] = *l.PID
		if !hasWaiting[wk] {
			hasWaiting[wk] = true
			allWaitingUnprobed[wk] = true
		}
		if l.BlockedBy != nil {
			allWaitingUnprobed[wk] = false
		} else {
			anyWaitingUnprobed[wk] = true
		}
		for _, b := range l.Blockers() {
			bk := v.blockerNodeKey(l, b)
			nodes[bk] = true
			nodePID[bk] = b
			parents[wk] = true
			if keyWanted[bk] == nil {
				keyWanted[bk] = map[lockObject]bool{}
			}
			keyWanted[bk][objectOf(l)] = true
			if !slices.Contains(children[bk], wk) {
				children[bk] = append(children[bk], wk)
			}
		}
	}
	sortKeys := func(ks []string) {
		sort.Slice(ks, func(i, j int) bool {
			pi, pj := nodePID[ks[i]], nodePID[ks[j]]
			if pi != pj {
				return pi < pj
			}
			return ks[i] < ks[j]
		})
	}
	keys := make([]string, 0, len(nodes))
	for k := range nodes {
		keys = append(keys, k)
		sortKeys(children[k])
	}
	sortKeys(keys)
	seen, path := map[string]bool{}, map[string]bool{}
	truncated := false

	// Build leaf equivalence helpers for coalescing strictly identical leaf siblings
	// under the same parent edge (same blocker set, object/mode, coverage, and identity).
	waitingByPID := map[int32][]facts.Lock{}
	for _, l := range waiting {
		if l.PID != nil {
			waitingByPID[*l.PID] = append(waitingByPID[*l.PID], l)
		}
	}
	identitySig := func(pid int32) string {
		if pid == facts.PreparedBlocker {
			return "2pc"
		}
		for _, l := range v.rows {
			if l.PID == nil || *l.PID != pid {
				continue
			}
			if l.Masked {
				return "masked"
			}
			return encodeKeyList([]string{cell(l.User), cell(l.App), cell(l.Query)})
		}
		return "none"
	}
	leafSig := func(key string) (string, bool) {
		pid := nodePID[key]
		if pid == facts.PreparedBlocker || len(children[key]) > 0 || seen[key] || path[key] || isDDLPredecessor(waiting, pid) {
			return "", false
		}
		wLocks := waitingByPID[pid]
		if len(wLocks) == 0 {
			return "", false
		}
		var reqParts []string
		for _, l := range wLocks {
			bPart := "unprobed"
			if l.BlockedBy != nil {
				bs := slices.Clone(l.Blockers())
				slices.Sort(bs)
				bStrs := make([]string, len(bs))
				for i, b := range bs {
					bStrs[i] = fmt.Sprint(b)
				}
				bPart = encodeKeyList(bStrs)
			}
			reqParts = append(reqParts, encodeKeyList([]string{bPart, l.Mode, objectOf(l).label()}))
		}
		slices.Sort(reqParts)
		lbl := lockTreeNodeLabel(parents[key], false, hasWaiting[key], allWaitingUnprobed[key], anyWaitingUnprobed[key])
		return encodeKeyList([]string{lbl, identitySig(pid), strings.Join(reqParts, "|")}), true
	}

	var visit func(string, int)
	visit = func(key string, depth int) {
		pid := nodePID[key]
		pad := strings.Repeat("  ", min(depth, 6))
		nodePrefix := "  " + pad
		if depth > 0 {
			nodePrefix = "  " + pad[:len(pad)-2] + "+- "
		}
		prefix := nodePrefix + "PID " + blockerName(pid)
		if path[key] {
			diagnosticLine(w, pal, prefix+" [cycle]", "1;31")
			return
		}
		if seen[key] {
			diagnosticLine(w, pal, prefix+" [seen above]", "2")
			return
		}
		if len(seen) >= lockTreePIDBudget {
			truncated = true
			return
		}
		seen[key] = true
		path[key] = true
		label := lockTreeNodeLabel(parents[key], len(children[key]) > 0, hasWaiting[key], allWaitingUnprobed[key], anyWaitingUnprobed[key])
		if isDDLPredecessor(waiting, pid) {
			label += " [DDL queue predecessor]"
		}
		diagnosticLine(w, pal, prefix+label, "1;33")
		indent := "  " + pad + "  "
		if len(keyWanted[key]) > 0 {
			diagnosticLine(w, pal, indent+"holds : "+v.holdsForKey(key, pid, keyWanted[key]), "")
			v.writeIdentity(w, pal, pid, indent)
		} else if len(waitingByPID[pid]) > 0 {
			for _, wl := range waitingByPID[pid] {
				diagnosticLine(w, pal, fmt.Sprintf("%swaits : %s on %s (%s)", indent, wl.Mode, objectOf(wl).label(), waited(wl)), "")
			}
			v.writeIdentity(w, pal, pid, indent)
		}
		kids := children[key]
		for i := 0; i < len(kids); {
			sig, ok := leafSig(kids[i])
			if !ok {
				visit(kids[i], depth+1)
				i++
				continue
			}
			j := i + 1
			for j < len(kids) && len(seen)+(j-i) < lockTreePIDBudget {
				nextSig, ok2 := leafSig(kids[j])
				if !ok2 || nextSig != sig {
					break
				}
				j++
			}
			if j-i == 1 {
				visit(kids[i], depth+1)
				i++
				continue
			}
			// Coalesce j-i identical leaf siblings cleanly with explicit PID list (never "..").
			var groupPIDs []int32
			minWait, maxWait := -1.0, -1.0
			anyWait := false
			for k := i; k < j; k++ {
				ck := kids[k]
				cpid := nodePID[ck]
				seen[ck] = true
				groupPIDs = append(groupPIDs, cpid)
				for _, wl := range waitingByPID[cpid] {
					if wl.WaitS != nil {
						if !anyWait || *wl.WaitS < minWait {
							minWait = *wl.WaitS
						}
						if !anyWait || *wl.WaitS > maxWait {
							maxWait = *wl.WaitS
						}
						anyWait = true
					}
				}
			}
			firstPID := groupPIDs[0]
			childPad := strings.Repeat("  ", min(depth+1, 6))
			cPrefix := "  " + childPad[:len(childPad)-2] + "+- "
			cIndent := "  " + childPad + "  "
			cLabel := lockTreeNodeLabel(true, false, hasWaiting[kids[i]], allWaitingUnprobed[kids[i]], anyWaitingUnprobed[kids[i]])
			diagnosticLine(w, pal, fmt.Sprintf("%sPID %s (%d sessions)%s", cPrefix, formatExplicitPIDGroup(groupPIDs), len(groupPIDs), cLabel), "1;33")
			waitAge := "?"
			if anyWait {
				if duration(minWait) == duration(maxWait) {
					waitAge = duration(minWait)
				} else {
					waitAge = duration(minWait) + ".." + duration(maxWait)
				}
			}
			for _, wl := range waitingByPID[firstPID] {
				diagnosticLine(w, pal, fmt.Sprintf("%swaits : %s on %s (%s)", cIndent, wl.Mode, objectOf(wl).label(), waitAge), "")
			}
			v.writeIdentity(w, pal, firstPID, cIndent)
			i = j
		}
		delete(path, key)
	}
	for _, k := range keys {
		if !parents[k] {
			visit(k, 0)
		}
	}
	// Rootless components are cycles; start at the lowest unvisited PID.
	for _, k := range keys {
		if !seen[k] {
			visit(k, 0)
		}
	}
	if truncated {
		diagnosticLine(w, pal, "  [truncated] blocking tree PID budget=50", "1;33")
	}
	if len(nodes) == 0 {
		diagnosticLine(w, pal, "  (none observed)", "2")
	}
}

func lockTreeNodeLabel(hasParent, hasChildren, waitingNode, allUnprobed, anyUnprobed bool) string {
	if !hasParent {
		if hasChildren {
			if anyUnprobed {
				return " [root holder; blocker unprobed]"
			}
			return " [root holder]"
		}
		if anyUnprobed || allUnprobed {
			return " [blocker unprobed]"
		}
		if waitingNode {
			return " [no visible blocker at snapshot]"
		}
		return ""
	}
	if anyUnprobed {
		return " [blocker unprobed]"
	}
	return ""
}

func (v *locksView) writeIdentity(w io.Writer, pal palette, pid int32, indent string) {
	if pid == facts.PreparedBlocker {
		return
	}
	for _, l := range v.rows {
		if l.PID == nil || *l.PID != pid {
			continue
		}
		if l.Masked {
			diagnosticLine(w, pal, indent+"session : redacted (insufficient privilege)", "")
			return
		}
		if l.User != nil || l.App != nil {
			diagnosticLine(w, pal, indent+"session : user="+cell(l.User)+" app="+cell(l.App), "")
		}
		if l.Query != nil && strings.TrimSpace(*l.Query) != "" {
			diagnosticLine(w, pal, indent+"sql     : "+cell(l.Query), "2")
		}
		return
	}
}

func formatExplicitPIDGroup(pids []int32) string {
	const maxExplicit = 8
	if len(pids) <= maxExplicit {
		parts := make([]string, len(pids))
		for i, p := range pids {
			parts[i] = fmt.Sprint(p)
		}
		return strings.Join(parts, ",")
	}
	parts := make([]string, 6)
	for i := 0; i < 6; i++ {
		parts[i] = fmt.Sprint(pids[i])
	}
	return fmt.Sprintf("%s,... (+%d)", strings.Join(parts, ","), len(pids)-6)
}
