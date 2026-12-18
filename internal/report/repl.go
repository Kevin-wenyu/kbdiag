package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// replView is the ha repl text layout (v2.5 constitution): on a primary the
// synchronous settings, then each downstream and how far it is behind; on a
// standby its upstream (with received_tli) and replay first.
type replView struct{ d facts.ReplDownstreams }

func (r *Report) SetRepl(d facts.ReplDownstreams) {
	v := &replView{d: d}
	r.constitution = v.write
}

func (v *replView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	if err := writeConstitutionHeader(w, r, "ha repl", width, r.missingProbes()); err != nil {
		return err
	}
	var err error
	if r.Context.Role == "standby" {
		if err = v.writeUpstream(r, w); err != nil {
			return err
		}
		if err = v.writeReplay(r, w); err != nil {
			return err
		}
	} else if err = v.writeSync(r, w); err != nil {
		return err
	}
	if err = v.writeDownstreams(r, w); err != nil {
		return err
	}
	return writeConstitutionNext(w, r, nil, width, 4)
}

// writeUpstream renders inst.upstream as a compact KV block. received_tli is
// shown only when the server reported it; a masked row shows "masked".
func (v *replView) writeUpstream(r *Report, w io.Writer) error {
	p := r.Data[facts.InstUpstreamID]
	if p.Status != facts.StatusOK {
		return nil
	}
	if err := viewSection(w, "UPSTREAM"); err != nil {
		return err
	}

	row := upstreamProbeRow(r)
	if row == nil {
		return sessionLine(w, "  upstream: no WAL receiver row")
	}
	if isNil(row["status"]) {
		return sessionLine(w, "  upstream: masked (insufficient privilege)")
	}
	upstream := "-"
	if h, ok := row["sender_host"].(*string); ok && h != nil {
		upstream = fullCell(h)
		if port, ok := number(row["sender_port"]); ok {
			upstream += fmt.Sprintf(":%d", int64(port))
		}
	}
	lastMsg := "-"
	if age, ok := number(row["last_msg_age_s"]); ok {
		lastMsg = duration(age) + " ago"
		if timeout, ok := number(row["wal_receiver_timeout_s"]); ok && timeout > 0 && age > timeout {
			lastMsg += "  (older than wal_receiver_timeout)"
		}
	}
	tli := receivedTLI(row)
	if tli == "" {
		tli = "-"
	}
	return writeViewKV(w, []viewKVItem{
		{Key: "status", Value: fullCell(row["status"])},
		{Key: "upstream", Value: upstream},
		{Key: "slot", Value: fullCell(row["slot_name"])},
		{Key: "last_msg", Value: lastMsg},
		{Key: "received_tli", Value: tli},
	})
}

func (v *replView) writeReplay(r *Report, w io.Writer) error {
	p := r.Data[facts.ReplReplayID]
	if p.Status != facts.StatusOK || len(p.Rows) == 0 {
		return nil
	}
	if err := viewSection(w, "REPLAY"); err != nil {
		return err
	}

	for _, row := range p.rows() {
		replayed := fullCell(row["replay_lsn"])
		if gap, ok := number(row["replay_gap_bytes"]); ok {
			if gap <= 0 {
				replayed += "  (caught up with what was received)"
			} else {
				replayed += "  (" + size(gap) + " received, not replayed yet)"
			}
		}
		last := "-"
		if s, ok := number(row["last_replay_age_s"]); ok {
			last = duration(s) + " ago"
		}
		paused := "no"
		if b, ok := row["replay_paused"].(bool); ok && b {
			paused = "yes"
		}
		if err := writeViewKV(w, []viewKVItem{
			{Key: "received", Value: fullCell(row["receive_lsn"])},
			{Key: "replayed", Value: replayed},
			{Key: "last_replayed", Value: last + " (age, not transport lag)"},
			{Key: "paused", Value: paused},
		}); err != nil {
			return err
		}
	}
	return nil
}

