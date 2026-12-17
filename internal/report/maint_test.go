package report

import "testing"

func TestDeadPercent(t *testing.T) {
	for _, tc := range []struct {
		live, dead int64
		want       string
	}{
		{-1, 2, "-"}, {2, -1, "-"}, {0, 0, "-"}, {3, 1, "25.0%"},
	} {
		if got := deadPercent(&tc.live, &tc.dead); got != tc.want {
			t.Errorf("live=%d dead=%d: got %s, want %s", tc.live, tc.dead, got, tc.want)
		}
	}
}

func TestTableFitsDisplayWidth(t *testing.T) {
	rows := [][]string{{"表"}}
	if !tableFitsWidth("  ", nil, rows, 4) || tableFitsWidth("  ", nil, rows, 3) {
		t.Fatal("expected two columns for 表")
	}
}
