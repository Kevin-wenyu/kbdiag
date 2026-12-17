package scenario

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
)

func TestHARemoteNext(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	c, d, s, u, p := replFacts(t, "node1", "_paused")
	c.Location, c.Endpoint, c.Host, c.Port, c.Database = "remote", "primary.example:54321", "primary.example", 54321, "ops;a"
	n, e := clusterFacts(t, "node1")
	a, q, _ := archiveFacts(t, "node1_sys")
	for _, tc := range []struct {
		r           *report.Report
		note, local string
	}{
		{Repl(c, d, s, u, p), "run on the missing standby", "ha slots"},
		{Cluster(c, n, e, facts.InstDownstreams{Status: facts.StatusOK}, labSync(nil)), "run on node2", "ha slots"},
		{Archive(c, a, q), "server log (log_directory)", "space"},
	} {
		var out bytes.Buffer
		if err := tc.r.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		_, next, ok := strings.Cut(out.String(), "\nNEXT\n")
		flat := strings.Join(strings.Fields(strings.NewReplacer("\\\n", " ", "#", " ").Replace(next)), " ")
		if !ok || !strings.Contains(flat, tc.note) || !strings.Contains(flat, "kbdiag -h 'primary.example' -p 54321 -U 'system' -d 'ops;a' "+tc.local) {
			t.Errorf("missing target or note:\n%s", next)
		}
		if tc.local != "space" && (!strings.Contains(next, "  kbdiag status") || strings.Contains(flat, "'ops;a' status")) {
			t.Errorf("wrong status host:\n%s", next)
		}
	}
}

func TestHAEmptySingletons(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := facts.Context{Role: "primary"}
	sb := facts.Context{Role: "standby"}
	d := facts.ReplDownstreams{Status: facts.StatusOK}
	na := facts.StatusNotApplicable
	for _, tc := range []struct {
		r      *report.Report
		labels []string
	}{
		{Repl(c, d, facts.ReplSync{Status: facts.StatusOK}, facts.InstUpstream{Status: na}, facts.ReplReplay{Status: na}), []string{"sync_repl"}},
		{Repl(sb, d, facts.ReplSync{Status: na}, facts.InstUpstream{Status: facts.StatusOK}, facts.ReplReplay{Status: facts.StatusOK}), []string{"replay", "no WAL receiver row"}},
		{WAL(c, facts.WALPosition{Status: facts.StatusOK}, facts.SpaceWAL{Status: facts.StatusOK}, facts.SlotList{Status: facts.StatusOK}, facts.ArchiveReady{Status: facts.StatusOK}), []string{"wal_pos", "sys_wal", "archive_queue"}},
		{Checkpoint(c, facts.CheckpointStats{Status: facts.StatusOK}, facts.CheckpointLast{Status: facts.StatusOK}, facts.CheckpointSettings{Status: facts.StatusOK}), []string{"last_checkpoint", "checkpoint_stats", "checkpoint_cfg"}},
	} {
		var out bytes.Buffer
		if err := tc.r.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		if strings.Count(text, "no row returned") != 1 || strings.Contains(text, ": ok") || strings.Contains(text, "(ok)") {
			t.Errorf("missing coverage:\n%s", text)
		}
		for _, label := range tc.labels {
			if !strings.Contains(text, label) {
				t.Errorf("missing %s:\n%s", label, text)
			}
		}
	}
}
