package main

import (
	"context"
	"fmt"
	"math/rand"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"
)

var validFaults = []string{"ddl", "bloat", "2pc", "temp", "slot", "standby"}

type faultSet map[string]bool

func parseFaults(raw string) (faultSet, error) {
	out := faultSet{}
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "all" {
		for _, f := range validFaults {
			out[f] = true
		}
		return out, nil
	}
	if raw == "none" {
		return out, nil
	}
	for _, part := range strings.Split(raw, ",") {
		f := strings.TrimSpace(part)
		if f == "" {
			continue
		}
		if !slices.Contains(validFaults, f) {
			return nil, fmt.Errorf("unknown fault %q (valid: all, none, %s)", f, strings.Join(validFaults, ","))
		}
		out[f] = true
	}
	return out, nil
}

func newRunCmd(opts *connOpts) *cobra.Command {
	var mode, faultsRaw string
	var duration time.Duration
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run bounded baseline workload or deterministic multi-fault incident simulation",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runWorkload(cmd.Context(), opts, mode, faultsRaw, duration)
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "incident", "simulation mode: baseline or incident")
	cmd.Flags().StringVar(&faultsRaw, "faults", "all", "comma-separated incident faults (ddl,bloat,2pc,temp,slot,standby or all/none)")
	cmd.Flags().DurationVar(&duration, "duration", 30*time.Minute, "automatic maximum runtime before graceful recovery")
	return cmd
}

func runWorkload(parentCtx context.Context, opts *connOpts, mode, faultsRaw string, duration time.Duration) error {
	if mode != "baseline" && mode != "incident" {
		return fmt.Errorf("unknown --mode %q (want baseline or incident)", mode)
	}
	if duration <= 0 {
		return fmt.Errorf("--duration must be positive, got %v", duration)
	}
	faults, err := parseFaults(faultsRaw)
	if err != nil {
		return err
	}
	if mode == "baseline" {
		faults = faultSet{}
	}

	pass := opts.resolvePassword("")
	adm, err := openRW(parentCtx, opts.Host, opts.Port, opts.User, pass, shopDB, "kbdiag_lab_ctrl")
	if err != nil {
		return fmt.Errorf("connect %s (did you run kbdiag-lab init?): %w", shopDB, err)
	}
	defer adm.Close(context.Background())

	var dataDir string
	_ = adm.QueryRow(parentCtx, `SHOW data_directory`).Scan(&dataDir)

	runCtx, cancel := context.WithTimeout(parentCtx, duration)
	defer cancel()

	// Guarantee pre-clean of stale 2PC/slot state when entering incident faults.
	if mode == "incident" {
		if faults["2pc"] {
			if err := rollbackLab2PCs(runCtx, opts, adm); err != nil {
				return fmt.Errorf("pre-clean lab 2pc: %w", err)
			}
		}
		if faults["slot"] {
			if err := ensureLabSlot(runCtx, adm); err != nil {
				return fmt.Errorf("setup fault slot: %w", err)
			}
		}
	}

	var wg sync.WaitGroup
	// Baseline traffic (kept under strict connection budget; avoids orders when ddl locks orders).
	bgOrderCount := 3
	if mode == "baseline" {
		bgOrderCount = 4
	}
	for i := 0; i < bgOrderCount; i++ {
		workerID := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			runOrderLoop(runCtx, opts, workerID, faults["ddl"])
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		runPayLoop(runCtx, opts)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		runCRMLoop(runCtx, opts)
	}()

	if mode == "baseline" || faults["temp"] {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runBILoop(runCtx, opts)
		}()
	}

	if mode == "incident" {
		if faults["ddl"] {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := runDDLLockChain(runCtx, opts); err != nil && runCtx.Err() == nil {
					fmt.Printf("warn: ddl lock chain ended: %v\n", err)
				}
			}()
		}
		if faults["bloat"] {
			for i := 0; i < 2; i++ {
				idx := i + 1
				wg.Add(1)
				go func() {
					defer wg.Done()
					runIdleHorizonHolder(runCtx, opts, idx)
				}()
			}
		}
		if faults["2pc"] {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := runTwoPCBlocker(runCtx, opts); err != nil && runCtx.Err() == nil {
					fmt.Printf("warn: 2pc fault ended: %v\n", err)
				}
			}()
		}
		if faults["standby"] && opts.StandbyHost != "" {
			wg.Add(1)
			go func() {
				defer wg.Done()
				runStandbyConflictHolder(runCtx, opts)
			}()
		}
	}

	// Resource & WAL watchdog (5s interval).
	var abortReason atomic.Value
	wg.Add(1)
	go func() {
		defer wg.Done()
		runWatchdog(runCtx, cancel, &abortReason, adm, dataDir, mode == "incident" && faults["slot"])
	}()

	fmt.Printf("kbdiag-lab running mode=%s duration=%s faults=%v (Ctrl-C to stop & recover)\n", mode, duration, activeFaultNames(faults))
	<-runCtx.Done()
	fmt.Println("stopping workload and recovering transient fault locks/2PC/slots...")
	wg.Wait()

	cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cleanCancel()
	if faults["2pc"] {
		if err := rollbackLab2PCs(cleanCtx, opts, adm); err != nil {
			return err
		}
	}
	if faults["slot"] {
		if _, err := adm.Exec(cleanCtx, `SELECT sys_drop_replication_slot($1) FROM sys_replication_slots WHERE slot_name = $1`, slotName); err != nil {
			return fmt.Errorf("drop lab slot %s: %w", slotName, err)
		}
	}
	if reason, _ := abortReason.Load().(string); reason != "" {
		return fmt.Errorf("aborted by watchdog: %s", reason)
	}
	fmt.Println("kbdiag-lab stopped cleanly (persistent kbdiag_lab_shop data preserved until clean).")
	return nil
}

