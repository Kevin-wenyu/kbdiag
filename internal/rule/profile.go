package rule

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

const (
	profileTempSpillBytesThreshold = int64(64 << 20) // 64 MiB in window
	profileTempSpillRateThreshold  = float64(10 << 20) // 10 MiB/s
	profileLockWaitSamplesMin      = 3
	profileLockWaitAgeMinS         = 10.0
)

type ProfileEvaluation struct {
	Window            facts.ProfileWindowRow
	DBStatus          facts.Status
	DBReason          string
	DBDeltas          []facts.ProfileDBDeltaRow
	WaitsStatus       facts.Status
	WaitsReason       string
	Waits             []facts.ProfileWaitRow
	FailedWaitSamples int
	FailedWaitReason  string
	WALErrorReason    string
	ValidDBCount      int
	InvalidDBCount    int
	MaskedWaitObs     int
	UntrackedWaitObs  int
	IdleWaitObs       int
	BackgroundWaitObs int
	LockWaitSamples   int
	PeakLockWaiters   int
	MaxLockWaitAgeS   *float64
	Result            Result
}

func parseLSN(s string) (uint64, bool) {
	hiStr, loStr, ok := strings.Cut(strings.TrimSpace(s), "/")
	if !ok || hiStr == "" || loStr == "" {
		return 0, false
	}
	hi, err1 := strconv.ParseUint(hiStr, 16, 32)
	lo, err2 := strconv.ParseUint(loStr, 16, 32)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return (hi << 32) | lo, true
}

func equalResetPtr(a, b *time.Time) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Equal(*b)
}

func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

func round3(v float64) float64 {
	return float64(int64(v*1000+0.5)) / 1000
}

