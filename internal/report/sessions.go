package report

import (
	"fmt"
	"io"
	"net"
	"sort"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// SessionsViewOptions controls the sessions text view. Filters affect only
// the detail table, never the top summary or findings.
type SessionsViewOptions struct {
	All             bool
	Wide            bool
	Limit           int
	Sort            string // "", "xact", "query"
	SessionUser     string
	SessionDB       string
	App             string // exact match on application_name
	State           string // "", "active", "idle", "idle-in-txn", "waiting"
	WaitType        string // case-insensitive match on wait_event_type (e.g. Lock, IO, LWLock)
	MinXactAgeS     float64
	SQLLen          int  // positive max display width when Unlimited is false (default 80)
	Unlimited       bool // true when --sql-len 0 was explicitly given
	BlockersPartial bool
	BlockersNote    string
}

// sessionsView is what the sessions text needs beyond Data: every row, not
// only the ones --limit leaves in the JSON, so the summary counts them all.
type sessionsView struct {
	rows []facts.Session
	opts SessionsViewOptions
}

// SetSessions makes the text output the hierarchical ASCII sessions layout:
// [OVERVIEW] -> [BLOCKING] -> [SESSIONS] (compact 2-line rows) -> [TOP SOURCES] -> [NEXT].
func (r *Report) SetSessions(rows []facts.Session, opts SessionsViewOptions) {
	r.sessions = &sessionsView{rows: rows, opts: opts}
}

type sessionKind int

const (
	kindClient sessionKind = iota
	kindWalsender
	kindBackground
	kindHidden // masked: KES does not tell us what it is
)

func kindOf(s facts.Session) sessionKind {
	switch {
	case s.Masked() || s.BackendType == nil:
		return kindHidden
	case *s.BackendType == "client backend":
		return kindClient
	case *s.BackendType == "walsender":
		return kindWalsender
	}
	return kindBackground
}

func (v *sessionsView) write(r *Report, w io.Writer, p Probe) error {
	if p.Status != "ok" {
		writeNotOK(w, facts.SessionActivityID, p)
		return nil
	}
	pal := paletteFor(w)
	blockingCounts, waitersByBlocker, pcBlocked := directBlockingMap(v.rows)

	v.writeOverview(w, pal, blockingCounts, waitersByBlocker, pcBlocked)
	v.writeBlockingFocus(w, pal, blockingCounts, waitersByBlocker, pcBlocked)
	if err := v.writeList(w, pal, blockingCounts, pcBlocked); err != nil {
		return err
	}
	if err := v.writeSources(w, pal); err != nil {
		return err
	}
	if err := writeCompactFindings(w, pal, r.Findings, termWidth(w)); err != nil {
		return err
	}
	v.writeNext(r, w, pal, blockingCounts, pcBlocked)
	return nil
}

type groupKey struct {
	userNull, dbNull, appNull, clientNull bool
	user, db, app, client                 string
	masked                                bool
}

func rawGroupKey(s facts.Session) groupKey {
	k := groupKey{
		userNull:   s.Usename == nil,
		dbNull:     s.Datname == nil,
		appNull:    s.ApplicationName == nil,
		clientNull: s.ClientAddr == nil,
		masked:     s.Masked(),
	}
	if s.Usename != nil {
		k.user = *s.Usename
	}
	if s.Datname != nil {
		k.db = *s.Datname
	}
	if s.ApplicationName != nil {
		k.app = *s.ApplicationName
	}
	if s.ClientAddr != nil {
		k.client = *s.ClientAddr
	}
	return k
}

const maxSummaryGroups = 5

func (v *sessionsView) writeOverview(w io.Writer, pal palette, blockingCounts map[int32]int, waitersByBlocker map[int32][]int32, pcBlocked int) {
	var n [4]int
	var active clientActivity
	stateCounts := map[string]int{}
	waitCounts := map[string]int{}

	for _, s := range v.rows {
		k := kindOf(s)
		n[k]++
		if k == kindClient || k == kindHidden {
			switch {
			case s.Masked():
				stateCounts["hidden"]++
			case s.Untracked():
				stateCounts["untracked"]++
			case s.State == nil:
				stateCounts["other"]++
			case *s.State == "active":
				stateCounts["active"]++
				if k == kindClient {
					active.add(s.WaitEventType, 1)
				}
			case *s.State == "idle":
				stateCounts["idle"]++
			case *s.State == "idle in transaction":
				stateCounts["idle-in-txn"]++
			case *s.State == "idle in transaction (aborted)":
				stateCounts["aborted"]++
			default:
				stateCounts["other"]++
			}
		}
		if isNonIdleWait(s) {
			waitCounts[*s.WaitEventType]++
		}
	}

	var parts []string
	if n[kindClient] > 0 || n[kindHidden] == 0 {
		parts = append(parts, plural(n[kindClient], "client session", "client sessions")+" (not counting kbdiag)")
	}
	if n[kindWalsender] > 0 {
		parts = append(parts, plural(n[kindWalsender], "walsender", "walsenders"))
	}
	if n[kindBackground] > 0 {
		parts = append(parts, fmt.Sprintf("%d background", n[kindBackground]))
	}
	if n[kindHidden] > 0 {
		parts = append(parts, fmt.Sprintf("%d hidden", n[kindHidden]))
	}

	_ = writeSection(w, pal, "OVERVIEW")
	fmt.Fprintf(w, "  connected   : %s\n", strings.Join(parts, ", "))
	if n[kindClient] > 0 {
		fmt.Fprintf(w, "  active clients: %s\n", active)
	}

	if n[kindClient]+n[kindHidden] > 0 {
		order := []string{"active", "idle-in-txn", "aborted", "idle", "other", "untracked", "hidden"}
		var sp []string
		for _, st := range order {
			if c := stateCounts[st]; c > 0 {
				item := fmt.Sprintf("%s=%d", st, c)
				if st == "idle-in-txn" || st == "aborted" {
					item = pal.yellow(item)
				}
				sp = append(sp, item)
			}
		}
		if len(sp) > 0 {
			fmt.Fprintf(w, "  states      : %s\n", strings.Join(sp, ", "))
		}
	}
	if len(waitCounts) > 0 {
		wkeys := make([]string, 0, len(waitCounts))
		for k := range waitCounts {
			wkeys = append(wkeys, k)
		}
		sort.Slice(wkeys, func(i, j int) bool {
			if waitCounts[wkeys[i]] != waitCounts[wkeys[j]] {
				return waitCounts[wkeys[i]] > waitCounts[wkeys[j]]
			}
			return wkeys[i] < wkeys[j]
		})
		var wp []string
		for _, k := range wkeys {
			item := fmt.Sprintf("%s=%d", k, waitCounts[k])
			if k == "Lock" {
				item = pal.yellow(item)
			}
			wp = append(wp, item)
		}
		fmt.Fprintf(w, "  wait events : %s (excl. idle Client/Activity)\n", strings.Join(wp, ", "))
	}
	if len(blockingCounts) > 0 || pcBlocked > 0 || v.opts.BlockersPartial {
		waiters := map[int32]bool{}
		for _, ws := range waitersByBlocker {
			for _, wp := range ws {
				waiters[wp] = true
			}
		}
		var bparts []string
		if len(blockingCounts) > 0 {
			bparts = append(bparts, fmt.Sprintf("%s -> %s", plural(len(blockingCounts), "direct blocker", "direct blockers"), plural(len(waiters), "waiting session", "waiting sessions")))
		}
		if pcBlocked > 0 {
			bparts = append(bparts, fmt.Sprintf("%s waiting on 2PC", plural(pcBlocked, "session", "sessions")))
		}
		if v.opts.BlockersPartial {
			bparts = append(bparts, "blocker lookup partial")
		}
		fmt.Fprintf(w, "  blocking    : %s\n", pal.yellow(strings.Join(bparts, "; ")))
		fmt.Fprintln(w, "                (sessions verdict judges idle-in-txn only)")
	}
}

func (v *sessionsView) writeBlockingFocus(w io.Writer, pal palette, blockingCounts map[int32]int, waitersByBlocker map[int32][]int32, pcBlocked int) {
	if len(blockingCounts) == 0 && pcBlocked == 0 && !(v.opts.BlockersPartial && v.opts.BlockersNote != "") {
		return
	}
	byPID := make(map[int32]facts.Session, len(v.rows))
	for _, s := range v.rows {
		byPID[s.PID] = s
	}
	pids := make([]int32, 0, len(blockingCounts))
	for pid := range blockingCounts {
		pids = append(pids, pid)
	}
	sort.Slice(pids, func(i, j int) bool {
		if blockingCounts[pids[i]] != blockingCounts[pids[j]] {
			return blockingCounts[pids[i]] > blockingCounts[pids[j]]
		}
		return pids[i] < pids[j]
	})

	_ = writeSection(w, pal, "BLOCKING FOCUS")
	for _, pid := range pids {
		ws := waitersByBlocker[pid]
		wstrs := make([]string, len(ws))
		for i, wp := range ws {
			wstrs[i] = fmt.Sprint(wp)
		}
		s, ok := byPID[pid]
		app := "-"
		st := "unknown"
		age := "-"
		if ok {
			app = name(s.ApplicationName)
			st = shortState(s)
			if s.StateAgeS != nil && !s.Masked() && !s.Untracked() {
				age = duration(*s.StateAgeS)
			}
		}
		countLabel := fmt.Sprintf("blocking %d", blockingCounts[pid])
		if v.opts.BlockersPartial {
			countLabel = fmt.Sprintf("blocking >=%d", blockingCounts[pid])
		}
		line := fmt.Sprintf("  PID %-6d %-18s %-14s (%s) -> %s (%s)",
			pid, fitWidthSafe(app, 18), st, age, pal.yellow(countLabel), strings.Join(wstrs, ","))
		if ok && len(s.BlockingPIDs) > 0 {
			line += fmt.Sprintf(" [blocked by %s]", formatBlockerPIDs(s.BlockingPIDs))
		}
		fmt.Fprintln(w, line)
	}
	if pcBlocked > 0 {
		fmt.Fprintf(w, "  2PC: %s directly blocked by prepared transaction(s) (run kbdiag txn)\n", plural(pcBlocked, "session is", "sessions are"))
	}
	if v.opts.BlockersPartial && v.opts.BlockersNote != "" {
		fmt.Fprintf(w, "  note: %s\n", v.opts.BlockersNote)
	}
}

func (v *sessionsView) writeSources(w io.Writer, pal palette) error {
	type groupStat struct {
		total     int
		active    int
		idleInTxn int
		sample    facts.Session
	}
	groups := map[groupKey]*groupStat{}
	for _, s := range v.rows {
		k := kindOf(s)
		if k != kindClient {
			continue
		}
		gk := rawGroupKey(s)
		g := groups[gk]
		if g == nil {
			g = &groupStat{sample: s}
			groups[gk] = g
		}
		g.total++
		if !s.Masked() && !s.Untracked() && s.State != nil {
			switch *s.State {
			case "active":
				g.active++
			case "idle in transaction", "idle in transaction (aborted)":
				g.idleInTxn++
			}
		}
	}
	if len(groups) == 0 {
		return nil
	}
	keys := make([]groupKey, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		gi, gj := groups[keys[i]], groups[keys[j]]
		if gi.total != gj.total {
			return gi.total > gj.total
		}
		if gi.active != gj.active {
			return gi.active > gj.active
		}
		if gi.idleInTxn != gj.idleInTxn {
			return gi.idleInTxn > gj.idleInTxn
		}
		ai := [4]string{name(gi.sample.Usename), name(gi.sample.Datname), name(gi.sample.ApplicationName), clientAddrOnly(gi.sample)}
		aj := [4]string{name(gj.sample.Usename), name(gj.sample.Datname), name(gj.sample.ApplicationName), clientAddrOnly(gj.sample)}
		for x := range ai {
			if ai[x] != aj[x] {
				return ai[x] < aj[x]
			}
		}
		return false
	})

	totalGroups := len(keys)
	limit := maxSummaryGroups
	if v.opts.All || v.opts.Wide {
		limit = 10
	}
	moreGroups, moreSessions := 0, 0
	if len(keys) > limit {
		for _, k := range keys[limit:] {
			moreGroups++
			moreSessions += groups[k].total
		}
		keys = keys[:limit]
	}

	_ = writeSection(w, pal, fmt.Sprintf("TOP SOURCES (%d groups)", totalGroups))
	narrow := !v.opts.Wide && termWidth(w) < 100
	rows := make([][]string, len(keys))
	for i, k := range keys {
		g := groups[k]
		u, d, a, cl := name(g.sample.Usename), name(g.sample.Datname), name(g.sample.ApplicationName), clientAddrOnly(g.sample)
		if narrow {
			u = fitWidthSafe(u, 10)
			d = fitWidthSafe(d, 12)
			a = fitWidthSafe(a, 16)
			cl = fitWidthSafe(cl, 15)
		}
		rows[i] = []string{
			fmt.Sprint(g.total), fmt.Sprint(g.active), fmt.Sprint(g.idleInTxn),
			u, d, a, cl,
		}
	}
	cols := []TableCol{
		{Title: "COUNT", Align: AlignRight},
		{Title: "ACT", Align: AlignRight},
		{Title: "TXN", Align: AlignRight},
		{Title: "USER", Align: AlignLeft},
		{Title: "DB", Align: AlignLeft},
		{Title: "APP", Align: AlignLeft},
		{Title: "CLIENT", Align: AlignLeft},
	}
	if err := writeAlignedTable(w, "  ", cols, rows, termWidth(w)); err != nil {
		return err
	}
	if moreGroups > 0 {
		fmt.Fprintf(w, "  ... %d more groups (%d sessions)\n", moreGroups, moreSessions)
	}
	return nil
}

