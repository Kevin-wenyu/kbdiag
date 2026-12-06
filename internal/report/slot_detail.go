package report

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"io"
)

func (r *Report) SetSlotDetail(d facts.SlotDetail) {
	r.layout = func(r *Report, w io.Writer) error {
		pal := paletteFor(w)
		width := termWidth(w)
		h := newDiagnosticWriter(w)
		h.section("SLOT DETAIL", "target="+d.Target)
		if d.Status != facts.StatusOK {
			h.line("  ", "unavailable: "+string(d.Status)+" "+d.Reason)
			return h.err
		}
		if len(d.Rows) == 0 {
			h.line("  ", "No matching replication slot observed")
			return h.err
		}
		for _, s := range d.Rows {
			row := s.Row()
			items := make([]kvItem, 0, len(facts.SlotDetailColumns))
			for i, name := range facts.SlotDetailColumns {
				value := cell(row[i])
				if name == "retained_wal_bytes" {
					value = bytesCell(row[i])
				}
				if name == "wal_status" && !d.HasWALStatus {
					value = "unavailable on this server version"
				}
				items = append(items, kvItem{Key: name, Value: value})
			}
			_ = writeKVBlock(w, "  ", items, width)
		}
		if d.WALStatusNote != "" {
			_ = writeKVBlock(w, "  ", []kvItem{{Key: "capability", Value: d.WALStatusNote}}, width)
		}
		_ = writeCompactFindings(w, pal, r.Findings, width)
		return h.err
	}
}
