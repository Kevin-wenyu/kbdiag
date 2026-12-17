package report

// SetMaintScope preserves schema identifiers for text output only.
func (r *Report) SetMaintScope(schemas []string, allSchemas bool) {
	r.maintScope = maintScope{schemas: append([]string(nil), schemas...), allSchemas: allSchemas}
	if r.Command == "freeze" {
		r.constitution = writeFreeze
	}
}

func (r *Report) SetTopObjects() { r.layout = (*Report).writeTopObjects }
