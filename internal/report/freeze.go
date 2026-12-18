package report

import (
	"fmt"
	"io"
	"math/big"
	"sort"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

type maintScope struct {
	schemas    []string
	allSchemas bool
}

func (r *Report) freezeBits(limits map[string]any) int {
	maxAge, _ := limits["autovacuum_freeze_max_age"].(int64)
	if r.xidBytes >= 8 || maxAge > facts.XIDStopAge {
		return 64
	}
	if r.xidBytes == 4 || limits != nil {
		return 32
	}
	return 0
}

func freezeLimitItems(row map[string]any, bits int) []viewKVItem {
	stop := "?"
	switch bits {
	case 32:
		stop = fmt.Sprintf("32-bit XID: %d", facts.XIDStopAge)
	case 64:
		stop = "64-bit XID: not applicable"
	}
	return []viewKVItem{
		{"freeze_max_age", freezeAge(row["autovacuum_freeze_max_age"])},
		{"mxid_freeze_max_age", freezeAge(row["autovacuum_multixact_freeze_max_age"])},
		{"vacuum_freeze_table_age", freezeAge(row["vacuum_freeze_table_age"])},
		{"stop_limit", stop},
	}
}

func freezeAge(v any) string {
	if age, ok := v.(int64); ok {
		return fmt.Sprint(age)
	}
	return "?"
}

func writeFreeze(r *Report, w io.Writer) error {
	v := r.maintScope
	width := termWidth(w)
	missing := r.missingProbes()
	limits := r.Data[facts.FreezeLimitsID].firstRow()
	if err := writeConstitutionHeader(w, r, "maint freeze", width, missing); err != nil {
		return err
	}
	if err := viewSection(w, "LIMITS"); err != nil {
		return err
	}
	maxAge, _ := limits["autovacuum_freeze_max_age"].(int64)
	mxMaxAge, _ := limits["autovacuum_multixact_freeze_max_age"].(int64)
	bits := r.freezeBits(limits)
	if err := writeViewKV(w, freezeLimitItems(limits, bits)); err != nil {
		return err
	}
	if p := r.Data[facts.FreezeDatabasesID]; p.Status == facts.StatusOK {
		if err := viewSection(w, fmt.Sprintf("DATABASES (%d)  instance-wide", len(p.Rows))); err != nil {
			return err
		}
		dbs := p.rows()
		sort.SliceStable(dbs, func(i, j int) bool {
			xa, _ := number(dbs[i]["xid_age"])
			xb, _ := number(dbs[j]["xid_age"])
			ma, _ := number(dbs[i]["mxid_age"])
			mb, _ := number(dbs[j]["mxid_age"])
			ga, gb := max(xa, ma), max(xb, mb)
			if ga != gb {
				return ga > gb
			}
			if xa != xb {
				return xa > xb
			}
			return identifierCell(dbs[i]["datname"]) < identifierCell(dbs[j]["datname"])
		})
		var rows [][]string
		for _, row := range dbs {
			xAge, xOK := row["xid_age"].(int64)
			mAge, mOK := row["mxid_age"].(int64)
			of, margin := freezeUrgency(xAge, xOK, maxAge, mAge, mOK, mxMaxAge)
			left := "?"
			if bits == 32 {
				hasStop := false
				var minLeft int64
				if xOK {
					minLeft = max(0, facts.XIDStopAge-xAge)
					hasStop = true
				}
				if mOK {
					mLeft := max(0, facts.MXIDStopAge-mAge)
					if !hasStop || mLeft < minLeft {
						minLeft = mLeft
						hasStop = true
					}
				}
				if hasStop {
					left = fmt.Sprint(minLeft)
				}
			}
			if bits == 64 {
				left = "-"
			}
			rows = append(rows, []string{identifierCell(row["datname"]), freezeAge(row["xid_age"]), of, margin, freezeAge(row["mxid_age"]), left})
		}
		if len(rows) > 0 {
			if err := writeTableWithSublines(w, "  ", paletteFor(w), []string{"DATABASE", "XID AGE", "MAX%", "TO MAX", "MXID AGE", "TO STOP"}, rows, nil, AlignLeft, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight); err != nil {
				return err
			}
		}
	}
	p := r.Data[facts.FreezeTablesID]
	scope := "all"
	if len(v.schemas) > 0 {
		scope = escapeControl(strings.Join(v.schemas, ", "))
	} else if !v.allSchemas {
		scope += " (use --schema to narrow)"
	}
	title := "TABLES"
	if p.Status == facts.StatusOK {
		title = fmt.Sprintf("TABLES (%d)  oldest first", len(p.Rows)+p.Truncated)
	}
	if err := viewSection(w, title); err != nil {
		return err
	}
	if err := writeDefinition(w, "  ", "Current database, schemas="+scope, width); err != nil {
		return err
	}
	if p.Status != facts.StatusOK {
		return writeConstitutionNext(w, r, nil, width, 4)
	}
	var rows [][]string
	for _, row := range p.rows() {
		sz := "?"
		if n, ok := number(row["heap_bytes_est"]); ok {
			sz = size(n)
		}
		rows = append(rows, []string{identifierCell(row["relation"]), relkind(identifierCell(row["relkind"])), freezeAge(row["xid_age"]), freezeAge(row["mxid_age"]), sz})
	}
	if len(rows) > 0 {
		if err := writeTableWithSublines(w, "  ", paletteFor(w), []string{"RELATION", "KIND", "XID AGE", "MXID AGE", "HEAP (EST.)"}, rows, nil, AlignLeft, AlignLeft, AlignRight, AlignRight, AlignRight); err != nil {
			return err
		}
	}
	writeTruncated(w, p.Truncated)
	return writeConstitutionNext(w, r, nil, width, 4)
}

// freezeUrgency picks the more urgent of (xAge/maxAge) and (mAge/mxMaxAge)
// using exact integer arithmetic (big.Int) so ratios like 58000000/200000000
// never lose precision to float64 rounding and large ages never overflow int64.
func freezeUrgency(xAge int64, xOK bool, maxAge int64, mAge int64, mOK bool, mxMaxAge int64) (pct string, margin string) {
	type cand struct {
		age, limit int64
	}
	var best *cand
	better := func(a, b cand) bool {
		lhs := new(big.Int).Mul(big.NewInt(a.age), big.NewInt(b.limit))
		rhs := new(big.Int).Mul(big.NewInt(b.age), big.NewInt(a.limit))
		if cmp := lhs.Cmp(rhs); cmp != 0 {
			return cmp > 0
		}
		return max(0, a.limit-a.age) < max(0, b.limit-b.age)
	}
	if xOK && maxAge > 0 {
		c := cand{xAge, maxAge}
		best = &c
	}
	if mOK && mxMaxAge > 0 {
		c := cand{mAge, mxMaxAge}
		if best == nil || better(c, *best) {
			best = &c
		}
	}
	if best == nil {
		return "?", "?"
	}
	num := new(big.Int).Mul(big.NewInt(max(0, best.age)), big.NewInt(100))
	pctVal := new(big.Int).Quo(num, big.NewInt(best.limit))
	return pctVal.String() + "%", fmt.Sprint(max(0, best.limit-best.age))
}
