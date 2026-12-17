package report

import (
	"fmt"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// WAL retention overlaps between slots. Only the largest known range is meaningful.
func inactiveSlots(p Probe) string {
	var count, holders int
	largest := -1.0
	name, value := "", ""
	unknown := ""

	for _, s := range p.rows() {
		if s["active"] != false {
			continue
		}
		count++
		n, ok := number(s["retained_wal_bytes"])
		if !ok && !isNil(s["restart_lsn"]) {
			unknown = cell(s["slot_name"])
		} else if max(0, n) > largest {
			// A slot with no restart LSN has not reserved WAL.
			largest = max(0, n)
			name, value = cell(s["slot_name"]), shortSize(largest)
		}
		if !isNil(s["xmin"]) || !isNil(s["catalog_xmin"]) {
			holders++
		}
	}
	if unknown != "" {
		value, name = "unknown", unknown
	}
	prefix := fmt.Sprintf("inactive slots=%d  max_retained=%s  slot=", count, value)
	suffix := ""
	if holders > 0 {
		suffix = fmt.Sprintf("  xmin_holders=%d", holders)
	}
	return prefix + fitWidth(name, max(3, 74-len(prefix)-len(suffix))) + suffix
}

func (r *Report) statusTiming(masked bool) []string {
	var out []string
	for _, v := range r.Data[facts.StatusLockWaitID].rows() {
		age, ok := number(v["max_wait_s"])
		switch {
		case !ok:
			out = append(out, "lock_wait    unknown (no observed waitstart)")
		case v["covered"] != v["total"]:
			out = append(out, fmt.Sprintf("lock_wait    max_observed=%s  coverage=%v/%v", shortAge(age), v["covered"], v["total"]))
		default:
			out = append(out, "lock_wait    max="+shortAge(age)+"  source=sys_locks.waitstart")
		}
	}
	meta := r.Data[facts.WaitSummaryID].Meta
	if age, ok := number(meta["oldest_xact_s"]); ok {
		for _, f := range r.Findings {
			if f.ID == "status.oldest_xact" {
				return out
			}
		}
		label := "oldest_xact  "
		if masked {
			label += "visible="
		}
		out = append(out, label+shortAge(age)+"  state="+cell(meta["oldest_xact_state"]))
	}
	return out
}
