package report

import (
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"github.com/Kevin-wenyu/kbdiag/internal/units"
)

func (r *Report) SetStatusActivity(groups []facts.Wait) { r.statusActivity = groups }

type clientActivity struct{ running, locks, other int }

func (a *clientActivity) add(event *string, n int) {
	switch {
	case event == nil:
		a.running += n
	case *event == "Lock":
		a.locks += n
	default:
		a.other += n
	}
}
func (a clientActivity) String() string {
	return fmt.Sprintf("%d running (no wait), %d lock waits, %d non-lock waits", a.running, a.locks, a.other)
}

func shortAge(s float64) string {
	parts := strings.Fields(duration(s))
	if len(parts) > 1 && strings.HasPrefix(parts[1], "0") {
		return parts[0]
	}
	return strings.Join(parts, "")
}
func shortSize(b float64) string { return strings.Replace(size(b), " bytes", " B", 1) }

func statusClients(groups []facts.Wait, masked bool, width int) []string {
	var clients, active, idle, txn, free, topN int
	counts := map[string]int{}
	top := ""
	for _, g := range groups {
		n := g.Clients
		if n == 0 {
			continue
		}
		clients += n
		switch deref(g.State) {
		case "idle":
			idle += n
		case "idle in transaction":
			txn += n
		case "active":
			active += n
			if g.WaitEventType == nil {
				free += n
				continue
			}
			typ := *g.WaitEventType
			counts[typ] += n
			event := typ + ":" + cell(g.WaitEvent)
			if n > topN || n == topN && event < top {
				topN, top = n, event
			}
		}
	}
	if masked && clients == 0 {
		return []string{"clients      unknown (masked)"}
	}
	line := fmt.Sprintf("clients      %d (excl self)", clients)
	if masked {
		line += " visible"
	}
	if clients > 0 {
		line += fmt.Sprintf("  active=%d  idle-in-txn=%d", active, txn)
	}
	parts := []string{line}
	add := func(field string) {
		i := len(parts) - 1
		if displayWidth(parts[i]+"  "+field) > width {
			parts = append(parts, "             "+field)
		} else {
			parts[i] += "  " + field
		}
	}
	if clients > 0 {
		add(fmt.Sprintf("idle=%d", idle))
	}
	if n := clients - active - txn - idle; n > 0 {
		add(fmt.Sprintf("other=%d", n))
	}
	if active == 0 {
		return parts
	}
	parts = append(parts, fmt.Sprintf("active_wait  no_wait=%d", free))
	var keys []string
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		add(fmt.Sprintf("%s=%d", escapeControl(k), counts[k]))
	}
	if topN > 0 {
		add(fmt.Sprintf("top=%s (%d/%d)", escapeControl(top), topN, active-free))
	}
	return parts
}

func statusDatabases(p Probe) string {
	var total float64
	visible := 0
	for _, row := range p.rows() {
		if n, ok := number(row["size_bytes"]); ok {
			total += n
			visible++
		}
	}
	n := len(p.Rows)
	switch {
	case p.Status != "ok":
		return "unknown"
	case visible == 0:
		return fmt.Sprintf("%d  size=unknown (0/%d visible)", n, n)
	case visible < n:
		return fmt.Sprintf("%d  visible_total=%s (%d/%d visible)", n, shortSize(total), visible, n)
	default:
		return fmt.Sprintf("%d  total=%s", n, shortSize(total))
	}
}

func statusDisk(p Probe) string {
	if p.Status == facts.StatusNotApplicable {
		if strings.Contains(reasonOf(p), "loopback") {
			return "n/a (TCP loopback)"
		}
		return "n/a (" + reasonOf(p) + ")"
	}
	if p.Status == "ok" && len(p.Rows) > 0 {
		row := p.rows()[0]
		used, u := number(row["used_bytes"])
		avail, a := number(row["avail_bytes"])
		if u && a && used+avail > 0 {
			return fmt.Sprintf("%.0f%% used  %s avail", 100*used/(used+avail), shortSize(avail))
		}
	}
	return "unknown"
}

