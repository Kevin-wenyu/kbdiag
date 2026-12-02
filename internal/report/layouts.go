package report

import "io"

// Set<Command> picks the text layout of a v0.2 command whose layout needs
// nothing beyond Data and Context.
func (r *Report) SetFreeze(schemas []string, allSchemas, is64BitXID bool) {
	v := &freezeView{schemas: append([]string(nil), schemas...), allSchemas: allSchemas, is64BitXID: is64BitXID}
	r.layout = func(r *Report, w io.Writer) error { return v.write(r, w) }
}

func (r *Report) SetTopObjects() { r.layout = (*Report).writeTopObjects }
