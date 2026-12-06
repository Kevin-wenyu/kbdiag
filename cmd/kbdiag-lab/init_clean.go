package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"
)

func newInitCmd(opts *connOpts) *cobra.Command {
	var scale string
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create kbdiag_lab_* roles, databases, skewed business tables, and diagnostic index/vacuum fixtures",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInit(cmd.Context(), opts, scale, force)
		},
	}
	cmd.Flags().StringVar(&scale, "scale", "small", "dataset scale: small (~200 MB) or medium (~1 GB)")
	cmd.Flags().BoolVar(&force, "force", false, "drop existing kbdiag_lab_* fixtures before initializing")
	return cmd
}

func newCleanCmd(opts *connOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "clean",
		Short: "Crash-recoverable cleanup of all kbdiag_lab_* 2PCs, slots, sessions, databases, and roles",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runClean(cmd.Context(), opts)
		},
	}
}

func newStatusCmd(opts *connOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Inspect current kbdiag_lab_* databases, sessions, 2PCs, slots, and VM memory headroom",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runLabStatus(cmd.Context(), opts)
		},
	}
}

func runInit(ctx context.Context, opts *connOpts, scaleName string, force bool) error {
	spec, err := scalePreset(scaleName)
	if err != nil {
		return err
	}
	t0 := time.Now()
	pass := opts.resolvePassword("")
	adm, err := openRW(ctx, opts.Host, opts.Port, opts.User, pass, "test", "kbdiag_lab_init")
	if err != nil {
		return fmt.Errorf("connect primary: %w", err)
	}
	defer adm.Close(context.Background())

	var existing int
	if err := adm.QueryRow(ctx, `SELECT count(*) FROM sys_database WHERE datname IN ($1, $2)`, shopDB, crmDB).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		if !force {
			return fmt.Errorf("existing %s/%s found; rerun with --force or clean first", shopDB, crmDB)
		}
		fmt.Println("force=true: cleaning existing kbdiag_lab_* objects...")
		if err := cleanupAll(ctx, opts, adm); err != nil {
			return err
		}
	}

	if err := createLabRoles(ctx, adm); err != nil {
		return err
	}
	for _, db := range []string{shopDB, crmDB} {
		if _, err := adm.Exec(ctx, "CREATE DATABASE "+quoteIdent(db)); err != nil {
			return fmt.Errorf("create database %s: %w", db, err)
		}
	}

	shopConn, err := openRW(ctx, opts.Host, opts.Port, opts.User, pass, shopDB, "kbdiag_lab_init")
	if err != nil {
		return fmt.Errorf("connect %s: %w", shopDB, err)
	}
	defer shopConn.Close(context.Background())

	if err := initShopSchemaAndData(ctx, shopConn, spec); err != nil {
		return err
	}

	crmConn, err := openRW(ctx, opts.Host, opts.Port, opts.User, pass, crmDB, "kbdiag_lab_init")
	if err != nil {
		return fmt.Errorf("connect %s: %w", crmDB, err)
	}
	defer crmConn.Close(context.Background())

	if err := initCRMSchemaAndData(ctx, crmConn, spec); err != nil {
		return err
	}

	var shopMB, crmMB string
	_ = adm.QueryRow(ctx, `SELECT pg_size_pretty(pg_database_size($1)), pg_size_pretty(pg_database_size($2))`, shopDB, crmDB).Scan(&shopMB, &crmMB)
	var trackGlobal string
	_ = adm.QueryRow(ctx, `SELECT coalesce(current_setting('sys_stat_statements.track', true), 'unavailable')`).Scan(&trackGlobal)
	trackOrder := verifyRoleTrack(ctx, opts, roleOrder)

	fmt.Printf("init complete in %s (scale=%s): %s=%s, %s=%s, global_track=%s, %s_track=%s\n",
		time.Since(t0).Round(100*time.Millisecond), scaleName, shopDB, shopMB, crmDB, crmMB, trackGlobal, roleOrder, trackOrder)
	return nil
}