func (r *Report) statusReplication() []string {
	var lines []string
	if r.Context.Role == "standby" {
		u := r.Data["inst.upstream"]
		if u.Status == "ok" && len(u.Rows) > 0 {
			row := u.rows()[0]
			line := fmt.Sprintf("receiver     %s  from=%s:%s  slot=%s", cell(row["status"]), cell(row["sender_host"]), cell(row["sender_port"]), cell(row["slot_name"]))
			if age, ok := number(row["last_msg_age_s"]); ok {
				timeout, _ := number(row["wal_receiver_timeout_s"])
				if timeout <= 0 || age <= timeout {
					ageField := "  last_msg=" + shortAge(age)
					if displayWidth(line+ageField) > 80 {
						line = "receiver     " + cell(row["status"]) + ageField + "  from=" + cell(row["sender_host"]) + ":" + cell(row["sender_port"])
					} else {
						line += ageField
					}
				}
			}
			if isNil(row["status"]) {
				line = "receiver     unknown (masked)"
			}
			lines = append(lines, line)
		}
		for _, row := range r.Data["repl.replay"].rows() {
			paused := "no"
			if row["replay_paused"] == true {
				paused = "yes"
			}
			lines = append(lines, "replay       paused="+paused+"  replay_gap="+replayGap(row["replay_gap_bytes"]))
		}
	}
	p := r.Data["repl.downstreams"]
	if p.Status != "ok" {
		return lines
	}
	rows := p.rows()
	sync := ""
	cfg := r.Data[facts.ReplSyncID]
	if cfg.Meta != nil {
		sync = fmt.Sprintf("  sync=%v/%v", cfg.Meta["available"], cfg.Meta["required"])
	}
	switch len(rows) {
	case 0:
		if r.Context.Role == "primary" {
			if sync != "" && len(cfg.Rows) > 0 {
				sync = "  synchronous_standby_names=" + cell(cfg.rows()[0]["synchronous_standby_names"])
			}
			lines = append(lines, "replication  downstreams=0"+sync)
		}
	case 1:
		row := rows[0]
		if isNil(row["state"]) {
			return append(lines, "replication  unknown (masked)")
		}
		lines = append(lines, fmt.Sprintf("replication  %s  %s  %s%s  replay_gap=%s", fitWidth(cell(row["application_name"]), 20), cell(row["state"]), cell(row["sync_state"]), sync, replayGap(row["replay_lag_bytes"])))
	default:
		streaming, missing := 0, 0
		var gap float64
		for _, row := range rows {
			if cell(row["state"]) == "streaming" {
				streaming++
			}
			if n, ok := number(row["replay_lag_bytes"]); ok {
				gap = max(gap, n)
			} else {
				missing++
			}
		}
		value := shortSize(gap)
		if missing > 0 {
			value = fmt.Sprintf("unknown (%d missing)", missing)
		}
		lines = append(lines, fmt.Sprintf("replication  streaming=%d/%d%s  max_replay_gap=%s", streaming, len(rows), sync, value))
	}
	return lines
}
func replayGap(v any) string {
	if n, ok := number(v); ok {
		return shortSize(max(0, n))
	}
	return "unknown"
}

func (r *Report) statusHeader(endpoint string, info map[string]any) string {
	c := r.Context
	if endpoint == "" {
		endpoint = c.Endpoint
	}
	if endpoint == "" || strings.HasPrefix(endpoint, "/tmp/.s.KINGBASE.") {
		endpoint = c.Location
		if info["port"] != nil {
			endpoint += ":" + cell(info["port"])
		}
	}
	db := ""
	if c.Database != "" {
		db = "  db=" + c.Database
	}
	stamp := strings.Replace(c.CollectedAt, "T", " ", 1)
	if len(stamp) > 19 {
		stamp = strings.TrimSuffix(stamp, ":00")
	}
	return fmt.Sprintf("status %s  %s  %s@%s%s  %s", r.Verdict, c.Role, c.User, endpoint, db, stamp)
}

