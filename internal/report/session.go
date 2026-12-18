package report

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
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
	peers    map[int32]*facts.Session
}

// SetSession keeps the selected activity and locks for detail rendering, and
// indexes already-collected activity for peer context without changing JSON.
func (r *Report) SetSession(pid int32, a facts.SessionActivity, l facts.LockList, found bool, all facts.SessionActivity) {
	v := &sessionView{pid: pid, activity: a, locks: l, found: found, peers: map[int32]*facts.Session{}}
	if all.Status == facts.StatusOK {
		for _, s := range all.Rows {
			v.peers[s.PID] = &s
		}
	}
	if l.Status == facts.StatusOK {
		v.locks.Rows = nil
		for _, x := range l.Rows {
			if v.mine(x) || slices.Contains(x.BlockedBy, pid) {
				v.locks.Rows = append(v.locks.Rows, x)
			}
			if x.PID == nil || *x.PID == pid {
				continue
			}
			s, known := v.peers[*x.PID]
			if x.Masked || known && (s == nil || s.Masked()) {
				// Either snapshot can withhold the peer, including later rows for the same PID.
				v.peers[*x.PID] = nil
				continue
			}
			if !known {
				s = &facts.Session{PID: *x.PID}
				v.peers[*x.PID] = s
			}
			if !s.Untracked() {
				s.Usename = cmp.Or(s.Usename, x.User)
				s.ApplicationName = cmp.Or(s.ApplicationName, x.App)
				s.ClientAddr = cmp.Or(s.ClientAddr, x.ClientAddr)
				s.Query = cmp.Or(s.Query, x.Query)
			}
		}
	}
	r.session = v
}

