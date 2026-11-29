package probe

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"strings"
	"testing"
)

func TestPrimaryRecoveryFallback(t *testing.T) {
	for _, version := range []string{"V8", "V9"} {
		for _, tc := range []struct {
			name, role string
			nodes      []facts.ClusterNode
			want       int32
		}{
			{"single", "primary", []facts.ClusterNode{{NodeID: 1, Type: "primary", Active: true}, {NodeID: 2, Type: "standby", Active: true}}, 1},
			{"multiple", "primary", []facts.ClusterNode{{NodeID: 1, Type: "primary", Active: true}, {NodeID: 2, Type: "primary", Active: true}}, 0},
			{"inactive", "primary", []facts.ClusterNode{{NodeID: 1, Type: "primary", Active: false}}, 0},
			{"standby", "standby", []facts.ClusterNode{{NodeID: 1, Type: "primary", Active: true}}, 0},
			{"unknown role", "", []facts.ClusterNode{{NodeID: 1, Type: "primary", Active: true}}, 0},
			{"explicit wins", "primary", []facts.ClusterNode{{NodeID: 1, Type: "primary", Active: true}, {NodeID: 2, Type: "standby", Active: true, IsLocal: true}}, 2},
		} {
			t.Run(version+"/"+tc.name, func(t *testing.T) {
				n := identifyPrimary(facts.ClusterNodes{Status: facts.StatusOK, Rows: tc.nodes}, tc.role)
				var found int32
				for _, row := range n.Rows {
					if row.IsLocal {
						if found != 0 {
							t.Fatal("multiple local nodes")
						}
						found = row.NodeID
					}
				}
				if found != tc.want {
					t.Fatalf("local=%d, want %d", found, tc.want)
				}
				if tc.name == "single" && !strings.Contains(n.Reason, "recovery role=primary") {
					t.Fatal("missing identification source", n.Reason)
				}
				if tc.name == "multiple" && !strings.Contains(n.Reason, "no fallback guess") {
					t.Fatal(n.Reason)
				}
			})
		}
	}
	if got := identifyPrimary(facts.ClusterNodes{Status: facts.StatusSkipped, Reason: "permission denied"}, "primary"); got.Reason != "permission denied" {
		t.Fatal(got)
	}
}
