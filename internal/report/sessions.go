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
	if err := r.sessionHeader(w, 0, true); err != nil || p.Status != facts.StatusOK {
		return err
	}
	pal := paletteFor(w)
	blockingCounts, waitersByBlocker, pcBlocked := directBlockingMap(v.rows)

	v.writeOverview(w, blockingCounts, waitersByBlocker, pcBlocked)
	v.writeBlockingFocus(w, blockingCounts, waitersByBlocker, pcBlocked)
	if err := v.writeList(w, pal, blockingCounts); err != nil {
		return err
	}
	if err := v.writeSources(w, pal); err != nil {
		return err
	}
	return v.writeNext(r, w, blockingCounts, pcBlocked)
}

func sessionLine(w io.Writer, s string) error {
	_, err := fmt.Fprintln(w, strings.Join(viewLine(s, termWidth(w)), "\n"))
	return err
}

func (r *Report) sessionHeader(w io.Writer, pid int32, found bool) error {
	missing := r.missingProbes()
	if !found {
		missing[facts.SessionActivityID] = fmt.Sprintf("PID %d not found (it may have ended)", pid)
	}
	var reasons []string
	for _, red := range r.Redacted {
		why := fmt.Sprintf("%s (%s)", plural(red.RowsAffected, "row", "rows"), red.Reason)
		switch red.ProbeID {
		case facts.SessionActivityID:
			// State is redacted once per reason, alongside the other hidden columns.
			if red.Field == "state" {
				reasons = append(reasons, why)
			}
		case facts.LockListID:
			delete(missing, red.ProbeID)
			missing[red.ProbeID+"."+red.Field] = why
		}
	}
	if len(reasons) > 0 {
		missing[facts.SessionActivityID] = strings.Join(reasons, ", ")
	}
	_, err := fmt.Fprintln(w, strings.Join(r.viewHeader("session", termWidth(w), missing), "\n"))
	return err
}

func (r *Report) sessionNext(w io.Writer, commands []string) error {
	return r.sessionNextLimit(w, commands, 2)
}