func (v *sessionView) write(r *Report, w io.Writer) error {
	if err := r.sessionHeader(w, v.pid, v.found); err != nil || !v.found {
		return err
	}
	if v.activity.Status != facts.StatusOK {
		fmt.Fprintf(w, "\nSESSION %d\n", v.pid)
	} else {
		for _, s := range v.activity.Rows {
			v.writeActivity(w, s)
		}
	}
	if v.locks.Status != facts.StatusOK {
		return v.writeNext(r, w)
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
	return v.writeNext(r, w)
}

func (v *sessionView) writeActivity(w io.Writer, s facts.Session) {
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
	if s.Masked() || s.Untracked() {
		wait = "?"
	} else if isNonIdleWait(s) {
		wait = cell(s.WaitEventType) + ":" + cell(s.WaitEvent)
		if *s.WaitEventType == "Client" && s.State != nil && (*s.State == "idle in transaction" || *s.State == "idle in transaction (aborted)") {
			wait += "  (waiting for client; SQL ended, txn open)"
		}
	}
	if wait == "-" && deref(s.State) == "active" && s.WaitEventType == nil {
		wait = "no_wait"
	}
	backend := hidden(s.BackendAgeS)
	if !s.Masked() && s.BackendAgeS != nil {
		backend = duration(*s.BackendAgeS)
	}
	fmt.Fprintf(w, "\nSESSION %d\n", s.PID)
	items := []kvItem{
		{Key: "user", Value: fullCell(s.Usename)},
		{Key: "database", Value: fullCell(s.Datname)},
		{Key: "application", Value: fullCell(s.ApplicationName)},
		{Key: "client", Value: client(s)},
		{Key: "type", Value: hidden(s.BackendType)},
		{Key: "backend", Value: backend},
		{Key: "state", Value: state},
		{Key: "xact", Value: age(s.XactAgeS)},
		{Key: "query", Value: age(s.QueryAgeS)},
		{Key: "wait", Value: wait},
		{Key: "xid / xmin", Value: cell(s.BackendXID) + " / " + cell(s.BackendXmin)},
	}
	if !s.Masked() && !s.Untracked() && s.QueryID != nil && *s.QueryID != "" {
		items = append(items, kvItem{Key: "queryid", Value: escapeControl(*s.QueryID)})
	}
	for _, it := range items {
		_ = sessionLine(w, fmt.Sprintf("  %-11s : %s", it.Key, it.Value))
	}

	// The whole statement: this is the command for reading one session's SQL.
	title := "SQL"
	if !s.Masked() && !s.Untracked() && s.State != nil && *s.State != "active" {
		title = "LAST SQL" // idle ones show the statement that already ended
	}
	fmt.Fprintln(w, "\n"+title)
	switch {
	case s.Masked() || s.Untracked():
		fmt.Fprintln(w, "  ?")
	case s.Query == nil || strings.TrimSpace(*s.Query) == "":
		fmt.Fprintln(w, "  -")
	default:
		for _, line := range sqlLines(*s.Query) {
			_ = sessionLine(w, "  "+line)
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
	s := v.peers[pid]
	if s == nil || s.Masked() {
		return "?", "?", "?"
	}
	app, identity, sql = "?", "?", "?"
	if s.ApplicationName != nil {
		app = fullCell(s.ApplicationName)
	}
	if s.Usename != nil {
		identity = sessionIdentity(*s)
		if s.Datname == nil {
			identity = strings.TrimSuffix(identity, "/-")
		}
	}
	if !s.Untracked() && s.Query != nil {
		sql = fullCell(s.Query)
	}
	return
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
	fmt.Fprintf(w, "\nWAITING FOR (%d)\n", len(waits))
	var rows [][]string
	var sqlLines []string
	for _, l := range waits {
		bs := l.Blockers()
		if len(bs) == 0 {
			by := "-"
			if l.BlockedBy == nil {
				by = "?"
			}
			rows = append(rows, []string{objectName(l), escapeControl(l.Mode), v.waited(l), by, "-", "-"})
			sqlLines = append(sqlLines, "")
			continue
		}
		for _, pid := range bs {
			app, identity, sql := v.peerFields(pid)
			if pid == facts.PreparedBlocker {
				app, identity, sql = "2PC", "-", "-"
			}
			rows = append(rows, []string{objectName(l), escapeControl(l.Mode), v.waited(l), blockerName(pid), app, identity})
			sqlLines = append(sqlLines, "    sql  "+sql)
		}
	}
	return writeTableWithSublines(w, "  ", paletteFor(w), []string{"object", "mode", "waited", "blocked_by", "app", "user@client/db"}, rows, sqlLines)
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
	fmt.Fprintf(w, "\nBLOCKING (%d)\n", len(waits))
	rows := make([][]string, 0, len(waits))
	var sqlLines []string
	for _, l := range waits {
		app, identity, sql := v.peerFields(*l.PID)
		rows = append(rows, []string{fmt.Sprint(*l.PID), app, identity, v.waited(l), objectName(l), escapeControl(l.Mode)})
		sqlLines = append(sqlLines, "    sql  "+sql)
	}
	return writeTableWithSublines(w, "  ", paletteFor(w), []string{"pid", "app", "user@client/db", "waited", "object", "mode"}, rows, sqlLines)
}

func (v *sessionView) writeNext(r *Report, w io.Writer) error {
	var commands []string
	seenBlocker := map[int32]bool{}
	emittedBlockers := 0
	waiting, blocking, has2PC := false, false, false
	for _, l := range v.locks.Rows {
		if v.locks.Status != facts.StatusOK || l.Granted {
			continue
		}
		if v.mine(l) {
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
					commands = append(commands, fmt.Sprintf("kbdiag session %d", pid))
					emittedBlockers++
				}
			}
		} else if l.PID != nil && slices.Contains(l.Blockers(), v.pid) {
			blocking = true
		}
	}
	if has2PC {
		commands = append(commands, "kbdiag txn")
	}
	if waiting || blocking {
		commands = append(commands, "kbdiag lock --tree")
	}
	if v.activity.Status == facts.StatusOK && len(v.activity.Rows) > 0 {
		s := v.activity.Rows[0]
		if !s.Masked() && !s.Untracked() {
			if s.QueryID != nil && *s.QueryID != "" {
				if _, err := strconv.ParseInt(*s.QueryID, 10, 64); err == nil {
					commands = append(commands, "kbdiag sql show --id="+*s.QueryID)
				}
			}
			if s.State != nil && (*s.State == "idle in transaction" || *s.State == "idle in transaction (aborted)") && s.BackendXID != nil {
				commands = append(commands, fmt.Sprintf("kbdiag txn --xid %d", *s.BackendXID))
			}
		}
	}
	contested := map[string]bool{}
	for _, l := range v.locks.Rows {
		if v.locks.Status == facts.StatusOK && !l.Granted && l.Locktype == "relation" && l.Relation != nil {
			contested[*l.Relation] = true
		}
	}
	emitTable := func(rel string) {
		if escapeControl(rel) != rel {
			commands = append(commands, "kbdiag session "+fmt.Sprint(v.pid)+" --json")
			return
		}
		commands = append(commands, "kbdiag lock --table "+shellQuote(rel))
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
	return r.sessionNextLimit(w, commands, 4)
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
	fmt.Fprintf(w, "\nHOLDS (%d)\n", len(rows))
	return writeTableWithSublines(w, "  ", paletteFor(w), []string{"object", "mode"}, rows, nil)
}

func objectName(l facts.Lock) string { return escapeControl(objectOf(l).label()) }

func (v *sessionView) waited(l facts.Lock) string {
	if l.WaitS == nil {
		return "?"
	}
	age := shortAge(*l.WaitS)
	if v.locks.WaitEstimated || !l.WaitExact {
		return "<=" + age + " (est.)"
	}
	return age
}
