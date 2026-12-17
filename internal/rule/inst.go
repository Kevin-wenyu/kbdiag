package rule

import (
	"fmt"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/units"
)

// Waits only reports; it has no threshold in v0.1. Hidden sessions keep the
// verdict from reading OK.
func Waits(w facts.WaitSummary) Result {
	judge, unknown := collected(w.Status)
	if judge && len(w.Redacted()) > 0 {
		unknown = true
	}
	return Result{Verdict: verdictOf(nil, unknown)}
}

// Status preserves the connection and upstream checks shared by instance summaries.
func Status(i facts.InstInfo, d facts.InstDatabases, n facts.InstDownstreams, u facts.InstUpstream) Result {
	judge, unknown := collected(i.Status)
	for _, st := range []facts.Status{d.Status, n.Status} {
		_, x := collected(st)
		unknown = unknown || x
	}
	var fs []Finding
	if judge {
		for _, x := range i.Rows {
			if f, ok := connections(x); ok {
				fs = append(fs, f)
			}
		}
	}
	f, ok, x := upstream(u)
	if ok {
		fs = append(fs, f)
	}
	return Result{Verdict: verdictOf(fs, unknown || x), Findings: fs}
}

// connections fails once every slot ordinary users may open is taken. Short
// of that there is no objective line: how full is too full depends on the
// application, so nothing is reported.
func connections(x facts.Info) (Finding, bool) {
	usable := x.Usable()
	if usable <= 0 || x.Connections < usable {
		return Finding{}, false
	}
	return Finding{
		ID:    "inst.connections",
		Level: LevelFAIL,
		Symptom: fmt.Sprintf("%d connections in use, reaching the %d ordinary users may open (max_connections %d minus %d reserved for superusers): ordinary users can no longer connect",
			x.Connections, usable, x.MaxConnections, x.SuperuserReserved),
		Evidence: []Evidence{{ProbeID: facts.InstInfoID, Fields: map[string]any{
			"connections": x.Connections, "max_connections": x.MaxConnections, "superuser_reserved_connections": x.SuperuserReserved,
		}}},
		Next: []Next{{Kind: "verify", Command: "kbdiag session", Note: "who holds the connections: the summary at the top counts them by user, database, application and client"}},
	}, true
}

// upstream warns when a standby receives no WAL: today's queries still run,
// but if the primary fails now there is no up-to-date standby to take over.
// A receiver that says streaming is stuck when nothing has come for longer
// than wal_receiver_timeout (user 2026-09-27, option B): a working receiver
// asks the sender for a reply at half of it, even from a quiet primary, and
// reconnects after all of it, so only a stopped or blocked one gets past it.
func upstream(u facts.InstUpstream) (f Finding, found, unknown bool) {
	judge, unknown := collected(u.Status)
	if !judge {
		return Finding{}, false, unknown
	}
	next := []Next{{Kind: "verify", Command: "kbdiag ha slots", Note: "run on the primary: is this standby's slot inactive?"}}
	if len(u.Rows) == 0 {
		return Finding{
			ID:       "inst.upstream",
			Level:    LevelWARN,
			Symptom:  "no WAL receiver on this standby. Primary-to-standby gap unknown.",
			Evidence: []Evidence{{ProbeID: facts.InstUpstreamID, Fields: map[string]any{"status": nil}}},
			Next:     next,
		}, true, false
	}
	for _, x := range u.Rows {
		if x.Status == nil {
			return Finding{}, false, true
		}
		if *x.Status == "streaming" {
			if x.LastMsgAgeS == nil || x.WALReceiverTimeoutS == nil || *x.WALReceiverTimeoutS <= 0 || *x.LastMsgAgeS <= *x.WALReceiverTimeoutS {
				continue
			}
			return Finding{
				ID:    "inst.upstream",
				Level: LevelWARN,
				Symptom: fmt.Sprintf("WAL receiver stale: last_msg=%s > wal_receiver_timeout=%s. Primary-to-standby gap unknown.",
					units.Duration(*x.LastMsgAgeS), units.Duration(*x.WALReceiverTimeoutS)),
				Evidence: []Evidence{{ProbeID: facts.InstUpstreamID, Fields: map[string]any{
					"status": *x.Status, "sender_host": x.SenderHost, "sender_port": x.SenderPort, "slot_name": x.SlotName,
					"last_msg_age_s": *x.LastMsgAgeS, "wal_receiver_timeout_s": *x.WALReceiverTimeoutS,
				}}},
				Next: next,
			}, true, false
		}
		return Finding{
			ID:      "inst.upstream",
			Level:   LevelWARN,
			Symptom: fmt.Sprintf("WAL receiver state=%s on this standby. Primary-to-standby gap unknown.", *x.Status),
			Evidence: []Evidence{{ProbeID: facts.InstUpstreamID, Fields: map[string]any{
				"status": *x.Status, "sender_host": x.SenderHost, "sender_port": x.SenderPort, "slot_name": x.SlotName,
			}}},
			Next: next,
		}, true, false
	}
	return Finding{}, false, false
}

