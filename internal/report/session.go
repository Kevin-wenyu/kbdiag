package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// sessionView is what the session <pid> text needs: the session's row and
// every lock row that involves it, as facts.
type sessionView struct {
	pid      int32
	activity facts.SessionActivity
	locks    facts.LockList
	found    bool
	peers    map[int32]facts.Session
}

// SetSession keeps the selected activity and locks for detail rendering, and
// indexes already-collected activity for peer context without changing JSON.
func (r *Report) SetSession(pid int32, a facts.SessionActivity, l facts.LockList, found bool, all facts.SessionActivity) {
	v := &sessionView{pid: pid, activity: a, locks: l, found: found, peers: map[int32]facts.Session{}}
	if all.Status == facts.StatusOK {
		for _, s := range all.Rows {
			v.peers[s.PID] = s
		}
	}
	r.session = v
}

func (v *sessionView) write(r *Report, w io.Writer) error {
	pal := paletteFor(w)
	width := termWidth(w)
	if !v.found {
		if err := writeSection(w, pal, fmt.Sprintf("SESSION %d", v.pid)); err != nil {
			return err
		}
		fmt.Fprintln(w, "  not found (it may have ended)")
		_ = writeCompactFindings(w, pal, r.Findings, width)
		v.writeNext(r, w)
		return nil
	}
	if v.activity.Status != facts.StatusOK {
		if err := writeSection(w, pal, fmt.Sprintf("SESSION %d", v.pid)); err != nil {
			return err
		}
		p := Probe{Status: v.activity.Status}
		if v.activity.Reason != "" {
			p.Reason = &v.activity.Reason
		}
		writeNotOK(w, facts.SessionActivityID, p)
	} else {
		for _, s := range v.activity.Rows {
			v.writeActivity(w, s)
		}
	}
	if v.locks.Status != facts.StatusOK {
		p := Probe{Status: v.locks.Status}
		if v.locks.Reason != "" {
			p.Reason = &v.locks.Reason
		}
		writeNotOK(w, facts.LockListID, p)
		_ = writeCompactFindings(w, pal, r.Findings, width)
		v.writeNext(r, w)
		return nil
	}
	if err := v.writeWaitingFor(w); err != nil {
		return err
	}
	if err := v.writeBlocking(w); err != nil {
		return err
	}
	if err := v.writeHolds(w); err != nil {
		return err
	}
	if err := writeCompactFindings(w, pal, r.Findings, width); err != nil {
		return err
	}
	v.writeNext(r, w)
	return nil
}

func (v *sessionView) writeActivity(w io.Writer, s facts.Session) {
	pal := paletteFor(w)
	width := termWidth(w)
	hidden := func(x any) string {
		if s.Masked() {
			return "?"
		}
		return cell(x)
	}
	age := func(x *float64) string {
		switch {
		case s.Masked() || s.Untracked():
			return "?"
		case x == nil:
			return "-"
		}
		return duration(*x)
	}
	state := hidden(s.State)
	if !s.Masked() && s.State != nil && s.StateAgeS != nil {
		state += "  (for " + duration(*s.StateAgeS) + ")"
	}
	wait := "-"
	if s.Masked() {
		wait = "?"
	} else if isNonIdleWait(s) {
		wait = cell(s.WaitEventType) + ":" + cell(s.WaitEvent)
		if *s.WaitEventType != "Lock" && deref(s.State) == "active" {
			wait += " (non-lock wait)"
		}
		if *s.WaitEventType == "Client" && s.State != nil && (*s.State == "idle in transaction" || *s.State == "idle in transaction (aborted)") {
			wait += "  (waiting for client; SQL ended, txn open)"
		}
	}
	if wait == "-" && deref(s.State) == "active" && s.WaitEventType == nil {
		wait = "running (no wait sampled)"
	}
	backend := hidden(s.BackendAgeS)
	if !s.Masked() && s.BackendAgeS != nil {
		backend = duration(*s.BackendAgeS)
	}
	_ = writeSection(w, pal, fmt.Sprintf("SESSION %d", s.PID))
	items := []kvItem{
		{Key: "user", Value: name(s.Usename)},
		{Key: "database", Value: name(s.Datname)},
		{Key: "application", Value: name(s.ApplicationName)},
		{Key: "client", Value: client(s)},
		{Key: "type", Value: hidden(s.BackendType)},
		{Key: "backend", Value: backend},
		{Key: "state", Value: state},
		{Key: "xact", Value: age(s.XactAgeS)},
		{Key: "query", Value: age(s.QueryAgeS)},
		{Key: "wait", Value: wait},
		{Key: "xid / xmin", Value: cell(s.BackendXID) + " / " + cell(s.BackendXmin)},
	}
	if !s.Masked() && s.QueryID != nil && *s.QueryID != "" {
		items = append(items, kvItem{Key: "queryid", Value: escapeControl(*s.QueryID)})
	}
	_ = writeKVBlock(w, "  ", items, width)

	// The whole statement: this is the command for reading one session's SQL.
	title := "SQL"
	if !s.Masked() && !s.Untracked() && s.State != nil && *s.State != "active" {
		title = "LAST SQL" // idle ones show the statement that already ended
	}
	_ = writeSection(w, pal, title)
	switch {
	case s.Masked():
		fmt.Fprintln(w, "  ?")
	case s.Query == nil || strings.TrimSpace(*s.Query) == "":
		fmt.Fprintln(w, "  -")
	default:
		for _, line := range sqlLines(*s.Query) {
			fmt.Fprintln(w, "  "+line)
		}
	}
}