func (v *sessionsView) writeNext(r *Report, w io.Writer, pal palette, blockingCounts map[int32]int, pcBlocked int) {
	var entries []nextEntry
	if len(blockingCounts) > 0 || pcBlocked > 0 {
		// Pick the top direct blocker PID as a concrete drill-down target.
		topPID := int32(0)
		topCnt := 0
		for pid, cnt := range blockingCounts {
			if cnt > topCnt || (cnt == topCnt && (topPID == 0 || pid < topPID)) {
				topPID = pid
				topCnt = cnt
			}
		}
		entries = append(entries, nextEntry{Command: "kbdiag lock --tree", Note: "inspect full lock blocking tree"})
		if topPID > 0 {
			entries = append(entries, nextEntry{Command: fmt.Sprintf("kbdiag session %d", topPID), Note: "inspect top direct blocker"})
		}
		if pcBlocked > 0 {
			entries = append(entries, nextEntry{Command: "kbdiag txn", Note: "inspect prepared transactions (2PC)"})
		}
	}
	for _, f := range r.Findings {
		for _, n := range f.Next {
			entries = append(entries, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
		}
	}
	_ = writeNextSection(w, pal, r, entries, termWidth(w))
}

func isNonIdleWait(s facts.Session) bool {
	if s.Masked() || s.Untracked() || s.WaitEventType == nil || *s.WaitEventType == "" {
		return false
	}
	wt := *s.WaitEventType
	if wt == "Activity" {
		return false
	}
	if s.State != nil && *s.State == "idle" && wt == "Client" {
		return false
	}
	return true
}

func (v *sessionsView) hasFilter() bool {
	o := v.opts
	return o.SessionUser != "" || o.SessionDB != "" || o.App != "" || o.State != "" || o.WaitType != "" || o.MinXactAgeS > 0
}

func (v *sessionsView) filterDesc() string {
	o := v.opts
	var p []string
	if o.SessionUser != "" {
		p = append(p, "user="+o.SessionUser)
	}
	if o.SessionDB != "" {
		p = append(p, "db="+o.SessionDB)
	}
	if o.App != "" {
		p = append(p, "app="+o.App)
	}
	if o.State != "" {
		p = append(p, "state="+o.State)
	}
	if o.WaitType != "" {
		p = append(p, "wait-type="+o.WaitType)
	}
	if o.MinXactAgeS > 0 {
		p = append(p, fmt.Sprintf("xact>=%s", duration(o.MinXactAgeS)))
	}
	return strings.Join(p, ", ")
}

func (v *sessionsView) matchesIdentity(s facts.Session) bool {
	o := v.opts
	if o.SessionUser != "" && (s.Usename == nil || *s.Usename != o.SessionUser) {
		return false
	}
	if o.SessionDB != "" && (s.Datname == nil || *s.Datname != o.SessionDB) {
		return false
	}
	if o.App != "" && (s.ApplicationName == nil || *s.ApplicationName != o.App) {
		return false
	}
	return true
}

func (v *sessionsView) matchesDynamic(s facts.Session) bool {
	o := v.opts
	if o.MinXactAgeS > 0 {
		if s.Masked() || s.Untracked() || s.XactAgeS == nil || *s.XactAgeS < o.MinXactAgeS {
			return false
		}
	}
	if o.WaitType != "" {
		if s.Masked() || s.Untracked() || s.WaitEventType == nil || !strings.EqualFold(*s.WaitEventType, o.WaitType) {
			return false
		}
	}
	switch o.State {
	case "":
		return true
	case "active":
		return s.State != nil && *s.State == "active"
	case "idle":
		return s.State != nil && *s.State == "idle"
	case "idle-in-txn":
		return s.State != nil && (*s.State == "idle in transaction" || *s.State == "idle in transaction (aborted)")
	case "waiting":
		return isNonIdleWait(s)
	}
	return true
}

// directBlockingMap computes, across all unfiltered sessions, how many
// distinct waiters each PID is directly blocking and their sorted PID list.
func directBlockingMap(rows []facts.Session) (map[int32]int, map[int32][]int32, int) {
	waitersByBlocker := map[int32]map[int32]bool{}
	pcWaiters := map[int32]bool{}
	for _, s := range rows {
		for _, b := range s.BlockingPIDs {
			if b == s.PID {
				continue
			}
			if b == 0 {
				pcWaiters[s.PID] = true
				continue
			}
			if waitersByBlocker[b] == nil {
				waitersByBlocker[b] = map[int32]bool{}
			}
			waitersByBlocker[b][s.PID] = true
		}
	}
	counts := make(map[int32]int, len(waitersByBlocker))
	lists := make(map[int32][]int32, len(waitersByBlocker))
	for b, ws := range waitersByBlocker {
		counts[b] = len(ws)
		lst := make([]int32, 0, len(ws))
		for wp := range ws {
			lst = append(lst, wp)
		}
		sort.Slice(lst, func(i, j int) bool { return lst[i] < lst[j] })
		lists[b] = lst
	}
	return counts, lists, len(pcWaiters)
}

func sortSessions(rows []facts.Session, mode string) {
	agePtr := func(s facts.Session) *float64 {
		if s.Masked() || s.Untracked() {
			return nil
		}
		if mode == "query" {
			return s.QueryAgeS
		}
		return s.XactAgeS
	}
	sort.SliceStable(rows, func(i, j int) bool {
		ai, aj := agePtr(rows[i]), agePtr(rows[j])
		switch {
		case ai != nil && aj == nil:
			return true
		case ai == nil && aj != nil:
			return false
		case ai != nil && aj != nil && *ai != *aj:
			return *ai > *aj
		}
		return rows[i].PID < rows[j].PID
	})
}

// writeList renders each matching session as a compact metadata row (keeping
// well within 100 columns in default mode) followed by an indented ASCII SQL
// detail line ("  > user/db | sql...") so terminals never wrap into soup.
func (v *sessionsView) writeList(w io.Writer, pal palette, blockingCounts map[int32]int, pcBlocked int) error {
	var shown []facts.Session
	hidden := 0
	filtered := v.hasFilter()
	hasDynamicFilter := v.opts.State != "" || v.opts.WaitType != "" || v.opts.MinXactAgeS > 0

	for _, s := range v.rows {
		if filtered && !v.matchesIdentity(s) {
			continue
		}
		k := kindOf(s)
		if !v.opts.All {
			if k == kindHidden {
				hidden++
				continue
			}
			if k != kindClient {
				continue
			}
			if !v.opts.All && v.opts.State != "idle" {
				isIdle := s.State != nil && *s.State == "idle"
				if isIdle && blockingCounts[s.PID] == 0 {
					continue
				}
			}
		} else if k == kindHidden && hasDynamicFilter {
			hidden++
			continue
		}
		if filtered && !v.matchesDynamic(s) {
			continue
		}
		shown = append(shown, s)
	}

	sortMode := v.opts.Sort
	if sortMode == "" {
		sortMode = "xact"
	}
	sortSessions(shown, sortMode)

	if len(shown) == 0 && hidden == 0 && !filtered {
		return nil
	}
	section := "ACTIVE & IN-TXN SESSIONS"
	if v.opts.All {
		section = "ALL SESSIONS"
	}
	if filtered {
		section = fmt.Sprintf("MATCHING SESSIONS (%s)", v.filterDesc())
	}
	meta := fmt.Sprintf("%d", len(shown))
	if hidden > 0 {
		if hasDynamicFilter {
			meta += fmt.Sprintf(" visible, %d hidden (cannot evaluate state/age)", hidden)
		} else {
			meta += fmt.Sprintf(" visible, %d hidden", hidden)
		}
	}
	if sortMode != "xact" {
		meta += fmt.Sprintf(", sorted by %s age", sortMode)
	}
	_ = writeSection(w, pal, fmt.Sprintf("%s (%s)", section, meta))
	if filtered {
		fmt.Fprintln(w, "  (filters affect text list only; summary, findings, and JSON remain unfiltered)")
	}
	if len(shown) == 0 {
		return nil
	}
	more := 0
	if v.opts.Limit > 0 && len(shown) > v.opts.Limit {
		more = len(shown) - v.opts.Limit
		shown = shown[:v.opts.Limit]
	}

	width := termWidth(w)
	narrow := !v.opts.Wide && width < 100
	explicitSQLLen := v.opts.SQLLen > 0

	// Build main rows first so column alignment stays crisp, then interleave the
	// indented SQL/context sub-line beneath each session row.
	var header []string
	switch {
	case v.opts.Wide:
		header = []string{"PID", "APP", "CLIENT"}
		if v.opts.All {
			header = append(header, "TYPE")
		}
		header = append(header, "STATE", "XACT", "QUERY", "STATE_AGE", "BACKEND", "WAIT", "BLOCK", "QID")
	case narrow:
		header = []string{"PID"}
		if v.opts.All {
			header = append(header, "TYPE")
		}
		header = append(header, "STATE", "XACT", "QUERY", "WAIT", "BLOCK")
	default:
		header = []string{"PID", "APP"}
		if v.opts.All {
			header = append(header, "TYPE")
		}
		header = append(header, "STATE", "XACT", "QUERY", "STATE_AGE", "WAIT", "BLOCK")
	}

	mainRows := make([][]string, len(shown))
	subLines := make([]string, len(shown))
	for i, s := range shown {
		masked := func(val any) string {
			if s.Masked() {
				return "?"
			}
			return cell(val)
		}
		age := func(val *float64) string {
			switch {
			case s.Masked() || s.Untracked():
				return "?"
			case val == nil:
				return "-"
			}
			return duration(*val)
		}
		wait := "-"
		if s.Masked() {
			wait = "?"
		} else if isNonIdleWait(s) {
			wait = cell(s.WaitEventType) + ":" + cell(s.WaitEvent)
		}
		blockCol := formatLocksCol(s, blockingCounts[s.PID], v.opts.BlockersPartial)
		stCol := shortState(s)

		var row []string
		switch {
		case v.opts.Wide:
			row = []string{fmt.Sprint(s.PID), fitWidthSafe(name(s.ApplicationName), 20), client(s)}
			if v.opts.All {
				row = append(row, masked(s.BackendType))
			}
			qid := "-"
			if s.Masked() {
				qid = "?"
			} else if s.QueryID != nil && *s.QueryID != "" {
				qid = *s.QueryID
			}
			row = append(row, stCol, age(s.XactAgeS), age(s.QueryAgeS), age(s.StateAgeS), age(s.BackendAgeS), wait, blockCol, qid)
		case narrow:
			row = []string{fmt.Sprint(s.PID)}
			if v.opts.All {
				row = append(row, masked(s.BackendType))
			}
			row = append(row, stCol, age(s.XactAgeS), age(s.QueryAgeS), wait, blockCol)
		default:
			row = []string{fmt.Sprint(s.PID), fitWidthSafe(name(s.ApplicationName), 20)}
			if v.opts.All {
				row = append(row, masked(s.BackendType))
			}
			row = append(row, stCol, age(s.XactAgeS), age(s.QueryAgeS), age(s.StateAgeS), wait, blockCol)
		}
		mainRows[i] = row

		// Compact secondary line: "    user/db | sql..." (or "    user/db (app) | sql..."
		// on narrow <=99-col terminals) filling the terminal cleanly without wrapping.
		var base string
		if narrow {
			uName := fitWidthSafe(name(s.Usename), 12)
			dName := fitWidthSafe(name(s.Datname), 12)
			appName := fitWidthSafe(name(s.ApplicationName), 18)
			base = fitWidthSafe(fmt.Sprintf("    %s/%s (%s)", uName, dName, appName), width)
		} else {
			base = fmt.Sprintf("    %s/%s", name(s.Usename), name(s.Datname))
		}
		prefix := base + " | "
		sql := "-"
		if s.Masked() {
			sql = "?"
		} else if s.Query != nil && strings.TrimSpace(*s.Query) != "" {
			oneLine := escapeControl(strings.Join(strings.Fields(*s.Query), " "))
			switch {
			case v.opts.Unlimited:
				sql = oneLine
			case explicitSQLLen:
				sql = fitWidthSafe(oneLine, v.opts.SQLLen)
			default:
				avail := width - displayWidth(prefix) - 1
				if avail < 4 {
					avail = 4
				}
				sql = fitWidthSafe(oneLine, avail)
			}
		}
		if sql != "-" {
			subLines[i] = prefix + sql
		} else if v.opts.All || narrow {
			subLines[i] = base
		}
	}

	if err := writeTableWithSublines(w, "  ", pal, header, mainRows, subLines); err != nil {
		return err
	}
	if more > 0 {
		fmt.Fprintf(w, "  ... %d more rows not shown (use --limit 0 to show all)\n", more)
	}
	return nil
}

func writeTableWithSublines(w io.Writer, indent string, pal palette, header []string, rows [][]string, subLines []string) error {
	all := append([][]string{header}, rows...)
	n := len(header)
	widths := make([]int, n)
	for _, r := range all {
		for i, c := range r {
			if i < n {
				widths[i] = max(widths[i], displayWidth(c))
			}
		}
	}
	formatRow := func(r []string) string {
		var b strings.Builder
		b.WriteString(indent)
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-displayWidth(c)+2))
			}
		}
		return strings.TrimRight(b.String(), " ")
	}
	if _, err := fmt.Fprintln(w, pal.bold(formatRow(header))); err != nil {
		return err
	}
	dashes := make([]string, n)
	for i, cw := range widths {
		dashes[i] = strings.Repeat("-", cw)
	}
	if _, err := fmt.Fprintln(w, formatRow(dashes)); err != nil {
		return err
	}
	for i, r := range rows {
		if _, err := fmt.Fprintln(w, formatRow(r)); err != nil {
			return err
		}
		if i < len(subLines) && subLines[i] != "" {
			if _, err := fmt.Fprintln(w, pal.dim(subLines[i])); err != nil {
				return err
			}
		}
	}
	return nil
}