func createLabRoles(ctx context.Context, adm *pgx.Conn) error {
	roles := []string{roleOrder, roleSettle, roleBI, roleMon}
	for _, r := range roles {
		if !isLabOwned(r) {
			return fmt.Errorf("refusing unmanaged role %q", r)
		}
		var exists bool
		if err := adm.QueryRow(ctx, `SELECT exists(SELECT 1 FROM sys_roles WHERE rolname=$1)`, r).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := adm.Exec(ctx, fmt.Sprintf("CREATE USER %s WITH PASSWORD %s", quoteIdent(r), quoteConnVal(rolePass))); err != nil {
				return fmt.Errorf("create user %s: %w", r, err)
			}
		}
	}
	if _, err := adm.Exec(ctx, fmt.Sprintf("GRANT sys_monitor TO %s", quoteIdent(roleMon))); err != nil {
		return fmt.Errorf("grant sys_monitor to %s: %w", roleMon, err)
	}
	// Protect 0-Swap VMs against runaway BI temp files.
	if _, err := adm.Exec(ctx, fmt.Sprintf("ALTER ROLE %s SET temp_file_limit = '256MB'", quoteIdent(roleBI))); err != nil {
		fmt.Printf("note: temp_file_limit not applied on %s: %v\n", roleBI, err)
	}
	for _, r := range []string{roleOrder, roleSettle, roleBI} {
		_, _ = adm.Exec(ctx, fmt.Sprintf("ALTER ROLE %s SET sys_stat_statements.track = 'top'", quoteIdent(r)))
	}
	return nil
}

func verifyRoleTrack(ctx context.Context, opts *connOpts, role string) string {
	c, err := openRW(ctx, opts.Host, opts.Port, role, rolePass, shopDB, "kbdiag_lab_probe")
	if err != nil {
		return "connect_err:" + err.Error()
	}
	defer c.Close(context.Background())
	var val string
	if err := c.QueryRow(ctx, `SELECT coalesce(current_setting('sys_stat_statements.track', true), 'unavailable')`).Scan(&val); err != nil {
		return "err:" + err.Error()
	}
	return val
}