// sqlLines keeps the statement's own line breaks, expands tabs and makes
// every other control character visible.
func sqlLines(q string) []string {
	q = strings.ReplaceAll(strings.ReplaceAll(q, "\r\n", "\n"), "\t", "    ")
	lines := strings.Split(strings.TrimRight(q, "\n"), "\n")
	for i, l := range lines {
		lines[i] = escapeControl(strings.TrimRight(l, " "))
	}
	return lines
}

func (v *sessionView) mine(l facts.Lock) bool { return l.PID != nil && *l.PID == v.pid }

func (v *sessionView) peerFields(pid int32) (app, identity, sql string) {
	s, ok := v.peers[pid]
	if !ok {
		return "?", "?/?", "?"
	}
	app = name(s.ApplicationName)
	identity = name(s.Usename) + "/" + name(s.Datname)
	sql = "?"
	if !s.Masked() && !s.Untracked() {
		sql = fitWidth(escapeControl(strings.Join(strings.Fields(derefQuery(s.Query)), " ")), maxCell)
	}
	return app, identity, sql
}

// writeWaitingFor lists the locks this session waits for as a borderless aligned table.
func (v *sessionView) writeWaitingFor(w io.Writer) error {
	var waits []facts.Lock
	for _, l := range v.locks.Rows {
		if v.mine(l) && !l.Granted {
			waits = append(waits, l)
		}
	}
	if len(waits) == 0 {
		return nil
	}
	pal := paletteFor(w)
	width := termWidth(w)
	if err := writeSection(w, pal, fmt.Sprintf("WAITING FOR (%d)", len(waits))); err != nil {
		return err
	}
	cols := []TableCol{
		{Title: "object", Align: AlignLeft},
		{Title: "mode", Align: AlignLeft},
		{Title: "waited", Align: AlignRight},
		{Title: "blocked_by", Align: AlignLeft},
		{Title: "blocker_app", Align: AlignLeft},
		{Title: "blocker_sql", Align: AlignLeft},
	}
	var rows [][]string
	for _, l := range waits {
		bs := l.Blockers()
		if len(bs) == 0 {
			by := "-"
			if l.BlockedBy == nil {
				by = "?"
			}
			rows = append(rows, []string{objectName(l), escapeControl(l.Mode), waited(l), by, "-", "-"})
			continue
		}
		for _, pid := range bs {
			app, _, sql := v.peerFields(pid)
			if pid == facts.PreparedBlocker {
				app, sql = "2PC", "-"
			}
			rows = append(rows, []string{objectName(l), escapeControl(l.Mode), waited(l), blockerName(pid), app, sql})
		}
	}
	return writeAlignedTable(w, "  ", cols, rows, width)
}

// writeBlocking lists the waiting lock rows directly blocked by this PID as a table.
func (v *sessionView) writeBlocking(w io.Writer) error {
	var waits []facts.Lock
	for _, l := range v.locks.Rows {
		if !l.Granted && l.PID != nil && !v.mine(l) {
			for _, pid := range l.Blockers() {
				if pid == v.pid {
					waits = append(waits, l)
					break
				}
			}
		}
	}
	if len(waits) == 0 {
		return nil
	}
	pal := paletteFor(w)
	width := termWidth(w)
	if err := writeSection(w, pal, fmt.Sprintf("BLOCKING (%d)", len(waits))); err != nil {
		return err
	}
	cols := []TableCol{
		{Title: "pid", Align: AlignLeft},
		{Title: "app", Align: AlignLeft},
		{Title: "user/db", Align: AlignLeft},
		{Title: "waited", Align: AlignRight},
		{Title: "object", Align: AlignLeft},
		{Title: "mode", Align: AlignLeft},
		{Title: "sql", Align: AlignLeft},
	}
	rows := make([][]string, 0, len(waits))
	for _, l := range waits {
		app, identity, sql := v.peerFields(*l.PID)
		rows = append(rows, []string{fmt.Sprint(*l.PID), app, identity, waited(l), objectName(l), escapeControl(l.Mode), sql})
	}
	return writeAlignedTable(w, "  ", cols, rows, width)
}

