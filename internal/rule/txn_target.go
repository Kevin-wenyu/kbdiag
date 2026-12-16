package rule

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// ParseTxnDrillFlags validates txn drill arguments without trimming either ID.
func ParseTxnDrillFlags(xidSet bool, rawXID string, gidSet bool, rawGID string) (kind string, xid uint64, gid string, err error) {
	if xidSet && gidSet {
		return "", 0, "", fmt.Errorf("--xid and --gid are mutually exclusive")
	}
	if xidSet {
		if rawXID == "" {
			return "", 0, "", fmt.Errorf("--xid must not be empty")
		}
		x, err := strconv.ParseUint(rawXID, 10, 64)
		if err != nil || x == 0 {
			return "", 0, "", fmt.Errorf("invalid --xid %q", rawXID)
		}
		return "xid", x, "", nil
	}
	if gidSet {
		if rawGID == "" {
			return "", 0, "", fmt.Errorf("--gid must not be empty")
		}
		return "gid", 0, rawGID, nil
	}
	return "", 0, "", nil
}

// TxnTargetInput carries full unfiltered facts plus typed selector and thresholds.
type TxnTargetInput struct {
	Kind       string
	XID        uint64
	GID        string
	Activity   facts.SessionActivity
	Prepared   facts.TxnPrepared
	Locks      facts.LockList
	Slots      *facts.SlotList
	Thresholds Thresholds
}

// TxnTargetAnalysis captures both owner/horizon matching and definite lock relations
// using full cluster evidence so scenario filtering and rule judgment never diverge.
type TxnTargetAnalysis struct {
	Target          facts.TxnTargetRow
	OwnerSessions   []facts.Session
	HorizonSessions []facts.Session
	MatchedPrepared []facts.Prepared
	RelatedSlots    []facts.Slot
	RelevantLocks   []facts.Lock
	DefiniteWaits   []facts.Lock
	Ambiguous2PCs   []facts.Lock
}