func initShopSchemaAndData(ctx context.Context, c *pgx.Conn, spec scaleSpec) error {
	ddls := []string{
		`CREATE TABLE merchant (id int PRIMARY KEY, code text NOT NULL, tier text NOT NULL, region text NOT NULL)`,
		`CREATE TABLE customer (id int PRIMARY KEY, email text NOT NULL, region text NOT NULL, created_at timestamptz NOT NULL)`,
		`CREATE TABLE orders (id bigint PRIMARY KEY, merchant_id int NOT NULL REFERENCES merchant(id), customer_id int NOT NULL REFERENCES customer(id), status text NOT NULL, total_cents bigint NOT NULL, created_at timestamptz NOT NULL, payload text NOT NULL)`,
		`CREATE TABLE order_items (id bigint PRIMARY KEY, order_id bigint NOT NULL REFERENCES orders(id), sku text NOT NULL, qty int NOT NULL, price_cents int NOT NULL)`,
		`CREATE TABLE account_ledger (id int PRIMARY KEY, merchant_id int NOT NULL, balance_cents bigint NOT NULL, updated_at timestamptz NOT NULL, note text NOT NULL)`,
		`CREATE TABLE audit_log (id bigint PRIMARY KEY, event_type text NOT NULL, actor text NOT NULL, created_at timestamptz NOT NULL, body text NOT NULL) WITH (autovacuum_enabled = false)`,
		`CREATE TABLE bad_idx_src (id int PRIMARY KEY, v int NOT NULL)`,
		`CREATE SCHEMA kbdiag_lab_s1`,
		`CREATE SCHEMA kbdiag_lab_s2`,
		`CREATE TABLE kbdiag_lab_s1.item_ref (id int PRIMARY KEY, k int NOT NULL)`,
		`CREATE TABLE kbdiag_lab_s2.item_ref (id int PRIMARY KEY, k int NOT NULL)`,
	}
	for _, q := range ddls {
		if _, err := c.Exec(ctx, q); err != nil {
			return fmt.Errorf("ddl %q: %w", q, err)
		}
	}

	loads := []string{
		fmt.Sprintf(`INSERT INTO merchant SELECT g, 'M-' || g, CASE WHEN g <= 5 THEN 'vip' ELSE 'std' END, 'region-' || (g %% 8) FROM generate_series(1, %d) g`, spec.Merchants),
		fmt.Sprintf(`INSERT INTO customer SELECT g, 'user' || g || '@example.com', 'region-' || (g %% 8), now() - (g %% 365) * interval '1 day' FROM generate_series(1, %d) g`, spec.Customers),
		// 60% of orders concentrate on hot merchants 1..5 to simulate real Zipf/80-20 skew.
		fmt.Sprintf(`INSERT INTO orders SELECT g, CASE WHEN g %% 10 < 6 THEN 1 + (g %% 5) ELSE 6 + (g %% %d) END, 1 + (g %% %d), CASE WHEN g %% 10 = 0 THEN 'pending' ELSE 'paid' END, 1000 + (g %% 9000), now() - (g %% 86400) * interval '1 second', repeat('order-payload-' || (g %% 100) || '-', 8) FROM generate_series(1, %d) g`, spec.Merchants-5, spec.Customers, spec.Orders),
		fmt.Sprintf(`INSERT INTO order_items SELECT g, 1 + ((g - 1) %% %d), 'SKU-' || (g %% 5000), 1 + (g %% 4), 500 + (g %% 2000) FROM generate_series(1, %d) g`, spec.Orders, spec.Items),
		fmt.Sprintf(`INSERT INTO account_ledger SELECT g, 1 + (g %% %d), 1000000, now(), repeat('ledger-', 6) FROM generate_series(1, %d) g`, spec.Merchants, spec.Ledger),
		fmt.Sprintf(`INSERT INTO audit_log SELECT g, 'evt-' || (g %% 12), 'order-api', now() - (g %% 3600) * interval '1 second', repeat('audit-', 12) FROM generate_series(1, %d) g`, spec.Audit),
		`INSERT INTO bad_idx_src VALUES (1, 42), (2, 42)`,
		`INSERT INTO kbdiag_lab_s1.item_ref SELECT g, g FROM generate_series(1, 100) g`,
		`INSERT INTO kbdiag_lab_s2.item_ref SELECT g, g FROM generate_series(1, 100) g`,
	}
	for _, q := range loads {
		if _, err := c.Exec(ctx, q); err != nil {
			return fmt.Errorf("load %q: %w", q[:min(len(q), 60)], err)
		}
	}

	idxs := []string{
		`CREATE INDEX idx_orders_merchant_created ON orders(merchant_id, created_at)`,
		`CREATE INDEX idx_orders_customer ON orders(customer_id)`,
		`CREATE INDEX idx_orders_unused_a ON orders(status, total_cents)`,
		`CREATE INDEX idx_orders_unused_b ON orders(status)`,
		`CREATE INDEX idx_items_order ON order_items(order_id)`,
		`CREATE INDEX idx_ledger_merchant ON account_ledger(merchant_id)`,
		`CREATE INDEX idx_shared ON kbdiag_lab_s1.item_ref(k)`,
		`CREATE INDEX idx_shared ON kbdiag_lab_s2.item_ref(k)`,
		`GRANT USAGE ON SCHEMA public, kbdiag_lab_s1, kbdiag_lab_s2 TO ` + strings.Join([]string{quoteIdent(roleOrder), quoteIdent(roleSettle), quoteIdent(roleBI)}, ", "),
		`GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO ` + strings.Join([]string{quoteIdent(roleOrder), quoteIdent(roleSettle)}, ", "),
		`GRANT SELECT ON ALL TABLES IN SCHEMA public TO ` + quoteIdent(roleBI),
		`ANALYZE`,
	}
	for _, q := range idxs {
		if _, err := c.Exec(ctx, q); err != nil {
			return fmt.Errorf("index/grant %q: %w", q, err)
		}
	}

	// Intentionally create an invalid index outside any explicit transaction block.
	if _, err := c.Exec(ctx, `CREATE UNIQUE INDEX CONCURRENTLY idx_bad_unique ON bad_idx_src(v)`); err == nil {
		return fmt.Errorf("expected duplicate concurrent unique index build to fail cleanly")
	}
	var valid bool
	if err := c.QueryRow(ctx, `SELECT i.indisvalid FROM sys_index i JOIN sys_class c ON c.oid=i.indexrelid WHERE c.relname='idx_bad_unique'`).Scan(&valid); err != nil {
		return fmt.Errorf("verify idx_bad_unique catalog row: %w", err)
	}
	if valid {
		return fmt.Errorf("idx_bad_unique unexpectedly valid")
	}
	return nil
}

func initCRMSchemaAndData(ctx context.Context, c *pgx.Conn, spec scaleSpec) error {
	stmts := []string{
		`CREATE TABLE crm_customers (id int PRIMARY KEY, segment text NOT NULL, updated_at timestamptz NOT NULL)`,
		`CREATE TABLE crm_tickets (id int PRIMARY KEY, customer_id int NOT NULL, priority text NOT NULL, summary text NOT NULL)`,
		`CREATE TABLE crm_settle_mirror (id int PRIMARY KEY, amount bigint NOT NULL, updated_at timestamptz NOT NULL)`,
		fmt.Sprintf(`INSERT INTO crm_customers SELECT g, CASE WHEN g %% 5 = 0 THEN 'enterprise' ELSE 'smb' END, now() FROM generate_series(1, %d) g`, spec.CRMUsers),
		fmt.Sprintf(`INSERT INTO crm_tickets SELECT g, 1 + (g %% %d), CASE WHEN g %% 4 = 0 THEN 'p1' ELSE 'p3' END, repeat('ticket-', 8) FROM generate_series(1, %d) g`, spec.CRMUsers, spec.CRMTicket),
		`INSERT INTO crm_settle_mirror SELECT g, g * 100, now() FROM generate_series(1, 100) g`,
		`CREATE INDEX idx_crm_tickets_cust ON crm_tickets(customer_id)`,
		`GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA public TO ` + strings.Join([]string{quoteIdent(roleOrder), quoteIdent(roleSettle), quoteIdent(roleBI)}, ", "),
		`ANALYZE`,
	}
	for _, q := range stmts {
		if _, err := c.Exec(ctx, q); err != nil {
			return fmt.Errorf("crm %q: %w", q[:min(len(q), 50)], err)
		}
	}
	return nil
}

