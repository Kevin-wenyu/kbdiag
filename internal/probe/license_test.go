package probe

import (
	"os"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func ptr(s string) *string { return &s }

func val(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

// The node1 capture (redacted): the comment lines, then
// get_license_validdays() on one line and get_license_info() after it.
func TestParseLicenseInfoCapture(t *testing.T) {
	b, err := os.ReadFile("../../e2e/testdata/captures/v02/license_node1_sys_info.txt")
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(l, "--") {
			lines = append(lines, l)
		}
	}
	if lines[0] != "-2" {
		t.Fatalf("validdays line = %q", lines[0])
	}
	text := strings.Join(lines[1:], "\n")
	l := parseLicenseInfo(&text)
	want := map[string]string{
		"file":            "/home/kingbase/cluster/install/kingbase/bin/../../license.dat",
		"product":         "KingbaseES V8",
		"edition":         "SALES-企业版 V8R6",
		"product_version": "V008R006C",
		"produced_on":     "2021-10-13",
		"validity_period": "0",
		"mac":             "00:00:00:00:00:00",
		"max_connections": "0",
	}
	got := map[string]string{
		"file": val(l.File), "product": val(l.Product), "edition": val(l.Edition), "product_version": val(l.ProductVersion),
		"produced_on": val(l.ProducedOn), "validity_period": val(l.ValidityPeriod), "mac": val(l.MAC), "max_connections": val(l.MaxConnections),
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s = %q, want %q", k, got[k], w)
		}
	}
	if l.FloatingBase == nil || *l.FloatingBase {
		t.Errorf("floating_base = %v, want false (禁用)", l.FloatingBase)
	}
	if l.ValidDays != nil {
		t.Error("the parser must not set valid_days: it comes from its own function")
	}
}

func TestParseLicenseInfoEdges(t *testing.T) {
	cases := []struct {
		name string
		text *string
		chk  func(t *testing.T, l facts.License)
	}{
		{"NULL", nil, func(t *testing.T, l facts.License) {
			if l != (facts.License{}) {
				t.Errorf("got %+v", l)
			}
		}},
		{"empty", ptr(""), func(t *testing.T, l facts.License) {
			if l != (facts.License{}) {
				t.Errorf("got %+v", l)
			}
		}},
		{"garbage", ptr("no separators here\n---\n------\n启用\n --- --- "), func(t *testing.T, l facts.License) {
			if l != (facts.License{}) {
				t.Errorf("got %+v", l)
			}
		}},
		{"CRLF and padding", ptr("License Type ---   /opt/lic.dat  \r\n  细分版本模板名  ---  启用  ---  TEST-企业版 V9  \r\n"), func(t *testing.T, l facts.License) {
			if val(l.File) != "/opt/lic.dat" || val(l.Edition) != "TEST-企业版 V9" {
				t.Errorf("file=%q edition=%q", val(l.File), val(l.Edition))
			}
		}},
		{"floating base on", ptr("浮动基准日期 --- 启用 --- 2026-10-01"), func(t *testing.T, l facts.License) {
			if l.FloatingBase == nil || !*l.FloatingBase {
				t.Errorf("floating_base = %v", l.FloatingBase)
			}
		}},
		{"value holding the separator", ptr("产品名称 --- 启用 --- a --- b"), func(t *testing.T, l facts.License) {
			if val(l.Product) != "a --- b" {
				t.Errorf("product = %q", val(l.Product))
			}
		}},
		{"path holding the separator", ptr("License Type --- /opt/a---b/license.dat"), func(t *testing.T, l facts.License) {
			if val(l.File) != "/opt/a---b/license.dat" {
				t.Errorf("file = %q", val(l.File))
			}
		}},
		{"value ending like a disabled field", ptr("产品名称 --- 启用 --- x ------ 禁用"), func(t *testing.T, l facts.License) {
			if val(l.Product) != "x ------ 禁用" {
				t.Errorf("product = %q", val(l.Product))
			}
		}},
		{"empty value", ptr("MAC地址 --- 启用 --- "), func(t *testing.T, l facts.License) {
			if l.MAC != nil {
				t.Errorf("mac = %q, want nil", val(l.MAC))
			}
		}},
		{"a disabled field other than the floating base", ptr("MAC地址 ------ 禁用\n最大连接数 ------ 禁用"), func(t *testing.T, l facts.License) {
			if l.MAC != nil || l.MaxConnections != nil || l.FloatingBase != nil {
				t.Errorf("got %+v", l)
			}
		}},
		{"names it does not keep", ptr("用户名称 --- 启用 --- 某单位\n项目名称 --- 启用 --- 某项目\nLicense序列号 --- 启用 --- X-1"), func(t *testing.T, l facts.License) {
			if l != (facts.License{}) {
				t.Errorf("customer fields leaked: %+v", l)
			}
		}},
		{"a field named twice keeps the last", ptr("产品名称 --- 启用 --- A\n产品名称 --- 启用 --- B"), func(t *testing.T, l facts.License) {
			if val(l.Product) != "B" {
				t.Errorf("product = %q", val(l.Product))
			}
		}},
		{"control characters are kept for the report to escape", ptr("产品名称 --- 启用 --- KES\x1b[2J"), func(t *testing.T, l facts.License) {
			if val(l.Product) != "KES\x1b[2J" {
				t.Errorf("product = %q", val(l.Product))
			}
		}},
		{"a very long text", ptr(strings.Repeat("产品名称 --- 启用 --- "+strings.Repeat("x", 1000)+"\n", 1000)), func(t *testing.T, l facts.License) {
			if len(val(l.Product)) != 1000 {
				t.Errorf("product length = %d", len(val(l.Product)))
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.chk(t, parseLicenseInfo(c.text)) })
	}
}
