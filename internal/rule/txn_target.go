package rule

import (
	"fmt"
	"slices"
	"strconv"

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

// TxnTarget builds a pure judgment for a target XID or GID.
// The variadic form accepts the typed inputs in the scenario and keeps pure
// rule tests independent of probe or connection packages.
func TxnTarget(args ...any) Result {
	kind, _ := argString(args, 0)
	var xid uint64
	var gid string
	var activity facts.SessionActivity
	var prepared facts.TxnPrepared
	var locks facts.LockList
	var slots *facts.SlotList
	for _, a := range args {
		switch v := a.(type) {
		case uint64:
			xid = v
		case string:
			if v == "xid" || v == "gid" {
				kind = v
			} else if kind == "gid" && gid == "" {
				gid = v
			}
		case facts.SessionActivity:
			activity = v
		case facts.TxnPrepared:
			prepared = v
		case facts.LockList:
			locks = v
		case *facts.SlotList:
			slots = v
		}
	}
	if kind == "" {
		kind, gid = argString(args, 0)
	}

	var fs []Finding
	owners := []int32{}
	horizons := []string{}
	matchKind := "none"

	if kind == "xid" {
		for _, s := range activity.Rows {
			if s.BackendXID != nil && *s.BackendXID == xid {
				if !slices.Contains(owners, s.PID) {
					owners = append(owners, s.PID)
				}
			} else if s.BackendXmin != nil && *s.BackendXmin == xid {
				horizons = append(horizons, fmt.Sprintf("session:%d(backend_xmin)", s.PID))
			}
		}
		for _, p := range prepared.Rows {
			if p.Transaction == xid {
				matchKind = "owner"
			}
		}
		if len(owners) > 0 || matchKind == "owner" {
			matchKind = "owner"
		} else if len(horizons) > 0 {
			matchKind = "horizon_reference"
		}
		if slots != nil {
			for _, s := range slots.Rows {
				if s.Xmin != nil && *s.Xmin == xid {
					horizons = append(horizons, fmt.Sprintf("slot:%s(xmin)", s.Name))
				}
				if s.CatalogXmin != nil && *s.CatalogXmin == xid {
					horizons = append(horizons, fmt.Sprintf("slot:%s(catalog_xmin)", s.Name))
				}
			}
			if matchKind == "none" && len(horizons) > 0 {
				matchKind = "horizon_reference"
			}
		}
	} else if kind == "gid" {
		for _, p := range prepared.Rows {
			if p.GID == gid {
				matchKind = "owner"
				break
			}
		}
	}

	if matchKind == "horizon_reference" {
		fs = append(fs, Finding{
			ID:       LevelOKID("txn.horizon_reference"),
			Level:    LevelOK,
			Symptom:  fmt.Sprintf("XID %d is retained as a transaction snapshot/VACUUM horizon reference, not a transaction owner", xid),
			Evidence: []Evidence{{ProbeID: facts.SessionActivityID, Fields: map[string]any{"target_xid": xid, "horizon_refs": horizons}}},
		})
		return Result{Verdict: VerdictOK, Findings: fs}
	}

	unknown := false
	if prepared.Status == facts.StatusNotApplicable && kind == "gid" {
		fs = append(fs, Finding{
			ID: "txn.gid_standby_na", Level: LevelOK,
			Symptom: "prepared 2PC transactions are only visible on the primary",
		})
		unknown = true
	}
	if matchKind == "none" {
		fs = append(fs, Finding{ID: "txn.not_found", Level: LevelOK,
			Symptom: fmt.Sprintf("no target %s was found", kind)})
		unknown = true
		if kind == "xid" && prepared.Status == facts.StatusNotApplicable {
			fs = append(fs, Finding{ID: "txn.prepared_standby_note", Level: LevelOK,
				Symptom: "prepared 2PC transactions are only visible on the primary"})
		}
	}
	if matchKind == "owner" {
		if kind == "xid" {
			for _, s := range activity.Rows {
				if s.BackendXID != nil && *s.BackendXID == xid && s.XactAgeS != nil {
					// The existing long-transaction threshold judgment is intentionally
					// invoked only for owner rows.
					if *s.XactAgeS >= Defaults.XactWarnS {
						fs = append(fs, Finding{ID: "txn.long", Level: LevelWARN,
							Symptom:  fmt.Sprintf("owner session %d has had a transaction open for %.0fs", s.PID, *s.XactAgeS),
							Evidence: []Evidence{{ProbeID: facts.SessionActivityID, Fields: map[string]any{"pid": s.PID, "backend_xid": xid, "xact_age_s": *s.XactAgeS}}},
							Next:     []Next{{Kind: "verify", Command: fmt.Sprintf("kbdiag session %d", s.PID)}}})
					}
				}
			}
			for _, p := range prepared.Rows {
				if p.Transaction == xid && p.AgeS >= Defaults.PreparedWarnS {
					fs = append(fs, Finding{ID: "txn.prepared", Level: LevelWARN,
						Symptom:  fmt.Sprintf("two-phase transaction %s was prepared %.0fs ago", p.GID, p.AgeS),
						Evidence: []Evidence{{ProbeID: facts.TxnPreparedID, Fields: map[string]any{"gid": p.GID, "transaction": p.Transaction}}}})
				}
			}
		} else {
			for _, p := range prepared.Rows {
				if p.GID == gid && p.AgeS >= Defaults.PreparedWarnS {
					fs = append(fs, Finding{ID: "txn.prepared", Level: LevelWARN,
						Symptom:  fmt.Sprintf("two-phase transaction %s was prepared %.0fs ago", p.GID, p.AgeS),
						Evidence: []Evidence{{ProbeID: facts.TxnPreparedID, Fields: map[string]any{"gid": p.GID, "transaction": p.Transaction}}}})
				}
			}
		}
		if locks.Status == facts.StatusOK {
			ambiguousPrepared := len(prepared.Rows) > 1
			for _, l := range locks.Rows {
				if !l.Granted && slices.Contains(l.BlockedBy, facts.PreparedBlocker) {
					if ambiguousPrepared {
						fs = append(fs, Finding{
							ID: "txn.prepared_blocker_ambiguous", Level: LevelOK,
							Symptom:  "blocked by prepared transaction (sys_blocking_pids=0; multiple 2PC active, may be this GID or another concurrent 2PC)",
							Evidence: []Evidence{{ProbeID: facts.LockListID, Fields: map[string]any{"blocked_by": []int32{0}, "relation": l.Relation, "locktype": l.Locktype}}},
						})
					}
				}
			}
		}
	}
	if locks.EdgesPartial {
		unknown = true
	}
	return Result{Verdict: verdictOf(fs, unknown), Findings: fs}
}

// LevelOKID is kept local and avoids introducing a LevelUNKNOWN constant.
func LevelOKID(id string) string { return id }

func argString(args []any, index int) (string, string) {
	if len(args) == 0 {
		return "", ""
	}
	s, _ := args[index].(string)
	if s == "xid" || s == "gid" {
		return s, ""
	}
	return "", s
}
