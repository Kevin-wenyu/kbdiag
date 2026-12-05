package report

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"io"
)

func (r *Report) SetSlotDetail(d facts.SlotDetail) {
	r.layout = func(_ *Report, w io.Writer) error {
		h := newDiagnosticWriter(w)
		h.section("SLOT DETAIL", "target="+d.Target)
		if d.Status != facts.StatusOK {
			h.line("+- ", "unavailable: "+string(d.Status)+" "+d.Reason)
			return h.err
		}
		if len(d.Rows) == 0 {
			h.line("+- ", "No matching replication slot observed")
			return h.err
		}
		for _, s := range d.Rows {
			row := s.Row()
			for i, name := range facts.SlotDetailColumns {
				value := cell(row[i])
				if name == "retained_wal_bytes" {
					value = bytesCell(row[i])
				}
				if name == "wal_status" && !d.HasWALStatus {
					value = "unavailable on this server version"
				}
				h.line("+- ", name+": "+value)
			}
		}
		if d.WALStatusNote != "" {
			h.line("+- ", "capability: "+d.WALStatusNote)
		}
		return h.err
	}
}
