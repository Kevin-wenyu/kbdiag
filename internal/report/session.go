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
	if !v.found {
		fmt.Fprintf(w, "\n%s\n  not found (it may have ended)\n", paletteFor(w).bold(fmt.Sprintf("[SESSION %d]", v.pid)))
		v.writeNext(r, w)
		return nil
	}
	if v.activity.Status != facts.StatusOK {
		fmt.Fprintf(w, "\n%s\n", paletteFor(w).bold(fmt.Sprintf("[SESSION %d]", v.pid)))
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
	v.writeNext(r, w)
	return nil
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
	if s.Masked() {
		wait = "?"
	} else if isNonIdleWait(s) {
		wait = cell(s.WaitEventType) + ":" + cell(s.WaitEvent)
		if *s.WaitEventType == "Client" && s.State != nil && (*s.State == "idle in transaction" || *s.State == "idle in transaction (aborted)") {
			wait += "  (waiting for client; SQL ended, txn open)"
		}
	}
	backend := hidden(s.BackendAgeS)
	if !s.Masked() && s.BackendAgeS != nil {
		backend = duration(*s.BackendAgeS)
	}
	fmt.Fprintf(w, "\n%s\n", paletteFor(w).bold(fmt.Sprintf("[SESSION %d]", s.PID)))
	writeKV(w, 0, [][2]string{
		{"user", name(s.Usename)},
		{"database", name(s.Datname)},
		{"application", name(s.ApplicationName)},
		{"client", client(s)},
		{"type", hidden(s.BackendType)},
		{"backend", backend},
		{"state", state},
		{"xact", age(s.XactAgeS)},
		{"query", age(s.QueryAgeS)},
		{"wait", wait},
		{"xid / xmin", cell(s.BackendXID) + " / " + cell(s.BackendXmin)},
	})

	if !s.Masked() && s.QueryID != nil && *s.QueryID != "" {
		writeKV(w, 0, [][2]string{{"queryid", escapeControl(*s.QueryID)}})
	}

	// The whole statement: this is the command for reading one session's SQL.
	title := "SQL"
	if !s.Masked() && !s.Untracked() && s.State != nil && *s.State != "active" {
		title = "LAST SQL" // idle ones show the statement that already ended
	}
	fmt.Fprintf(w, "\n%s\n", paletteFor(w).bold("["+title+"]"))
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

// writeWaitingFor lists the locks this session waits for.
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
	fmt.Fprintf(w, "\n%s\n", pal.yellow(fmt.Sprintf("[WAITING FOR (%d)]", len(waits))))
	for _, l := range waits {
		fmt.Fprintf(w, "  %s | %s | waited %s\n", objectName(l), escapeControl(l.Mode), waited(l))
		for _, pid := range l.Blockers() {
			v.writePeer(w, pid, "blocked by", "", "")
		}
	}
	return nil
}

// writeBlocking lists the waiting lock rows directly blocked by this PID.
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
	fmt.Fprintf(w, "\n%s\n", paletteFor(w).yellow(fmt.Sprintf("[BLOCKING (%d)]", len(waits))))
	for _, l := range waits {
		v.writePeer(w, *l.PID, "PID", "waited "+waited(l), objectName(l)+" ("+escapeControl(l.Mode)+")")
	}
	return nil
}

func (v *sessionView) writePeer(w io.Writer, pid int32, label, suffix, lockDetail string) {
	s, ok := v.peers[pid]
	app, identity, sql := "?", "?/?", "?"
	if ok {
		app = name(s.ApplicationName)
		identity = name(s.Usename) + "/" + name(s.Datname)
		if !s.Masked() && !s.Untracked() {
			sql = escapeControl(strings.Join(strings.Fields(derefQuery(s.Query)), " "))
		}
	}
	line := fmt.Sprintf("%s %s | APP %s", label, blockerName(pid), app)
	if suffix != "" {
		line += " | " + suffix
	}
	width := termWidth(w)
	fmt.Fprintln(w, "  "+fitWidth(line, max(1, width-2)))
	if lockDetail != "" {
		fmt.Fprintln(w, "    lock: "+fitWidth(lockDetail, max(1, width-10)))
	}
	if pid != facts.PreparedBlocker {
		fmt.Fprintln(w, "    "+paletteFor(w).dim(fitWidth("> "+identity+" | "+sql, max(1, width-4))))
	}
}

func (v *sessionView) writeNext(r *Report, w io.Writer) {
	pal := paletteFor(w)
	width := termWidth(w)
	fmt.Fprintf(w, "\n%s\n", pal.bold("[NEXT]"))
	seenBlocker := map[int32]bool{}
	emittedBlockers := 0
	has2PC := false
	for _, l := range v.locks.Rows {
		if v.locks.Status != facts.StatusOK || !v.mine(l) || l.Granted {
			continue
		}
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
				writeNextLine(w, pal, r, "  ", fmt.Sprintf("kbdiag session %d", pid), "inspect upstream blocker", width)
				emittedBlockers++
			}
		}
	}
	writeNextLine(w, pal, r, "  ", "kbdiag lock --tree", "global blocking picture", width)
	if has2PC {
		writeNextLine(w, pal, r, "  ", "kbdiag txn", "inspect blocking prepared transaction (2PC) and horizon", width)
	} else {
		writeNextLine(w, pal, r, "  ", "kbdiag txn", "transaction horizon and prepared transactions", width)
	}
	contested := map[string]bool{}
	for _, l := range v.locks.Rows {
		if v.locks.Status == facts.StatusOK && !l.Granted && l.Locktype == "relation" && l.Relation != nil {
			contested[*l.Relation] = true
		}
	}
	emitTable := func(rel string) {
		if escapeControl(rel) != rel {
			writeNextLine(w, pal, r, "  ", "kbdiag session "+fmt.Sprint(v.pid)+" --json", "retrieve the raw relation name", width)
			return
		}
		writeNextLine(w, pal, r, "  ", "kbdiag lock --table "+shellQuote(rel), "held relation locks", width)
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
	fmt.Fprintf(w, "\n%s\n", paletteFor(w).bold(fmt.Sprintf("[HOLDS (%d)]", len(rows))))
	return writeTable(w, "  ", []string{"object", "mode"}, rows)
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
