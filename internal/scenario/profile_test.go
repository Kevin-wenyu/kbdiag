package scenario

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func strPtr(s string) *string   { return &s }
func f64Ptr(v float64) *float64 { return &v }

func TestProfileEdgeCasesAndContract(t *testing.T) {
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(10 * time.Second)
	r0 := t0.Add(-24 * time.Hour)
	r1 := t0.Add(5 * time.Second) // reset happened mid-window!
	lsn0, lsn1 := "0/1000000", "0/1100000"

	t.Run("stats_reset positive delta, zero denominators, track_io_timing=off, valid DB retained", func(t *testing.T) {
		cap := facts.ProfileCapture{
			RequestedDurationS: 10,
			Completion:         "complete",
			Settings:           facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackIOTiming: "off", TrackCounts: "on"},
			PeakBackends:       map[int64]int64{1: 8, 2: 4, 3: 1},
			SamplesRequested:   11,
			SamplesCompleted:   11,
			Baseline: &facts.ProfileDBSample{
				TakenAt: t0,
				WAL:     facts.ProfileLSNPoint{InRecovery: false, LSN: &lsn0},
				DBs: []facts.ProfileDBRow{
					{DatID: 1, Datname: "shop", NumBackends: 3, XactCommit: 100, BlksHit: 800, BlksRead: 200, BlkReadTimeMS: 50, StatsReset: &r0},
					// DB 2 resets mid-window AND still has higher commit count than t0 (positive delta after reset!).
					{DatID: 2, Datname: "reset_positive", NumBackends: 2, XactCommit: 50, StatsReset: &r0},
					// DB 3 has zero block accesses -> hit_ratio must be nil ("-"), not 0%/100%/NaN.
					{DatID: 3, Datname: "idle_zero", NumBackends: 1, XactCommit: 0, BlksHit: 0, BlksRead: 0, StatsReset: &r0},
				},
			},
			Latest: &facts.ProfileDBSample{
				TakenAt: t1,
				WAL:     facts.ProfileLSNPoint{InRecovery: false, LSN: &lsn1},
				DBs: []facts.ProfileDBRow{
					{DatID: 1, Datname: "shop", NumBackends: 5, XactCommit: 200, BlksHit: 900, BlksRead: 300, BlkReadTimeMS: 50, StatsReset: &r0},
					{DatID: 2, Datname: "reset_positive", NumBackends: 4, XactCommit: 500, StatsReset: &r1},
					{DatID: 3, Datname: "idle_zero", NumBackends: 1, XactCommit: 0, BlksHit: 0, BlksRead: 0, StatsReset: &r0},
				},
			},
			ActivitySamples: []facts.ProfileActivitySample{
				{TakenAt: t0, Status: facts.StatusOK, Groups: []facts.ProfileWaitGroup{
					{WaitEventType: strPtr("IO"), WaitEvent: strPtr("DataFileRead"), State: strPtr("active"), Sessions: 2, MaxWaitAgeS: f64Ptr(0.2)},
					{State: strPtr("idle"), Sessions: 5},
				}},
			},
		}
		rep := Profile(facts.Context{Role: "primary", User: "system", Location: "local"}, cap)
		checkContract(t, rep)
		// Because DB 2 reset mid-window -> coverage incomplete -> UNKNOWN (exit 3) when no WARN/FAIL.
		if rep.Verdict != rule.VerdictUNKNOWN || report.ExitCode(rep.Verdict) != 3 {
			t.Fatalf("expected UNKNOWN due to invalidated reset DB, got %s", rep.Verdict)
		}
		var out bytes.Buffer
		if err := rep.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		for _, want := range []string{"status sample  UNKNOWN", "WINDOW", "DATABASE DELTA", "WAIT SAMPLES", "1024 kB generated", "stats_reset changed"} {
			if !strings.Contains(text, want) {
				t.Fatalf("missing %q in:\n%s", want, text)
			}
		}
		// Check JSON zero denominator hit_ratio is null and track_io_timing=off blk_read_s is null.
		var jb bytes.Buffer
		if err := rep.WriteJSON(&jb); err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			Data map[string]report.Probe `json:"data"`
		}
		if err := json.Unmarshal(jb.Bytes(), &parsed); err != nil {
			t.Fatal(err)
		}
		dbRows := parsed.Data[facts.ProfileDBDeltaID].Rows
		if len(dbRows) != 3 {
			t.Fatalf("expected 3 db delta rows, got %d", len(dbRows))
		}
		// Verify reset_positive invalid row has valid=false and xact_commit=nil (not 450!).
		foundReset, foundZero := false, false
		for _, row := range dbRows {
			switch row[1] {
			case "reset_positive":
				foundReset = true
				if row[2] != false || row[6] != nil {
					t.Fatalf("reset DB must be invalid with nil delta: %v", row)
				}
			case "idle_zero":
				foundZero = true
				if row[2] != true || row[10] != nil || row[20] != nil {
					t.Fatalf("idle_zero hit_ratio/blk_read_s must be null: %v", row)
				}
			case "shop":
				if row[20] != nil { // track_io_timing=off
					t.Fatalf("track_io_timing=off must yield null blk_read_s: %v", row)
				}
			}
		}
		if !foundReset || !foundZero {
			t.Fatalf("missing expected rows in %v", dbRows)
		}
	})

	t.Run("standby NULL replay LSN and mid-window promotion", func(t *testing.T) {
		capNull := facts.ProfileCapture{
			RequestedDurationS: 5,
			Completion:         "complete",
			Settings:           facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackIOTiming: "on", TrackCounts: "on"},
			Baseline:           &facts.ProfileDBSample{TakenAt: t0, WAL: facts.ProfileLSNPoint{InRecovery: true, LSN: nil}},
			Latest:             &facts.ProfileDBSample{TakenAt: t0.Add(5 * time.Second), WAL: facts.ProfileLSNPoint{InRecovery: true, LSN: nil}},
			ActivitySamples:    []facts.ProfileActivitySample{{TakenAt: t0, Status: facts.StatusOK}},
		}
		repNull := Profile(facts.Context{Role: "standby"}, capNull)
		checkContract(t, repNull)
		var out bytes.Buffer
		_ = repNull.WriteText(&out)
		if !strings.Contains(out.String(), "standby replay LSN NULL") {
			t.Fatalf("expected NULL standby replay notice:\n%s", out.String())
		}

		capPromote := capNull
		capPromote.Baseline = &facts.ProfileDBSample{TakenAt: t0, WAL: facts.ProfileLSNPoint{InRecovery: true, LSN: &lsn0}}
		capPromote.Latest = &facts.ProfileDBSample{TakenAt: t1, WAL: facts.ProfileLSNPoint{InRecovery: false, LSN: &lsn1}}
		repPromo := Profile(facts.Context{Role: "standby"}, capPromote)
		if repPromo.Verdict != rule.VerdictUNKNOWN {
			t.Fatalf("expected UNKNOWN on mid-window promotion, got %s", repPromo.Verdict)
		}
	})

	t.Run("WARN overrides redacted/interrupted, lock waits, temp spill, deadlocks", func(t *testing.T) {
		capWarn := facts.ProfileCapture{
			RequestedDurationS: 10,
			Completion:         "interrupted",
			Reason:             "context canceled",
			Settings:           facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackIOTiming: "on", TrackCounts: "on"},
			PeakBackends:       map[int64]int64{1: 12},
			SamplesRequested:   11,
			SamplesCompleted:   4,
			Baseline: &facts.ProfileDBSample{
				TakenAt: t0,
				WAL:     facts.ProfileLSNPoint{InRecovery: false, LSN: &lsn0},
				DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "shop", Deadlocks: 0, TempBytes: 0, TempFiles: 0, BlkReadTimeMS: 100}},
			},
			Latest: &facts.ProfileDBSample{
				TakenAt: t0.Add(3 * time.Second),
				WAL:     facts.ProfileLSNPoint{InRecovery: false, LSN: &lsn1},
				DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "shop", Deadlocks: 2, TempBytes: 70 << 20, TempFiles: 4, BlkReadTimeMS: 1600}},
			},
			ActivitySamples: []facts.ProfileActivitySample{
				{TakenAt: t0, Status: facts.StatusOK, Groups: []facts.ProfileWaitGroup{
					{WaitEventType: strPtr("Lock"), WaitEvent: strPtr("relation"), State: strPtr("active"), Sessions: 2, MaxWaitAgeS: f64Ptr(11.5)},
					{Sessions: 3, Masked: 3},
				}},
				{TakenAt: t0.Add(time.Second), Status: facts.StatusOK, Groups: []facts.ProfileWaitGroup{
					{WaitEventType: strPtr("Lock"), WaitEvent: strPtr("relation"), State: strPtr("active"), Sessions: 2, MaxWaitAgeS: f64Ptr(12.5)},
				}},
				{TakenAt: t0.Add(2 * time.Second), Status: facts.StatusOK, Groups: []facts.ProfileWaitGroup{
					{WaitEventType: strPtr("Lock"), WaitEvent: strPtr("relation"), State: strPtr("active"), Sessions: 1, MaxWaitAgeS: f64Ptr(13.5)},
				}},
			},
		}
		t.Setenv("COLUMNS", "80")
		rep := Profile(facts.Context{Role: "primary", User: "kbdiag_ro", Location: "local"}, capWarn)
		checkContract(t, rep)
		if rep.Verdict != rule.VerdictWARN || report.ExitCode(rep.Verdict) != 1 {
			t.Fatalf("confirmed WARN must stay WARN (exit 1) even when interrupted+redacted, got %s", rep.Verdict)
		}
		if len(rep.Findings) != 3 {
			t.Fatalf("expected 3 WARN findings (deadlocks, temp_spill, lock_waits), got %+v", rep.Findings)
		}
		if len(rep.Redacted) == 0 {
			t.Fatalf("expected non-empty redacted list")
		}
		var out bytes.Buffer
		if err := rep.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		for _, want := range []string{"status sample  WARN", "REDACTED\n--------", "FINDINGS\n--------", "profile.deadlocks", "profile.temp_spill", "profile.lock_waits", "1.50s"} {
			if !strings.Contains(text, want) {
				t.Fatalf("missing %q in:\n%s", want, text)
			}
		}
		for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
			if len(line) > 80 {
				t.Fatalf("80-col width exceeded (%d): %q", len(line), line)
			}
			for _, b := range []byte(line) {
				if b < 32 || b > 126 {
					t.Fatalf("non-ASCII byte %x in line %q", b, line)
				}
			}
		}
	})

	t.Run("partial failed wait sample reports UNKNOWN never OK", func(t *testing.T) {
		capPartialErr := facts.ProfileCapture{
			RequestedDurationS: 10,
			Completion:         "complete",
			Settings:           facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackIOTiming: "off", TrackCounts: "on"},
			PeakBackends:       map[int64]int64{1: 1},
			SamplesRequested:   2,
			SamplesCompleted:   2,
			Baseline: &facts.ProfileDBSample{
				TakenAt: t0,
				WAL:     facts.ProfileLSNPoint{InRecovery: false, LSN: &lsn0, Status: facts.StatusOK},
				DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "app", NumBackends: 1, XactCommit: 10, StatsReset: &r0}},
			},
			Latest: &facts.ProfileDBSample{
				TakenAt: t1,
				WAL:     facts.ProfileLSNPoint{InRecovery: false, LSN: &lsn1, Status: facts.StatusOK},
				DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "app", NumBackends: 1, XactCommit: 20, StatsReset: &r0}},
			},
			ActivitySamples: []facts.ProfileActivitySample{
				{TakenAt: t0, Status: facts.StatusOK, Groups: []facts.ProfileWaitGroup{{State: strPtr("idle"), Sessions: 1}}},
				{TakenAt: t1, Status: facts.StatusError, Reason: "statement timeout"},
			},
		}
		rep := Profile(facts.Context{Role: "primary", User: "system", Location: "local"}, capPartialErr)
		checkContract(t, rep)
		if rep.Verdict != rule.VerdictUNKNOWN || report.ExitCode(rep.Verdict) != 3 {
			t.Fatalf("expected UNKNOWN when any activity sample fails, got %s", rep.Verdict)
		}
		var out bytes.Buffer
		if err := rep.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "1 failed samples") {
			t.Fatalf("expected failed wait sample note in text:\n%s", out.String())
		}
	})

	t.Run("WAL error reports UNKNOWN never OK", func(t *testing.T) {
		capWalErr := facts.ProfileCapture{
			RequestedDurationS: 10,
			Completion:         "complete",
			Settings:           facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackIOTiming: "off", TrackCounts: "on"},
			PeakBackends:       map[int64]int64{1: 1},
			SamplesRequested:   2,
			SamplesCompleted:   2,
			Baseline: &facts.ProfileDBSample{
				TakenAt: t0,
				WAL:     facts.ProfileLSNPoint{Status: facts.StatusError, Reason: "wal query failed"},
				DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "app", NumBackends: 1, XactCommit: 10, StatsReset: &r0}},
			},
			Latest: &facts.ProfileDBSample{
				TakenAt: t1,
				WAL:     facts.ProfileLSNPoint{InRecovery: false, LSN: &lsn1, Status: facts.StatusOK},
				DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "app", NumBackends: 1, XactCommit: 20, StatsReset: &r0}},
			},
			ActivitySamples: []facts.ProfileActivitySample{
				{TakenAt: t0, Status: facts.StatusOK},
			},
		}
		rep := Profile(facts.Context{Role: "primary", User: "system", Location: "local"}, capWalErr)
		checkContract(t, rep)
		if rep.Verdict != rule.VerdictUNKNOWN || report.ExitCode(rep.Verdict) != 3 {
			t.Fatalf("expected UNKNOWN when WAL probe fails, got %s", rep.Verdict)
		}
		var out bytes.Buffer
		if err := rep.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "unavailable (wal query failed)") {
			t.Fatalf("expected WAL error reason in text:\n%s", out.String())
		}
	})
}

