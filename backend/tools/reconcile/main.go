package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"
)

func envWithFallback(primary, fallback string) string {
	if v := os.Getenv(primary); v != "" {
		return v
	}
	return os.Getenv(fallback)
}

func main() {
	cfg := Config{}
	flag.StringVar(&cfg.OrdersDSN, "orders-dsn", envWithFallback("ORDERS_DATABASE_URL", "DATABASE_URL"), "PostgreSQL DSN для orders-db")
	flag.StringVar(&cfg.PartsDSN, "parts-dsn", envWithFallback("PARTS_DATABASE_URL", "DATABASE_URL"), "PostgreSQL DSN для parts-db")
	flag.StringVar(&cfg.AuthDSN, "auth-dsn", envWithFallback("AUTH_DATABASE_URL", "DATABASE_URL"), "PostgreSQL DSN для auth-db (опционально)")
	flag.BoolVar(&cfg.DryRun, "dry-run", true, "Режим проверки без записи изменений в БД (по умолчанию true; для применения передайте -dry-run=false)")
	flag.BoolVar(&cfg.ReconcileEarnings, "reconcile-earnings", true, "Заполнять отсутствующие завершённые заказы в processed_order_earnings без двойного начисления")
	flag.BoolVar(&cfg.SyncEarningsTotal, "sync-earnings-total", false, "Принудительно синхронизировать earnings(id=1).total_amount по сумме завершённых заказов")
	flag.BoolVar(&cfg.ResetOutbox, "reset-outbox", true, "Сбросить зависшие/failed события outbox_events в статус pending")
	jsonOut := flag.Bool("json", false, "Выводить отчёт в формате JSON")
	timeout := flag.Duration("timeout", 2*time.Minute, "Таймаут выполнения сверки")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	report, err := Run(ctx, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "reconcile error: %v\n", err)
		os.Exit(1)
	}

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
		return
	}

	printReport(report)
}

func printReport(r *Report) {
	mode := "DRY-RUN (изменения НЕ применялись)"
	if !r.DryRun {
		mode = "APPLY (изменения применены)"
	}

	fmt.Printf("=== Avtoplaneta DB Reconciliation [%s] ===\n", mode)
	fmt.Printf("Завершённых заказов проверено:   %d\n", r.Plan.CompletedOrdersScanned)
	fmt.Printf("Позиций уже учтено/списано:      %d\n", r.Plan.AlreadyAccountedItems)
	fmt.Printf("Требуют до-списания запчастей:   %d\n", len(r.Plan.StockAdjustments))
	fmt.Printf("Пропущено (уже проданы/удалены): %d\n", len(r.Plan.StockSkips))
	fmt.Printf("Выручка в earnings (id=1):       %.2f\n", r.Plan.CurrentEarningsTotal)
	fmt.Printf("Сумма завершённых заказов:       %.2f\n", r.Plan.CompletedOrdersTotal)
	fmt.Printf("Отсутствует в processed_earnings:%d\n", len(r.Plan.EarningsBackfill))

	if len(r.Plan.StockAdjustments) > 0 {
		fmt.Println("\n--- План корректировки остатков ---")
		for _, adj := range r.Plan.StockAdjustments {
			fmt.Printf("  order=%d part=%d (%q): qty %d -> %d (deduct=%d, op=%s, partial=%v)\n",
				adj.OrderID, adj.PartID, adj.PartName, adj.CurrentQuantity, adj.TargetQuantity,
				adj.DeductAmount, adj.OperationID, adj.PartialClamped)
		}
	}

	if len(r.Plan.StockSkips) > 0 {
		fmt.Println("\n--- Пропущенные позиции ---")
		for _, s := range r.Plan.StockSkips {
			fmt.Printf("  order=%d part=%d reason=%s\n", s.OrderID, s.PartID, s.Reason)
		}
	}

	if !r.DryRun {
		fmt.Printf("\nПрименено списаний:              %d (конкурентно пропущено: %d)\n", r.StockApplied, r.StockSkippedConcurrent)
		fmt.Printf("Добавлено в processed_earnings:  %d\n", r.EarningsBackfillApplied)
		if r.EarningsTotalSynced {
			fmt.Printf("earnings.total_amount обновлён:  %.2f\n", r.SyncedEarningsValue)
		}
	}

	if len(r.OutboxResets) > 0 {
		fmt.Println("\n--- Outbox events ---")
		for _, o := range r.OutboxResets {
			fmt.Printf("  %s: найдено зависших=%d, сброшено=%d\n", o.Database, o.Found, o.Reset)
		}
	}
}
