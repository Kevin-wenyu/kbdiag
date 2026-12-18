package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// haSummaryView renders `kbdiag ha` under the v2.5 constitution: four compact
// blocks (CLUSTER, REPLICATION, SLOTS, WAL & ARCHIVE) built from the merged
// probe evidence, instead of dumping every probe section. Probes that were
// skipped, errored or masked are summarized once in the header's UNKNOWN
// lines; blocks only render what the evidence actually contains.
type haSummaryView struct{}

// SetHASummary marks the report for the compact HA overview renderer.
func (r *Report) SetHASummary() { r.constitution = haSummaryView{}.write }

func (haSummaryView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	if err := writeConstitutionHeader(w, r, "ha", width, r.missingProbes()); err != nil {
		return err
	}
	if err := haSummaryCluster(r, w); err != nil {
		return err
	}
	if err := haSummaryReplication(r, w); err != nil {
		return err
	}
	if err := haSummarySlots(r, w); err != nil {
		return err
	}
	if err := haSummaryWALArchive(r, w); err != nil {
		return err
	}

	drilldowns := []string{"kbdiag ha cluster", "kbdiag ha repl", "kbdiag ha slots", "kbdiag wal", "kbdiag wal archive"}
	if p, ok := r.Data[facts.ClusterNodesID]; ok && r.Context.Database != "esrep" &&
		p.Status != facts.StatusOK && p.Reason != nil && strings.Contains(*p.Reason, "no repmgr schema") {
		drilldowns[0] = "kbdiag ha cluster -d esrep"
	}
	return writeConstitutionNext(w, r, drilldowns, width, 6)
}

// haSummaryCluster summarizes repmgr's node table in one or two lines.
func haSummaryCluster(r *Report, w io.Writer) error {
	p := r.Data[facts.ClusterNodesID]
	if p.Status != facts.StatusOK && p.Status != facts.StatusNotApplicable {
		return nil
	}
	if err := viewSection(w, "CLUSTER"); err != nil {
		return err
	}
	if p.Status != facts.StatusOK {
		return sessionLine(w, "  "+clusterUnavailable(r.Context.Database))
	}
	rows := p.rows()
	if len(rows) == 0 {
		return sessionLine(w, "  no repmgr nodes recorded")
	}
	primaries := 0
	var local string
	for _, row := range rows {
		if b, ok := row["active"].(bool); ok && b {
			if t, _ := row["type"].(string); t == "primary" {
				primaries++
			}
		}
		if b, ok := row["is_local"].(bool); ok && b {
			local = fullCell(row["node_name"])
			if t, _ := row["type"].(string); t != "" {
				local += " (" + t + ")"
			}
		}
	}
	line := fmt.Sprintf("  nodes=%d  active_primaries=%d", len(rows), primaries)
	if local != "" {
		line += "  local=" + local
	}
	return sessionLine(w, line)
}