func (r *Report) sessionNextLimit(w io.Writer, commands []string, limit int) error {
	for _, f := range r.Findings {
		for _, n := range f.Next {
			if n.Command != "" {
				commands = append(commands, n.Command)
			}
		}
	}
	if len(commands) == 0 {
		return nil
	}
	_, err := fmt.Fprintln(w, strings.Join(r.nextLines(commands, termWidth(w), limit), "\n"))
	return err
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

func (v *sessionsView) writeOverview(w io.Writer, blockingCounts map[int32]int, waitersByBlocker map[int32][]int32, pcBlocked int) {
	var n [4]int
	var active, idle, txn, noWait int
	waits := map[string]int{}
	for _, s := range v.rows {
		k := kindOf(s)
		n[k]++
		if k != kindClient {
			continue
		}
		switch deref(s.State) {
		case "idle":
			idle++
		case "idle in transaction", "idle in transaction (aborted)":
			txn++
		case "active":
			active++
			if deref(s.WaitEventType) == "" {
				noWait++
			} else {
				waits[fullCell(s.WaitEventType)+":"+fullCell(s.WaitEvent)]++
			}
		}
	}
	clients := fmt.Sprintf("%d", n[kindClient])
	if n[kindHidden] > 0 {
		if n[kindClient] == 0 {
			clients = "?"
		} else {
			clients += " visible"
		}
		clients += fmt.Sprintf("  hidden=%d", n[kindHidden])
	}
	summary := "clients      " + clients + " (excl self)"
	if n[kindClient] > 0 {
		summary += fmt.Sprintf("  active=%d  idle-in-txn=%d  idle=%d", active, txn, idle)
		if other := n[kindClient] - active - idle - txn; other > 0 {
			summary += fmt.Sprintf("  other=%d", other)
		}
	}
	_ = sessionLine(w, summary)
	if active > 0 {
		var events []string
		for k, c := range waits {
			events = append(events, fmt.Sprintf("%s=%d", k, c))
		}
		sort.Strings(events)
		_ = sessionLine(w, strings.TrimSpace(fmt.Sprintf("active_wait  no_wait=%d  %s", noWait, strings.Join(events, "  "))))
	}
	if n[kindWalsender]+n[kindBackground] > 0 {
		_ = sessionLine(w, fmt.Sprintf("other        walsenders=%d  background=%d", n[kindWalsender], n[kindBackground]))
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
		_ = sessionLine(w, "  blocking    : "+strings.Join(bparts, ", "))
		_ = sessionLine(w, "  Verdict covers idle-in-txn only.")
	}
}

func (v *sessionsView) writeBlockingFocus(w io.Writer, blockingCounts map[int32]int, waitersByBlocker map[int32][]int32, pcBlocked int) {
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

	fmt.Fprintln(w, "\nBLOCKING FOCUS")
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
			app = fullCell(s.ApplicationName)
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
			pid, app, st, age, countLabel, strings.Join(wstrs, ","))
		if ok && len(s.BlockingPIDs) > 0 {
			line += fmt.Sprintf(" [blocked by %s]", formatBlockerPIDs(s.BlockingPIDs))
		}
		_ = sessionLine(w, line)
	}
	if pcBlocked > 0 {
		_ = sessionLine(w, "  2PC: "+plural(pcBlocked, "session", "sessions")+" directly blocked by prepared transactions")
	}
	if v.opts.BlockersPartial && v.opts.BlockersNote != "" {
		_ = sessionLine(w, "  note: "+v.opts.BlockersNote)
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
		ai := [4]string{fullCell(gi.sample.Usename), fullCell(gi.sample.Datname), fullCell(gi.sample.ApplicationName), clientAddrOnly(gi.sample)}
		aj := [4]string{fullCell(gj.sample.Usename), fullCell(gj.sample.Datname), fullCell(gj.sample.ApplicationName), clientAddrOnly(gj.sample)}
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

	fmt.Fprintf(w, "\nTOP SOURCES (%s)\n", plural(totalGroups, "GROUP", "GROUPS"))
	rows := make([][]string, len(keys))
	for i, k := range keys {
		g := groups[k]
		u, d, a, cl := fullCell(g.sample.Usename), fullCell(g.sample.Datname), fullCell(g.sample.ApplicationName), clientAddrOnly(g.sample)
		rows[i] = []string{
			fmt.Sprint(g.total), fmt.Sprint(g.active), fmt.Sprint(g.idleInTxn),
			u, d, a, cl,
		}
	}
	if err := writeTableWithSublines(w, "  ", pal, []string{"COUNT", "ACT", "TXN", "USER", "DB", "APP", "CLIENT"}, rows, nil); err != nil {
		return err
	}
	if moreGroups > 0 {
		return sessionLine(w, fmt.Sprintf("  ... %d more groups (%d sessions)", moreGroups, moreSessions))
	}
	return nil
}

