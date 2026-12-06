package facts

import "time"

const (
	ProfileWindowID  = "profile.window"
	ProfileDBDeltaID = "profile.db_delta"
	ProfileWaitsID   = "profile.waits"
)

var (
	ProfileWindowColumns = []string{
		"requested_duration_s", "elapsed_s", "completion",
		"samples_requested", "samples_completed", "samples_missed",
		"wal_role", "wal_bytes", "wal_bytes_per_s",
		"track_activities", "track_io_timing", "track_counts",
	}
	ProfileDBDeltaColumns = []string{
		"datid", "datname", "valid", "invalid_reason",
		"numbackends", "peak_backends",
		"xact_commit", "xact_rollback",
		"blks_hit", "blks_read", "hit_ratio",
		"tup_returned", "tup_fetched", "tup_inserted", "tup_updated", "tup_deleted",
		"conflicts", "temp_files", "temp_bytes", "deadlocks",
		"blk_read_s", "blk_write_s",
	}
	ProfileWaitColumns = []string{
		"wait_event_type", "wait_event", "state",
		"sample_observations", "peak_sessions", "max_wait_age_s",
	}
)

type ProfileSettings struct {
	Status          Status
	Reason          string
	TrackActivities string
	TrackIOTiming   string
	TrackCounts     string
}

type ProfileDBRow struct {
	DatID          int64
	Datname        string
	NumBackends    int64
	XactCommit     int64
	XactRollback   int64
	BlksRead       int64
	BlksHit        int64
	TupReturned    int64
	TupFetched     int64
	TupInserted    int64
	TupUpdated     int64
	TupDeleted     int64
	Conflicts      int64
	TempFiles      int64
	TempBytes      int64
	Deadlocks      int64
	BlkReadTimeMS  float64
	BlkWriteTimeMS float64
	StatsReset     *time.Time
}

type ProfileLSNPoint struct {
	InRecovery bool
	LSN        *string
	Status     Status
	Reason     string
}

type ProfileDBSample struct {
	TakenAt time.Time
	DBs     []ProfileDBRow
	WAL     ProfileLSNPoint
}

type ProfileWaitGroup struct {
	WaitEventType *string
	WaitEvent     *string
	State         *string
	Sessions      int
	Masked        int
	Background    int
	MaxWaitAgeS   *float64
}

type ProfileActivitySample struct {
	TakenAt time.Time
	Status  Status
	Reason  string
	Groups  []ProfileWaitGroup
}

type ProfileCapture struct {
	RequestedDurationS float64
	Completion         string // complete, interrupted, timeout, disconnected, unavailable
	Reason             string
	Settings           ProfileSettings
	Baseline           *ProfileDBSample
	Latest             *ProfileDBSample
	PeakBackends       map[int64]int64
	SamplesRequested   int
	SamplesCompleted   int
	SamplesMissed      int
	ActivitySamples    []ProfileActivitySample
}

type ProfileWindowRow struct {
	RequestedDurationS float64
	ElapsedS           float64
	Completion         string
	WALRole            string
	WALBytes           *int64
	WALBytesPerS       *float64
	TrackActivities    string
	TrackIOTiming      string
	TrackCounts        string
	SamplesRequested   int
	SamplesCompleted   int
	SamplesMissed      int
}

func (r ProfileWindowRow) Row() []any {
	return []any{
		r.RequestedDurationS, r.ElapsedS, r.Completion,
		r.SamplesRequested, r.SamplesCompleted, r.SamplesMissed,
		r.WALRole, r.WALBytes, r.WALBytesPerS,
		r.TrackActivities, r.TrackIOTiming, r.TrackCounts,
	}
}

type ProfileDBDeltaRow struct {
	DatID         int64
	Datname       string
	Valid         bool
	InvalidReason *string
	NumBackends   *int64
	PeakBackends  *int64
	XactCommit    *int64
	XactRollback  *int64
	BlksHit       *int64
	BlksRead      *int64
	HitRatio      *float64
	TupReturned   *int64
	TupFetched    *int64
	TupInserted   *int64
	TupUpdated    *int64
	TupDeleted    *int64
	Conflicts     *int64
	TempFiles     *int64
	TempBytes     *int64
	Deadlocks     *int64
	BlkReadS      *float64
	BlkWriteS     *float64
}

func (r ProfileDBDeltaRow) Row() []any {
	return []any{
		r.DatID, r.Datname, r.Valid, r.InvalidReason,
		r.NumBackends, r.PeakBackends,
		r.XactCommit, r.XactRollback,
		r.BlksHit, r.BlksRead, r.HitRatio,
		r.TupReturned, r.TupFetched, r.TupInserted, r.TupUpdated, r.TupDeleted,
		r.Conflicts, r.TempFiles, r.TempBytes, r.Deadlocks,
		r.BlkReadS, r.BlkWriteS,
	}
}

type ProfileWaitRow struct {
	WaitEventType      *string
	WaitEvent          *string
	State              *string
	SampleObservations int
	PeakSessions       int
	MaxWaitAgeS        *float64
}

func (r ProfileWaitRow) Row() []any {
	return []any{
		r.WaitEventType, r.WaitEvent, r.State,
		r.SampleObservations, r.PeakSessions, r.MaxWaitAgeS,
	}
}