// haSummaryReplication shows the synchronous settings and downstream count on
// a primary, or the upstream receiver and replay position on a standby. The
// section is skipped entirely when no probe produced a usable row.
func haSummaryReplication(r *Report, w io.Writer) error {
	var lines []string
	if r.Context.Role == "standby" {
		if row := upstreamProbeRow(r); row != nil && isNil(row["status"]) {
			lines = append(lines, "upstream: masked")
		} else if row != nil {
			upstream := "-"
			if h, ok := row["sender_host"].(*string); ok && h != nil {
				upstream = fullCell(h)
				if port, ok := number(row["sender_port"]); ok {
					upstream += fmt.Sprintf(":%d", int64(port))
				}
			}
			tli := receivedTLI(row)
			if tli == "" {
				tli = "-"
			}
			lines = append(lines, fmt.Sprintf("upstream=%s  slot=%s  status=%s  received_tli=%s",
				upstream, fullCell(row["slot_name"]), fullCell(row["status"]), tli))
		} else if p := r.Data[facts.InstUpstreamID]; p.Status == facts.StatusOK {
			lines = append(lines, "upstream: no WAL receiver row")
		}
		if p := r.Data[facts.ReplReplayID]; p.Status == facts.StatusOK {
			for _, row := range p.rows() {
				line := fmt.Sprintf("replay received=%s replayed=%s", fullCell(row["receive_lsn"]), fullCell(row["replay_lsn"]))
				if gap, ok := number(row["replay_gap_bytes"]); ok && gap > 0 {
					line += fmt.Sprintf(" gap=%s", size(gap))
				}
				if b, ok := row["replay_paused"].(bool); ok && b {
					line += " paused=yes"
				}
				lines = append(lines, line)
			}
		}
	} else {
		// primary
		if p := r.Data[facts.ReplSyncID]; p.Status == facts.StatusOK {
			for _, row := range p.rows() {
				names := "(none)"
				if s, ok := row["synchronous_standby_names"].(*string); ok && s != nil && *s != "" {
					names = fullCell(*s)
				}
				lines = append(lines, fmt.Sprintf("synchronous_standby_names=%s  synchronous_commit=%s",
					names, fullCell(row["synchronous_commit"])))
			}
		}
		if p := r.Data[facts.ReplDownstreamsID]; p.Status == facts.StatusOK {
			sync := 0
			hasLagBytes, hasLagS := false, false
			maxLagBytes, maxLagS := 0.0, 0.0
			for _, row := range p.rows() {
				if s := fullCell(row["sync_state"]); s == "sync" || s == "quorum" {
					sync++
				}
				if b, ok := number(row["replay_lag_bytes"]); ok {
					b = max(0, b)
					if !hasLagBytes || b > maxLagBytes {
						maxLagBytes = b
						hasLagBytes = true
					}
				}
				if s, ok := number(row["replay_lag_s"]); ok && s >= 0 {
					if !hasLagS || s > maxLagS {
						maxLagS = s
						hasLagS = true
					}
				}
			}
			count := synchronousCount(r, sync)
			sep := "="
			if strings.HasPrefix(count, ">=") {
				sep = ""
			}
			line := fmt.Sprintf("downstreams=%d  synchronous_now%s%s", len(p.Rows), sep, count)
			if hasLagBytes {
				line += "  max_replay_lag=" + size(maxLagBytes)
				if hasLagS {
					line += " (" + duration(maxLagS) + ")"
				}
			} else if hasLagS {
				line += "  max_replay_lag=" + duration(maxLagS)
			}
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	if err := viewSection(w, "REPLICATION"); err != nil {
		return err
	}
	for _, line := range lines {
		if err := sessionLine(w, "  "+line); err != nil {
			return err
		}
	}
	return nil
}

// haSummarySlots reports the largest observed slot span.
func haSummarySlots(r *Report, w io.Writer) error {
	p := r.Data[facts.SlotListID]
	if p.Status != facts.StatusOK {
		return nil
	}
	if err := viewSection(w, "SLOTS"); err != nil {
		return err
	}
	if len(p.Rows) == 0 {
		return sessionLine(w, "  no replication slots")
	}
	return sessionLine(w, fmt.Sprintf("  count=%d  %s", len(p.Rows), slotSummary(p)))
}

// haSummaryWALArchive merges position, sys_wal usage and the archive queue;
// like REPLICATION it is skipped when nothing was collected.
func haSummaryWALArchive(r *Report, w io.Writer) error {
	var lines []string
	if p := r.Data[facts.WALPositionID]; p.Status == facts.StatusOK {
		for _, row := range p.rows() {
			lsnKey := "lsn"
			if b, ok := row["in_recovery"].(bool); ok && b {
				lsnKey = "replayed"
			}
			line := fmt.Sprintf("%s=%s", lsnKey, fullCell(row["lsn"]))
			if f, ok := row["wal_file"].(*string); ok && f != nil {
				line += "  file=" + fullCell(*f)
				if tli, ok := parseWALFileTLI(*f); ok {
					line += fmt.Sprintf("  current_tli=%d", tli)
				}
			}
			lines = append(lines, line)
		}
	}
	if p := r.Data[facts.SpaceWALID]; p.Status == facts.StatusOK {
		for _, row := range p.rows() {
			files, _ := number(row["files"])
			bytes, _ := number(row["bytes"])
			line := fmt.Sprintf("sys_wal=%s, %s", plural(int(files), "file", "files"), size(bytes))
			if b, ok := number(row["max_wal_size_bytes"]); ok {
				line += "  max_wal_size=" + size(b)
			}
			if b, ok := number(row["wal_keep_bytes"]); ok {
				line += "  wal_keep=" + size(b)
			}
			lines = append(lines, line)
		}
	}
	archiveStatusOK := false
	q := r.Data[facts.ArchiveReadyID]
	queueSummary := ""
	if q.Status == facts.StatusOK && len(q.Rows) > 0 {
		qr := q.rows()[0]
		ready, _ := number(qr["ready"])
		queueSummary = fmt.Sprintf(".ready=%d", int64(ready))
		if age, ok := number(qr["oldest_ready_age_s"]); ok && ready > 0 {
			if age < 0 {
				queueSummary += "  oldest=clock skew"
			} else {
				queueSummary += "  oldest=" + duration(age)
			}
		}
	}
	if p := r.Data[facts.ArchiveStatusID]; p.Status == facts.StatusOK && len(p.Rows) > 0 {
		archiveStatusOK = true
		for _, row := range p.rows() {
			line := "archive_mode=" + fullCell(row["archive_mode"])
			if queueSummary != "" {
				line += "  " + queueSummary
			}
			lines = append(lines, line)
		}
	}
	if !archiveStatusOK && queueSummary != "" {
		lines = append(lines, "archive_queue  "+queueSummary)
	}
	if len(lines) == 0 {
		return nil
	}
	if err := viewSection(w, "WAL & ARCHIVE"); err != nil {
		return err
	}
	for _, line := range lines {
		if err := sessionLine(w, "  "+line); err != nil {
			return err
		}
	}
	return nil
}
