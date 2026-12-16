package report

import (
	"fmt"
	"io"
	"reflect"
	"sort"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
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

// writeStatus keeps the summary bounded; full database lists belong in space.
func (r *Report) writeStatus(w io.Writer) error {
	fmt.Fprintln(w, "INSTANCE")
	info := r.Data["inst.info"]
	if info.Status == "ok" {
		for _, row := range info.rows() {
			start := cell(row["start_time"])
			if t, err := time.Parse(time.RFC3339, start); err == nil {
				start = t.Format(time.DateTime)
			}
			up, _ := number(row["uptime_s"])
			writeKV(w, 11, [][2]string{
				{"uptime", duration(up) + "  (since " + start + ")"},
				{"data_dir", cell(row["data_directory"]) + "  (port " + cell(row["port"]) + ")"},
				{"connections", fmt.Sprintf("%s / %s  (max %s, reserved %s, includes collector)", cell(row["connections"]), cell(row["usable_connections"]), cell(row["max_connections"]), cell(row["superuser_reserved_connections"]))},
			})
		}
	} else {
		writeKV(w, 11, [][2]string{{"instance", statusUnavailable(info)}})
	}
	activity := statusUnavailable(r.Data["wait.summary"])
	if p := r.Data["wait.summary"]; p.Status == "ok" {
		var active clientActivity
		clients, others, hidden, idle := 0, 0, 0, 0
		for _, g := range r.statusActivity {
			clients += g.Clients
			others += g.OtherBackends
			hidden += g.Sessions - g.Clients - g.OtherBackends
			switch deref(g.State) {
			case "active":
				active.add(g.WaitEventType, g.Clients)
			case "idle in transaction", "idle in transaction (aborted)":
				idle += g.Clients
			}
		}
		activity = fmt.Sprintf("%d clients, %d background/workers, %d unclassified (collector excluded)\n  clients     : %s, %d idle-in-txn", clients, others, hidden, active, idle)
		for _, red := range r.Redacted {
			if red.ProbeID == "wait.summary" {
				activity += "  (masked/redacted; visible sessions only)"
				break
			}
		}
	}
	license := statusUnavailable(r.Data["license.info"])
	if p := r.Data["license.info"]; p.Status == "ok" {
		for _, row := range p.rows() {
			if days, ok := number(row["valid_days"]); ok {
				license = fmt.Sprintf("%.0fd remaining", days)
				if days == -2 {
					license = "permanent"
				} else if days < 0 {
					license = "expired"
				}
			}
		}
	}
	writeKV(w, 11, [][2]string{{"activity", activity}, {"license", license}})
	fmt.Fprintln(w, "REPLICATION")
	if r.Context.Role == "standby" {
		p := r.Data["inst.upstream"]
		upstream := statusUnavailable(p)
		if p.Status == "ok" {
			upstream = "no WAL receiver"
			for _, row := range p.rows() {
				msg := "unavailable"
				if age, ok := number(row["last_msg_age_s"]); ok {
					msg = duration(age) + " ago"
				}
				upstream = fmt.Sprintf("%s from %s:%s (slot %s, msg %s)", cell(row["status"]), cell(row["sender_host"]), cell(row["sender_port"]), cell(row["slot_name"]), msg)
			}
		}
		replay := statusUnavailable(r.Data["repl.replay"])
		if p := r.Data["repl.replay"]; p.Status == "ok" {
			for _, row := range p.rows() {
				state := "active"
				if row["replay_paused"] == true {
					state = "paused"
				}
				lag := "unavailable"
				if n, ok := number(row["replay_gap_bytes"]); ok {
					lag = size(max(0, n))
				}
				replay = state + ", lag " + lag
			}
		}
		writeKV(w, 11, [][2]string{{"upstream", upstream}, {"replay", replay}})
	}
	down := r.Data["inst.downstreams"]
	if down.Status != "ok" {
		writeKV(w, 11, [][2]string{{"downstreams", statusUnavailable(down)}})
	} else {
		writeKV(w, 11, [][2]string{{"downstreams", fmt.Sprint(len(down.Rows))}})
		var table [][]string
		lagRows := r.Data["repl.downstreams"].rows()
		for j, row := range down.rows() {
			lag := "unavailable"
			if j < len(lagRows) {
				if n, ok := number(lagRows[j]["replay_lag_bytes"]); ok {
					lag = size(max(0, n))
				}
			}
			table = append(table, []string{cell(row["application_name"]), cell(row["client_addr"]), cell(row["state"]), cell(row["sync_state"]), lag})
		}
		if len(table) > 0 {
			cols := []TableCol{
				{Title: "name", Align: AlignLeft},
				{Title: "address", Align: AlignLeft},
				{Title: "state", Align: AlignLeft},
				{Title: "sync", Align: AlignLeft},
				{Title: "replay_lag", Align: AlignRight},
			}
			width := termWidth(w)
			if b, ok := w.(*domainLayoutBuffer); ok {
				width = b.width
			}
			if err := writeAlignedTable(w, "  ", cols, table, width); err != nil {
				return err
			}
		}
	}
	fmt.Fprintln(w, "STORAGE")
	dbs := r.Data["inst.databases"]
	summary := statusUnavailable(dbs)
	if dbs.Status == "ok" {
		total, largest := float64(0), float64(-1)
		name, hidden := "", 0
		for _, row := range dbs.rows() {
			if n, ok := number(row["size_bytes"]); ok {
				total += n
				if n > largest {
					largest, name = n, cell(row["datname"])
				}
			} else {
				hidden++
			}
		}
		summary = fmt.Sprintf("%d, total %s", len(dbs.Rows), size(total))
		if largest >= 0 {
			summary += fmt.Sprintf("  (largest: %s %s)", name, size(largest))
		}
		if hidden > 0 {
			summary += fmt.Sprintf("  (%d sizes unavailable; partial total)", hidden)
		}
	}
	disk := r.Data["inst.disk"]
	diskText := statusUnavailable(disk)
	if disk.Status == "ok" {
		for _, row := range disk.rows() {
			used, _ := number(row["used_bytes"])
			avail, _ := number(row["avail_bytes"])
			total, _ := number(row["total_bytes"])
			pct := "unavailable"
			if used+avail > 0 {
				pct = fmt.Sprintf("%.0f%%", used*100/(used+avail))
			}
			diskText = fmt.Sprintf("%s / %s used (%s), %s free", size(used), size(total), pct, size(avail))
		}
	}
	writeKV(w, 11, [][2]string{{"databases", summary}, {"data_disk", diskText}})
	return nil
}

func statusUnavailable(p Probe) string {
	reason := string(p.Status)
	if p.Reason != nil {
		reason = *p.Reason
	}
	if reason == "" || reason == "ok" {
		reason = "no data"
	}
	return "unavailable (" + escapeControl(reason) + ")"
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