// Slots flags inactive replication slots: nothing consumes them, yet they
// keep WAL and, with an xmin, hold back the vacuum horizon. WARN: the harm
// (a full disk, bloat, no up-to-date standby) comes later, not now.
func Slots(l facts.SlotList) Result {
	judge, unknown := collected(l.Status)
	if !judge {
		return Result{Verdict: verdictOf(nil, unknown)}
	}
	var fs []Finding
	for _, s := range l.Rows {
		if s.Active {
			continue
		}
		symptom := fmt.Sprintf("replication slot %s is inactive, ", s.Name)
		switch {
		case s.RetainedWALBytes == nil && s.RestartLSN == nil:
			symptom += "retaining no WAL"
		case s.RetainedWALBytes == nil:
			symptom += "retained WAL unknown"
		default:
			// a standby's replay can pass restart_lsn for a moment
			symptom += "retaining " + units.Bytes(max(0, float64(*s.RetainedWALBytes))) + " WAL"
		}
		if s.Xmin != nil {
			symptom += fmt.Sprintf(", xmin %d holding back the vacuum horizon", *s.Xmin)
		}
		if s.CatalogXmin != nil { // logical slots: holds back vacuum of system catalogs
			symptom += fmt.Sprintf(", catalog_xmin %d holding back the system catalogs' horizon", *s.CatalogXmin)
		}
		nextNote := "run on this slot's downstream node (usually a standby): if it cannot connect, the node is down; inst.upstream warns when it has no receiver, the receiver is not streaming, or nothing has come for longer than wal_receiver_timeout"
		if s.Type == "logical" {
			nextNote = "verify the downstream logical replication subscriber/consumer is running; on a physical standby, kbdiag status checks inst.upstream"
		}
		fs = append(fs, Finding{
			ID:      "slot.inactive",
			Level:   LevelWARN,
			Symptom: symptom,
			Evidence: []Evidence{{ProbeID: facts.SlotListID, Fields: map[string]any{
				"slot_name": s.Name, "active": s.Active, "xmin": s.Xmin, "catalog_xmin": s.CatalogXmin, "retained_wal_bytes": s.RetainedWALBytes,
			}}},
			Next: []Next{{Kind: "verify", Command: "kbdiag status", Note: nextNote}},
		})
	}
	return Result{Verdict: verdictOf(fs, unknown), Findings: fs}
}

// StatusDisk uses df's non-root capacity, including the filesystem reserve.
func StatusDisk(d facts.InstDisk) Result    { return statusDisk(d, facts.InstDiskID, "data") }
func StatusWALDisk(d facts.InstDisk) Result { return statusDisk(d, facts.StatusWALDiskID, "WAL") }
func statusDisk(d facts.InstDisk, id, kind string) Result {
	judge, unknown := collected(d.Status)
	var fs []Finding
	if judge {
		if len(d.Rows) == 0 {
			unknown = true
		}
		for _, row := range d.Rows {
			capacity := float64(row.UsedBytes) + float64(row.AvailBytes)
			if capacity <= 0 {
				unknown = true
				continue
			}
			pct := float64(row.UsedBytes) * 100 / capacity
			if pct < 90 {
				continue
			}
			level := LevelWARN
			if pct >= 95 {
				level = LevelFAIL
			}
			fs = append(fs, Finding{ID: id, Level: level,
				Symptom:  fmt.Sprintf(kind+" filesystem is %.1f%% used: running out of disk space can stop database writes", pct),
				Evidence: []Evidence{{ProbeID: id, Fields: map[string]any{"used_bytes": row.UsedBytes, "avail_bytes": row.AvailBytes, "total_bytes": row.TotalBytes}}},
				Next:     []Next{{Kind: "verify", Command: "kbdiag space", Note: "inspect disk, WAL and database usage before reclaiming space"}},
			})
		}
	}
	return Result{Verdict: verdictOf(fs, unknown), Findings: fs}
}

// OldestXact reports the oldest visible client transaction. Waits handles masking.
func OldestXact(w facts.WaitSummary) (facts.Wait, Result) {
	var oldest facts.Wait
	if w.Status == facts.StatusOK {
		for _, g := range w.Rows {
			if g.Clients > 0 && g.State != nil && *g.State != "disabled" && g.OldestXactS != nil && (oldest.OldestXactS == nil || *g.OldestXactS > *oldest.OldestXactS) {
				oldest = g
			}
		}
	}
	if oldest.OldestXactS == nil || *oldest.OldestXactS < Defaults.XactWarnS {
		return oldest, Result{Verdict: VerdictOK}
	}
	return oldest, Result{Verdict: VerdictWARN, Findings: []Finding{{
		ID: "status.oldest_xact", Level: LevelWARN,
		Symptom:  fmt.Sprintf("oldest visible transaction open for %s, state=%s", units.Duration(*oldest.OldestXactS), *oldest.State),
		Evidence: []Evidence{{ProbeID: facts.WaitSummaryID, Fields: map[string]any{"oldest_xact_s": *oldest.OldestXactS, "state": *oldest.State, "threshold_s": Defaults.XactWarnS}}},
		Next:     []Next{{Kind: "verify", Command: "kbdiag txn", Note: "inspect the oldest visible transaction"}},
	}}}
}