func activeFaultNames(fs faultSet) []string {
	var out []string
	for _, k := range validFaults {
		if fs[k] {
			out = append(out, k)
		}
	}
	return out
}

func ensureLabSlot(ctx context.Context, adm *pgx.Conn) error {
	_, _ = adm.Exec(ctx, `SELECT sys_drop_replication_slot($1) FROM sys_replication_slots WHERE slot_name = $1`, slotName)
	if _, err := adm.Exec(ctx, `SELECT * FROM sys_create_physical_replication_slot($1, true)`, slotName); err != nil {
		if _, err2 := adm.Exec(ctx, `SELECT * FROM sys_create_physical_replication_slot($1)`, slotName); err2 != nil {
			return err2
		}
	}
	var hasLSN bool
	if err := adm.QueryRow(ctx, `SELECT restart_lsn IS NOT NULL FROM sys_replication_slots WHERE slot_name = $1`, slotName).Scan(&hasLSN); err != nil {
		return err
	}
	if !hasLSN {
		fmt.Printf("note: slot %s created without initial restart_lsn\n", slotName)
	}
	return nil
}

func runOrderLoop(ctx context.Context, opts *connOpts, id int, ddlLocksOrders bool) {
	rng := rand.New(rand.NewSource(time.Now().UnixNano() + int64(id)*100))
	c, err := openRW(ctx, opts.Host, opts.Port, roleOrder, rolePass, shopDB, "order-api")
	if err != nil {
		return
	}
	defer c.Close(context.Background())

	for ctx.Err() == nil {
		merchantID := 6 + rng.Intn(400)
		if rng.Intn(10) < 6 {
			merchantID = 1 + rng.Intn(5) // Zipf-skewed hot merchants
		}
		var n int64
		if ddlLocksOrders {
			_ = c.QueryRow(ctx, `SELECT coalesce(sum(balance_cents), 0) FROM account_ledger WHERE merchant_id = $1`, merchantID).Scan(&n)
		} else {
			_ = c.QueryRow(ctx, `SELECT count(*) FROM orders WHERE merchant_id = $1 AND status = 'paid'`, merchantID).Scan(&n)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(60 * time.Millisecond):
		}
	}
}