const (
	labCleanTerminateSQL = `
		SELECT pg_terminate_backend(pid)
		FROM sys_stat_activity
		WHERE pid <> sys_backend_pid()
		  AND (datname IN ($1, $2)
		       OR left(usename, length($3)) = $3)`
	labPrefixCondition2PC   = `left(gid, length($1)) = $1`
	labPrefixConditionSlots = `left(slot_name, length($1)) = $1`
	labPrefixConditionRoles = `left(rolname, length($1)) = $1`
)

func runClean(ctx context.Context, opts *connOpts) error {
	pass := opts.resolvePassword("")
	adm, err := openRW(ctx, opts.Host, opts.Port, opts.User, pass, "test", "kbdiag_lab_clean")
	if err != nil {
		return err
	}
	defer adm.Close(context.Background())

	if err := cleanupAll(ctx, opts, adm); err != nil {
		return err
	}

	var p2pc, pSlots, pDBs, pRoles int
	if err := adm.QueryRow(ctx, `SELECT count(*) FROM sys_prepared_xacts WHERE `+labPrefixCondition2PC, labPrefix).Scan(&p2pc); err != nil {
		return fmt.Errorf("verify cleaned 2pc: %w", err)
	}
	if err := adm.QueryRow(ctx, `SELECT count(*) FROM sys_replication_slots WHERE `+labPrefixConditionSlots, labPrefix).Scan(&pSlots); err != nil {
		return fmt.Errorf("verify cleaned slots: %w", err)
	}
	if err := adm.QueryRow(ctx, `SELECT count(*) FROM sys_database WHERE datname IN ($1, $2)`, shopDB, crmDB).Scan(&pDBs); err != nil {
		return fmt.Errorf("verify cleaned dbs: %w", err)
	}
	if err := adm.QueryRow(ctx, `SELECT count(*) FROM sys_roles WHERE `+labPrefixConditionRoles, labPrefix).Scan(&pRoles); err != nil {
		return fmt.Errorf("verify cleaned roles: %w", err)
	}
	fmt.Printf("clean verified: 2pc=%d slots=%d dbs=%d roles=%d\n", p2pc, pSlots, pDBs, pRoles)
	if p2pc+pSlots+pDBs+pRoles > 0 {
		return fmt.Errorf("clean incomplete: 2pc=%d slots=%d dbs=%d roles=%d", p2pc, pSlots, pDBs, pRoles)
	}
	return nil
}

