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
		return sessionLine(w, "slots: "+statusReasonLine(v.list.Status, v.list.Reason))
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
	inactive, retained := 0, int64(0)
	for _, s := range rows {
		catalog = catalog || s.CatalogXmin != nil
		if !s.Active {
			inactive++
		}
		if s.RetainedWALBytes != nil {
			retained += max(0, *s.RetainedWALBytes)
		}
	}
	if err := viewSection(w, fmt.Sprintf("SLOTS (%d)", len(rows))); err != nil {
		return err
	}
	if err := sessionLine(w, fmt.Sprintf("  inactive=%d  retained=%s", inactive, size(float64(retained)))); err != nil {
		return err
	}
	header := []string{"NAME", "TYPE", "ACTIVE", "RETAINED", "XMIN"}
	if catalog {
		header = append(header, "CATALOG_XMIN")
	}
	header = append(header, "XMIN_AGE", "RESTART_LSN")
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
	if err := writeTableWithSublines(w, "  ", paletteFor(w), header, out, nil); err != nil {
		return err
	}
	return writeConstitutionNext(w, r, findingsNextCommands(r), width, 4)
}