func runPayLoop(ctx context.Context, opts *connOpts) {
	rng := rand.New(rand.NewSource(time.Now().UnixNano() + 777))
	c, err := openRW(ctx, opts.Host, opts.Port, roleOrder, rolePass, shopDB, "pay-worker")
	if err != nil {
		return
	}
	defer c.Close(context.Background())

	_, _ = c.Exec(ctx, `SET lock_timeout = '500ms'`)

	for ctx.Err() == nil {
		// Reserve id=1 for 2PC conflict and audit_log id=1,2 for idle holders to avoid self-deadlock.
		targetID := 10 + rng.Intn(500)
		_, _ = c.Exec(ctx, `UPDATE account_ledger SET balance_cents = balance_cents + 1, updated_at = now() WHERE id = $1`, targetID)
		_, _ = c.Exec(ctx, `UPDATE audit_log SET body = 'churn-' || extract(epoch from clock_timestamp())::text WHERE id = $1`, 10+rng.Intn(200))
		select {
		case <-ctx.Done():
			return
		case <-time.After(40 * time.Millisecond):
		}
	}
}

func runCRMLoop(ctx context.Context, opts *connOpts) {
	c, err := openRW(ctx, opts.Host, opts.Port, roleOrder, rolePass, crmDB, "crm-sync")
	if err != nil {
		return
	}
	defer c.Close(context.Background())

	for ctx.Err() == nil {
		var cnt int64
		_ = c.QueryRow(ctx, `SELECT count(*) FROM crm_tickets t JOIN crm_customers u ON u.id = t.customer_id WHERE t.priority = 'p1' AND u.segment = 'enterprise'`).Scan(&cnt)
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func runBILoop(ctx context.Context, opts *connOpts) {
	c, err := openRW(ctx, opts.Host, opts.Port, roleBI, rolePass, shopDB, "bi-export")
	if err != nil {
		return
	}
	defer c.Close(context.Background())
	_, _ = c.Exec(ctx, `SET max_parallel_workers_per_gather = 0`)

	for ctx.Err() == nil {
		// Hits order_items + customer (never orders, avoiding DDL queue collision) and spills past work_mem=4MB.
		rows, err := c.Query(ctx, `
			SELECT c.region, i.sku, count(*), sum(i.qty::bigint * i.price_cents) AS rev
			FROM order_items i
			JOIN customer c ON c.id = ((i.order_id % 20000) + 1)
			GROUP BY c.region, i.sku
			ORDER BY rev DESC
			LIMIT 25
		`)
		if err == nil {
			for rows.Next() {
			}
			rows.Close()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func runDDLLockChain(ctx context.Context, opts *connOpts) error {
	pass := opts.resolvePassword("")

	// Layer 1: bi-export opens an active transaction holding AccessShareLock on orders.
	holder, err := openRW(ctx, opts.Host, opts.Port, roleBI, rolePass, shopDB, "bi-export")
	if err != nil {
		return err
	}
	defer holder.Close(context.Background())

	var holderPID int32
	if _, err := holder.Exec(ctx, `BEGIN`); err != nil {
		return err
	}
	if err := holder.QueryRow(ctx, `SELECT sys_backend_pid()`).Scan(&holderPID); err != nil {
		return err
	}
	var cnt int64
	if err := holder.QueryRow(ctx, `SELECT count(*) FROM orders WHERE id <= 100`).Scan(&cnt); err != nil {
		return err
	}
	defer func() { _, _ = holder.Exec(context.Background(), `ROLLBACK`) }()

	// Layer 2: flyway-migrate runs ALTER TABLE waiting on AccessExclusiveLock behind holderPID.
	ddlConn, err := openRW(ctx, opts.Host, opts.Port, opts.User, pass, shopDB, "flyway-migrate")
	if err != nil {
		return err
	}
	var ddlPID int32
	if err := ddlConn.QueryRow(ctx, `SELECT sys_backend_pid()`).Scan(&ddlPID); err != nil {
		ddlConn.Close(context.Background())
		return err
	}
	go func() {
		_, _ = ddlConn.Exec(ctx, `ALTER TABLE orders ADD COLUMN IF NOT EXISTS kbdiag_lab_col int`)
	}()
	defer ddlConn.Close(context.Background())

	adm, err := openRW(ctx, opts.Host, opts.Port, opts.User, pass, shopDB, "kbdiag_lab_ctrl")
	if err != nil {
		return err
	}
	defer adm.Close(context.Background())
	defer terminatePIDs(adm, ddlPID)

	if !waitUntilBlocked(ctx, adm, ddlPID, holderPID) {
		return fmt.Errorf("ddlConn %d did not queue on holder %d", ddlPID, holderPID)
	}

	// Layer 3: 4 order-api waiters queue behind flyway-migrate's AccessExclusiveLock request.
	var waiterPIDs []int32
	for i := 0; i < 4; i++ {
		w, wErr := openRW(ctx, opts.Host, opts.Port, roleOrder, rolePass, shopDB, "order-api")
		if wErr != nil {
			continue
		}
		var wPID int32
		if w.QueryRow(ctx, `SELECT sys_backend_pid()`).Scan(&wPID) == nil {
			waiterPIDs = append(waiterPIDs, wPID)
			go func(conn *pgx.Conn) {
				var x int64
				_ = conn.QueryRow(ctx, `SELECT total_cents FROM orders WHERE id = 1`).Scan(&x)
			}(w)
		}
		defer w.Close(context.Background())
	}
	defer terminatePIDs(adm, waiterPIDs...)

	<-ctx.Done()
	return nil
}

func runIdleHorizonHolder(ctx context.Context, opts *connOpts, idx int) {
	c, err := openRW(ctx, opts.Host, opts.Port, roleOrder, rolePass, shopDB, "order-api")
	if err != nil {
		return
	}
	defer c.Close(context.Background())
	_, _ = c.Exec(ctx, `BEGIN ISOLATION LEVEL REPEATABLE READ`)
	// Holds both backend_xmin (snapshot) and backend_xid (tiny row update in audit_log).
	var n int64
	_ = c.QueryRow(ctx, `SELECT count(*) FROM account_ledger`).Scan(&n)
	_, _ = c.Exec(ctx, `UPDATE audit_log SET actor = 'idle-holder' WHERE id = $1`, idx)
	<-ctx.Done()
	_, _ = c.Exec(context.Background(), `ROLLBACK`)
}

func runTwoPCBlocker(ctx context.Context, opts *connOpts) error {
	pass := opts.resolvePassword("")
	c1, err := openRW(ctx, opts.Host, opts.Port, opts.User, pass, shopDB, "settle-2pc")
	if err == nil {
		_, err = c1.Exec(ctx, fmt.Sprintf(`BEGIN; UPDATE account_ledger SET balance_cents = balance_cents + 1 WHERE id = 1; PREPARE TRANSACTION %s`, quoteConnVal(gidShop)))
		c1.Close(context.Background())
		if err != nil {
			return fmt.Errorf("prepare shop 2pc: %w", err)
		}
	}
	c2, err := openRW(ctx, opts.Host, opts.Port, opts.User, pass, crmDB, "settle-2pc")
	if err == nil {
		_, err = c2.Exec(ctx, fmt.Sprintf(`BEGIN; UPDATE crm_settle_mirror SET amount = amount + 1 WHERE id = 1; PREPARE TRANSACTION %s`, quoteConnVal(gidCRM)))
		c2.Close(context.Background())
		if err != nil {
			return fmt.Errorf("prepare crm 2pc: %w", err)
		}
	}

	waiter, err := openRW(ctx, opts.Host, opts.Port, roleSettle, rolePass, shopDB, "settle-2pc")
	if err != nil {
		return err
	}
	var waiterPID int32
	_ = waiter.QueryRow(ctx, `SELECT sys_backend_pid()`).Scan(&waiterPID)
	go func() {
		_, _ = waiter.Exec(ctx, `UPDATE account_ledger SET balance_cents = balance_cents + 1 WHERE id = 1`)
	}()
	defer waiter.Close(context.Background())

	adm, admErr := openRW(ctx, opts.Host, opts.Port, opts.User, pass, shopDB, "kbdiag_lab_ctrl")
	if admErr == nil {
		defer adm.Close(context.Background())
		defer terminatePIDs(adm, waiterPID)
	}

	<-ctx.Done()
	return nil
}

func runStandbyConflictHolder(ctx context.Context, opts *connOpts) {
	pass := opts.resolvePassword("")
	c, err := openRW(ctx, opts.StandbyHost, opts.StandbyPort, opts.User, pass, shopDB, "kbdiag_lab_standby")
	if err != nil {
		fmt.Printf("note: standby conflict holder skipped (%v)\n", err)
		return
	}
	defer c.Close(context.Background())
	_, _ = c.Exec(ctx, `BEGIN ISOLATION LEVEL REPEATABLE READ`)
	var cnt int64
	_ = c.QueryRow(ctx, `SELECT count(*) FROM account_ledger`).Scan(&cnt)
	<-ctx.Done()
	_, _ = c.Exec(context.Background(), `ROLLBACK`)
}

func runWatchdog(ctx context.Context, cancel context.CancelFunc, abortReason *atomic.Value, adm *pgx.Conn, dataDir string, slotEnabled bool) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	walDir := filepath.Join(dataDir, "sys_wal")

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if m, err := readMemAvailableMiB(); err == nil && m < minAvailMiB {
				msg := fmt.Sprintf("MemAvailable=%d MiB < %d MiB", m, minAvailMiB)
				fmt.Printf("WATCHDOG STOP: %s\n", msg)
				abortReason.Store(msg)
				cancel()
				return
			}
			if !slotEnabled {
				continue
			}
			if dataDir != "" {
				if freeB, err := fsFreeBytes(walDir); err == nil && freeB < minFreeWAL {
					fmt.Printf("WATCHDOG DROP SLOT: sys_wal free=%.1f GiB < 20 GiB\n", float64(freeB)/(1<<30))
					_, _ = adm.Exec(context.Background(), `SELECT sys_drop_replication_slot($1) FROM sys_replication_slots WHERE slot_name = $1`, slotName)
				}
			}
			var retained int64
			err := adm.QueryRow(ctx, `SELECT coalesce(sys_wal_lsn_diff(sys_current_wal_lsn(), restart_lsn)::bigint, 0) FROM sys_replication_slots WHERE slot_name = $1`, slotName).Scan(&retained)
			if err == nil && retained > maxSlotWAL {
				fmt.Printf("WATCHDOG DROP SLOT: retained WAL=%.2f GiB > 2 GiB\n", float64(retained)/(1<<30))
				_, _ = adm.Exec(context.Background(), `SELECT sys_drop_replication_slot($1) FROM sys_replication_slots WHERE slot_name = $1`, slotName)
			}
		}
	}
}

func waitUntilBlocked(ctx context.Context, adm *pgx.Conn, waiterPID, blockerPID int32) bool {
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		var hit bool
		if adm.QueryRow(ctx, `SELECT $2 = ANY(sys_blocking_pids($1))`, waiterPID, blockerPID).Scan(&hit) == nil && hit {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(150 * time.Millisecond):
		}
	}
	return false
}

func terminatePIDs(adm *pgx.Conn, pids ...int32) {
	for _, pid := range pids {
		if pid > 0 {
			_, _ = adm.Exec(context.Background(), `SELECT pg_terminate_backend($1)`, pid)
		}
	}
}

func rollbackLab2PCs(ctx context.Context, opts *connOpts, adm *pgx.Conn) error {
	pass := opts.resolvePassword("")
	rows, err := adm.Query(ctx, `SELECT gid, database::text FROM sys_prepared_xacts WHERE `+labPrefixCondition2PC, labPrefix)
	if err != nil {
		return fmt.Errorf("query active lab 2pc: %w", err)
	}
	type prep struct{ gid, db string }
	var preps []prep
	for rows.Next() {
		var p prep
		if err := rows.Scan(&p.gid, &p.db); err != nil {
			rows.Close()
			return fmt.Errorf("scan active lab 2pc: %w", err)
		}
		preps = append(preps, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate active lab 2pc: %w", err)
	}
	rows.Close()
	for _, p := range preps {
		c, err := openRW(ctx, opts.Host, opts.Port, opts.User, pass, p.db, "kbdiag_lab_clean")
		if err != nil {
			return fmt.Errorf("connect %s for 2pc rollback: %w", p.db, err)
		}
		_, rbErr := c.Exec(ctx, "ROLLBACK PREPARED "+quoteConnVal(p.gid))
		c.Close(context.Background())
		if rbErr != nil {
			return fmt.Errorf("rollback prepared %s: %w", p.gid, rbErr)
		}
	}
	return nil
}