func (r *Report) statusNext(width int) []string {
	if r.Verdict == rule.VerdictOK && len(r.Redacted) == 0 {
		return nil
	}
	var commands []string
	ordered := append([]Finding(nil), r.Findings...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Level == rule.LevelFAIL && ordered[j].Level != rule.LevelFAIL })
	for _, f := range ordered {
		switch f.ID {
		case "license.expired", "license.expiring":
			commands = append(commands, "kbdiag server license")
		case "repl.sync_short", "inst.upstream", "repl.replay_paused":
			commands = append(commands, "kbdiag ha repl")
		case "slot.inactive":
			commands = append(commands, "kbdiag ha slots")
		case "archive.noop", "archive.failing":
			commands = append(commands, "kbdiag wal archive")
		case "status.oldest_xact":
			for _, g := range r.statusActivity {
				if g.Clients > 0 && deref(g.WaitEventType) == "Lock" && deref(g.State) == "active" {
					commands = append(commands, "kbdiag lock")
					break
				}
			}
			commands = append(commands, "kbdiag txn")
		default:
			for _, n := range f.Next {
				if n.Command != "" {
					commands = append(commands, n.Command)
				}
			}
		}
	}
	if len(commands) == 0 {
		for _, red := range r.Redacted {
			switch red.ProbeID {
			case "wait.summary":
				commands = append(commands, "kbdiag session waits")
			case "inst.databases":
				commands = append(commands, "kbdiag space db")
			default:
				commands = append(commands, "kbdiag ha repl")
			}
		}
	}
	if l := r.Data[facts.StatusLockWaitID]; len(commands) == 0 && (l.Status == facts.StatusOK || l.Status == facts.StatusSkipped || l.Status == facts.StatusError) {
		commands = append(commands, "kbdiag lock")
	}
	if len(commands) == 0 {
		commands = append(commands, "kbdiag check")
	}
	out := []string{"", "NEXT"}
	seen := map[string]bool{}
	for _, cmd := range commands {
		full, ok := r.formatNextCommand(cmd)
		if !ok || seen[full] || escapeControl(full) != full || displayWidth(full)+2 > width {
			continue
		}
		seen[full] = true
		out = append(out, "  "+full)
		if len(seen) == 2 {
			break
		}
	}
	if len(seen) == 0 {
		return append(out, "  # Preserve the original connection flags. Inspect --json for details.")
	}
	return out
}

func (r *Report) statusAlerts() ([]string, []string, bool, bool) {
	var alerts, coverage []string
	upstream := false
	slotsShown := false
	for _, level := range []rule.Level{rule.LevelFAIL, rule.LevelWARN} {
		for _, f := range r.Findings {
			if f.Level != level {
				continue
			}
			msg := strings.TrimSuffix(f.Symptom, ". Primary-to-standby gap unknown.")
			switch f.ID {
			case "inst.upstream":
				upstream = true
			case "slot.inactive":
				if slotsShown {
					continue
				}
				slotsShown = true
				msg = inactiveSlots(r.Data[facts.SlotListID])
			case "repl.sync_short":
				ev := f.Evidence[0].Fields
				msg = fmt.Sprintf("sync candidates=%d/%d  synchronous_commit=%s", len(ev["candidates"].([]string)), ev["required"], ev["synchronous_commit"])
			case "status.oldest_xact":
				ev := f.Evidence[0].Fields
				msg = fmt.Sprintf("oldest_xact=%s  state=%s  threshold=%s", shortAge(ev["oldest_xact_s"].(float64)), ev["state"], shortAge(ev["threshold_s"].(float64)))
			case "archive.failing":
				msg = "archive failing: last attempt failed"
				for _, row := range r.Data[facts.ArchiveStatusID].rows() {
					if age, ok := number(row["last_failed_age_s"]); ok {
						msg = "archive failing  last_failed=" + shortAge(age)
					}
				}
			case "archive.noop":
				msg = "archive_command is a no-op. WAL archival unverified."
			case facts.StatusWALDiskID:
				msg = "wal_disk  " + statusDisk(r.Data[facts.StatusWALDiskID])
			case "license.expired":
				msg = "license expired. Restart at risk."
			case "license.expiring":
				msg = "license expiring. Check remaining days."
			case "inst.connections":
				msg = "ordinary connection limit reached"
			case "repl.replay_paused":
				msg = "WAL replay paused on this standby"
			case "inst.disk":
				msg = "data_disk  " + statusDisk(r.Data["inst.disk"])
			}
			alerts = append(alerts, string(level)+"  "+msg)
		}
	}
	missing := map[string]string{}
	for id, p := range r.Data {
		if p.Status == facts.StatusSkipped || p.Status == facts.StatusError {
			reason := reasonOf(p)
			if strings.HasPrefix(reason, "inst.info was not collected") {
				reason = "missing inst.info"
			}
			if strings.HasPrefix(reason, "insufficient_privilege:") {
				reason = "insufficient_privilege"
			}
			missing[id] = "unknown (" + reason + ")"
		}
	}
	for _, red := range r.Redacted {
		missing[red.ProbeID] = fmt.Sprintf("masked=%d", red.RowsAffected)
	}
	for _, row := range r.Data[facts.StatusLockWaitID].rows() {
		if row["covered"] != row["total"] || isNil(row["max_wait_s"]) {
			missing[facts.StatusLockWaitID] = "incomplete waitstart coverage"
		}
	}
	if missing["repl.downstreams"] == missing["inst.downstreams"] {
		delete(missing, "repl.downstreams")
	}
	for id, why := range missing {
		coverage = append(coverage, "UNKNOWN  "+id+" "+why)
	}
	sort.Strings(coverage)
	if r.Verdict == rule.VerdictUNKNOWN && len(coverage) == 0 {
		coverage = append(coverage, "UNKNOWN  incomplete evidence (see --json)")
	}
	return alerts, coverage, upstream, missing["wait.summary"] != ""
}

