package report

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// waitsView is the waits text layout: what the sessions that are doing
// something wait on, biggest pile first; idle sessions, walsenders in main
// loop, and background processes are counted separately.
type waitsView struct{ summary facts.WaitSummary }

func (r *Report) SetWaits(w facts.WaitSummary) { r.waits = &waitsView{summary: w} }

// maxPIDs caps the pid list of one group; --json has them all.
const maxPIDs = 10

func (v *waitsView) write(r *Report, w io.Writer) error {
	pal := paletteFor(w)
	diagnosticSection(w, pal, "OVERVIEW")
	if v.summary.Status != facts.StatusOK {
		diagnosticStatus(w, facts.WaitSummaryID, v.summary.Status, v.summary.Reason)
		return nil
	}
	var shown []facts.Wait
	busy, idle, walsender, background, hidden, untracked := 0, 0, 0, 0, 0, 0
	for _, g := range v.summary.Rows {
		hidden += g.Masked
		rest := g.Sessions - g.Masked
		wsCount := min(rest, len(g.Walsenders))
		switch {
		case rest == 0:
		// Activity: a process idling in its main loop (walsender with
		// nothing to send, checkpointer between checkpoints, KSH workers),
		// whatever its state says. Separate walsenders from internal daemons.
		case g.WaitEventType != nil && *g.WaitEventType == "Activity":
			walsender += wsCount
			background += rest - wsCount
		case g.State != nil && *g.State == "idle":
			idle += rest
		// a background process (no state) not waiting on anything
		case g.State == nil && g.WaitEventType == nil:
			walsender += wsCount
			background += rest - wsCount
		case g.State != nil && *g.State == "disabled":
			untracked += rest // what it does is not reported
		default:
			// a background process with no wait event is working, not
			// stuck: the KES ksh writer running its metric query
			if g.WaitEventType == nil && len(g.Background) > 0 {
				walsender += len(g.Walsenders)
				background += len(g.Background) - len(g.Walsenders)
				rest -= len(g.Background)
				g.Sessions -= len(g.Background)
				g.PIDs = slices.DeleteFunc(slices.Clone(g.PIDs), func(p int32) bool { return slices.Contains(g.Background, p) })
				if rest <= 0 {
					continue
				}
			}
			// includes walsender / background processes waiting on a real wait
			// event (e.g. SyncRep, IO, buffer pin)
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
	unknown := hidden + untracked
	if unknown > 0 {
		diagnosticLine(w, pal, fmt.Sprintf("  active/waiting : %d visible (%d unknown: masked or untracked)", busy, unknown), "")
	} else {
		diagnosticLine(w, pal, fmt.Sprintf("  active/waiting : %d sessions", busy), "")
	}
	if len(shown) > 0 {
		diagnosticSection(w, pal, "ACTIVE / WAITING")
		cols := []TableCol{
			{Title: "wait_event", Align: AlignLeft},
			{Title: "sessions", Align: AlignRight},
			{Title: "state", Align: AlignLeft},
			{Title: "pids", Align: AlignLeft},
		}
		var rows [][]string
		for _, g := range shown {
			rows = append(rows, []string{
				waitLabel(g),
				fmt.Sprint(g.Sessions - g.Masked),
				waitStateLabel(g),
				pidList(g.PIDs),
			})
		}
		if err := writeAlignedTable(w, "  ", cols, rows, termWidth(w)); err != nil {
			return err
		}
	} else if unknown > 0 {
		diagnosticLine(w, pal, fmt.Sprintf("  No visible active or waiting sessions (%d hidden/untracked; state unknown)", unknown), "2")
	} else {
		diagnosticLine(w, pal, "  No active or waiting sessions observed", "2")
	}
	var parts []string
	if idle > 0 {
		parts = append(parts, fmt.Sprintf("%d idle", idle))
	}
	if walsender > 0 {
		parts = append(parts, plural(walsender, "walsender", "walsenders")+" (idle/main loop)")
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
		for _, part := range parts {
			diagnosticLine(w, pal, "  - "+part, "2")
		}
	}

	width := termWidth(w)
	if err := writeCompactFindings(w, pal, r.Findings, width); err != nil {
		return err
	}
	var nextEntries []nextEntry
	for _, g := range shown {
		if len(g.PIDs) > 0 && g.Masked == 0 {
			nextEntries = append(nextEntries, nextEntry{Command: fmt.Sprintf("kbdiag session %d", g.PIDs[0]), Note: "inspect session"})
			for _, group := range shown {
				if group.WaitEventType != nil && *group.WaitEventType == "Lock" {
					nextEntries = append(nextEntries, nextEntry{Command: "kbdiag lock --tree", Note: "inspect lock queues"})
					break
				}
			}
			break
		}
	}
	for _, f := range r.Findings {
		for _, n := range f.Next {
			nextEntries = append(nextEntries, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
		}
	}
	return writeNextSection(w, pal, r, nextEntries, width)
}

func waitStateLabel(g facts.Wait) string {
	rest := g.Sessions - g.Masked
	if len(g.Walsenders) > 0 && len(g.Walsenders) == rest {
		if g.State != nil {
			return cell(g.State) + " (walsender)"
		}
		return "(walsender)"
	}
	if g.State == nil {
		return "(background)"
	}
	return cell(g.State)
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
