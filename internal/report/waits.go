package report

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// waitsView is the waits text layout (plan 2026-09-26-polish-remaining,
// stage 5): what the sessions that are doing something wait on, biggest
// pile first; idle sessions and background processes only counted.
type waitsView struct{ summary facts.WaitSummary }

func (r *Report) SetWaits(w facts.WaitSummary) { r.waits = &waitsView{summary: w} }

// maxPIDs caps the pid list of one group; --json has them all.
const maxPIDs = 10

func (v *waitsView) write(w io.Writer) error {
	pal := paletteFor(w)
	diagnosticSection(w, pal, "OVERVIEW")
	if v.summary.Status != facts.StatusOK {
		diagnosticStatus(w, facts.WaitSummaryID, v.summary.Status, v.summary.Reason)
		return nil
	}
	var shown []facts.Wait
	busy, idle, background, hidden, untracked := 0, 0, 0, 0, 0
	for _, g := range v.summary.Rows {
		hidden += g.Masked
		rest := g.Sessions - g.Masked
		switch {
		case rest == 0:
		// Activity: a process idling in its main loop (walsender with
		// nothing to send, checkpointer between checkpoints, KSH workers),
		// whatever its state says
		case g.WaitEventType != nil && *g.WaitEventType == "Activity":
			background += rest
		case g.State != nil && *g.State == "idle":
			idle += rest
		// a background process (no state) not waiting on anything
		case g.State == nil && g.WaitEventType == nil:
			background += rest
		case g.State != nil && *g.State == "disabled":
			untracked += rest // what it does is not reported
		default:
			// a background process with no wait event is working, not
			// stuck: the KES ksh writer running its metric query
			if g.WaitEventType == nil && len(g.Background) > 0 {
				background += len(g.Background)
				rest -= len(g.Background)
				g.Sessions -= len(g.Background)
				g.PIDs = slices.DeleteFunc(slices.Clone(g.PIDs), func(p int32) bool { return slices.Contains(g.Background, p) })
				if rest == 0 {
					continue
				}
			}
			// includes background processes stuck on a real wait (a
			// checkpointer on IO, the startup process on a buffer pin)
			busy += rest
			shown = append(shown, g)
		}
	}
	sort.SliceStable(shown, func(i, j int) bool {
		a, b := shown[i], shown[j]
		if a.Sessions != b.Sessions {
			return a.Sessions > b.Sessions
		}
		if aa, ba := isActive(a), isActive(b); aa != ba {
			return aa
		}
		if waitLabel(a) != waitLabel(b) {
			return waitLabel(a) < waitLabel(b)
		}
		return cell(a.State) < cell(b.State)
	})
	diagnosticLine(w, pal, fmt.Sprintf("  active/waiting : %d sessions", busy), "")
	if len(shown) > 0 {
		diagnosticSection(w, pal, "ACTIVE / WAITING")
	}
	if len(shown) > 0 {
		for _, g := range shown {
			state := cell(g.State)
			if g.State == nil {
				state = "(background)"
			}
			style := "1"
			if g.WaitEventType != nil && *g.WaitEventType == "Lock" {
				style = "1;33"
			}
			diagnosticLine(w, pal, fmt.Sprintf("  +- %s | %d sessions | %s", waitLabel(g), g.Sessions-g.Masked, state), style)
			diagnosticLine(w, pal, "     > PIDs: "+pidList(g.PIDs), "")
		}
	} else {
		diagnosticLine(w, pal, "  No active or waiting sessions observed", "2")
	}
	var parts []string
	if idle > 0 {
		parts = append(parts, fmt.Sprintf("%d idle", idle))
	}
	if background > 0 {
		parts = append(parts, fmt.Sprintf("%d background", background))
	}
	// we cannot tell whether these are idle: not "not idle" either
	if hidden > 0 {
		parts = append(parts, fmt.Sprintf("%d hidden (state unknown)", hidden))
	}
	if untracked > 0 {
		parts = append(parts, fmt.Sprintf("%d untracked (state unknown)", untracked))
	}
	if len(parts) > 0 {
		diagnosticSection(w, pal, "COUNTED ONLY")
	}
	if len(parts) > 0 {
		for _, part := range parts {
			diagnosticLine(w, pal, "  - "+part, "2")
		}
	}

	for _, g := range shown {
		if len(g.PIDs) > 0 && g.Masked == 0 {
			diagnosticSection(w, pal, "NEXT")
			diagnosticLine(w, pal, fmt.Sprintf("  - inspect session: kbdiag session %d", g.PIDs[0]), "")
			for _, group := range shown {
				if group.WaitEventType != nil && *group.WaitEventType == "Lock" {
					diagnosticLine(w, pal, "  - inspect lock queues: kbdiag lock --tree", "")
					break
				}
			}
			break
		}
	}

	return nil
}

func isActive(g facts.Wait) bool { return g.State != nil && *g.State == "active" }

// waitLabel is "type:event"; a session executing (active, or in a
// fastpath function call) without a wait event is running.
func waitLabel(g facts.Wait) string {
	switch {
	case g.WaitEventType != nil:
		return cell(g.WaitEventType) + ":" + cell(g.WaitEvent)
	case isActive(g) || (g.State != nil && *g.State == "fastpath function call"):
		return "(running)"
	}
	return "-"
}

func pidList(pids []int32) string {
	var s []string
	for i, p := range pids {
		if i == maxPIDs {
			s = append(s, fmt.Sprintf("... (+%d)", len(pids)-maxPIDs))
			break
		}
		s = append(s, fmt.Sprint(p))
	}
	return strings.Join(s, " ")
}
