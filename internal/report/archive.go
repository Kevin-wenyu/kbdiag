package report

import (
	"fmt"
	"io"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// archiveView is the wal archive text layout (v2.5 constitution): settings
// with the command redacted, the archiver's two counters with their last
// WAL, then what waits in archive_status.
type archiveView struct{ s facts.ArchiveStatus }

func (r *Report) SetArchive(s facts.ArchiveStatus) {
	v := &archiveView{s: facts.RedactArchive(s)}
	r.constitution = v.write
}

func (v *archiveView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	if err := writeConstitutionHeader(w, r, "wal archive", width, r.missingProbes()); err != nil {
		return err
	}
	if err := v.writeSettings(r, w); err != nil {
		return err
	}
	if err := v.writeQueue(r, w); err != nil {
		return err
	}
	return writeConstitutionNext(w, r, nil, width, 4)
}

func (v *archiveView) writeSettings(r *Report, w io.Writer) error {
	if v.s.Status != facts.StatusOK || len(v.s.Rows) == 0 {
		return nil
	}
	if err := viewSection(w, "SETTINGS"); err != nil {
		return err
	}
	a := v.s.Rows[0]
	mode := fullCell(a.Mode)
	switch {
	case a.Mode == "off":
		mode += "  (archiving is off)"
	case r.Context.Role == "standby" && a.Mode != "always":
		mode += "  (a standby archives only with always)"
	}
	items := []viewKVItem{{Key: "archive_mode", Value: mode}}
	if a.Mode != "off" {
		cmd := "(empty)"
		if a.Command != nil && *a.Command != "" {
			cmd = fullCell(*a.Command)
		}
		items = append(items, viewKVItem{Key: "archive_command", Value: cmd})
	}
	timeout := fmt.Sprintf("%ds", a.TimeoutS)
	if a.TimeoutS == 0 {
		timeout = "0 (off)"
	}
	items = append(items, viewKVItem{Key: "archive_timeout", Value: timeout})
	if err := writeViewKV(w, items); err != nil {
		return err
	}
	last := "none recorded"
	if a.LastArchivedTime != nil {
		last = a.LastArchivedTime.Format(time.RFC3339)
	}
	if err := sessionLine(w, fmt.Sprintf("  last reported success: %s", last)); err != nil {
		return err
	}
	if a.LastFailedTime != nil {
		if err := sessionLine(w, fmt.Sprintf("  last reported failure: %s", a.LastFailedTime.Format(time.RFC3339))); err != nil {
			return err
		}
	}
	return sessionLine(w, "  Recoverability unverified: verify archived WAL and restore tests.")
}

// writeQueue renders the archiver counters (one row per status, as in the
// old layout) and the pending .ready/.done counts.
func (v *archiveView) writeQueue(r *Report, w io.Writer) error {
	if v.s.Status == facts.StatusOK && len(v.s.Rows) > 0 {
		a := v.s.Rows[0]
		since := ""
		if a.StatsReset != nil {
			since = "  (counting since " + a.StatsReset.Format(time.RFC3339) + ")"
		}
		if err := viewSection(w, "ARCHIVER"+since); err != nil {
			return err
		}
		rows := [][]string{
			archiverRow("archived", a.ArchivedCount, a.LastArchivedWAL, a.LastArchivedAgeS),
			archiverRow("failed", a.FailedCount, a.LastFailedWAL, a.LastFailedAgeS),
		}
		if err := writeTableWithSublines(w, "  ", paletteFor(w),
			[]string{"STATUS", "COUNT", "LAST_WAL", "AGE"}, rows, nil,
			AlignLeft, AlignRight, AlignLeft, AlignRight); err != nil {
			return err
		}
	}
	p := r.Data[facts.ArchiveReadyID]
	if p.Status != facts.StatusOK || len(p.Rows) == 0 {
		return nil
	}
	if err := viewSection(w, "QUEUE"); err != nil {
		return err
	}
	row := p.rows()[0]
	ready, _ := number(row["ready"])
	done, _ := number(row["done"])
	items := []viewKVItem{
		{Key: ".ready", Value: fmt.Sprint(int64(ready))},
		{Key: ".done", Value: fmt.Sprint(int64(done))},
	}
	if age, ok := number(row["oldest_ready_age_s"]); ok && ready > 0 {
		ageStr := duration(age)
		if age < 0 {
			ageStr = "clock skew"
		}
		items = append(items, viewKVItem{Key: "oldest .ready age", Value: ageStr})
	}
	return writeViewKV(w, items)
}

func archiverRow(what string, n int64, wal *string, age *float64) []string {
	walStr := "-"
	ageStr := "-"
	if wal != nil {
		walStr = fullCell(*wal)
		if age != nil && *age < 0 {
			ageStr = "clock skew"
		} else {
			ageStr = ago(age)
		}
	}
	return []string{what, fmt.Sprint(n), walStr, ageStr}
}