func (v *replView) writeSync(r *Report, w io.Writer) error {
	p := r.Data[facts.ReplSyncID]
	if p.Status != facts.StatusOK || len(p.Rows) == 0 {
		return nil
	}
	if err := viewSection(w, "SYNC"); err != nil {
		return err
	}

	for _, row := range p.rows() {
		names := ""
		if s, ok := row["synchronous_standby_names"].(*string); ok && s != nil {
			names = *s
		}
		shown := "(none: asynchronous only)"
		kv := []viewKVItem{{Key: "synchronous_standby_names", Value: shown}, {Key: "synchronous_commit", Value: fullCell(row["synchronous_commit"])}}
		if names != "" {
			shown = fullCell(names)
			need, _, desc, ok := rule.SyncNames(names)
			switch {
			case !ok:
				kv[0].Value = shown + "  (not understood)"
			case need > 0:
				kv[0].Value = shown + "  (" + desc + ")"
			default:
				kv[0].Value = shown
			}
			if ok && need > 0 && v.d.Status == facts.StatusOK {
				s := rule.SyncStreaming(v.d)
				line := synchronousCount(r, len(s))
				if len(s) > 0 {
					line += " (" + strings.Join(s, ", ") + ")"
				}
				kv = append(kv, viewKVItem{Key: "synchronous now", Value: line})
			}
		}
		if err := writeViewKV(w, kv); err != nil {
			return err
		}
	}
	return nil
}

func (v *replView) writeDownstreams(r *Report, w io.Writer) error {
	// A standby with no cascading replica gets no empty table; the primary
	// always shows the count so "no replicas" is explicit.
	if r.Context.Role == "standby" && v.d.Status == facts.StatusOK && len(v.d.Rows) == 0 {
		return nil
	}
	if v.d.Status != facts.StatusOK {
		return nil
	}
	if err := viewSection(w, "DOWNSTREAMS"); err != nil {
		return err
	}
	if len(v.d.Rows) == 0 {
		return sessionLine(w, "  no downstream replicas observed")
	}
	var rows [][]string
	var subs []string
	optLag := func(s *float64) string {
		if s == nil {
			return "-"
		}
		if *s < 0 {
			return "clock skew"
		}
		return duration(*s)
	}
	for _, x := range v.d.Rows {
		reply := "-"
		if x.ReplyAgeS != nil {
			if *x.ReplyAgeS < 0 {
				reply = "clock skew"
			} else {
				reply = duration(*x.ReplyAgeS) + " ago"
			}
		}
		rows = append(rows, []string{fullCell(x.ApplicationName), fullCell(x.ClientAddr), fullCell(x.State), fullCell(x.SyncState),
			behind(x.SentLagBytes), behind(x.FlushLagBytes), behind(x.ReplayLagBytes), optLag(x.ReplayLagS), reply})
		subs = append(subs, fmt.Sprintf("    pid=%d  sync_priority=%s  write_lag=%s  flush_lag=%s",
			x.PID, fullCell(x.SyncPriority), optLag(x.WriteLagS), optLag(x.FlushLagS)))
	}
	if err := writeTableWithSublines(w, "  ", paletteFor(w),
		[]string{"NAME", "ADDRESS", "STATE", "SYNC", "SENT", "FLUSHED", "REPLAYED", "REPLAY_LAG", "LAST_REPLY"}, rows, subs,
		AlignLeft, AlignLeft, AlignLeft, AlignLeft, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight); err != nil {
		return err
	}
	return sessionLine(w, fmt.Sprintf("  %s; lag columns are bytes/seconds behind this node's position", plural(len(rows), "downstream", "downstreams")))
}

func synchronousCount(r *Report, visible int) string {
	for _, red := range r.Redacted {
		if red.ProbeID == facts.ReplDownstreamsID && red.Field == "sync_state" && red.RowsAffected > 0 {
			if red.RowsAffected == len(r.Data[facts.ReplDownstreamsID].Rows) {
				return "? (masked)"
			}
			return fmt.Sprintf(">=%d (partial)", visible)
		}
	}
	return fmt.Sprint(visible)
}
