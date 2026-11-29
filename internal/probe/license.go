package probe

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// licenseInfoSQL is license.info: how many days the license has left and
// what it says. Both functions are KES's own and PUBLIC may run them
// (proacl empty); they answer on a standby too. get_license_validdays()
// is an integer: -2 for a permanent license, -1 (officially) for an expired
// one, else the days left. get_license_info() is one text, a line per
// field: "名称 --- 启用 --- 值", "名称 ------ 禁用" for a field the license
// does not use, and first "License Type --- <path of license.dat>".
// Source: KES FAQ (License 相关) and V9 manual (License 管理); captured on
// node1 and node2 2026-10-19 (V008R006C009B0014, system and kbdiag_ro).
// The license_information view the V9 manual names does not exist there.
const licenseInfoSQL = `select get_license_validdays()::bigint, get_license_info()`

func LicenseInfo(ctx context.Context, x *pgx.Conn) facts.LicenseInfo {
	st, reason, out := collectMeta(ctx, x, facts.LicenseInfoID, "default", licenseInfoSQL, func(r pgx.CollectableRow) (facts.License, error) {
		var days *int64
		var text *string
		if err := r.Scan(&days, &text); err != nil {
			return facts.License{}, err
		}
		l := parseLicenseInfo(text)
		l.ValidDays = days
		return l, nil
	})
	return facts.LicenseInfo{Status: st, Reason: reason, Rows: out}
}

// licenseFields are the get_license_info() names kbdiag keeps.
var licenseFields = map[string]func(*facts.License, *string){
	"产品名称":    func(l *facts.License, v *string) { l.Product = v },
	"细分版本模板名": func(l *facts.License, v *string) { l.Edition = v },
	"产品版本号":   func(l *facts.License, v *string) { l.ProductVersion = v },
	"生产日期":    func(l *facts.License, v *string) { l.ProducedOn = v },
	"有效期间":    func(l *facts.License, v *string) { l.ValidityPeriod = v },
	"MAC地址":   func(l *facts.License, v *string) { l.MAC = v },
	"最大连接数":   func(l *facts.License, v *string) { l.MaxConnections = v },
}

// parseLicenseInfo reads the fields kbdiag keeps out of get_license_info().
// It is collection, not judgment: a line it does not know is ignored, a
// field that is missing stays nil, and a NULL or empty text gives nothing.
// Tested in license_test.go against the node1 capture.
func parseLicenseInfo(text *string) facts.License {
	var l facts.License
	if text == nil {
		return l
	}
	for _, line := range strings.Split(*text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		// "名称 ------ 禁用": the field is not used by this license (a name has
		// no "---" in it, so a value ending in "------ 禁用" is not taken)
		if name, rest, ok := strings.Cut(line, "------"); ok && strings.TrimSpace(rest) == "禁用" && !strings.Contains(name, "---") {
			if strings.TrimSpace(name) == "浮动基准日期" {
				f := false
				l.FloatingBase = &f
			}
			continue
		}
		// at most 3 parts: a value keeps any "---" of its own as it is
		parts := strings.SplitN(line, "---", 3)
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		switch {
		case parts[0] == "License Type" && len(parts) >= 2:
			l.File = nonEmpty(strings.TrimSpace(strings.SplitN(line, "---", 2)[1]))
		case len(parts) == 3 && parts[1] == "启用":
			v := nonEmpty(parts[2])
			if parts[0] == "浮动基准日期" {
				t := true
				l.FloatingBase = &t
				continue
			}
			if set, ok := licenseFields[parts[0]]; ok {
				set(&l, v)
			}
		}
	}
	return l
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
