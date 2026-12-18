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
		case "idle in transaction", "idle in transaction (aborted)":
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

func (r *Report) statusReplication(width int) []string {
	var lines []string
	if r.Context.Role == "standby" {
		u := r.Data["inst.upstream"]
		if u.Status == "ok" && len(u.Rows) > 0 {
			row := u.rows()[0]
			line := fmt.Sprintf("receiver     %s  from=%s:%s  slot=%s", fullCell(row["status"]), fullCell(row["sender_host"]), fullCell(row["sender_port"]), fullCell(row["slot_name"]))
			if age, ok := number(row["last_msg_age_s"]); ok {
				timeout, _ := number(row["wal_receiver_timeout_s"])
				if timeout <= 0 || age <= timeout {
					ageField := "  last_msg=" + shortAge(age)
					if displayWidth(line+ageField) <= width {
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
	switch {
	case len(rows) == 0:
		if r.Context.Role == "primary" {
			if sync != "" && len(cfg.Rows) > 0 {
				sync = "  synchronous_standby_names=" + fullCell(cfg.rows()[0]["synchronous_standby_names"])
			}
			lines = append(lines, "replication  downstreams=0"+sync)
		}
	case len(rows) <= 3:
		maskedCount := 0
		for _, row := range rows {
			if isNil(row["state"]) {
				maskedCount++
			}
		}
		if maskedCount == len(rows) {
			return append(lines, "replication  unknown (masked)")
		}
		syncShown := false
		for idx, row := range rows {
			prefix := "replication  "
			if idx > 0 {
				prefix = "             "
			}
			if isNil(row["state"]) {
				name := fullCell(row["application_name"])
				if name != "-" {
					lines = append(lines, prefix+name+"  unknown (masked)")
				} else {
					lines = append(lines, prefix+"unknown (masked)")
				}
				continue
			}
			parts := []string{fullCell(row["application_name"])}
			if addr := fullCell(row["client_addr"]); !isNil(row["client_addr"]) && addr != "-" {
				parts = append(parts, addr)
			}
			parts = append(parts, cell(row["state"]), cell(row["sync_state"]))
			if !syncShown && sync != "" {
				parts = append(parts, strings.TrimPrefix(sync, "  "))
				syncShown = true
			}
			gap := "replay_gap=" + replayGap(row["replay_lag_bytes"])
			if lagS, ok := number(row["replay_lag_s"]); ok && lagS > 0 {
				gap += " (lag " + shortAge(lagS) + ")"
			}
			parts = append(parts, gap)
			lines = append(lines, prefix+strings.Join(parts, "  "))
		}
	default:
		streaming, maskedCount, missing := 0, 0, 0
		var gap, maxLagS float64
		for _, row := range rows {
			if isNil(row["state"]) {
				maskedCount++
				continue
			}
			if cell(row["state"]) == "streaming" {
				streaming++
			}
			if n, ok := number(row["replay_lag_bytes"]); ok {
				gap = max(gap, n)
			} else {
				missing++
			}
			if lagS, ok := number(row["replay_lag_s"]); ok && lagS > maxLagS {
				maxLagS = lagS
			}
		}
		if maskedCount == len(rows) {
			return append(lines, "replication  unknown (masked)")
		}
		visible := len(rows) - maskedCount
		value := shortSize(gap)
		if missing > 0 {
			value = fmt.Sprintf("unknown (%d missing)", missing)
		}
		lagField := ""
		if maxLagS > 0 {
			if maskedCount > 0 {
				lagField = "  visible_max_replay_lag=" + shortAge(maxLagS)
			} else {
				lagField = "  max_replay_lag=" + shortAge(maxLagS)
			}
		}
		if maskedCount > 0 {
			lines = append(lines, fmt.Sprintf("replication  streaming=%d/%d  masked=%d%s  visible_max_replay_gap=%s%s", streaming, visible, maskedCount, sync, value, lagField))
		} else {
			lines = append(lines, fmt.Sprintf("replication  streaming=%d/%d%s  max_replay_gap=%s%s", streaming, len(rows), sync, value, lagField))
		}
	}
	return lines
}
func replayGap(v any) string {
	if n, ok := number(v); ok {
		return shortSize(max(0, n))
	}
	return "unknown"
}

func (r *Report) statusNextCommands() []string {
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
	return commands
}

func (r *Report) statusNextBlocks(width int) [][]string {
	commands := r.statusNextCommands()
	if len(commands) == 0 {
		return nil
	}
	var blocks [][]string
	seen := map[string]bool{}
	for _, cmd := range commands {
		full, ok := r.formatNextCommand(cmd)
		if !ok || seen[full] || escapeControl(full) != full {
			continue
		}
		seen[full] = true
		blocks = append(blocks, wrapShellTokens("  ", full, "    ", width))
		if len(blocks) == 2 {
			break
		}
	}
	if len(blocks) == 0 {
		return [][]string{{"  # Preserve the original connection flags. Inspect --json for details."}}
	}
	return blocks
}

func (r *Report) statusNext(width int) []string {
	blocks := r.statusNextBlocks(width)
	if len(blocks) == 0 {
		return nil
	}
	out := []string{"", "NEXT"}
	for _, b := range blocks {
		out = append(out, b...)
	}
	return out
}

func (r *Report) statusAlerts() ([]outputAlert, []string, bool) {
	var alerts []outputAlert

	slotsShown := false
	for _, level := range []rule.Level{rule.LevelFAIL, rule.LevelWARN} {
		for _, f := range r.Findings {
			if f.Level != level {
				continue
			}
			msg := strings.TrimSuffix(f.Symptom, ". Primary-to-standby gap unknown.")
			note := ""
			switch f.ID {
			case "inst.upstream":
				note = "      Primary-to-standby gap unknown."
			case "slot.inactive":
				if slotsShown {
					continue
				}
				slotsShown = true
				msg = inactiveSlots(r.Data[facts.SlotListID])
			case "repl.sync_short":
				if len(f.Evidence) > 0 {
					ev := f.Evidence[0].Fields
					if cands, ok := ev["candidates"].([]string); ok {
						msg = fmt.Sprintf("sync candidates=%d/%v  synchronous_commit=%v", len(cands), ev["required"], ev["synchronous_commit"])
					}
				}
			case "status.oldest_xact":
				if len(f.Evidence) > 0 {
					ev := f.Evidence[0].Fields
					if age, ok := number(ev["oldest_xact_s"]); ok {
						if thr, ok := number(ev["threshold_s"]); ok {
							msg = fmt.Sprintf("oldest_xact=%s  state=%v  threshold=%s", shortAge(age), ev["state"], shortAge(thr))
						}
					}
				}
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
				msg = "usable connection limit reached"
			case "repl.replay_paused":
				msg = "WAL replay paused on this standby"
			case "inst.disk":
				msg = "data_disk  " + statusDisk(r.Data["inst.disk"])
			}
			alerts = append(alerts, outputAlert{level: level, line: string(level) + "  " + msg, note: note})
		}
	}
	missing := r.missingProbes()
	for _, row := range r.Data[facts.StatusLockWaitID].rows() {
		if row["covered"] != row["total"] || isNil(row["max_wait_s"]) {
			missing[facts.StatusLockWaitID] = "incomplete waitstart coverage"
		}
	}
	if missing["repl.downstreams"] == missing["inst.downstreams"] {
		delete(missing, "repl.downstreams")
	}
	coverage := r.coverageLines(missing)
	return alerts, coverage, missing["wait.summary"] != ""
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
		dir := fullCell(info["data_directory"])
		if dir == "-" {
			dir = "unknown"
		}
		body = append(body, "data_dir     "+dir)
		if healthy {
			body = append(body, "")
		}
		body = append(body, fmt.Sprintf("connections  %s/%s (max %s, reserved %s, incl self)", cell(info["connections"]), cell(info["usable_connections"]), cell(info["max_connections"]), cell(info["superuser_reserved_connections"])))
	}
	if r.Data["wait.summary"].Status == "ok" {
		body = append(body, statusClients(r.statusActivity, masked, width)...)
	}
	body = append(body, r.statusTiming(masked)...)
	body = append(body, r.statusReplication(width)...)
	body = append(body, "data_disk    "+statusDisk(r.Data["inst.disk"]))
	if wal, ok := r.Data[facts.StatusWALDiskID]; ok && wal.Status != facts.StatusNotApplicable {
		body = append(body, "wal_disk     "+statusDisk(wal))
	}
	body = append(body, "databases    "+statusDatabases(r.Data["inst.databases"]))
	return body
}

func wrapHeaderFields(header string, width int) []string {
	safe := escapeControl(header)
	if width <= 0 || displayWidth(safe) <= width {
		return []string{safe}
	}
	parts := strings.Split(safe, "  ")
	var out []string
	cur := ""
	indent := ""
	flush := func() {
		if cur == "" {
			return
		}
		if displayWidth(cur) > width {
			var b strings.Builder
			_ = writeDefinition(&b, indent, strings.TrimPrefix(cur, indent), width)
			for _, ln := range strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n") {
				out = append(out, ln)
			}
		} else {
			out = append(out, cur)
		}
		cur = ""
		indent = "  "
	}
	for _, p := range parts {
		if p == "" {
			continue
		}
		if cur == "" {
			cur = indent + p
			continue
		}
		cand := cur + "  " + p
		if displayWidth(cand) <= width {
			cur = cand
			continue
		}
		flush()
		cur = indent + p
	}
	flush()
	return out
}

func wrapStatusLine(s string, width int) []string {
	safe := escapeControl(s)
	if width <= 0 || displayWidth(safe) <= width {
		return []string{safe}
	}
	return viewLine(safe, width)
}

func buildWrappedAlerts(alerts []outputAlert, coverage []string, width, maxLines int) []string {
	if maxLines <= 0 || len(alerts)+len(coverage) == 0 {
		return nil
	}
	// Pre-wrap each alert and coverage item into physical lines.
	wrappedAlerts := make([][]string, len(alerts))
	for i, a := range alerts {
		ls := wrapStatusLine(a.line, width)
		if a.note != "" {
			ls = append(ls, wrapStatusLine(a.note, width)...)
		}
		wrappedAlerts[i] = ls
	}
	wrappedCov := make([][]string, len(coverage))
	for i, c := range coverage {
		wrappedCov[i] = wrapStatusLine(c, width)
	}
	totalLines := 0
	for _, ls := range wrappedAlerts {
		totalLines += len(ls)
	}
	for _, ls := range wrappedCov {
		totalLines += len(ls)
	}
	avail := maxLines
	if totalLines > maxLines {
		avail = maxLines - 1 // reserve 1 line for "More ..." summary
	}
	var lines []string
	shownAlerts := 0
	for i, ls := range wrappedAlerts {
		if len(lines)+len(ls) > avail {
			// Always show at least the highest-priority alert while preserving room for
			// the overflow summary line whenever additional alerts/coverage exist.
			if shownAlerts == 0 && len(lines) == 0 {
				limit := maxLines
				if len(alerts)+len(coverage) > 1 && avail > 0 {
					limit = avail
				}
				take := min(len(ls), limit)
				lines = append(lines, ls[:take]...)
				shownAlerts = i + 1
			}
			break
		}
		lines = append(lines, ls...)
		shownAlerts = i + 1
	}
	shownCov := 0
	for i, ls := range wrappedCov {
		if len(lines)+len(ls) > avail {
			break
		}
		lines = append(lines, ls...)
		shownCov = i + 1
	}
	if (shownAlerts < len(alerts) || shownCov < len(coverage)) && len(lines) < maxLines {
		var hiddenFail, hiddenWarn int
		for _, a := range alerts[shownAlerts:] {
			if a.level == rule.LevelFAIL {
				hiddenFail++
			} else {
				hiddenWarn++
			}
		}
		var moreParts []string
		if hiddenFail > 0 {
			moreParts = append(moreParts, fmt.Sprintf("%d FAIL", hiddenFail))
		}
		if hiddenWarn > 0 {
			moreParts = append(moreParts, fmt.Sprintf("%d WARN", hiddenWarn))
		}
		if hiddenCov := len(coverage) - shownCov; hiddenCov > 0 {
			label := "incomplete probes"
			if hiddenCov == 1 {
				label = "incomplete probe"
			}
			moreParts = append(moreParts, fmt.Sprintf("%d %s", hiddenCov, label))
		}
		moreLine := "More  " + strings.Join(moreParts, ", ") + "  (see --json)"
		if displayWidth(moreLine) > width && width > 0 {
			moreLine = "More  " + strings.Join(moreParts, ", ")
		}
		lines = append(lines, moreLine)
	}
	return lines
}

func (r *Report) writeStatus(w io.Writer, endpoint string) error {
	width := termWidth(w)
	var info map[string]any
	if rows := r.Data["inst.info"].rows(); len(rows) > 0 {
		info = rows[0]
	}
	lines := wrapHeaderFields(r.commandHeader("status", endpoint, info), width)
	alerts, coverage, masked := r.statusAlerts()
	body := r.statusBody(info, width, len(alerts)+len(coverage) == 0, masked)
	nextBlocks := r.statusNextBlocks(width)
	budget := 22
	if len(alerts)+len(coverage)+len(nextBlocks) == 0 {
		budget = 15
	}
	// Reserve minimum room for the highest-priority alert (plus 1 overflow line
	// when additional alerts or incomplete probes exist).
	minAlertLines := 0
	if len(alerts) > 0 {
		minAlertLines = len(wrapStatusLine(alerts[0].line, width))
		if alerts[0].note != "" {
			minAlertLines += len(wrapStatusLine(alerts[0].note, width))
		}
		if len(alerts)+len(coverage) > 1 {
			minAlertLines++
		}
		minAlertLines = min(minAlertLines, max(0, budget-len(lines)))
	} else if len(coverage) > 0 {
		minAlertLines = len(wrapStatusLine(coverage[0], width))
		if len(coverage) > 1 {
			minAlertLines++
		}
		minAlertLines = min(minAlertLines, max(0, budget-len(lines)))
	}
	// Select complete NEXT command blocks that fit within physical-line budget
	// without cutting any shell command in half.
	var next []string
	if len(nextBlocks) > 0 {
		nextBudget := budget - len(lines) - minAlertLines
		if minAlertLines > 0 {
			nextBudget-- // allow blank separator after alerts when body follows, or before NEXT
		}
		var chosen [][]string
		used := 2 // "" + "NEXT"
		for _, blk := range nextBlocks {
			if used+len(blk) <= nextBudget {
				chosen = append(chosen, blk)
				used += len(blk)
			}
		}
		if len(chosen) > 0 {
			next = []string{"", "NEXT"}
			for _, blk := range chosen {
				next = append(next, blk...)
			}
		}
	}
	if len(alerts)+len(coverage) > 0 {
		// Reserve the urgent evidence before spending the remaining lines on detail.
		maxAlertBudget := max(0, budget-len(lines)-len(next))
		preferred := max(6, budget-len(lines)-len(body)-len(next)-1)
		alertLimit := min(maxAlertBudget, max(preferred, minAlertLines))
		alertOut := buildWrappedAlerts(alerts, coverage, width, alertLimit)
		lines = append(lines, alertOut...)
		if len(lines)+len(next)+1 < budget && len(body) > 0 {
			lines = append(lines, "")
		}
	}
	rem := max(0, budget-len(lines)-len(next))
	if len(body) > rem {
		if rem >= 1 {
			body = append(body[:rem-1], "More  additional evidence (see --json)")
		} else {
			body = nil
		}
	}
	lines = append(lines, body...)
	for j, s := range lines {
		lines[j] = escapeControl(s)
	}
	all := append(lines, next...)
	if len(all) > budget {
		all = all[:budget]
	}
	_, err := fmt.Fprintln(w, strings.Join(all, "\n"))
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

func identifierCell(v any) string {
	if isNil(v) {
		return "-"
	}
	if s, ok := v.(string); ok {
		return escapeControl(s)
	}
	if p, ok := v.(*string); ok && p != nil {
		return escapeControl(*p)
	}
	return fullCell(v)
}

// writeDatabases lists the largest first; sizes we may not read go last.
func writeDatabases(w io.Writer, p Probe, sizeRedacted bool) error {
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
		dbs = append(dbs, db{identifierCell(row["datname"]), s, ok})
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
	title := fmt.Sprintf("DATABASES  count=%d", len(dbs))
	if len(dbs) > hidden {
		title += "  visible total=" + size(total)
	}
	if hidden > 0 {
		title += fmt.Sprintf("  hidden sizes=%d", hidden)
	}
	if err := viewSection(w, title); err != nil || len(dbs) == 0 {
		return err
	}
	var rows [][]string
	for _, d := range dbs {
		sz := "-"
		if d.ok {
			sz = size(d.size)
		} else if sizeRedacted {
			sz = "?"
		}
		rows = append(rows, []string{d.name, sz})
	}
	return writeTableWithSublines(w, "  ", paletteFor(w), []string{"DATABASE", "SIZE"}, rows, nil,
		AlignLeft, AlignRight)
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