func cleanupAll(ctx context.Context, opts *connOpts, adm *pgx.Conn) error {
	pass := opts.resolvePassword("")

	// Terminate only sessions inside lab databases or owned by kbdiag_lab_* roles.
	if _, err := adm.Exec(ctx, labCleanTerminateSQL, shopDB, crmDB, labPrefix); err != nil {
		return fmt.Errorf("terminate lab sessions: %w", err)
	}

	type prep struct{ gid, db string }
	rows, err := adm.Query(ctx, `SELECT gid, database::text FROM sys_prepared_xacts WHERE `+labPrefixCondition2PC, labPrefix)
	if err != nil {
		return fmt.Errorf("query lab prepared xacts: %w", err)
	}
	var preps []prep
	for rows.Next() {
		var p prep
		if scanErr := rows.Scan(&p.gid, &p.db); scanErr != nil {
			rows.Close()
			return fmt.Errorf("scan lab prepared xact: %w", scanErr)
		}
		preps = append(preps, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate lab prepared xacts: %w", err)
	}
	rows.Close()
	for _, p := range preps {
		c, cErr := openRW(ctx, opts.Host, opts.Port, opts.User, pass, p.db, "kbdiag_lab_clean")
		if cErr != nil {
			return fmt.Errorf("connect %s for 2pc rollback: %w", p.db, cErr)
		}
		_, rbErr := c.Exec(ctx, "ROLLBACK PREPARED "+quoteConnVal(p.gid))
		c.Close(context.Background())
		if rbErr != nil {
			return fmt.Errorf("rollback prepared %s: %w", p.gid, rbErr)
		}
	}

	sRows, sErr := adm.Query(ctx, `SELECT slot_name::text FROM sys_replication_slots WHERE `+labPrefixConditionSlots, labPrefix)
	if sErr != nil {
		return fmt.Errorf("query lab replication slots: %w", sErr)
	}
	var slots []string
	for sRows.Next() {
		var s string
		if err := sRows.Scan(&s); err != nil {
			sRows.Close()
			return fmt.Errorf("scan lab replication slot: %w", err)
		}
		slots = append(slots, s)
	}
	if err := sRows.Err(); err != nil {
		sRows.Close()
		return fmt.Errorf("iterate lab replication slots: %w", err)
	}
	sRows.Close()
	for _, s := range slots {
		if _, err := adm.Exec(ctx, `SELECT sys_drop_replication_slot($1)`, s); err != nil {
			return fmt.Errorf("drop replication slot %s: %w", s, err)
		}
	}

	for _, db := range []string{shopDB, crmDB} {
		if _, err := adm.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM sys_stat_activity WHERE pid <> sys_backend_pid() AND datname = $1`, db); err != nil {
			return fmt.Errorf("terminate sessions on %s: %w", db, err)
		}
		if _, err := adm.Exec(ctx, "DROP DATABASE IF EXISTS "+quoteIdent(db)); err != nil {
			return fmt.Errorf("drop database %s: %w", db, err)
		}
	}
	for _, r := range []string{roleOrder, roleSettle, roleBI, roleMon} {
		if !isLabOwned(r) {
			continue
		}
		if _, err := adm.Exec(ctx, "DROP USER IF EXISTS "+quoteIdent(r)); err != nil {
			return fmt.Errorf("drop user %s: %w", r, err)
		}
	}
	return nil
}

func runLabStatus(ctx context.Context, opts *connOpts) error {
	pass := opts.resolvePassword("")
	adm, err := openRW(ctx, opts.Host, opts.Port, opts.User, pass, "test", "kbdiag_lab_status")
	if err != nil {
		return err
	}
	defer adm.Close(context.Background())

	var inRecovery bool
	if err := adm.QueryRow(ctx, `SELECT sys_is_in_recovery()`).Scan(&inRecovery); err != nil {
		return fmt.Errorf("check recovery status: %w", err)
	}
	lsnExpr := `sys_current_wal_lsn()`
	if inRecovery {
		lsnExpr = `sys_last_wal_replay_lsn()`
	}

	var dbInfo, sessInfo, slotInfo, twoPCInfo string
	if err := adm.QueryRow(ctx, `SELECT coalesce(string_agg(datname || '=' || pg_size_pretty(pg_database_size(oid)), ', '), 'none') FROM sys_database WHERE datname IN ($1, $2)`, shopDB, crmDB).Scan(&dbInfo); err != nil {
		return fmt.Errorf("query lab dbs: %w", err)
	}
	if err := adm.QueryRow(ctx, `SELECT count(*)::text || ' active/idle lab sessions' FROM sys_stat_activity WHERE pid <> sys_backend_pid() AND (datname IN ($1,$2) OR left(usename, length($3)) = $3)`, shopDB, crmDB, labPrefix).Scan(&sessInfo); err != nil {
		return fmt.Errorf("query lab sessions: %w", err)
	}
	if err := adm.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(string_agg(slot_name || '(' || coalesce(pg_size_pretty(sys_wal_lsn_diff(%s, restart_lsn)), 'null_lsn') || ')', ', '), 'none') FROM sys_replication_slots WHERE `+labPrefixConditionSlots, lsnExpr), labPrefix).Scan(&slotInfo); err != nil {
		return fmt.Errorf("query lab slots: %w", err)
	}
	if err := adm.QueryRow(ctx, `SELECT coalesce(string_agg(gid || '@' || database, ', '), 'none') FROM sys_prepared_xacts WHERE `+labPrefixCondition2PC, labPrefix).Scan(&twoPCInfo); err != nil {
		return fmt.Errorf("query lab 2pc: %w", err)
	}

	memStr := "n/a"
	if m, err := readMemAvailableMiB(); err == nil {
		memStr = fmt.Sprintf("%d MiB", m)
	}
	fmt.Printf("dbs: %s\nsessions: %s\n2pc: %s\nslots: %s\nMemAvailable: %s\n", dbInfo, sessInfo, twoPCInfo, slotInfo, memStr)
	return nil
}
