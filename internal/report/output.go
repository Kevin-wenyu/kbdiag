package report

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func (r *Report) commandHeader(cmd, endpoint string, info map[string]any) string {
	c := r.Context
	if endpoint == "" {
		endpoint = c.Endpoint
	}
	if endpoint == "" || strings.HasPrefix(endpoint, "/tmp/.s.KINGBASE.") {
		endpoint = c.Location
		if port, ok := strings.CutPrefix(c.Endpoint, "/tmp/.s.KINGBASE."); ok && info["port"] == nil {
			endpoint += ":" + port
		} else if info["port"] != nil {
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
	return fmt.Sprintf("%s %s  %s  %s@%s%s  %s", cmd, r.Verdict, c.Role, c.User, endpoint, db, stamp)
}

func (r *Report) nextLines(commands []string, width, limit int) []string {
	out := []string{"", "NEXT"}
	seen := map[string]bool{}
	for _, cmd := range commands {
		full, ok := r.formatNextCommand(cmd)
		if !ok || seen[full] || escapeControl(full) != full || (r.Command == "status" && displayWidth(full)+2 > width) {
			continue
		}
		seen[full] = true
		out = append(out, wrapShellTokens("  ", full, "    ", width)...)
		if len(seen) == limit {
			break
		}
	}
	if len(seen) == 0 {
		return append(out, "  # Preserve the original connection flags. Inspect --json for details.")
	}
	return out
}

type outputAlert struct {
	level rule.Level
	line  string
	note  string
}

func probeLabel(id string) string {
	switch id {
	case facts.SQLTopID:
		return "statements"
	case facts.SQLShowID:
		return "sql_profile"
	case facts.SQLShowActiveID:
		return "active_sessions"
	case facts.ParamsChangedID:
		return "parameters"
	case "inst.identity":
		return "identity"
	case CheckDomainsID:
		return "domains"
	case "inst.downstreams", "repl.downstreams":
		return "replication"
	case "inst.disk":
		return "data_disk"
	case facts.StatusWALDiskID:
		return "wal_disk"
	case "inst.databases":
		return "databases"
	case "inst.info":
		return "instance"
	case "inst.upstream":
		return "receiver"
	case facts.TxnFeedbackID:
		return "repl_feedback"
	case facts.TxnPreparedID:
		return "prepared"
	case facts.TxnHorizonID:
		return "horizon"
	case facts.TxnHorizonHoldersID:
		return "horizon_holders"
	case facts.TxnTargetID:
		return "target"
	case facts.TxnLongID, facts.SessionActivityID:
		return "sessions"
	case facts.LockListID:
		return "locks"
	case facts.LockListID + ".wait_s":
		return "wait_time"
	case facts.LockListID + ".blocked_by":
		return "blockers"
	case facts.ProfileWindowID:
		return "window"
	case facts.ProfileDBDeltaID:
		return "database_delta"
	case facts.ProfileWaitsID:
		return "wait_samples"
	case facts.ProgressListID:
		return "operations"
	case facts.ProgressCheckpointID:
		return "checkpoint_progress"
	case facts.WaitSummaryID:
		return "clients"
	case facts.StatusLockWaitID:
		return "lock_wait"
	case "license.info":
		return "license"
	case "repl.replay":
		return "replay"
	case facts.ReplSyncID:
		return "sync_repl"
	case facts.SlotListID:
		return "slots"
	case facts.ArchiveStatusID:
		return "archive"
	case facts.ClusterNodesID:
		return "cluster"
	case facts.ClusterEventsID:
		return "cluster_events"
	case facts.ClusterSyncID:
		return "cluster_sync"
	case facts.WALPositionID:
		return "wal_pos"
	case facts.ObjSummaryID:
		return "objects"
	case facts.ObjTablesID:
		return "tables"
	case facts.ObjIndexesID:
		return "indexes"
	case facts.ObjIndexDetailID, "obj.index_detail":
		return "index_detail"
	case facts.TableInfoID:
		return "relation"
	case facts.TableSizeID:
		return "storage"
	case facts.TableStatsID:
		return "statistics"
	case facts.TableIndexesID:
		return "table_indexes"
	case facts.PartitionSummaryID:
		return "partitions"
	case facts.PartitionNodesID:
		return "partition_tree"
	case facts.PartitionSchemasID:
		return "leaf_schemas"
	case facts.PartitionBoundsID:
		return "bounds"
	case facts.SeqListID:
		return "sequences"
	case "maint.scope":
		return "scope"
	case facts.VacuumTablesID:
		return "vacuum_tables"
	case facts.VacuumProgressID:
		return "vacuum_running"
	case facts.FreezeTablesID:
		return "freeze_tables"
	case facts.FreezeDatabasesID:
		return "freeze_databases"
	case facts.FreezeLimitsID:
		return "freeze_limits"
	case facts.VacuumSettingsID:
		return "vacuum_settings"
	case facts.SpaceDiskID:
		return "disk"
	case facts.SpaceTablespacesID:
		return "tablespaces"
	case facts.SpaceWALID:
		return "sys_wal"
	case facts.ArchiveReadyID:
		return "archive_queue"
	case facts.CheckpointStatsID:
		return "checkpoint_stats"
	case facts.CheckpointLastID:
		return "last_checkpoint"
	case facts.CheckpointSettingsID:
		return "checkpoint_cfg"
	case facts.SlotDetailID:
		return "slot"
	default:
		return id
	}
}

func (r *Report) missingProbes() map[string]string {
	missing := map[string]string{}
	for id, p := range r.Data {
		if p.Status == facts.StatusSkipped || p.Status == facts.StatusError {
			reason := reasonOf(p)
			if strings.HasPrefix(reason, "inst.info was not collected") {
				reason = "missing instance info"
			}
			if reason == "table.info was not collected" {
				reason = "missing relation metadata"
			}
			switch r.Command {
			case "top", "sql.show", "inst.summary", "params", "license", "check", "profile", "progress", "waits", "maint.summary", "vacuum", "freeze", "space", "space.db", "space.tablespace", "obj.summary", "obj.tables", "obj.indexes", "obj.partition", "table", "seq":
			// These views rely on the header for the full failure reason.
			default:
				if strings.HasPrefix(reason, "insufficient_privilege:") {
					reason = "insufficient_privilege"
				}
			}
			missing[id] = reason
		}
	}
	// Deduplicate field-level entries per (probe, reason) before summing across reasons.
	type probeReason struct{ probe, reason string }
	redByReason := map[probeReason]int{}
	for _, red := range r.Redacted {
		if red.ProbeID == facts.ParamsChangedID && red.RowsAffected == 0 && missing[red.ProbeID] == "" {
			missing[red.ProbeID] = "limited privileges (superuser-only parameters hidden)"
		}
		k := probeReason{red.ProbeID, red.Reason}
		if red.RowsAffected > redByReason[k] {
			redByReason[k] = red.RowsAffected
		}
	}
	redTotals := map[string]int{}
	for k, n := range redByReason {
		redTotals[k.probe] += n
	}
	for id, n := range redTotals {
		msg := fmt.Sprintf("masked=%d", n)
		if why := missing[id]; why != "" {
			msg = why + "; " + msg
		}
		missing[id] = msg
	}
	return missing
}

func (r *Report) coverageLines(missing map[string]string) []string {
	var coverage []string
	byReason := map[string]map[string]bool{}
	for id, why := range missing {
		label := probeLabel(id)
		if byReason[why] == nil {
			byReason[why] = map[string]bool{}
		}
		byReason[why][label] = true
	}
	for why, set := range byReason {
		var labels []string
		for label := range set {
			labels = append(labels, label)
		}
		sort.Strings(labels)
		coverage = append(coverage, "UNKNOWN  "+strings.Join(labels, ", ")+": "+why)
	}
	sort.Strings(coverage)
	if r.Verdict == rule.VerdictUNKNOWN && len(coverage) == 0 {
		coverage = append(coverage, "UNKNOWN  incomplete evidence (see --json)")
	}
	return coverage
}

func alertLines(alerts []outputAlert, coverage []string, room int) []string {
	var lines []string
	totalLines := len(coverage)
	for _, a := range alerts {
		totalLines++
		if a.note != "" {
			totalLines++
		}
	}
	avail := room
	if totalLines > room {
		avail = room - 1
	}
	shown, used := 0, 0
	for _, a := range alerts {
		need := 1
		if a.note != "" {
			need = 2
		}
		if shown > 0 && used+need > avail {
			break
		}
		lines = append(lines, a.line)
		if a.note != "" {
			lines = append(lines, a.note)
		}
		used += need
		shown++
	}
	inc := min(len(coverage), max(avail-used, 0))
	lines = append(lines, coverage[:inc]...)
	if shown < len(alerts) || inc < len(coverage) {
		var hiddenFail, hiddenWarn int
		for _, a := range alerts[shown:] {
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
		if hiddenCov := len(coverage) - inc; hiddenCov > 0 {
			label := "incomplete probes"
			if hiddenCov == 1 {
				label = "incomplete probe"
			}
			moreParts = append(moreParts, fmt.Sprintf("%d %s", hiddenCov, label))
		}
		lines = append(lines, "More  "+strings.Join(moreParts, ", ")+"  (see --json)")
	}
	return lines
}

func viewLine(s string, width int) []string {
	indent := len(s) - len(strings.TrimLeft(s, " "))
	return wrapPlainText(escapeControl(s), strings.Repeat(" ", min(indent+2, width/2)), width)
}

func sessionIdentity(s facts.Session) string {
	if s.Masked() {
		return "?"
	}
	addr := fullCell(s.ClientAddr)
	if deref(s.ClientAddr) == "" {
		if kindOf(s) == kindBackground {
			return fullCell(s.Usename) + "/" + fullCell(s.Datname)
		}
		addr = "local"
	}
	return fullCell(s.Usename) + "@" + addr + "/" + fullCell(s.Datname)
}

func (r *Report) viewHeader(cmd string, width int, missing map[string]string) []string {
	var info map[string]any
	if port := r.targetContext().Port; port != 0 {
		info = map[string]any{"port": port}
	}
	lines := viewLine(r.commandHeader(cmd, r.Context.Endpoint, info), width)
	var alerts []outputAlert
	for _, level := range []rule.Level{rule.LevelFAIL, rule.LevelWARN} {
		for _, f := range r.Findings {
			if f.Level == level {
				msg := f.Symptom
				if f.ID == "lock.waiting" && len(f.Evidence) > 0 {
					if pid, ok := f.Evidence[0].Fields["waiter_pid"].(int32); ok {
						msg = fmt.Sprintf("PID %d reached the lock wait threshold", pid)
					}
				}
				a := outputAlert{level: level, line: string(level) + "  " + msg}
				if cause := deref(f.Cause); cause != "" {
					a.note = "  Cause: " + cause
				}
				alerts = append(alerts, a)
			}
		}
	}
	for _, s := range append(alertLines(alerts, nil, 6), r.coverageLines(missing)...) {
		lines = append(lines, viewLine(s, width)...)
	}
	return lines
}
