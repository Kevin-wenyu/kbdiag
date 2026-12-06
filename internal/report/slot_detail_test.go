package report

import (
	"bytes"
	"errors"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"io"
	"strings"
	"testing"
)

func TestSetSlotDetailLayoutOnly(t *testing.T) {
	r := &Report{}
	r.SetSlotDetail(facts.SlotDetail{Status: facts.StatusOK, Target: "slot", Rows: []facts.SlotDetailRow{{Name: "slot", Type: "physical", Active: true}}})
	if r.slots != nil || r.layout == nil {
		t.Fatal("detail must only set layout")
	}
	var b bytes.Buffer
	if err := r.layout(r, &b); err != nil {
		t.Fatal(err)
	}
	const want = "\nSLOT DETAIL\n-----------\n  target=slot\n  slot_name           : slot\n  plugin              : -\n  slot_type           : physical\n  database            : -\n  temporary           : false\n  active              : true\n  active_pid          : -\n  xmin                : -\n  catalog_xmin        : -\n  xmin_age            : -\n  restart_lsn         : -\n  confirmed_flush_lsn : -\n  retained_wal_bytes  : -\n  wal_status          : unavailable on this server version\n"
	if b.String() != want {
		t.Fatalf("want %q\ngot %q", want, b.String())
	}
}

func TestSlotDetailLayoutStates(t *testing.T) {
	for _, tt := range []struct {
		d    facts.SlotDetail
		want string
	}{
		{facts.SlotDetail{Status: facts.StatusOK, Target: "absent"}, "No matching replication slot observed"},
		{facts.SlotDetail{Status: facts.StatusSkipped, Reason: "permission denied"}, "permission denied"},
		{facts.SlotDetail{Status: facts.StatusError, Reason: "broken"}, "broken"},
	} {
		r := &Report{}
		r.SetSlotDetail(tt.d)
		var b bytes.Buffer
		if err := r.layout(r, &b); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), tt.want) {
			t.Fatal(b.String())
		}
	}
}

type slotDetailFailWriter struct{}

func (slotDetailFailWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestSlotDetailWriterFailure(t *testing.T) {
	for _, st := range []facts.Status{facts.StatusOK, facts.StatusSkipped} {
		r := &Report{}
		r.SetSlotDetail(facts.SlotDetail{Status: st})
		if err := r.layout(r, slotDetailFailWriter{}); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("got %v", err)
		}
	}
}

func TestSlotDetailEscapesAndWraps(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	name := "slot\x1b[2J" + strings.Repeat("x", 100)
	r := &Report{}
	r.SetSlotDetail(facts.SlotDetail{Status: facts.StatusOK, Target: name, Rows: []facts.SlotDetailRow{{Name: name}}})
	var b bytes.Buffer
	if err := r.layout(r, &b); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(b.String(), '\x1b') {
		t.Fatal("unescaped terminal control")
	}
	for _, line := range strings.Split(b.String(), "\n") {
		if len(line) > 80 {
			t.Fatalf("line too wide: %q", line)
		}
	}
}