func (v *sessionView) writeNext(r *Report, w io.Writer) {
	pal := paletteFor(w)
	width := termWidth(w)
	var entries []nextEntry
	for _, f := range r.Findings {
		for _, n := range f.Next {
			entries = append(entries, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
		}
	}
	seenBlocker := map[int32]bool{}
	emittedBlockers := 0
	waiting, has2PC := false, false
	for _, l := range v.locks.Rows {
		if v.locks.Status != facts.StatusOK || !v.mine(l) || l.Granted {
			continue
		}
		waiting = true
		for _, pid := range l.Blockers() {
			if pid == facts.PreparedBlocker {
				has2PC = true
				continue
			}
			if pid == v.pid || seenBlocker[pid] {
				continue
			}
			seenBlocker[pid] = true
			if emittedBlockers < 2 {
				entries = append(entries, nextEntry{Command: fmt.Sprintf("kbdiag session %d", pid), Note: "inspect upstream blocker"})
				emittedBlockers++
			}
		}
	}
	if has2PC {
		entries = append(entries, nextEntry{Command: "kbdiag txn", Note: "inspect prepared blocker (2PC)"})
	}
	if waiting {
		entries = append(entries, nextEntry{Command: "kbdiag lock --tree", Note: "global blocking picture"})
	}
	contested := map[string]bool{}
	for _, l := range v.locks.Rows {
		if v.locks.Status == facts.StatusOK && !l.Granted && l.Locktype == "relation" && l.Relation != nil {
			contested[*l.Relation] = true
		}
	}
	emitTable := func(rel string) {
		if escapeControl(rel) != rel {
			entries = append(entries, nextEntry{Command: "kbdiag session " + fmt.Sprint(v.pid) + " --json", Note: "retrieve the raw relation name"})
			return
		}
		entries = append(entries, nextEntry{Command: "kbdiag lock --table " + shellQuote(rel), Note: "held relation locks"})
	}
	seen := map[string]bool{}
	emittedTables := 0
	for _, pass := range []bool{true, false} {
		for _, l := range v.locks.Rows {
			if v.locks.Status != facts.StatusOK || !v.mine(l) || !l.Granted || l.Locktype != "relation" || l.Relation == nil || seen[*l.Relation] {
				continue
			}
			if pass && !contested[*l.Relation] {
				continue
			}
			if !pass && (emittedTables > 0 || len(contested) > 0) {
				break
			}
			seen[*l.Relation] = true
			emitTable(*l.Relation)
			emittedTables++
			if (pass && emittedTables >= 2) || (!pass && emittedTables >= 1) {
				break
			}
		}
	}
	_ = writeNextSection(w, pal, r, entries, width)
}

// writeHolds lists the locks this session holds. Every transaction holds
// its own virtualxid, and a writing one its transactionid; those are left
// out unless someone waits for them (the xid is shown above).
func (v *sessionView) writeHolds(w io.Writer) error {
	contested := map[lockObject]bool{}
	for _, l := range v.locks.Rows {
		if !l.Granted && !v.mine(l) {
			contested[objectOf(l)] = true
		}
	}
	var rows [][]string
	seen := map[[2]string]bool{} // subtransactions, several tuples: same line
	for _, l := range v.locks.Rows {
		if !v.mine(l) || !l.Granted {
			continue
		}
		if (l.Locktype == "virtualxid" || l.Locktype == "transactionid") && !contested[objectOf(l)] {
			continue
		}
		row := [2]string{objectName(l), l.Mode}
		if seen[row] {
			continue
		}
		seen[row] = true
		rows = append(rows, row[:])
	}
	if len(rows) == 0 {
		return nil
	}
	pal := paletteFor(w)
	if err := writeSection(w, pal, fmt.Sprintf("HOLDS (%d)", len(rows))); err != nil {
		return err
	}
	return writeAlignedTable(w, "  ", []TableCol{
		{Title: "object", Align: AlignLeft},
		{Title: "mode", Align: AlignLeft},
	}, rows, termWidth(w))
}

func objectName(l facts.Lock) string { return fitWidth(escapeControl(objectOf(l).label()), maxName) }

func waited(l facts.Lock) string {
	if l.WaitS == nil {
		return "?" // masked, or untracked: the wait is unseen
	}
	return duration(*l.WaitS)
}

func derefQuery(q *string) string {
	if q == nil || strings.TrimSpace(*q) == "" {
		return "-"
	}
	return *q
}
