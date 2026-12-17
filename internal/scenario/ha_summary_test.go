package scenario

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"golang.org/x/text/width"
)

// Exercise every source field, so adding a source without collecting it once
// (or starting it after cancellation) is a regression rather than a silent gap.
func TestSummaryCollectorsOnceAndCancellation(t *testing.T) {
	for _, sources := range []any{HASummarySources{}, MaintSummarySources{}, InstSummarySources{}} {
		for _, cancelled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%T/cancel=%v", sources, cancelled), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				value := reflect.New(reflect.TypeOf(sources)).Elem()
				calls := make([]int, value.NumField())
				for i := 0; i < value.NumField(); i++ {
					index := i
					fn := value.Field(i).Type()
					value.Field(i).Set(reflect.MakeFunc(fn, func(args []reflect.Value) []reflect.Value {
						calls[index]++
						out := reflect.New(fn.Out(0)).Elem()
						out.FieldByName("Status").SetString("ok")
						if cancelled {
							cancel()
						}
						return []reflect.Value{out}
					}))
				}
				var data any
				switch s := value.Interface().(type) {
				case HASummarySources:
					data = CollectHASummary(ctx, s)
				case MaintSummarySources:
					data = CollectMaintSummary(ctx, s)
				case InstSummarySources:
					data = CollectInstSummary(ctx, s)
				}
				d := reflect.ValueOf(data)
				for i, n := range calls {
					want := 1
					if cancelled && i > 0 {
						want = 0
					}
					if n != want {
						t.Fatalf("source %d calls=%d want=%d", i, n, want)
					}
					status := d.Field(i).FieldByName("Status").String()
					if want == 0 && status != "skipped" {
						t.Fatalf("source %d status=%s", i, status)
					}
				}
			})
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := CollectHASummary(ctx, HASummarySources{Nodes: func(context.Context) facts.ClusterNodes {
		t.Fatal("called with exhausted budget")
		return facts.ClusterNodes{}
	}})
	if d.Nodes.Status != facts.StatusSkipped || d.Nodes.Reason == "" {
		t.Fatal(d.Nodes)
	}
}

func TestHAClusterSyncReusesNodes(t *testing.T) {
	calls := 0
	d := CollectHASummary(context.Background(), HASummarySources{
		Nodes: func(context.Context) facts.ClusterNodes {
			calls++
			return facts.ClusterNodes{Status: facts.StatusOK, Rows: []facts.ClusterNode{{NodeID: 7, IsLocal: true}}}
		},
		ClusterSync: func(_ context.Context, n facts.ClusterNodes) facts.ClusterSyncs {
			if len(n.Rows) != 1 || n.Rows[0].NodeID != 7 {
				t.Fatal("lost collected nodes", n)
			}
			return facts.ClusterSyncs{Status: facts.StatusOK}
		},
	})
	if calls != 1 || d.ClusterSync.Status != facts.StatusOK {
		t.Fatal(calls, d)
	}
}

func TestHASummaryPreservesLeafFindings(t *testing.T) {
	c := facts.Context{Role: "primary"}
	d := CollectHASummary(context.Background(), HASummarySources{})
	d.Slots = facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: "abandoned", Active: false, RetainedWALBytes: i64(1 << 30)}}}
	got := HASummary(c, d)
	leaf := Slots(c, d.Slots)
	if got.Command != "ha.summary" || got.Verdict != leaf.Verdict || !reflect.DeepEqual(got.Findings, leaf.Findings) {
		t.Fatalf("summary findings changed: %#v vs %#v", got.Findings, leaf.Findings)
	}
	if !reflect.DeepEqual(got.Data[facts.SlotListID], leaf.Data[facts.SlotListID]) {
		t.Fatal("slot evidence changed")
	}
	if _, ok := got.Data[facts.InstDownstreamsID]; ok {
		t.Fatal("duplicated sender probe")
	}
}

// textWidth mirrors report.displayWidth (unexported): East-Asian wide and
// fullwidth runes count as two columns.
func textWidth(s string) int {
	n := 0
	for _, r := range s {
		switch width.LookupRune(r).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			n += 2
		default:
			n++
		}
	}
	return n
}