func shortState(s facts.Session) string {
	if s.Masked() {
		return "?"
	}
	if s.State == nil {
		return "-"
	}
	switch *s.State {
	case "idle in transaction":
		return "idle in txn"
	case "idle in transaction (aborted)":
		return "aborted"
	default:
		return cell(s.State)
	}
}

func formatBlockerPIDs(pids []int32) string {
	seen := map[int32]bool{}
	var bs []string
	for _, p := range pids {
		if seen[p] {
			continue
		}
		seen[p] = true
		if p == 0 {
			bs = append(bs, "2PC")
		} else {
			bs = append(bs, fmt.Sprint(p))
		}
	}
	return strings.Join(bs, ",")
}

func formatLocksCol(s facts.Session, blocking int, partial bool) string {
	var parts []string
	if blocking > 0 {
		if partial {
			parts = append(parts, fmt.Sprintf("blocking >=%d", blocking))
		} else {
			parts = append(parts, fmt.Sprintf("blocking %d", blocking))
		}
	}
	if s.Masked() || s.Untracked() || s.BlockingPIDs == nil {
		if len(parts) == 0 {
			return "?"
		}
		parts = append(parts, "by ?")
		return strings.Join(parts, "; ")
	}
	if len(s.BlockingPIDs) > 0 {
		parts = append(parts, "by "+formatBlockerPIDs(s.BlockingPIDs))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, "; ")
}