func (v *sessionsView) writeNext(r *Report, w io.Writer, blockingCounts map[int32]int, pcBlocked int) error {
	var commands []string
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
		commands = append(commands, "kbdiag lock --tree")
		if topPID > 0 {
			commands = append(commands, fmt.Sprintf("kbdiag session %d", topPID))
		}
		if pcBlocked > 0 {
			commands = append(commands, "kbdiag txn")
		}
	}
	return r.sessionNext(w, commands)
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
func (v *sessionsView) writeList(w io.Writer, pal palette, blockingCounts map[int32]int) error {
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
	fmt.Fprintln(w)
	_ = sessionLine(w, fmt.Sprintf("%s (%s)", section, strings.ToUpper(meta)))
	if filtered {
		_ = sessionLine(w, "  Filters affect only the list. Summary, alerts and JSON remain unfiltered.")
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
		if s.Masked() || s.Untracked() {
			wait = "?"
		} else if isNonIdleWait(s) {
			wait = fullCell(s.WaitEventType) + ":" + fullCell(s.WaitEvent)
		}
		blockCol := formatLocksCol(s, blockingCounts[s.PID], v.opts.BlockersPartial)
		stCol := shortState(s)

		var row []string
		switch {
		case v.opts.Wide:
			row = []string{fmt.Sprint(s.PID), fullCell(s.ApplicationName), client(s)}
			if v.opts.All {
				row = append(row, masked(s.BackendType))
			}
			qid := "-"
			if s.Masked() || s.Untracked() {
				qid = "?"
			} else if s.QueryID != nil && *s.QueryID != "" {
				qid = escapeControl(*s.QueryID)
			}
			row = append(row, stCol, age(s.XactAgeS), age(s.QueryAgeS), age(s.StateAgeS), age(s.BackendAgeS), wait, blockCol, qid)
		case narrow:
			row = []string{fmt.Sprint(s.PID)}
			if v.opts.All {
				row = append(row, masked(s.BackendType))
			}
			row = append(row, stCol, age(s.XactAgeS), age(s.QueryAgeS), wait, blockCol)
		default:
			row = []string{fmt.Sprint(s.PID), fullCell(s.ApplicationName)}
			if v.opts.All {
				row = append(row, masked(s.BackendType))
			}
			row = append(row, stCol, age(s.XactAgeS), age(s.QueryAgeS), age(s.StateAgeS), wait, blockCol)
		}
		mainRows[i] = row

		base := "    " + sessionIdentity(s)
		if narrow && !s.Masked() && s.ApplicationName != nil {
			base += " (" + fullCell(s.ApplicationName) + ")"
		}
		prefix := base + " | "
		sql := "-"
		if s.Masked() || s.Untracked() {
			sql = "?"
		} else if s.Query != nil && strings.TrimSpace(*s.Query) != "" {
			oneLine := escapeControl(strings.Join(strings.Fields(*s.Query), " "))
			switch {
			case v.opts.Unlimited:
				sql = oneLine
			case explicitSQLLen:
				sql = fitWidthSafe(oneLine, v.opts.SQLLen)
			default:
				sql = fitWidthSafe(oneLine, max(24, width-displayWidth(prefix)))
			}
		}
		if sql != "-" {
			subLines[i] = prefix + sql
		} else {
			subLines[i] = base
		}
	}

	if err := writeTableWithSublines(w, "  ", pal, header, mainRows, subLines); err != nil {
		return err
	}
	if more > 0 {
		return sessionLine(w, fmt.Sprintf("  ... %d more rows not shown (use --limit 0 to show all)", more))
	}
	return nil
}

func writeTableWithSublines(w io.Writer, indent string, pal palette, header []string, rows [][]string, subLines []string, alignment ...Align) error {
	return writeTableDetails(w, indent, pal, header, rows, func(i int) error {
		if i < len(subLines) && subLines[i] != "" {
			return sessionLine(w, subLines[i])
		}
		return nil
	}, alignment...)
}

func writeTableDetails(w io.Writer, indent string, pal palette, header []string, rows [][]string, detail func(int) error, alignment ...Align) error {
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
			align := AlignLeft
			if i < len(alignment) {
				align = alignment[i]
			}
			b.WriteString(padAligned(c, widths[i], align))
			if i < len(r)-1 {
				b.WriteString("  ")
			}
		}
		return strings.TrimRight(b.String(), " ")
	}
	width := termWidth(w)
	total := len(indent) + 2*(len(header)-1)
	for _, n := range widths {
		total += n
	}
	aligned := total <= width
	if aligned {
		if _, err := fmt.Fprintln(w, pal.bold(formatRow(header))); err != nil {
			return err
		}
	}
	for i, row := range rows {
		line := formatRow(row)
		preserve := false
		if !aligned {
			var fields []string
			for j, value := range row {
				preserve = preserve || strings.Contains(value, "  ")
				fields = append(fields, header[j]+"="+value)
			}
			line = indent + strings.Join(fields, "  ")
		}
		if preserve {
			if err := writeDefinition(w, indent, line[len(indent):], width); err != nil {
				return err
			}
		} else if err := sessionLine(w, line); err != nil {
			return err
		}
		if err := detail(i); err != nil {
			return err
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
	if deref(s.WaitEventType) == "Lock" && (s.Masked() || s.Untracked() || s.BlockingPIDs == nil) {
		if len(parts) == 0 {
			return "?"
		}
		parts = append(parts, "by ?")
		return strings.Join(parts, "; ")
	}
	if deref(s.WaitEventType) == "Lock" && len(s.BlockingPIDs) > 0 {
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
	return fullCell(s.ClientAddr)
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
