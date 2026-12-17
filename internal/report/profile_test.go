package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestSamplingViewsNarrow(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	name, lock, n := "业务  库\n表", "Lock", int64(1)
	var sample, waits, progress Report
	sample.SetProfile(rule.ProfileEvaluation{Window: facts.ProfileWindowRow{WALRole: "role_changed"}, DBStatus: facts.StatusOK, DBDeltas: []facts.ProfileDBDeltaRow{{Datname: name}}, WaitsStatus: facts.StatusOK, MaskedWaitObs: 1})
	waits.SetWaits(facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{{WaitEventType: &lock, WaitEvent: &name, Sessions: 1}, {Sessions: 1, Masked: 1}}})
	progress.SetProgress(facts.ProgressList{Status: facts.StatusOK, Rows: []facts.Operation{{Relation: &name, WaitingLockers: &n}}}, facts.ProgressList{Status: facts.StatusError})
	for r, wants := range map[*Report][]string{
		&sample:   {"\nWINDOW\n", "role changed", "counted_only"},
		&waits:    {"\nACTIVE / WAITING\n", "1 hidden", "kbdiag lock --tree"},
		&progress: {"\nRUNNING\n", "incomplete coverage", "kbdiag lock"},
	} {
		var b bytes.Buffer
		if err := r.WriteText(&b); err != nil {
			t.Fatal(err)
		}
		for _, want := range append(wants, `业务  库\x0a表`) {
			if !strings.Contains(b.String(), want) {
				t.Errorf("missing %q in %s", want, b.String())
				break
			}
		}
		for _, line := range strings.Split(b.String(), "\n") {
			if displayWidth(line) > 60 {
				t.Errorf("wide line %q", line)
			}
		}
	}
}

func TestSampleMissingCoverage(t *testing.T) {
	t.Setenv("COLUMNS", "")
	const reason = "sampling timed out"
	r := New("profile", facts.Context{}, rule.Result{Verdict: rule.VerdictUNKNOWN})
	ids := []string{facts.ProfileWindowID, facts.ProfileDBDeltaID, facts.ProfileWaitsID, facts.ProgressListID, facts.ProgressCheckpointID, facts.WaitSummaryID}
	for _, id := range ids {
		if probeLabel(id) == id {
			t.Errorf("raw probe %s", id)
		}
	}
	for _, id := range ids[1:3] {
		r.AddProbe(id, facts.StatusError, reason, nil, nil, 0)
	}
	r.SetProfile(rule.ProfileEvaluation{DBStatus: facts.StatusError, DBReason: reason, WaitsStatus: facts.StatusError, WaitsReason: reason, FailedWaitSamples: 2})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.String(), reason) != 1 || !strings.Contains(b.String(), "2 failed samples") {
		t.Fatal(b.String())
	}
}