// fitWidthSafe handles tiny widths (1..3) without exceeding w with "...".
func fitWidthSafe(s string, w int) string {
	if w <= 0 || displayWidth(s) <= w {
		return s
	}
	if w <= 3 {
		var b strings.Builder
		n := 0
		for _, r := range s {
			rw := displayWidth(string(r))
			if n+rw > w {
				break
			}
			b.WriteRune(r)
			n += rw
		}
		return b.String()
	}
	return fitWidth(s, w)
}

// clientAddrOnly is used in the summary table so connections from the same IP
// aggregate together regardless of ephemeral client_port.
func clientAddrOnly(s facts.Session) string {
	switch {
	case s.Masked():
		return "?"
	case s.ClientAddr == nil:
		if k := kindOf(s); k == kindClient || k == kindWalsender {
			return "local"
		}
		return "-"
	}
	return cell(s.ClientAddr)
}

// client is where the session comes from in the wide detail list, including
// port (IPv6-safe via net.JoinHostPort) so connections stay distinct.
func client(s facts.Session) string {
	addr := clientAddrOnly(s)
	if s.Masked() || s.ClientAddr == nil || s.ClientPort == nil || *s.ClientPort <= 0 {
		return addr
	}
	return net.JoinHostPort(addr, fmt.Sprint(*s.ClientPort))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