// Profile evaluates a bounded multi-tick snapshot capture without making network calls.
func Profile(c facts.ProfileCapture) ProfileEvaluation {
	eval := ProfileEvaluation{
		DBStatus:    facts.StatusSkipped,
		WaitsStatus: facts.StatusSkipped,
		Window: facts.ProfileWindowRow{
			RequestedDurationS: c.RequestedDurationS,
			Completion:         c.Completion,
			SamplesRequested:   c.SamplesRequested,
			SamplesCompleted:   c.SamplesCompleted,
			SamplesMissed:      c.SamplesMissed,
			WALRole:            "unknown",
			TrackActivities:    c.Settings.TrackActivities,
			TrackIOTiming:      c.Settings.TrackIOTiming,
			TrackCounts:        c.Settings.TrackCounts,
		},
	}
	if eval.Window.Completion == "" {
		eval.Window.Completion = "unavailable"
	}

	var elapsedS float64
	if c.Baseline != nil && c.Latest != nil {
		elapsedS = c.Latest.TakenAt.Sub(c.Baseline.TakenAt).Seconds()
		if elapsedS < 0 {
			elapsedS = 0
		}
		eval.Window.ElapsedS = round3(elapsedS)
	}

	incomplete := eval.Window.Completion != "complete" || elapsedS <= 0 || c.SamplesMissed > 0

	// Evaluate WAL throughput strictly when elapsed > 0 and node role did not flip.
	if c.Baseline != nil && c.Latest != nil {
		if (c.Baseline.WAL.Status != "" && c.Baseline.WAL.Status != facts.StatusOK) ||
			(c.Latest.WAL.Status != "" && c.Latest.WAL.Status != facts.StatusOK) {
			incomplete = true
			if c.Latest.WAL.Reason != "" {
				eval.WALErrorReason = c.Latest.WAL.Reason
			} else {
				eval.WALErrorReason = c.Baseline.WAL.Reason
			}
		}
		if c.Baseline.WAL.InRecovery != c.Latest.WAL.InRecovery {
			eval.Window.WALRole = "role_changed"
			incomplete = true
		} else {
			if c.Latest.WAL.InRecovery {
				eval.Window.WALRole = "standby"
			} else {
				eval.Window.WALRole = "primary"
			}
			if eval.WALErrorReason == "" && elapsedS > 0 && c.Baseline.WAL.LSN != nil && c.Latest.WAL.LSN != nil {
				if startLSN, ok1 := parseLSN(*c.Baseline.WAL.LSN); ok1 {
					if endLSN, ok2 := parseLSN(*c.Latest.WAL.LSN); ok2 && endLSN >= startLSN {
						bytesDelta := int64(endLSN - startLSN)
						rate := round1(float64(bytesDelta) / elapsedS)
						eval.Window.WALBytes = &bytesDelta
						eval.Window.WALBytesPerS = &rate
					}
				}
			}
		}
	}

	// Evaluate sys_stat_database deltas paired by datid and validated via stats_reset.
	var fs []Finding
	var totalTempBytes, totalTempFiles int64
	switch {
	case c.Settings.TrackCounts == "off":
		eval.DBStatus = facts.StatusSkipped
		eval.DBReason = "track_counts=off"
		incomplete = true
	case c.Baseline == nil || c.Latest == nil || elapsedS <= 0:
		eval.DBStatus = facts.StatusSkipped
		if c.Reason != "" {
			eval.DBReason = c.Reason
		} else {
			eval.DBReason = "insufficient elapsed snapshots for delta"
		}
		incomplete = true
	default:
		eval.DBStatus = facts.StatusOK
		t0ByID := make(map[int64]facts.ProfileDBRow, len(c.Baseline.DBs))
		for _, r := range c.Baseline.DBs {
			t0ByID[r.DatID] = r
		}
		t1ByID := make(map[int64]facts.ProfileDBRow, len(c.Latest.DBs))
		for _, r := range c.Latest.DBs {
			t1ByID[r.DatID] = r
		}
		idSet := map[int64]bool{}
		for id := range t0ByID {
			idSet[id] = true
		}
		for id := range t1ByID {
			idSet[id] = true
		}
		ids := make([]int64, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

		for _, id := range ids {
			r0, has0 := t0ByID[id]
			r1, has1 := t1ByID[id]
			row := facts.ProfileDBDeltaRow{DatID: id}
			if peak, ok := c.PeakBackends[id]; ok {
				p := peak
				row.PeakBackends = &p
			}
			switch {
			case !has0:
				row.Datname = r1.Datname
				nb := r1.NumBackends
				row.NumBackends = &nb
				reason := "database created during window"
				row.InvalidReason = &reason
				eval.InvalidDBCount++
				incomplete = true
			case !has1:
				row.Datname = r0.Datname
				reason := "database dropped during window"
				row.InvalidReason = &reason
				eval.InvalidDBCount++
				incomplete = true
			case !equalResetPtr(r0.StatsReset, r1.StatsReset) || counterDecreased(r0, r1):
				row.Datname = r1.Datname
				nb := r1.NumBackends
				row.NumBackends = &nb
				reason := "stats_reset changed or counter decreased"
				row.InvalidReason = &reason
				eval.InvalidDBCount++
				incomplete = true
			default:
				row.Datname = r1.Datname
				row.Valid = true
				eval.ValidDBCount++
				nb := r1.NumBackends
				row.NumBackends = &nb

				xc := r1.XactCommit - r0.XactCommit
				xr := r1.XactRollback - r0.XactRollback
				bh := r1.BlksHit - r0.BlksHit
				br := r1.BlksRead - r0.BlksRead
				tr := r1.TupReturned - r0.TupReturned
				tf := r1.TupFetched - r0.TupFetched
				ti := r1.TupInserted - r0.TupInserted
				tu := r1.TupUpdated - r0.TupUpdated
				td := r1.TupDeleted - r0.TupDeleted
				cf := r1.Conflicts - r0.Conflicts
				tfi := r1.TempFiles - r0.TempFiles
				tby := r1.TempBytes - r0.TempBytes
				dl := r1.Deadlocks - r0.Deadlocks

				row.XactCommit = &xc
				row.XactRollback = &xr
				row.BlksHit = &bh
				row.BlksRead = &br
				row.TupReturned = &tr
				row.TupFetched = &tf
				row.TupInserted = &ti
				row.TupUpdated = &tu
				row.TupDeleted = &td
				row.Conflicts = &cf
				row.TempFiles = &tfi
				row.TempBytes = &tby
				row.Deadlocks = &dl

				if bh+br > 0 {
					hr := round1(float64(bh) * 100.0 / float64(bh+br))
					row.HitRatio = &hr
				}
				if c.Settings.TrackIOTiming == "on" {
					rs := round3((r1.BlkReadTimeMS - r0.BlkReadTimeMS) / 1000.0)
					ws := round3((r1.BlkWriteTimeMS - r0.BlkWriteTimeMS) / 1000.0)
					if rs >= 0 {
						row.BlkReadS = &rs
					}
					if ws >= 0 {
						row.BlkWriteS = &ws
					}
				}
				totalTempBytes += tby
				totalTempFiles += tfi
				if dl > 0 {
					fs = append(fs, Finding{
						ID:      "profile.deadlocks",
						Level:   LevelWARN,
						Symptom: fmt.Sprintf("database %s recorded %d deadlock(s) during %.1fs profile window", r1.Datname, dl, eval.Window.ElapsedS),
						Evidence: []Evidence{{
							ProbeID: facts.ProfileDBDeltaID,
							Fields: map[string]any{
								"datname":   r1.Datname,
								"deadlocks": dl,
								"elapsed_s": eval.Window.ElapsedS,
							},
						}},
						Next: []Next{{Kind: "verify", Command: "kbdiag lock --tree", Note: "check current lock contention and blockers"}},
					})
				}
			}
			eval.DBDeltas = append(eval.DBDeltas, row)
		}

		// Sort deltas by activity descending (commits+rollbacks, temp_bytes, datname).
		sort.SliceStable(eval.DBDeltas, func(i, j int) bool {
			ai, aj := eval.DBDeltas[i], eval.DBDeltas[j]
			if ai.Valid != aj.Valid {
				return ai.Valid
			}
			workI := valOrZero(ai.XactCommit) + valOrZero(ai.XactRollback) + valOrZero(ai.TempBytes)
			workJ := valOrZero(aj.XactCommit) + valOrZero(aj.XactRollback) + valOrZero(aj.TempBytes)
			if workI != workJ {
				return workI > workJ
			}
			return ai.Datname < aj.Datname
		})

		tempRate := 0.0
		if elapsedS > 0 {
			tempRate = round1(float64(totalTempBytes) / elapsedS)
		}
		if totalTempBytes >= profileTempSpillBytesThreshold || (elapsedS > 0 && tempRate >= profileTempSpillRateThreshold) {
			fs = append(fs, Finding{
				ID:      "profile.temp_spill",
				Level:   LevelWARN,
				Symptom: fmt.Sprintf("temporary file spill reached %s (%d files, %s/s) during %.1fs window", bytesHuman(totalTempBytes), totalTempFiles, bytesHuman(int64(tempRate)), eval.Window.ElapsedS),
				Evidence: []Evidence{{
					ProbeID: facts.ProfileDBDeltaID,
					Fields: map[string]any{
						"temp_bytes":       totalTempBytes,
						"temp_bytes_per_s": tempRate,
						"temp_files":       totalTempFiles,
						"elapsed_s":        eval.Window.ElapsedS,
					},
				}},
				Next: []Next{{Kind: "verify", Command: "kbdiag sql top --by temp", Note: "find SQL statements writing temporary blocks"}},
			})
		}
	}

	// Aggregate sys_stat_activity samples while separating masked, untracked, idle, and background.
	if c.Settings.TrackActivities == "off" {
		eval.WaitsStatus = facts.StatusSkipped
		eval.WaitsReason = "track_activities=off"
		incomplete = true
	} else if len(c.ActivitySamples) == 0 {
		eval.WaitsStatus = facts.StatusSkipped
		if c.Reason != "" {
			eval.WaitsReason = c.Reason
		} else {
			eval.WaitsReason = "no wait activity samples collected"
		}
		incomplete = true
	} else {
		type waitKey struct{ wtype, event, state string }
		type waitAgg struct {
			wt, we, st *string
			obs        int
			peak       int
			maxAge     *float64
		}
		agg := map[waitKey]*waitAgg{}
		var anyOKSample bool
		var failedSamples int
		var lastErrStatus facts.Status
		var lastErrReason string
		for _, sample := range c.ActivitySamples {
			if sample.Status != facts.StatusOK {
				incomplete = true
				failedSamples++
				if sample.Status != "" {
					lastErrStatus = sample.Status
				}
				if sample.Reason != "" {
					lastErrReason = sample.Reason
				}
				continue
			}
			anyOKSample = true
			lockWaitersTick := 0
			for _, g := range sample.Groups {
				if g.Masked > 0 {
					eval.MaskedWaitObs += g.Masked
				}
				rest := g.Sessions - g.Masked
				if rest <= 0 {
					continue
				}
				if g.WaitEventType != nil && *g.WaitEventType == "Activity" {
					eval.BackgroundWaitObs += rest
					continue
				}
				if g.State != nil && *g.State == "disabled" {
					eval.UntrackedWaitObs += rest
					continue
				}
				if g.State != nil && *g.State == "idle" {
					eval.IdleWaitObs += rest
					continue
				}
				if g.State == nil && g.WaitEventType == nil {
					eval.BackgroundWaitObs += rest
					continue
				}
				nonBG := rest - min(rest, g.Background)
				if g.Background > 0 && g.WaitEventType == nil {
					eval.BackgroundWaitObs += min(rest, g.Background)
					if nonBG <= 0 {
						continue
					}
					rest = nonBG
				}

				if g.WaitEventType != nil && *g.WaitEventType == "Lock" {
					lockWaitersTick += rest
					if g.MaxWaitAgeS != nil && (eval.MaxLockWaitAgeS == nil || *g.MaxWaitAgeS > *eval.MaxLockWaitAgeS) {
						v := *g.MaxWaitAgeS
						eval.MaxLockWaitAgeS = &v
					}
				}

				k := waitKey{strVal(g.WaitEventType), strVal(g.WaitEvent), strVal(g.State)}
				a := agg[k]
				if a == nil {
					a = &waitAgg{wt: g.WaitEventType, we: g.WaitEvent, st: g.State}
					agg[k] = a
				}
				a.obs += rest
				if rest > a.peak {
					a.peak = rest
				}
				if g.MaxWaitAgeS != nil && (a.maxAge == nil || *g.MaxWaitAgeS > *a.maxAge) {
					v := *g.MaxWaitAgeS
					a.maxAge = &v
				}
			}
			if lockWaitersTick > 0 {
				eval.LockWaitSamples++
				if lockWaitersTick > eval.PeakLockWaiters {
					eval.PeakLockWaiters = lockWaitersTick
				}
			}
		}

		eval.FailedWaitSamples = failedSamples
		eval.FailedWaitReason = lastErrReason
		if !anyOKSample {
			eval.WaitsStatus = lastErrStatus
			if eval.WaitsStatus == "" {
				eval.WaitsStatus = facts.StatusSkipped
			}
			eval.WaitsReason = lastErrReason
			if eval.WaitsReason == "" {
				eval.WaitsReason = "wait activity sampling unavailable"
			}
			incomplete = true
		} else {
			eval.WaitsStatus = facts.StatusOK
			for _, a := range agg {
				eval.Waits = append(eval.Waits, facts.ProfileWaitRow{
					WaitEventType:      a.wt,
					WaitEvent:          a.we,
					State:              a.st,
					SampleObservations: a.obs,
					PeakSessions:       a.peak,
					MaxWaitAgeS:        a.maxAge,
				})
			}
			sort.SliceStable(eval.Waits, func(i, j int) bool {
				ai, aj := eval.Waits[i], eval.Waits[j]
				if ai.SampleObservations != aj.SampleObservations {
					return ai.SampleObservations > aj.SampleObservations
				}
				if ai.PeakSessions != aj.PeakSessions {
					return ai.PeakSessions > aj.PeakSessions
				}
				return strVal(ai.WaitEventType)+":"+strVal(ai.WaitEvent) < strVal(aj.WaitEventType)+":"+strVal(aj.WaitEvent)
			})
			if eval.MaskedWaitObs > 0 || eval.UntrackedWaitObs > 0 {
				incomplete = true
			}
			if eval.LockWaitSamples >= profileLockWaitSamplesMin && eval.MaxLockWaitAgeS != nil && *eval.MaxLockWaitAgeS >= profileLockWaitAgeMinS {
				fs = append(fs, Finding{
					ID:      "profile.lock_waits",
					Level:   LevelWARN,
					Symptom: fmt.Sprintf("lock waits observed in %d samples (peak %d sessions, max wait age %.1fs)", eval.LockWaitSamples, eval.PeakLockWaiters, *eval.MaxLockWaitAgeS),
					Evidence: []Evidence{{
						ProbeID: facts.ProfileWaitsID,
						Fields: map[string]any{
							"wait_samples":    eval.LockWaitSamples,
							"max_wait_age_s":  *eval.MaxLockWaitAgeS,
							"peak_waiters":    eval.PeakLockWaiters,
							"elapsed_s":       eval.Window.ElapsedS,
						},
					}},
					Next: []Next{{Kind: "verify", Command: "kbdiag lock --tree", Note: "inspect active blocking chain and holders"}},
				})
			}
		}
	}

	eval.Result = Result{Verdict: verdictOf(fs, incomplete), Findings: fs}
	return eval
}

func counterDecreased(a, b facts.ProfileDBRow) bool {
	return b.XactCommit < a.XactCommit ||
		b.XactRollback < a.XactRollback ||
		b.BlksRead < a.BlksRead ||
		b.BlksHit < a.BlksHit ||
		b.TupReturned < a.TupReturned ||
		b.TupFetched < a.TupFetched ||
		b.TupInserted < a.TupInserted ||
		b.TupUpdated < a.TupUpdated ||
		b.TupDeleted < a.TupDeleted ||
		b.Conflicts < a.Conflicts ||
		b.TempFiles < a.TempFiles ||
		b.TempBytes < a.TempBytes ||
		b.Deadlocks < a.Deadlocks ||
		b.BlkReadTimeMS < a.BlkReadTimeMS ||
		b.BlkWriteTimeMS < a.BlkWriteTimeMS
}

func valOrZero(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func strVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func bytesHuman(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