// AnalyzeTxnTarget matches one XID or GID against full cluster evidence while
// strictly isolating owner rows from horizon-reference rows.
func AnalyzeTxnTarget(in TxnTargetInput) TxnTargetAnalysis {
	row := facts.TxnTargetRow{
		TargetKind:    in.Kind,
		MatchKind:     "none",
		OwnerPIDs:     []int32{},
		HorizonRefs:   []string{},
		BlockingPIDs:  []int32{},
		BlockedByPIDs: []int32{},
	}
	if in.Kind == "xid" {
		s := strconv.FormatUint(in.XID, 10)
		row.TargetXID = &s
	} else if in.Kind == "gid" {
		g := in.GID
		row.TargetGID = &g
	}

	var out TxnTargetAnalysis
	ownerPIDSet := map[int32]bool{}
	horizonPIDSet := map[int32]bool{}
	preparedXIDSet := map[uint64]bool{}

	switch in.Kind {
	case "xid":
		if in.Activity.Status == facts.StatusOK {
			for _, s := range in.Activity.Rows {
				if s.BackendXID != nil && *s.BackendXID == in.XID {
					if !ownerPIDSet[s.PID] {
						ownerPIDSet[s.PID] = true
						row.OwnerPIDs = append(row.OwnerPIDs, s.PID)
					}
					out.OwnerSessions = append(out.OwnerSessions, s)
				} else if s.BackendXmin != nil && *s.BackendXmin == in.XID {
					ref := fmt.Sprintf("session:%d(backend_xmin)", s.PID)
					if !slices.Contains(row.HorizonRefs, ref) {
						row.HorizonRefs = append(row.HorizonRefs, ref)
					}
					if !horizonPIDSet[s.PID] {
						horizonPIDSet[s.PID] = true
						out.HorizonSessions = append(out.HorizonSessions, s)
					}
				}
			}
		}
		if in.Prepared.Status == facts.StatusOK {
			for _, p := range in.Prepared.Rows {
				if p.Transaction == in.XID {
					out.MatchedPrepared = append(out.MatchedPrepared, p)
					preparedXIDSet[p.Transaction] = true
				}
			}
		}
		if in.Slots != nil && in.Slots.Status == facts.StatusOK {
			for _, s := range in.Slots.Rows {
				matched := false
				if s.Xmin != nil && *s.Xmin == in.XID {
					ref := fmt.Sprintf("slot:%s(xmin)", s.Name)
					if !slices.Contains(row.HorizonRefs, ref) {
						row.HorizonRefs = append(row.HorizonRefs, ref)
					}
					matched = true
				}
				if s.CatalogXmin != nil && *s.CatalogXmin == in.XID {
					ref := fmt.Sprintf("slot:%s(catalog_xmin)", s.Name)
					if !slices.Contains(row.HorizonRefs, ref) {
						row.HorizonRefs = append(row.HorizonRefs, ref)
					}
					matched = true
				}
				if matched {
					out.RelatedSlots = append(out.RelatedSlots, s)
				}
			}
		}
	case "gid":
		if in.Prepared.Status == facts.StatusOK {
			for _, p := range in.Prepared.Rows {
				if p.GID == in.GID {
					out.MatchedPrepared = append(out.MatchedPrepared, p)
					preparedXIDSet[p.Transaction] = true
				}
			}
		}
		if len(out.MatchedPrepared) > 0 && in.Activity.Status == facts.StatusOK {
			for _, s := range in.Activity.Rows {
				if s.BackendXID != nil && preparedXIDSet[*s.BackendXID] {
					if !ownerPIDSet[s.PID] {
						ownerPIDSet[s.PID] = true
						row.OwnerPIDs = append(row.OwnerPIDs, s.PID)
					}
					out.OwnerSessions = append(out.OwnerSessions, s)
				}
			}
		}
	}

	if len(out.MatchedPrepared) > 0 {
		p := out.MatchedPrepared[0]
		g, o, d, a := p.GID, p.Owner, p.Database, p.AgeS
		row.PreparedGID, row.PreparedOwner, row.PreparedDatabase, row.PreparedAgeS = &g, &o, &d, &a
	}

	if len(out.OwnerSessions) > 0 || len(out.MatchedPrepared) > 0 {
		row.MatchKind = "owner"
	} else if len(row.HorizonRefs) > 0 {
		row.MatchKind = "horizon_reference"
	}

	if in.Locks.Status == facts.StatusOK && row.MatchKind == "owner" {
		solePrepared := in.Prepared.Status == facts.StatusOK && len(in.Prepared.Rows) == 1
		multiPrepared := in.Prepared.Status == facts.StatusOK && len(in.Prepared.Rows) > 1

		for _, l := range in.Locks.Rows {
			relevant := false
			definiteWait := false
			ambiguousPrepared := false

			// Target's own locks (session owner or 2PC held locks).
			if l.PID != nil && ownerPIDSet[*l.PID] {
				relevant = true
				if !l.Granted {
					definiteWait = true
					for _, b := range l.Blockers() {
						if !slices.Contains(row.BlockedByPIDs, b) {
							row.BlockedByPIDs = append(row.BlockedByPIDs, b)
						}
					}
				}
			}
			if l.PID == nil && l.Granted && l.XID != nil {
				if tx, err := strconv.ParseUint(*l.XID, 10, 64); err == nil && preparedXIDSet[tx] {
					relevant = true
				}
			}

			// Waiters blocked by the target owner sessions or target prepared xact.
			if !l.Granted {
				blockers := l.Blockers()
				for _, b := range blockers {
					if b != facts.PreparedBlocker && ownerPIDSet[b] {
						relevant = true
						definiteWait = true
						if l.PID != nil && !slices.Contains(row.BlockingPIDs, *l.PID) {
							row.BlockingPIDs = append(row.BlockingPIDs, *l.PID)
						}
					}
				}
				if len(out.MatchedPrepared) > 0 && slices.Contains(blockers, facts.PreparedBlocker) {
					if solePrepared {
						relevant = true
						definiteWait = true
						if l.PID != nil && !slices.Contains(row.BlockingPIDs, *l.PID) {
							row.BlockingPIDs = append(row.BlockingPIDs, *l.PID)
						}
					} else if multiPrepared {
						ambiguousPrepared = true
					}
				}
			}

			if relevant {
				out.RelevantLocks = append(out.RelevantLocks, l)
			}
			if definiteWait {
				out.DefiniteWaits = append(out.DefiniteWaits, l)
			}
			if ambiguousPrepared {
				out.Ambiguous2PCs = append(out.Ambiguous2PCs, l)
			}
		}
	}

	out.Target = row
	return out
}

