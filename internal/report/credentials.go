package report

import "github.com/Kevin-wenyu/kbdiag/internal/facts"

func redactFindingCredentials(findings []Finding) []Finding {
	out := append([]Finding(nil), findings...)
	for i := range out {
		f := &out[i]
		f.Symptom = facts.RedactCredentials(f.Symptom)
		if f.Cause != nil {
			s := facts.RedactCredentials(*f.Cause)
			f.Cause = &s
		}
		f.Next = append([]Next(nil), f.Next...)
		for j := range f.Next {
			n := &f.Next[j]
			n.Command = facts.RedactCredentials(n.Command)
			n.SQL = facts.RedactCredentials(n.SQL)
			n.Note = facts.RedactCredentials(n.Note)
		}
		f.Evidence = append([]Evidence(nil), f.Evidence...)
		for j := range f.Evidence {
			e := &f.Evidence[j]
			fields := make(map[string]any, len(e.Fields))
			name, _ := e.Fields["name"].(string)
			for k, v := range e.Fields {
				key := k
				if k == "setting" || k == "boot_val" || k == "reset_val" {
					key = name
				}
				switch x := v.(type) {
				case string:
					fields[k] = *facts.PrivateSetting(key, &x)
				case *string:
					fields[k] = facts.PrivateSetting(key, x)
				default:
					fields[k] = v
				}
			}
			e.Fields = fields
		}
	}
	return out
}
