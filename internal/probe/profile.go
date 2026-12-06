package probe

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

const profileSettingsSQL = `
select coalesce(current_setting('track_activities', true), ''),
       coalesce(current_setting('track_io_timing', true), ''),
       coalesce(current_setting('track_counts', true), '')`

// profileDBStatSQL reads all V8/V9-aligned counters from sys_stat_database.
const profileDBStatSQL = `
select datid::bigint,
       coalesce(datname, ''),
       coalesce(numbackends, 0)::bigint,
       coalesce(xact_commit, 0)::bigint,
       coalesce(xact_rollback, 0)::bigint,
       coalesce(blks_read, 0)::bigint,
       coalesce(blks_hit, 0)::bigint,
       coalesce(tup_returned, 0)::bigint,
       coalesce(tup_fetched, 0)::bigint,
       coalesce(tup_inserted, 0)::bigint,
       coalesce(tup_updated, 0)::bigint,
       coalesce(tup_deleted, 0)::bigint,
       coalesce(conflicts, 0)::bigint,
       coalesce(temp_files, 0)::bigint,
       coalesce(temp_bytes, 0)::bigint,
       coalesce(deadlocks, 0)::bigint,
       coalesce(blk_read_time, 0)::double precision,
       coalesce(blk_write_time, 0)::double precision,
       stats_reset
from sys_stat_database
where datid <> 0
order by datid`

const profileWALPosSQL = `
select sys_is_in_recovery(),
       case when sys_is_in_recovery() then sys_last_wal_replay_lsn()
            else sys_current_wal_lsn() end::text`

const profileActivitySQL = `
select wait_event_type,
       wait_event,
       state,
       count(*)::int as sessions,
       count(*) filter (where query = '<insufficient privilege>')::int as masked,
       count(*) filter (where backend_type not in ('client backend', 'parallel worker')
                         and query is distinct from '<insufficient privilege>')::int as background,
       max(greatest(0.0, round(extract(epoch from now() - state_change)::numeric, 1)::float8))
         filter (where query is distinct from '<insufficient privilege>' and state <> 'disabled') as max_wait_age_s
from sys_stat_activity
where pid <> sys_backend_pid()
group by wait_event_type, wait_event, state`

// ProfileSampler abstracts SQL collection across ticks so unit tests can verify
// timing, cancellation, partial deltas, resets, and redaction without a server.
type ProfileSampler interface {
	Settings(ctx context.Context) facts.ProfileSettings
	Snapshot(ctx context.Context, trackActivities string) (facts.ProfileDBSample, facts.ProfileActivitySample, facts.Status, string)
}

type pgxProfileSampler struct {
	conn *pgx.Conn
}

func (s *pgxProfileSampler) Settings(ctx context.Context) facts.ProfileSettings {
	type row struct{ ta, tio, tc string }
	st, reason, rows := collectMeta(ctx, s.conn, "profile.settings", "default", profileSettingsSQL, func(r pgx.CollectableRow) (row, error) {
		var out row
		err := r.Scan(&out.ta, &out.tio, &out.tc)
		return out, err
	})
	var res facts.ProfileSettings
	res.Status, res.Reason = st, reason
	if st == facts.StatusOK && len(rows) > 0 {
		res.TrackActivities = rows[0].ta
		res.TrackIOTiming = rows[0].tio
		res.TrackCounts = rows[0].tc
	}
	return res
}

func (s *pgxProfileSampler) Snapshot(ctx context.Context, trackActivities string) (facts.ProfileDBSample, facts.ProfileActivitySample, facts.Status, string) {
	now := time.Now()
	dbSt, dbReason, dbRows := collectMeta(ctx, s.conn, facts.ProfileDBDeltaID, "default", profileDBStatSQL, func(r pgx.CollectableRow) (facts.ProfileDBRow, error) {
		var row facts.ProfileDBRow
		err := r.Scan(
			&row.DatID, &row.Datname, &row.NumBackends,
			&row.XactCommit, &row.XactRollback,
			&row.BlksRead, &row.BlksHit,
			&row.TupReturned, &row.TupFetched, &row.TupInserted, &row.TupUpdated, &row.TupDeleted,
			&row.Conflicts, &row.TempFiles, &row.TempBytes, &row.Deadlocks,
			&row.BlkReadTimeMS, &row.BlkWriteTimeMS, &row.StatsReset,
		)
		return row, err
	})
	if dbSt != facts.StatusOK {
		return facts.ProfileDBSample{TakenAt: now}, facts.ProfileActivitySample{TakenAt: now}, dbSt, dbReason
	}

	var wal facts.ProfileLSNPoint
	walSt, walReason, walRows := collectMeta(ctx, s.conn, "profile.wal", "default", profileWALPosSQL, func(r pgx.CollectableRow) (facts.ProfileLSNPoint, error) {
		var pt facts.ProfileLSNPoint
		err := r.Scan(&pt.InRecovery, &pt.LSN)
		return pt, err
	})
	if walSt != facts.StatusOK {
		// WAL failure should only fail WAL rate rather than erasing DB delta, unless canceled/disconnected.
		if ctx.Err() != nil {
			return facts.ProfileDBSample{TakenAt: now}, facts.ProfileActivitySample{TakenAt: now}, walSt, walReason
		}
		wal = facts.ProfileLSNPoint{Status: walSt, Reason: walReason, LSN: nil}
	} else {
		if len(walRows) > 0 {
			wal = walRows[0]
		}
		wal.Status = facts.StatusOK
	}

	var actSample facts.ProfileActivitySample
	actSample.TakenAt = now
	if trackActivities == "off" {
		actSample.Status = facts.StatusSkipped
		actSample.Reason = "track_activities=off"
	} else {
		actSt, actReason, groups := collectMeta(ctx, s.conn, facts.ProfileWaitsID, "default", profileActivitySQL, func(r pgx.CollectableRow) (facts.ProfileWaitGroup, error) {
			var g facts.ProfileWaitGroup
			err := r.Scan(&g.WaitEventType, &g.WaitEvent, &g.State, &g.Sessions, &g.Masked, &g.Background, &g.MaxWaitAgeS)
			return g, err
		})
		actSample.Status = actSt
		actSample.Reason = actReason
		actSample.Groups = groups
	}

	return facts.ProfileDBSample{TakenAt: now, DBs: dbRows, WAL: wal}, actSample, facts.StatusOK, ""
}

