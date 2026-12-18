package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// slotDetailView renders `kbdiag slots <name>` under the v2.5 constitution:
// the shared header (with the not-found probe noted as missing evidence),
// then one compact KV block per matching row.
type slotDetailView struct{ d facts.SlotDetail }

func (r *Report) SetSlotDetail(d facts.SlotDetail) {
	v := &slotDetailView{d: d}
	r.constitution = v.write
}

func (v *slotDetailView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	missing := r.missingProbes()
	if v.d.Status != facts.StatusOK && missing[facts.SlotDetailID] == "" {
		missing[facts.SlotDetailID] = v.d.Reason
	}
	if v.d.Status == facts.StatusOK && len(v.d.Rows) == 0 {
		missing[facts.SlotDetailID] = fmt.Sprintf("no slot named %s", v.d.Target)
	}
	if err := writeConstitutionHeader(w, r, "ha slots", width, missing); err != nil {
		return err
	}
	if v.d.Status != facts.StatusOK {
		return nil
	}
	if err := viewSection(w, "SLOT "+escapeControl(v.d.Target)); err != nil {
		return err
	}
	if len(v.d.Rows) == 0 {
		return sessionLine(w, "  No matching replication slot observed")
	}
	for _, s := range v.d.Rows {
		row := s.Row()
		var items []viewKVItem
		for i, name := range facts.SlotDetailColumns {
			value := fullCell(row[i])
			if name == "retained_wal_bytes" {
				if n, ok := number(row[i]); ok {
					value = size(max(0, n))
				} else {
					value = "-"
				}
			}
			if name == "wal_status" && !v.d.HasWALStatus {
				value = "unavailable on this server version"
			}
			items = append(items, viewKVItem{Key: name, Value: value})
		}
		if err := writeViewKV(w, items); err != nil {
			return err
		}
	}
	if v.d.WALStatusNote != "" {
		if err := sessionLine(w, "  capability: "+v.d.WALStatusNote); err != nil {
			return err
		}
	}
	return writeConstitutionNext(w, r, nil, width, 4)
}
