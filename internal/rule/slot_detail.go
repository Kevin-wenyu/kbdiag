package rule

import (
	"fmt"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func SlotDrill(target string, list facts.SlotList, detail facts.SlotDetail) Result {
	if detail.Status != facts.StatusOK {
		return Result{Verdict: VerdictUNKNOWN}
	}
	if len(detail.Rows) == 0 {
		fs := []Finding{{ID: "slot.not_found", Level: LevelOK, Symptom: fmt.Sprintf("replication slot %q was not found", target), Evidence: []Evidence{{ProbeID: facts.SlotDetailID, Fields: map[string]any{"slot_name": target}}}}}
		return Result{Verdict: verdictOf(fs, true), Findings: fs}
	}
	var fs []Finding
	for _, s := range detail.Rows {
		// Reuse the list rule's WAL and vacuum-horizon explanation for this target.
		base := Slots(facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: s.Name, Type: s.Type, Active: s.Active, ActivePID: s.ActivePID, Xmin: s.Xmin, CatalogXmin: s.CatalogXmin, XminAge: s.XminAge, RestartLSN: s.RestartLSN, RetainedWALBytes: s.RetainedWALBytes}}})
		for _, f := range base.Findings {
			for i := range f.Evidence {
				f.Evidence[i].ProbeID = facts.SlotDetailID
			}
			if s.Xmin != nil {
				f.Next = append(f.Next, Next{Kind: "verify", Command: fmt.Sprintf("kbdiag txn --xid %d", *s.Xmin), Note: "inspect the transaction or snapshot horizon retained by this slot"})
			} else if s.CatalogXmin != nil {
				f.Next = append(f.Next, Next{Kind: "verify", Command: fmt.Sprintf("kbdiag txn --xid %d", *s.CatalogXmin), Note: "inspect the catalog snapshot horizon retained by this logical slot"})
			}
			fs = append(fs, f)
		}
		if s.WALStatus != nil && (*s.WALStatus == "lost" || *s.WALStatus == "unreserved") {
			level := LevelWARN
			if *s.WALStatus == "lost" {
				level = LevelFAIL
			}
			fs = append(fs, Finding{ID: "slot.wal_lost", Level: level, Symptom: fmt.Sprintf("replication slot %s has wal_status=%s: required WAL is no longer reserved", s.Name, *s.WALStatus), Evidence: []Evidence{{ProbeID: facts.SlotDetailID, Fields: map[string]any{"slot_name": s.Name, "wal_status": *s.WALStatus, "retained_wal_bytes": s.RetainedWALBytes}}}, Next: []Next{{Kind: "verify", Command: "kbdiag wal", Note: "inspect retained WAL and verify the downstream consumer's recovery requirements"}}})
		}
	}
	return Result{Verdict: verdictOf(fs, list.Status != facts.StatusOK), Findings: fs}
}