// Profile collects bounded 1s incremental database, WAL, and wait-sample snapshots.
func Profile(ctx context.Context, x *pgx.Conn, duration time.Duration) facts.ProfileCapture {
	return RunProfile(ctx, &pgxProfileSampler{conn: x}, duration, time.Second)
}

func completionFromContext(ctx context.Context, fallback string) string {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "timeout"
	case errors.Is(ctx.Err(), context.Canceled):
		return "interrupted"
	case fallback != "":
		return fallback
	default:
		return "unavailable"
	}
}

func recordPeakBackends(peaks map[int64]int64, rows []facts.ProfileDBRow) {
	for _, r := range rows {
		if cur, ok := peaks[r.DatID]; !ok || r.NumBackends > cur {
			peaks[r.DatID] = r.NumBackends
		}
	}
}

// RunProfile executes the monotonic bounded sampling loop using autocommit queries.
// Interrupted or timed-out runs retain baseline->latest successful snapshots without
// issuing any further SQL on a canceled context.
func RunProfile(ctx context.Context, sampler ProfileSampler, duration, step time.Duration) facts.ProfileCapture {
	if step <= 0 {
		step = time.Second
	}
	if duration <= 0 {
		duration = 10 * time.Second
	}
	totalTicks := int(duration / step)
	if duration%step != 0 {
		totalTicks++
	}
	if totalTicks < 1 {
		totalTicks = 1
	}

	out := facts.ProfileCapture{
		RequestedDurationS: duration.Seconds(),
		PeakBackends:       map[int64]int64{},
		SamplesRequested:   1 + totalTicks,
	}

	if ctx.Err() != nil {
		out.Completion = completionFromContext(ctx, "unavailable")
		out.Reason = ctx.Err().Error()
		return out
	}

	settings := sampler.Settings(ctx)
	out.Settings = settings
	if ctx.Err() != nil {
		out.Completion = completionFromContext(ctx, "unavailable")
		out.Reason = settings.Reason
		return out
	}

	startWall := time.Now()
	db0, act0, st0, reason0 := sampler.Snapshot(ctx, settings.TrackActivities)
	if st0 != facts.StatusOK {
		out.Completion = completionFromContext(ctx, "disconnected")
		if ctx.Err() == nil && st0 == facts.StatusSkipped {
			out.Completion = "unavailable"
		}
		out.Reason = reason0
		return out
	}
	out.Baseline = &db0
	out.Latest = &db0
	out.SamplesCompleted = 1
	out.ActivitySamples = append(out.ActivitySamples, act0)
	recordPeakBackends(out.PeakBackends, db0.DBs)

	for tick := 1; tick <= totalTicks; tick++ {
		target := startWall.Add(time.Duration(tick) * step)
		wait := time.Until(target)
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				out.Completion = completionFromContext(ctx, "interrupted")
				out.Reason = ctx.Err().Error()
				return out
			case <-timer.C:
			}
		} else {
			// Skip missed intermediate slots without catch-up burst queries.
			for tick < totalTicks && time.Now().After(startWall.Add(time.Duration(tick+1)*step)) {
				out.SamplesMissed++
				tick++
			}
		}
		if ctx.Err() != nil {
			out.Completion = completionFromContext(ctx, "interrupted")
			out.Reason = ctx.Err().Error()
			return out
		}

		dbK, actK, stK, reasonK := sampler.Snapshot(ctx, settings.TrackActivities)
		if stK != facts.StatusOK {
			out.Completion = completionFromContext(ctx, "disconnected")
			out.Reason = reasonK
			return out
		}
		out.Latest = &dbK
		out.SamplesCompleted++
		out.ActivitySamples = append(out.ActivitySamples, actK)
		recordPeakBackends(out.PeakBackends, dbK.DBs)
	}

	out.Completion = "complete"
	return out
}