func (r *Report) statusBody(info map[string]any, width int, healthy, masked bool) []string {
	var body []string
	version := strings.TrimPrefix(r.Context.Version, "KingbaseES ")
	details := "KES " + version
	if mode := r.Context.DatabaseMode; mode != "" {
		details += "  database_mode=" + mode
	}
	if up, ok := number(info["uptime_s"]); ok {
		details += "  up=" + shortAge(up)
	}
	license := "unknown"
	for _, row := range r.Data["license.info"].rows() {
		if d, ok := number(row["valid_days"]); ok {
			switch {
			case d == -2:
				license = "permanent"
			case d < 0:
				license = "expired"
			default:
				license = fmt.Sprintf("%.0fd", d)
			}
		}
	}
	body = append(body, details+"  license="+license)
	if info != nil {
		dir := cell(info["data_directory"])
		if dir == "-" {
			dir = "unknown"
		}
		body = append(body, "data_dir     "+dir)
		if healthy {
			body = append(body, "")
		}
		body = append(body, fmt.Sprintf("connections  %s/%s ordinary limit (incl self)  max=%s reserved=%s", cell(info["connections"]), cell(info["usable_connections"]), cell(info["max_connections"]), cell(info["superuser_reserved_connections"])))
	}
	if r.Data["wait.summary"].Status == "ok" {
		body = append(body, statusClients(r.statusActivity, masked, width)...)
	}
	body = append(body, r.statusTiming(masked)...)
	body = append(body, r.statusReplication()...)
	body = append(body, "data_disk    "+statusDisk(r.Data["inst.disk"]))
	if wal, ok := r.Data[facts.StatusWALDiskID]; ok && wal.Status != facts.StatusNotApplicable {
		body = append(body, "wal_disk     "+statusDisk(wal))
	}
	body = append(body, "databases    "+statusDatabases(r.Data["inst.databases"]))
	return body
}

func (r *Report) writeStatus(w io.Writer, endpoint string) error {
	width := min(80, termWidth(w))
	var info map[string]any
	if rows := r.Data["inst.info"].rows(); len(rows) > 0 {
		info = rows[0]
	}
	lines := []string{r.statusHeader(endpoint, info)}
	alerts, coverage, upstream, masked := r.statusAlerts()
	body := r.statusBody(info, width, len(alerts)+len(coverage) == 0, masked)
	next := r.statusNext(width)
	budget := 22
	if len(alerts)+len(coverage)+len(next) == 0 {
		budget = 15
	}
	if len(alerts)+len(coverage) > 0 {
		// Reserve the urgent evidence before spending the remaining lines on detail.
		room := max(6, budget-len(body)-len(next)-2)
		if upstream {
			room--
		}
		var shown, inc int
		if len(alerts)+len(coverage) > room {
			room--
		}
		shown = min(len(alerts), max(room, 1))
		inc = min(len(coverage), max(room-shown, 0))
		lines = append(lines, alerts[:shown]...)
		if upstream {
			lines = append(lines, "      Primary-to-standby gap unknown.")
		}
		lines = append(lines, coverage[:inc]...)
		if shown+inc < len(alerts)+len(coverage) {
			lines = append(lines, fmt.Sprintf("More  %d WARN, %d incomplete probes  (see --json)", len(alerts)-shown, len(coverage)-inc))
		}
		lines = append(lines, "")
	}
	if len(lines)+len(body)+len(next) > budget {
		body = append(body[:budget-len(lines)-len(next)-1], "More  additional evidence (see --json)")
	}
	lines = append(lines, body...)
	for j, s := range lines {
		lines[j] = fitWidth(escapeControl(s), width)
	}
	_, err := fmt.Fprintln(w, strings.Join(append(lines, next...), "\n"))
	return err
}
func writeUpstreamAs(w io.Writer, p Probe, title string) error {
	fmt.Fprintln(w, "\n"+title)
	if len(p.Rows) == 0 {
		// Same key width as a full upstream, so the value lines up with
		// what the reader saw on other standbys.
		writeKV(w, len("last_msg"), [][2]string{{"status", "(no walreceiver process)"}})
		return nil
	}
	for _, row := range p.rows() {
		up := "-"
		if row["sender_host"] != nil && !isNil(row["sender_host"]) {
			up = cell(row["sender_host"]) + ":" + cell(row["sender_port"])
		}
		last := "-"
		if s, ok := number(row["last_msg_age_s"]); ok {
			last = duration(s) + " ago"
		}
		writeKV(w, 0, [][2]string{{"status", cell(row["status"])}, {"upstream", up}, {"slot", cell(row["slot_name"])}, {"last_msg", last}})
	}
	return nil
}