// TxnTarget judges one XID or GID from full cluster evidence without letting
// missing/ambiguous evidence overwrite confirmed WARN/FAIL findings.
func TxnTarget(in TxnTargetInput) Result {
	th := in.Thresholds
	if th == (Thresholds{}) {
		th = Defaults
	}
	a := AnalyzeTxnTarget(in)

	var fs []Finding
	unknown := false

	// Missing/partial collection downgrades OK -> UNKNOWN, never masking WARN/FAIL.
	if in.Activity.Status != facts.StatusOK {
		unknown = true
	}
	if in.Locks.Status != facts.StatusOK && in.Locks.Status != facts.StatusNotApplicable {
		unknown = true
	}
	if in.Locks.Status == facts.StatusOK && in.Locks.EdgesPartial {
		unknown = true
	}
	if in.Prepared.Status != facts.StatusOK && in.Prepared.Status != facts.StatusNotApplicable {
		unknown = true
	}
	if in.Slots == nil || (in.Slots.Status != facts.StatusOK && in.Slots.Status != facts.StatusNotApplicable) {
		unknown = true
	}

	if in.Kind == "gid" && in.Prepared.Status == facts.StatusNotApplicable {
		fs = append(fs, Finding{
			ID:       "txn.gid_standby_na",
			Level:    LevelOK,
			Symptom:  "prepared 2PC transactions are only visible on the primary",
			Evidence: txnTargetEvidence(a.Target),
		})
		return Result{Verdict: verdictOf(fs, true), Findings: fs}
	}

	switch a.Target.MatchKind {
	case "horizon_reference":
		fs = append(fs, Finding{
			ID:      "txn.horizon_reference",
			Level:   LevelOK,
			Symptom: fmt.Sprintf("XID %d has no active transaction owner; retained as snapshot/VACUUM horizon by %s", in.XID, strings.Join(a.Target.HorizonRefs, ", ")),
			Evidence: []Evidence{{ProbeID: facts.TxnTargetID, Fields: map[string]any{
				"target_xid":   strconv.FormatUint(in.XID, 10),
				"horizon_refs": a.Target.HorizonRefs,
			}}},
		})
		for _, s := range a.RelatedSlots {
			if !s.Active {
				fs = append(fs, Finding{
					ID:      "slot.inactive",
					Level:   LevelWARN,
					Symptom: fmt.Sprintf("replication slot %s holding horizon %d is inactive", s.Name, in.XID),
					Evidence: []Evidence{{ProbeID: facts.SlotListID, Fields: map[string]any{
						"slot_name": s.Name, "active": s.Active, "xmin": s.Xmin, "catalog_xmin": s.CatalogXmin, "retained_wal_bytes": s.RetainedWALBytes,
					}}},
					Next: []Next{{Kind: "verify", Command: fmt.Sprintf("kbdiag ha slots %s", s.Name), Note: "inspect the inactive slot holding this XID horizon"}},
				})
			}
		}
		return Result{Verdict: verdictOf(fs, unknown), Findings: fs}

	case "none":
		fs = append(fs, Finding{
			ID:       "txn.not_found",
			Level:    LevelOK,
			Symptom:  fmt.Sprintf("no target %s was found", in.Kind),
			Evidence: txnTargetEvidence(a.Target),
		})
		if in.Kind == "xid" && in.Prepared.Status == facts.StatusNotApplicable {
			fs = append(fs, Finding{
				ID:      "txn.prepared_standby_note",
				Level:   LevelOK,
				Symptom: "prepared 2PC transactions are only visible on the primary",
			})
		}
		return Result{Verdict: verdictOf(fs, true), Findings: fs}
	}

	// Owner match: evaluate long-running session owners (preserving masked/untracked semantics).
	for _, s := range a.OwnerSessions {
		if s.Masked() || s.Untracked() {
			unknown = true
			continue
		}
		if s.XactAgeS == nil || *s.XactAgeS < th.XactWarnS {
			continue
		}
		state := "-"
		if s.State != nil {
			state = *s.State
		}
		fs = append(fs, Finding{
			ID:      "txn.long",
			Level:   LevelWARN,
			Symptom: fmt.Sprintf("owner session %d has had a transaction open for %.0fs, now %s", s.PID, *s.XactAgeS, state),
			Evidence: []Evidence{{ProbeID: facts.SessionActivityID, Fields: map[string]any{
				"pid": s.PID, "state": s.State, "xact_age_s": *s.XactAgeS, "backend_xid": s.BackendXID, "backend_xmin": s.BackendXmin,
			}}},
			Next: []Next{{Kind: "verify", Command: fmt.Sprintf("kbdiag session %d", s.PID), Note: "inspect the owner session, locks held, and wait state"}},
		})
	}

	// Evaluate matched prepared transactions using the configured threshold.
	for _, p := range a.MatchedPrepared {
		if p.AgeS < th.PreparedWarnS {
			continue
		}
		note := fmt.Sprintf("check the 2PC coordinator in database %s for the intended outcome before COMMIT PREPARED or ROLLBACK PREPARED", p.Database)
		if strings.IndexFunc(p.GID, unicode.IsControl) >= 0 {
			note = "the gid has control characters and the text shows it escaped: take the raw gid from JSON and check the 2PC coordinator before commit or rollback"
		}
		fs = append(fs, Finding{
			ID:      "txn.prepared",
			Level:   LevelWARN,
			Symptom: fmt.Sprintf("two-phase transaction %s prepared %.0fs ago and not finished, holding back the vacuum horizon", p.GID, p.AgeS),
			Evidence: []Evidence{{ProbeID: facts.TxnPreparedID, Fields: map[string]any{
				"gid": p.GID, "owner": p.Owner, "database": p.Database, "age_s": p.AgeS, "transaction": p.Transaction,
			}}},
			Next: []Next{{Kind: "verify", Command: "kbdiag txn --json", Note: note}},
		})
	}

	// Evaluate confirmed target lock waits (target waiting or definite downstream waiters).
	if in.Locks.Status == facts.StatusOK && len(a.DefiniteWaits) > 0 {
		waitRes := Locks(facts.LockList{
			Status:        facts.StatusOK,
			Rows:          a.DefiniteWaits,
			WaitEstimated: in.Locks.WaitEstimated,
			EdgesPartial:  in.Locks.EdgesPartial,
		}, th)
		fs = append(fs, waitRes.Findings...)
		if waitRes.Verdict == VerdictUNKNOWN {
			unknown = true
		}
	}

	// Honest uncertainty when multiple concurrent 2PCs prevent attributing blocked_by=[0].
	for _, l := range a.Ambiguous2PCs {
		unknown = true
		fs = append(fs, Finding{
			ID:      "txn.prepared_blocker_ambiguous",
			Level:   LevelOK,
			Symptom: "blocked by prepared transaction (sys_blocking_pids=0; multiple 2PC active, may be this GID or another concurrent 2PC)",
			Evidence: []Evidence{{ProbeID: facts.LockListID, Fields: map[string]any{
				"pid": l.PID, "blocked_by": []int32{facts.PreparedBlocker}, "relation": l.Relation, "locktype": l.Locktype,
			}}},
		})
	}

	return Result{Verdict: verdictOf(fs, unknown), Findings: fs}
}

func txnTargetEvidence(row facts.TxnTargetRow) []Evidence {
	return []Evidence{{ProbeID: facts.TxnTargetID, Fields: map[string]any{
		"target_kind": row.TargetKind,
		"target_xid":  row.TargetXID,
		"target_gid":  row.TargetGID,
	}}}
}
