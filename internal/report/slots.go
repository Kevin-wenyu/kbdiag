package report

import (
	"fmt"
	"io"
	"sort"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// slotsView is the slots text layout (plan 2026-09-26-polish-remaining,
// stage 6): one row per slot, inactive ones first, then the ones keeping
// the most WAL.
type slotsView struct{ list facts.SlotList }

func (r *Report) SetSlots(l facts.SlotList) { r.slots = &slotsView{list: l} }

func (v *slotsView) write(w io.Writer) error {
	if v.list.Status != facts.StatusOK {
		writeNotOKAs(w, facts.SlotListID, v.list.Status, v.list.Reason)
		return nil
	}
	if len(v.list.Rows) == 0 {
		fmt.Fprintln(w, "\nNo replication slots observed on this node")
		return nil
	}
	fmt.Fprintln(w, "\nslots")
	writeKV(w, 0, [][2]string{{"count", fmt.Sprint(len(v.list.Rows))}})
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
	cols := []TableCol{
		{Title: "name", Align: AlignLeft},
		{Title: "type", Align: AlignLeft},
		{Title: "active", Align: AlignLeft},
		{Title: "retained", Align: AlignRight},
		{Title: "xmin", Align: AlignLeft},
	}
	if catalog {
		cols = append(cols, TableCol{Title: "catalog xmin", Align: AlignLeft})
	}
	cols = append(cols, TableCol{Title: "xmin age", Align: AlignRight}, TableCol{Title: "restart_lsn", Align: AlignLeft})
	out := make([][]string, len(rows))
	for i, s := range rows {
		active := "no"
		if s.Active {
			active = "yes"
			if s.ActivePID != nil {
				active = fmt.Sprintf("yes (pid %d)", *s.ActivePID)
			}
		}
		retained := "-"
		if s.RetainedWALBytes != nil {
			retained = size(max(0, float64(*s.RetainedWALBytes))) // see rule.Slots
		}
		row := []string{escapeControl(s.Name), cell(s.Type), active, retained, cell(s.Xmin)}
		if catalog {
			row = append(row, cell(s.CatalogXmin))
		}
		out[i] = append(row, cell(s.XminAge), cell(s.RestartLSN))
	}
	return writeAlignedTable(w, "  ", cols, out, layoutWidth(w))
}
