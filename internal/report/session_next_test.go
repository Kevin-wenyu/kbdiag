package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestSessionNextSupportsIndexRelationLocks(t *testing.T) {
	pid := int32(42)
	rel := "kb_s1.target_pkey"
	v := sessionView{pid: pid, locks: facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: &pid, Locktype: "relation", Relation: &rel, Granted: true, Mode: "RowExclusiveLock"},
	}}}
	var out bytes.Buffer
	v.writeNext(&Report{}, &out)
	if !strings.Contains(out.String(), "kbdiag lock --table 'kb_s1.target_pkey'") {
		t.Fatalf("missing relation lock drill-down: %s", &out)
	}
	if strings.Contains(out.String(), "kbdiag object table ") {
		t.Fatalf("table command cannot inspect an index: %s", &out)
	}
}
