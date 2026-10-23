package facts

// LicenseInfoID is the probe_id of the instance's license.
const LicenseInfoID = "license.info"

// LicenseInfoColumns is the column contract of license.info (PRD §5.2).
var LicenseInfoColumns = []string{"valid_days", "file", "product", "edition", "product_version", "produced_on", "validity_period", "floating_base", "mac", "max_connections"}

// License is the single row of license.info: get_license_validdays() and the
// fields of get_license_info() kbdiag reads. The user name, project name and
// serial number the license also carries are left out: no check needs them
// and they name the customer. A field the text did not have is nil.
type License struct {
	ValidDays      *int64  // -2 permanent; another negative value expired; else days left
	File           *string // the license.dat the instance loaded
	Product        *string // 产品名称
	Edition        *string // 细分版本模板名, e.g. SALES-企业版 V8R6
	ProductVersion *string // 产品版本号
	ProducedOn     *string // 生产日期, as the text gives it
	ValidityPeriod *string // 有效期间: the days the license lasts, 0 for permanent
	FloatingBase   *bool   // 浮动基准日期: the period counts from the replacement day, not the production date
	MAC            *string // MAC地址 the license is bound to; all zeros when it is not
	MaxConnections *string // 最大连接数, 0 for unlimited
}

func (l License) Row() []any {
	return []any{l.ValidDays, l.File, l.Product, l.Edition, l.ProductVersion, l.ProducedOn, l.ValidityPeriod, l.FloatingBase, l.MAC, l.MaxConnections}
}

type LicenseInfo struct {
	Status Status
	Reason string
	Rows   []License
}