// writeDatabases lists the largest first; sizes we may not read go last.
func writeDatabases(w io.Writer, p Probe, title string) error {
	type db struct {
		name string
		size float64
		ok   bool
	}
	var dbs []db
	var total float64
	hidden := 0
	for _, row := range p.rows() {
		s, ok := number(row["size_bytes"])
		dbs = append(dbs, db{cell(row["datname"]), s, ok})
		if ok {
			total += s
		} else {
			hidden++
		}
	}
	sort.SliceStable(dbs, func(i, j int) bool {
		a, b := dbs[i], dbs[j]
		if a.ok != b.ok {
			return a.ok
		}
		if a.size != b.size {
			return a.size > b.size
		}
		return a.name < b.name
	})
	fmt.Fprintf(w, "\n%s\n", title)
	var kv [][2]string
	kv = append(kv, [2]string{"count", fmt.Sprint(len(dbs))})
	if len(dbs) > hidden {
		kv = append(kv, [2]string{"total", size(total)})
	}
	if hidden > 0 {
		kv = append(kv, [2]string{"hidden_sizes", fmt.Sprint(hidden)})
	}
	writeKV(w, 0, kv)
	var rows [][]string
	for _, d := range dbs {
		sz := "-"
		if d.ok {
			sz = size(d.size)
		}
		rows = append(rows, []string{domainASCII(d.name), domainASCII(sz)})
	}
	width := termWidth(w)
	if b, ok := w.(*domainLayoutBuffer); ok {
		width = b.width
	}
	return writeAlignedTable(w, "  ", []TableCol{
		{Title: "database", Align: AlignLeft},
		{Title: "size", Align: AlignRight},
	}, rows, width)
}

// writeKV aligns values with " : " after the widest key, or after width if wider.
func writeKV(w io.Writer, width int, kv [][2]string) {
	for _, x := range kv {
		width = max(width, len(x[0]))
	}
	for _, x := range kv {
		fmt.Fprintf(w, "  %-*s : %s\n", width, x[0], x[1])
	}
}

// rows returns every row as a column → value map.
func (p Probe) rows() []map[string]any {
	out := make([]map[string]any, len(p.Rows))
	for i, r := range p.Rows {
		m := map[string]any{}
		for j, c := range p.Columns {
			if j < len(r) {
				m[c] = r[j]
			}
		}
		out[i] = m
	}
	return out
}

func isNil(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// number reads any numeric cell, through a pointer; NULL is not a number.
func number(v any) (float64, bool) {
	if isNil(v) {
		return 0, false
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	switch {
	case rv.CanInt():
		return float64(rv.Int()), true
	case rv.CanUint():
		return float64(rv.Uint()), true
	case rv.CanFloat():
		return rv.Float(), true
	}
	return 0, false
}

// size and duration are the shared human units (internal/units).
func size(b float64) string { return units.Bytes(b) }

// sizeOf is size for a nullable column: "-" when NULL.
func sizeOf(b *int64) string {
	if b == nil {
		return "-"
	}
	return size(float64(*b))
}
func duration(s float64) string { return units.Duration(s) }
