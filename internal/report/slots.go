package report

import (
	"fmt"
	"io"
	"sort"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// slotsView is the ha slots text layout (v2.5 constitution): one row per
// slot, inactive ones first, then the ones keeping the most WAL.
type slotsView struct{ list facts.SlotList }

func (r *Report) SetSlots(l facts.SlotList) {
	v := &slotsView{list: l}
	r.slots = v
	r.constitution = v.write
}

func (v *slotsView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	if err := writeConstitutionHeader(w, r, "ha slots", width, r.missingProbes()); err != nil {
		return err
	}
	if v.list.Status != facts.StatusOK {
		return nil
	}
	if len(v.list.Rows) == 0 {
		return sessionLine(w, "No replication slots observed on this node")
	}
	rows := append([]facts.Slot(nil), v.list.Rows...)
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Active != b.Active {
			return !a.Active
		}
		ah := a.Xmin != nil || a.CatalogXmin != nil
		bh := b.Xmin != nil || b.CatalogXmin != nil
		if !a.Active && ah != bh {
			return ah
		}
		if (a.RetainedWALBytes == nil) != (b.RetainedWALBytes == nil) {
			return a.RetainedWALBytes != nil
		}
		if a.RetainedWALBytes != nil && max(0, *a.RetainedWALBytes) != max(0, *b.RetainedWALBytes) {
			return *a.RetainedWALBytes > *b.RetainedWALBytes
		}
		return a.Name < b.Name
	})
	// catalog_xmin only matters for logical slots; the column appears when
	// some slot has one
	catalog := false
	for _, s := range rows {
		catalog = catalog || s.CatalogXmin != nil
	}
	if err := viewSection(w, fmt.Sprintf("SLOTS (%d)", len(rows))); err != nil {
		return err
	}
	if err := sessionLine(w, "  "+slotSummary(r.Data[facts.SlotListID])); err != nil {
		return err
	}
	header := []string{"NAME", "TYPE", "ACTIVE", "RETAINED", "XMIN"}
	align := []Align{AlignLeft, AlignLeft, AlignLeft, AlignRight, AlignRight}
	if catalog {
		header = append(header, "CATALOG_XMIN")
		align = append(align, AlignRight)
	}
	header = append(header, "XMIN_AGE", "RESTART_LSN")
	align = append(align, AlignRight, AlignLeft)
	var out [][]string
	for _, s := range rows {
		active := "no"
		if s.Active {
			active = "yes"
			if s.ActivePID != nil {
				active = fmt.Sprintf("yes (pid %d)", *s.ActivePID)
			}
		}
		kept := "-"
		if s.RetainedWALBytes != nil {
			kept = size(max(0, float64(*s.RetainedWALBytes))) // see rule.Slots
		}
		row := []string{fullCell(s.Name), fullCell(s.Type), active, kept, fullCell(s.Xmin)}
		if catalog {
			row = append(row, fullCell(s.CatalogXmin))
		}
		out = append(out, append(row, fullCell(s.XminAge), fullCell(s.RestartLSN)))
	}
	if err := writeTableWithSublines(w, "  ", paletteFor(w), header, out, nil, align...); err != nil {
		return err
	}
	var next []string
	if top := rows[0]; top.Name != "" && escapeControl(top.Name) == top.Name {
		next = append(next, "kbdiag ha slots "+shellQuote(top.Name))
	}
	for _, s := range rows {
		xid := s.Xmin
		if xid == nil {
			xid = s.CatalogXmin
		}
		if xid != nil {
			next = append(next, fmt.Sprintf("kbdiag txn --xid %d", *xid))
			break
		}
	}
	return writeConstitutionNext(w, r, next, width, 4)
}

// Slot spans end at the same WAL position and overlap.
func slotSummary(p Probe) string {
	inactive := 0
	span := -1.0
	for _, row := range p.rows() {
		if active, ok := row["active"].(bool); ok && !active {
			inactive++
		}
		if n, ok := number(row["retained_wal_bytes"]); ok {
			span = max(span, 0, n)
		}
	}
	largest := "-"
	if span >= 0 {
		largest = size(span)
	}
	return fmt.Sprintf("inactive=%d  largest_slot_span=%s", inactive, largest)
}
