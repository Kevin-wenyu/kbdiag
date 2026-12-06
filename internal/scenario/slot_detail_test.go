package scenario

import (
	"bytes"
	"encoding/json"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"strings"
	"testing"
)

func TestSlotDetailScenario(t *testing.T) {
	for _, tt := range []struct {
		name   string
		detail facts.SlotDetail
		want   rule.Verdict
	}{
		{"v8", facts.SlotDetail{Status: facts.StatusOK, Rows: []facts.SlotDetailRow{{Name: "physical", Type: "physical", Active: true}}, WALStatusNote: "wal_status column not present in this server version's sys_replication_slots"}, rule.VerdictOK},
		{"not found", facts.SlotDetail{Status: facts.StatusOK, Rows: []facts.SlotDetailRow{}}, rule.VerdictUNKNOWN},
	} {
		t.Run(tt.name, func(t *testing.T) {
			list := facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: "physical", Type: "physical", Active: true}, {Name: "other", Type: "logical"}}}
			r := SlotDetail(facts.Context{}, "physical", list, tt.detail)
			if r.Command != "slots" || r.Verdict != tt.want || len(r.Redacted) != 0 {
				t.Fatalf("%+v", r)
			}
			if len(r.Data[facts.SlotListID].Rows) != 2 {
				t.Fatal("lost context rows")
			}
			p := r.Data[facts.SlotDetailID]
			if p.Status != facts.StatusOK || p.Rows == nil || len(p.Rows) != len(tt.detail.Rows) {
				t.Fatalf("%+v", p)
			}
			if tt.name == "v8" {
				encoded, err := json.Marshal(p)
				if err != nil {
					t.Fatal(err)
				}
				const want = `{"status":"ok","reason":null,"columns":["slot_name","plugin","slot_type","database","temporary","active","active_pid","xmin","catalog_xmin","xmin_age","restart_lsn","confirmed_flush_lsn","retained_wal_bytes","wal_status"],"rows":[["physical",null,"physical",null,false,true,null,null,null,null,null,null,null,null]],"truncated":0}`
				if string(encoded) != want {
					t.Fatalf("JSON snapshot: %s", encoded)
				}
			}
			var b bytes.Buffer
			if err := r.WriteJSON(&b); err != nil {
				t.Fatal(err)
			}
			var decoded map[string]any
			if err := json.Unmarshal(b.Bytes(), &decoded); err != nil {
				t.Fatal(err)
			}
			data := decoded["data"].(map[string]any)[facts.SlotDetailID].(map[string]any)
			if tt.name == "not found" {
				if report.ExitCode(r.Verdict) != 3 || len(data["rows"].([]any)) != 0 {
					t.Fatal(b.String())
				}
			} else {
				row := data["rows"].([]any)[0].([]any)
				for _, i := range []int{1, 3, 6, 7, 8, 9, 10, 11, 12, 13} {
					if row[i] != nil {
						t.Fatalf("column %s coerced NULL: %v", facts.SlotDetailColumns[i], row[i])
					}
				}
			}
			b.Reset()
			if err := r.WriteText(&b); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(b.String(), "SLOT DETAIL\n-----------") {
				t.Fatalf("detail layout bypassed: %s", b.String())
			}
			if tt.name == "v8" && !strings.Contains(b.String(), "wal_status") && !strings.Contains(b.String(), "unavailable on this server version") {
				t.Fatal(b.String())
			}
			if tt.name == "v8" && !strings.Contains(b.String(), "unavailable on this server version") {
				t.Fatal(b.String())
			}
		})
	}
}