func TestDomainASCIIWidthAndJSONStability(t *testing.T) {
	c := facts.Context{Role: "primary", Version: "KES V9", User: "reader", Database: "app", CollectedAt: time.Unix(0, 0)}
	d := CollectHASummary(context.Background(), HASummarySources{})
	long := strings.Repeat("schema_", 20) + "\u4e2d\x1b"
	d.Slots = facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: long, Active: false, RetainedWALBytes: i64(1 << 30)}}}
	reps := []*report.Report{
		Repl(c, d.Downstreams, d.Sync, d.Upstream, d.Replay), Slots(c, d.Slots), Cluster(c, d.Nodes, d.Events, facts.InstDownstreams{}, d.ClusterSync),
		WAL(c, d.Position, d.WAL, d.Slots, d.Ready), Archive(c, d.Archive, d.Ready), Checkpoint(c, facts.CheckpointStats{}, facts.CheckpointLast{}, facts.CheckpointSettings{}),
		Vacuum(c, facts.VacuumTables{}, facts.VacuumProgress{}, facts.VacuumSettings{}, VacuumOptions{}), Freeze(c, facts.FreezeDatabases{}, facts.FreezeTables{}, facts.FreezeLimits{}, FreezeOptions{}),
		Params(c, facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{{Name: long, PendingRestart: true}}}), License(c, facts.LicenseInfo{}),
		HASummary(c, d), MaintSummary(c, MaintSummaryData{}, MaintSummaryOptions{}), InstSummary(c, InstSummaryData{}),
	}
	for _, width := range []int{40, 60, 80, 120, 200} {
		t.Setenv("COLUMNS", fmt.Sprint(width))
		for _, rep := range reps {
			t.Run(fmt.Sprintf("%s/%d", rep.Command, width), func(t *testing.T) {
				var before, after, out bytes.Buffer
				if err := rep.WriteJSON(&before); err != nil {
					t.Fatal(err)
				}
				if err := rep.WriteTextAt(&out, "host:54321"); err != nil {
					t.Fatal(err)
				}
				if err := rep.WriteJSON(&after); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(before.Bytes(), after.Bytes()) {
					t.Fatal("text mutated JSON contract")
				}
				wantLabel := rep.Command
				switch wantLabel {
				case "ha.summary":
					wantLabel = "ha"
				case "maint.summary":
					wantLabel = "maint"
				case "inst.summary":
					wantLabel = "server"
				}
				// The v2.5 constitution views (ha/wal domain) keep UTF-8 and
				// render the shared viewHeader; the older domain views still
				// escape everything to ASCII with an endpoint= token.
				constitution := map[string]bool{
					"repl": true, "slots": true, "cluster": true, "wal": true,
					"archive": true, "checkpoint": true, "ha": true,
					"maint": true, "freeze": true, "vacuum": true,
				}[wantLabel]
				if constitution {
					for _, s := range []string{wantLabel + " ", "reader@host:54321"} {
						if !strings.Contains(out.String(), s) {
							t.Fatalf("missing %s: %s", s, out.String())
						}
					}
				} else {
					for _, s := range []string{wantLabel + "  ", "endpoint=host:54321"} {
						if !strings.Contains(out.String(), s) {
							t.Fatalf("missing %s: %s", s, out.String())
						}
					}
				}
				for _, b := range out.Bytes() {
					if b == 27 || (!constitution && b > 127) {
						t.Fatalf("non-ASCII/control output: %q", out.String())
					}
				}
				for _, line := range strings.Split(out.String(), "\n") {
					if textWidth(line) > width {
						t.Fatalf("line exceeds width %d: %q", width, line)
					}
					for _, b := range []byte(line) {
						if b < 32 || b == 127 {
							t.Fatalf("control byte in output: %q", out.String())
						}
					}
				}
			})
		}
	}
}

func TestSummaryMissingSourcesUnknown(t *testing.T) {
	c := facts.Context{Role: "primary"}
	for _, r := range []*report.Report{HASummary(c, CollectHASummary(context.Background(), HASummarySources{})), MaintSummary(c, CollectMaintSummary(context.Background(), MaintSummarySources{}), MaintSummaryOptions{}), InstSummary(c, CollectInstSummary(context.Background(), InstSummarySources{}))} {
		if r.Verdict != rule.VerdictUNKNOWN {
			t.Fatalf("%s falsely healthy: %s", r.Command, r.Verdict)
		}
	}
}

