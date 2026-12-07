package probe

import (
	"context"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/jackc/pgx/v5"
)

// All replication connections, independent of --limit and snapshot functions.
// State is collected to distinguish hidden columns from an honest NULL xmin.
const txnFeedbackSQL = `select pid, backend_xmin::text, state::text
from sys_stat_replication
where pid <> sys_backend_pid()
order by pid`

func TxnFeedback(ctx context.Context, x *pgx.Conn) facts.TxnFeedback {
	st, reason, out := collectMeta(ctx, x, facts.TxnFeedbackID, "default", txnFeedbackSQL, func(r pgx.CollectableRow) (facts.Feedback, error) {
		var f facts.Feedback
		var xmin *string
		if err := r.Scan(&f.PID, &xmin, &f.State); err != nil {
			return f, err
		}
		var err error
		f.BackendXmin, err = parseXIDPtr(xmin)
		return f, err
	})
	return facts.TxnFeedback{Status: st, Reason: reason, Rows: out}
}
