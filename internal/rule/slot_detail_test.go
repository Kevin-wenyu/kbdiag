package rule

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"strings"
	"testing"
)

func TestSlotDrill(t *testing.T) {
	xmin := uint64(4294967301)
	lost, unreserved, reserved := "lost", "unreserved", "reserved"
	for _, tt := range []struct {
		name   string
		status facts.Status
		rows   []facts.SlotDetailRow
		has    bool
		want   Verdict
		id     string
	}{
		{"missing", facts.StatusOK, nil, true, VerdictUNKNOWN, "slot.not_found"},
		{"failed", facts.StatusError, nil, true, VerdictUNKNOWN, ""},
		{"skipped", facts.StatusSkipped, nil, true, VerdictUNKNOWN, ""},
		{"healthy", facts.StatusOK, []facts.SlotDetailRow{{Name: "s", Active: true, WALStatus: &reserved}}, true, VerdictOK, ""},
		{"v8 healthy", facts.StatusOK, []facts.SlotDetailRow{{Name: "s", Active: true}}, false, VerdictOK, ""},
		{"v8 inactive", facts.StatusOK, []facts.SlotDetailRow{{Name: "s", Type: "physical", Xmin: &xmin}}, false, VerdictWARN, "slot.inactive"},
		{"logical inactive", facts.StatusOK, []facts.SlotDetailRow{{Name: "s", Type: "logical", Xmin: &xmin, CatalogXmin: &xmin}}, true, VerdictWARN, "slot.inactive"},
		{"unreserved", facts.StatusOK, []facts.SlotDetailRow{{Name: "s", Active: true, WALStatus: &unreserved}}, true, VerdictWARN, "slot.wal_lost"},
		{"lost", facts.StatusOK, []facts.SlotDetailRow{{Name: "s", Active: true, WALStatus: &lost}}, true, VerdictFAIL, "slot.wal_lost"},
		{"inactive lost", facts.StatusOK, []facts.SlotDetailRow{{Name: "s", WALStatus: &lost}}, true, VerdictFAIL, "slot.inactive"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := SlotDrill("s", facts.SlotList{Status: facts.StatusOK}, facts.SlotDetail{Status: tt.status, Rows: tt.rows, HasWALStatus: tt.has})
			if got.Verdict != tt.want {
				t.Fatalf("%+v", got)
			}
			if tt.id != "" && (len(got.Findings) == 0 || got.Findings[0].ID != tt.id) {
				t.Fatalf("%+v", got)
			}
			for _, f := range got.Findings {
				for _, e := range f.Evidence {
					if e.ProbeID != facts.SlotDetailID {
						t.Fatalf("evidence: %+v", e)
					}
				}
			}
			if strings.Contains(tt.name, "inactive") && tt.name != "inactive lost" {
				joined := ""
				for _, n := range got.Findings[0].Next {
					joined += n.Command + " " + n.Note
				}
				if !strings.Contains(joined, "kbdiag txn --xid 4294967301") {
					t.Fatal(joined)
				}
				if tt.name == "logical inactive" && !strings.Contains(joined, "subscriber/consumer") {
					t.Fatal(joined)
				}
			}
			if tt.name == "missing" {
				if got.Findings[0].Level != LevelOK {
					t.Fatal(got)
				}
				if Merge(got, Result{Findings: []Finding{{Level: LevelWARN}}}).Verdict != VerdictWARN {
					t.Fatal("unknown masks warn")
				}
				if Merge(got, Result{Findings: []Finding{{Level: LevelFAIL}}}).Verdict != VerdictFAIL {
					t.Fatal("unknown masks fail")
				}
			}
		})
	}
}

func TestSlotDrillContextFailureAndUnrelatedSlots(t *testing.T) {
	detail := facts.SlotDetail{Status: facts.StatusOK, Rows: []facts.SlotDetailRow{{Name: "target", Active: true}}, HasWALStatus: true}
	list := facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: "other", Active: false}}}
	if got := SlotDrill("target", list, detail); got.Verdict != VerdictOK {
		t.Fatal(got)
	}
	list.Status = facts.StatusSkipped
	if got := SlotDrill("target", list, detail); got.Verdict != VerdictUNKNOWN {
		t.Fatal(got)
	}
	detail.Rows[0].Active = false
	if got := SlotDrill("target", list, detail); got.Verdict != VerdictWARN {
		t.Fatal(got)
	}
}
