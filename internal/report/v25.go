package report

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// The v2.5 "output constitution" views (ha, ha repl, ha slots, ha cluster,
// wal, wal archive, wal checkpoint) own their whole text output: a single
// viewHeader line with top FAIL/WARN/UNKNOWN alerts, plain section titles,
// aligned tables and KV rows that keep UTF-8 (escapeControl only, no
// \uXXXX escaping), and NEXT commands at the bottom. They bypass
// renderDomainBody entirely; the Report.constitution func renders everything.

// writeConstitutionHeader prints the shared header block.
func writeConstitutionHeader(w io.Writer, r *Report, cmd string, width int, missing map[string]string) error {
	for _, id := range []string{facts.ReplReplayID, facts.ReplSyncID,
		facts.WALPositionID, facts.SpaceWALID, facts.ArchiveStatusID, facts.ArchiveReadyID,
		facts.CheckpointLastID, facts.CheckpointStatsID, facts.CheckpointSettingsID,
		facts.InstInfoID, facts.LicenseInfoID, facts.VacuumSettingsID, facts.FreezeLimitsID, "maint.scope",
	} {
		if p := r.Data[id]; p.Status == facts.StatusOK && len(p.Rows) == 0 {
			missing[id] = "no row returned"
		}
	}
	if missing[facts.ClusterSyncID] == "cluster.nodes was not collected" {
		missing[facts.ClusterSyncID] = "cluster metadata unavailable"
	}
	_, err := fmt.Fprintln(w, strings.Join(r.viewHeader(cmd, width, missing), "\n"))
	return err
}

// viewSection prints a bare uppercase section title, like "WAITING FOR",
// preceded by a blank line and wrapped like any other output line.
func viewSection(w io.Writer, title string) error {
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	for _, l := range viewLine(title, termWidth(w)) {
		if _, err := fmt.Fprintln(w, l); err != nil {
			return err
		}
	}
	return nil
}

// viewKVItem is one aligned "key : value" row.
type viewKVItem struct {
	Key   string
	Value string
}

// writeViewKV prints aligned key : value rows. Values keep UTF-8; only
// control/bidi characters are escaped (viewLine). Empty values show "-".
func writeViewKV(w io.Writer, items []viewKVItem) error {
	return writeKVRows(w, items, false)
}

func writeKVRows(w io.Writer, items []viewKVItem, preserveSpaces bool) error {
	width := termWidth(w)
	kw := 0
	for _, it := range items {
		kw = max(kw, len(it.Key))
	}
	for _, it := range items {
		v := it.Value
		if v == "" {
			v = "-"
		}
		line := fmt.Sprintf("  %-*s : %s", kw, it.Key, v)
		if preserveSpaces && displayWidth(escapeControl(line)) > width {
			if err := writeDefinition(w, "  ", line[2:], width); err != nil {
				return err
			}
			continue
		}
		for _, l := range viewLine(line, width) {
			if _, err := fmt.Fprintln(w, l); err != nil {
				return err
			}
		}
	}
	return nil
}

// Preserve the destination note for commands that must run on a different host.
func otherNode(note string) bool { return strings.HasPrefix(note, "run on ") }

func writeConstitutionNext(w io.Writer, r *Report, commands []string, width, limit int) error {
	var steps []Next
	for _, f := range r.Findings {
		for _, n := range f.Next {
			if n.Command != "" || n.SQL != "" || n.Note != "" {
				steps = append(steps, n)
			}
		}
	}
	if len(steps) == 0 {
		if len(commands) == 0 {
			return nil
		}
		_, err := fmt.Fprintln(w, strings.Join(r.nextLines(commands, width, limit), "\n"))
		return err
	}
	for _, cmd := range commands {
		steps = append(steps, Next{Command: cmd})
	}
	return writeNextSteps(w, r, steps, width, limit)
}

func writeNextSteps(w io.Writer, r *Report, steps []Next, width, limit int) error {
	var out strings.Builder
	out.WriteString("\nNEXT\n")
	seen := map[string]bool{}
	for _, step := range steps {
		cmd := normalizePublicCommand(step.Command)
		step.Note = normalizePublicNote(step.Note)
		key := cmd
		if cmd == "" {
			if step.SQL == "" {
				cleanNote := strings.Join(strings.Fields(escapeControl(step.Note)), " ")
				if cleanNote == "" {
					continue
				}
				key = "note\x00" + cleanNote
				step.Note = cleanNote
			} else {
				step.SQL = escapeControl(step.SQL)
				key = "sql\x00" + step.SQL
			}
		} else if otherNode(step.Note) {
			key += "\n" + step.Note
		} else {
			full, ok := r.formatNextCommand(cmd)
			if !ok {
				continue
			}
			cmd, key = full, full
		}
		if seen[key] || escapeControl(cmd) != cmd {
			continue
		}
		if limit > 0 && len(seen) == limit {
			if r.Command == "maint.summary" {
				writeWrappedCommentLines(&out, "More guidance in --json", "  # ", width)
			}
			break
		}
		seen[key] = true
		if cmd == "" {
			if step.SQL == "" {
				writeWrappedCommentLines(&out, step.Note, "  # ", width)
			} else {
				writeRawSQLNext(&out, "  ", step.SQL, step.Note, width)
			}
		} else {
			writeRawShellNext(&out, palette{}, "  ", cmd, step.Note, width)
		}
	}
	if len(seen) == 0 {
		out.WriteString("  # Preserve the original connection flags. Inspect --json for details.\n")
	}
	_, err := io.WriteString(w, out.String())
	return err
}

func writeRawSQLNext(w io.Writer, prefix, sqlText, comment string, width int) {
	cleanComment := strings.Join(strings.Fields(escapeControl(comment)), " ")
	if cleanComment == "" {
		for _, line := range wrapPlainText(prefix+sqlText, "    ", width) {
			fmt.Fprintln(w, line)
		}
		return
	}
	single := fmt.Sprintf("%s%s  # %s", prefix, sqlText, cleanComment)
	if width <= 0 || displayWidth(single) <= width {
		fmt.Fprintln(w, single)
		return
	}
	for _, line := range wrapPlainText(prefix+sqlText, "    ", width) {
		fmt.Fprintln(w, line)
	}
	writeWrappedCommentLines(w, cleanComment, "    # ", width)
}

// upstreamProbeRow returns the first inst.upstream row as a column map, or
// nil when the probe has no usable row.
func upstreamProbeRow(r *Report) map[string]any {
	p := r.Data[facts.InstUpstreamID]
	if p.Status != facts.StatusOK || len(p.Rows) == 0 {
		return nil
	}
	return p.rows()[0]
}

// receivedTLI reads the received_tli column of an inst.upstream probe row;
// missing/NULL reports "" so callers can show "-".
func receivedTLI(row map[string]any) string {
	if row == nil {
		return ""
	}
	if v, ok := number(row["received_tli"]); ok {
		return fmt.Sprintf("%d", int64(v))
	}
	return ""
}

// Only a complete WAL segment name identifies a timeline.
func parseWALFileTLI(name string) (uint32, bool) {
	var segment [12]byte
	if len(name) != hex.EncodedLen(len(segment)) {
		return 0, false
	}
	if _, err := hex.Decode(segment[:], []byte(name)); err != nil {
		return 0, false
	}
	tli := binary.BigEndian.Uint32(segment[:4])
	return tli, tli != 0
}