func TestHASummaryGoldens(t *testing.T) {
	t.Setenv("COLUMNS", "")
	for _, name := range []string{"primary", "standby", "masked"} {
		t.Run(name, func(t *testing.T) {
			node := "node1"
			if name == "standby" {
				node = "node2"
			}
			var d HASummaryData
			var c facts.Context
			c, d.Downstreams, d.Sync, d.Upstream, d.Replay = replFacts(t, node, "")
			c.Database = "esrep"
			d.Nodes, d.Events = clusterFacts(t, node)
			d.Position, d.WAL, d.Slots, d.Ready = walFacts(t)
			d.Archive = facts.ArchiveStatus{Status: facts.StatusOK, Rows: []facts.Archiver{{Mode: "off"}}}
			d.Ready.Rows = []facts.ArchiveQueue{{}}
			if name == "standby" {
				d.ClusterSync = syncStandby
				d.Position.Rows = []facts.Position{{InRecovery: true, LSN: d.Replay.Rows[0].ReplayLSN}}
				d.Slots.Rows = nil
			} else {
				d.ClusterSync = labSync(d.Sync.Rows[0].StandbyNames)
			}
			if name == "masked" {
				c.User = "kbdiag_ro"
				d.Downstreams.Rows = []facts.Replica{{PID: 1, ApplicationName: str("node2")}}
			}
			assertGolden(t, "ha_summary_"+name, HASummary(c, d))
		})
	}
}

func TestHASynchronousNow(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c, d, s, u, r := replFacts(t, "node1", "")
	d.Rows = []facts.Replica{{PID: 1}}
	for _, tc := range []struct{ summary, detail string }{{"synchronous_now=? (masked)", "synchronous now : ? (masked)"}, {"synchronous_now>=1 (partial)", "synchronous now : >=1 (partial)"}} {
		h := CollectHASummary(context.Background(), HASummarySources{})
		h.Downstreams, h.Sync, h.Upstream, h.Replay = d, s, u, r
		for _, rep := range []*report.Report{Repl(c, d, s, u, r), HASummary(c, h)} {
			want := tc.summary
			if rep.Command == "repl" {
				want = tc.detail
			}
			if got := strings.Join(strings.Fields(adversarialText(t, rep)), " "); !strings.Contains(got, want) {
				t.Errorf("%s missing %q\n%s", rep.Command, want, got)
			}
		}
		d.Rows = append(d.Rows, facts.Replica{PID: 2, ApplicationName: str("node2"), State: str("streaming"), SyncState: str("quorum")})
	}
}

func TestHALargestSlotSpan(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "system", "local")
	d := CollectHASummary(context.Background(), HASummarySources{})
	d.Slots = facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: "a", RetainedWALBytes: i64(3 << 30)}, {Name: "b", RetainedWALBytes: i64(1 << 30)}, {Name: "unused"}}}
	for _, want := range []string{"largest_slot_span=3072 MB", "largest_slot_span=-"} {
		for _, rep := range []*report.Report{Slots(c, d.Slots), HASummary(c, d)} {
			if got := adversarialText(t, rep); !strings.Contains(got, want) {
				t.Errorf("%s missing %q\n%s", rep.Command, want, got)
			}
		}
		d.Slots.Rows = []facts.Slot{{Name: "unused"}}
	}
}

func TestHARepmgrUnavailable(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "system", "local")
	c.Database = "test"
	d := CollectHASummary(context.Background(), HASummarySources{})
	d.Nodes = facts.ClusterNodes{Status: facts.StatusNotApplicable, Reason: "no repmgr schema in database test"}
	var buf bytes.Buffer
	if err := HASummary(c, d).WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, "repmgr metadata unavailable in database test") || !strings.Contains(got, "kbdiag ha cluster -d esrep") || strings.Contains(got, "not a repmgr cluster") {
		t.Fatal(got)
	}
}
