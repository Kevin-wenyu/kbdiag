package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func writeTxnHorizon(r *Report, w io.Writer) {
	pal := paletteFor(w)
	line := func(s string) {
		diagnosticLine(w, pal, "  "+s, "")
	}
	diagnosticSection(w, pal, "HORIZON")
	p := r.Data[facts.TxnHorizonID]
	h := p.Rows[0]
	line(fmt.Sprintf("%s scope=primary_cleanup (observed candidates)", h[0]))
	for i := 2; i <= 4; i++ {
		line(p.Columns[i] + " : " + cell(h[i]))
	}
	diagnosticSection(w, pal, "HOLDERS")
	holders := r.Data[facts.TxnHorizonHoldersID].Rows
	if len(holders) == 0 {
		line("none observed")
	}
	for _, v := range holders {
		source := v[2].(string)
		id := v[3].(string)
		label := id
		switch source {
		case "session.activity.backend_xid":
			label = "backend PID " + strings.TrimPrefix(id, "pid:") + " xid (transaction owner)"
		case "session.activity.backend_xmin":
			label = "backend PID " + strings.TrimPrefix(id, "pid:") + " xmin (snapshot horizon)"
		case "txn.prepared.transaction":
			label = "2PC " + id + " (prepared xid owner)"
		case "slot.list.xmin":
			label = "slot " + id + " xmin"
		case "slot.list.catalog_xmin":
			label = "slot " + id + " catalog_xmin"
		}
		line(fmt.Sprintf("xid=%s %s scope=%s %s", cell(v[0]), v[1], v[4], label))
	}
	diagnosticSection(w, pal, "HORIZON COVERAGE")
	line("coverage=" + h[5].(string) + "; candidates do not prove tuple retention")
	for _, source := range h[6].([]string) {
		line(source + " not collected/fully visible; an older horizon holder may exist")
	}
}
