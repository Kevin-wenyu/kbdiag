package probe

import (
	"context"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

type mockProfileSampler struct {
	settings      facts.ProfileSettings
	onSnapshot    func(idx int, ctx context.Context) (facts.ProfileDBSample, facts.ProfileActivitySample, facts.Status, string)
	snapshotCalls int
}

func (m *mockProfileSampler) Settings(ctx context.Context) facts.ProfileSettings {
	return m.settings
}

func (m *mockProfileSampler) Snapshot(ctx context.Context, _ string) (facts.ProfileDBSample, facts.ProfileActivitySample, facts.Status, string) {
	m.snapshotCalls++
	return m.onSnapshot(m.snapshotCalls, ctx)
}

func TestRunProfileCompleteAndCancelledPartial(t *testing.T) {
	t.Run("complete 2 ticks", func(t *testing.T) {
		lsn0, lsn2 := "0/1000000", "0/1001000"
		sampler := &mockProfileSampler{
			settings: facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackIOTiming: "on", TrackCounts: "on"},
			onSnapshot: func(idx int, ctx context.Context) (facts.ProfileDBSample, facts.ProfileActivitySample, facts.Status, string) {
				lsn := lsn0
				if idx >= 3 {
					lsn = lsn2
				}
				return facts.ProfileDBSample{
					TakenAt: time.Unix(int64(idx), 0),
					DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "app", NumBackends: int64(idx + 1), XactCommit: int64(idx * 10)}},
					WAL:     facts.ProfileLSNPoint{LSN: &lsn},
				}, facts.ProfileActivitySample{TakenAt: time.Unix(int64(idx), 0), Status: facts.StatusOK}, facts.StatusOK, ""
			},
		}
		cap := RunProfile(context.Background(), sampler, 20*time.Millisecond, 10*time.Millisecond)
		if cap.Completion != "complete" || cap.SamplesCompleted != 3 || cap.SamplesRequested != 3 {
			t.Fatalf("unexpected capture: %+v", cap)
		}
		if cap.PeakBackends[1] != 4 || cap.Baseline == nil || cap.Latest == nil || cap.Latest.DBs[0].XactCommit != 30 {
			t.Fatalf("missing peak/latest data: %+v", cap)
		}
	})

	t.Run("mid-window cancel retains prior baseline to latest without post-cancel SQL", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		lsn := "0/2000000"
		sampler := &mockProfileSampler{
			settings: facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackCounts: "on"},
			onSnapshot: func(idx int, c context.Context) (facts.ProfileDBSample, facts.ProfileActivitySample, facts.Status, string) {
				if c.Err() != nil {
					t.Fatalf("Snapshot called on canceled context at idx=%d", idx)
				}
				if idx == 2 {
					cancel()
				}
				return facts.ProfileDBSample{
					TakenAt: time.Unix(int64(idx), 0),
					DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "app", XactCommit: int64(idx * 5)}},
					WAL:     facts.ProfileLSNPoint{LSN: &lsn},
				}, facts.ProfileActivitySample{TakenAt: time.Unix(int64(idx), 0), Status: facts.StatusOK}, facts.StatusOK, ""
			},
		}
		cap := RunProfile(ctx, sampler, 50*time.Millisecond, 10*time.Millisecond)
		if cap.Completion != "interrupted" || cap.SamplesCompleted != 2 || sampler.snapshotCalls != 2 {
			t.Fatalf("expected interrupted partial with 2 snapshots, got %+v calls=%d", cap, sampler.snapshotCalls)
		}
		if cap.Latest == nil || cap.Baseline == nil || cap.Latest.TakenAt.Equal(cap.Baseline.TakenAt) {
			t.Fatalf("expected non-zero partial endpoint pair, got %+v", cap)
		}
	})

	t.Run("immediate cancel before t0", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		sampler := &mockProfileSampler{
			onSnapshot: func(idx int, _ context.Context) (facts.ProfileDBSample, facts.ProfileActivitySample, facts.Status, string) {
				t.Fatal("must not call Snapshot on already canceled context")
				return facts.ProfileDBSample{}, facts.ProfileActivitySample{}, facts.StatusError, ""
			},
		}
		cap := RunProfile(ctx, sampler, 10*time.Millisecond, 5*time.Millisecond)
		if cap.Completion != "interrupted" || cap.Baseline != nil {
			t.Fatalf("unexpected capture: %+v", cap)
		}
	})

	t.Run("timeout completion and disconnect without reconnect", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(15*time.Millisecond))
		defer cancel()
		lsn := "0/3000000"
		sampler := &mockProfileSampler{
			settings: facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackCounts: "on"},
			onSnapshot: func(idx int, _ context.Context) (facts.ProfileDBSample, facts.ProfileActivitySample, facts.Status, string) {
				return facts.ProfileDBSample{
					TakenAt: time.Unix(int64(idx), 0),
					DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "app", XactCommit: int64(idx)}},
					WAL:     facts.ProfileLSNPoint{LSN: &lsn},
				}, facts.ProfileActivitySample{TakenAt: time.Unix(int64(idx), 0), Status: facts.StatusOK}, facts.StatusOK, ""
			},
		}
		cap := RunProfile(ctx, sampler, 80*time.Millisecond, 25*time.Millisecond)
		if cap.Completion != "timeout" {
			t.Fatalf("expected timeout, got %+v", cap)
		}

		// Disconnect on tick 2 keeps baseline and completes as disconnected without reconnect.
		disconn := &mockProfileSampler{
			settings: facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackCounts: "on"},
			onSnapshot: func(idx int, _ context.Context) (facts.ProfileDBSample, facts.ProfileActivitySample, facts.Status, string) {
				if idx == 2 {
					return facts.ProfileDBSample{}, facts.ProfileActivitySample{}, facts.StatusError, "unexpected EOF"
				}
				return facts.ProfileDBSample{
					TakenAt: time.Unix(int64(idx), 0),
					DBs:     []facts.ProfileDBRow{{DatID: 1, Datname: "app"}},
					WAL:     facts.ProfileLSNPoint{LSN: &lsn},
				}, facts.ProfileActivitySample{TakenAt: time.Unix(int64(idx), 0), Status: facts.StatusOK}, facts.StatusOK, ""
			},
		}
		dc := RunProfile(context.Background(), disconn, 20*time.Millisecond, 5*time.Millisecond)
		if dc.Completion != "disconnected" || dc.SamplesCompleted != 1 || disconn.snapshotCalls != 2 {
			t.Fatalf("expected clean disconnected outcome without reconnect, got %+v calls=%d", dc, disconn.snapshotCalls)
		}
	})
}