func TestProfileGoldens(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(10 * time.Second)
	r0 := t0.Add(-24 * time.Hour)
	lsn0, lsn1 := "0/1000000", "0/2000000"

	makeCap := func(inRecovery bool, deadlocks int64, tempBytes int64) facts.ProfileCapture {
		return facts.ProfileCapture{
			RequestedDurationS: 10,
			Completion:         "complete",
			Settings:           facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackIOTiming: "on", TrackCounts: "on"},
			PeakBackends:       map[int64]int64{1: 6},
			SamplesRequested:   11,
			SamplesCompleted:   11,
			Baseline: &facts.ProfileDBSample{
				TakenAt: t0,
				WAL:     facts.ProfileLSNPoint{Status: facts.StatusOK, InRecovery: inRecovery, LSN: &lsn0},
				DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "shop", NumBackends: 3, XactCommit: 100, BlksHit: 900, BlksRead: 100, BlkReadTimeMS: 50, StatsReset: &r0}},
			},
			Latest: &facts.ProfileDBSample{
				TakenAt: t1,
				WAL:     facts.ProfileLSNPoint{Status: facts.StatusOK, InRecovery: inRecovery, LSN: &lsn1},
				DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "shop", NumBackends: 5, XactCommit: 350, Deadlocks: deadlocks, TempBytes: tempBytes, BlksHit: 1900, BlksRead: 150, BlkReadTimeMS: 120, StatsReset: &r0}},
			},
			ActivitySamples: []facts.ProfileActivitySample{
				{TakenAt: t0, Status: facts.StatusOK, Groups: []facts.ProfileWaitGroup{
					{WaitEventType: strPtr("IO"), WaitEvent: strPtr("DataFileRead"), State: strPtr("active"), Sessions: 2, MaxWaitAgeS: f64Ptr(0.2)},
					{State: strPtr("idle"), Sessions: 4},
				}},
			},
		}
	}

	cPrimary := v02Context("primary", "system", "local")
	t.Run("primary", func(t *testing.T) {
		assertGolden(t, "profile_primary", Profile(cPrimary, makeCap(false, 0, 0)))
	})
	t.Run("warn", func(t *testing.T) {
		assertGolden(t, "profile_warn", Profile(cPrimary, makeCap(false, 2, 128<<20)))
	})
	t.Run("standby", func(t *testing.T) {
		cStandby := v02Context("standby", "system", "local")
		assertGolden(t, "profile_standby", Profile(cStandby, makeCap(true, 0, 0)))
	})
}
