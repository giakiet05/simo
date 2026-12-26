// Command import-legacy copies accounts from the database of the old Simo app.
//
// It reads LEGACY_DATABASE_URL and writes to DATABASE_URL. Nothing is kept unless
// -commit is given, and the old database is never changed.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/signal"
	"slices"
	"time"
	_ "time/tzdata" // the container image has no time zone files

	"github.com/jackc/pgx/v5/pgxpool"

	"simo-online/server/internal/legacy"
	"simo-online/server/internal/postgres"
	"simo-online/server/migrations"
)

func main() {
	email := flag.String("email", "", "copy only this account")
	timezone := flag.String("timezone", "Asia/Ho_Chi_Minh", "time zone that turns old timestamps into days")
	commit := flag.Bool("commit", false, "keep the result; without it this is a trial run")
	flag.Parse()
	if err := run(*email, *timezone, *commit); err != nil {
		fmt.Fprintln(os.Stderr, "import failed:", err)
		os.Exit(1)
	}
}

// run connects to both databases, imports and prints a report for each account.
func run(email, timezone string, commit bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if _, err := time.LoadLocation(timezone); err != nil {
		return fmt.Errorf("unknown time zone: %w", err)
	}
	source, err := openSource(ctx)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := postgres.Open(ctx, os.Getenv("DATABASE_URL"), 4)
	if err != nil {
		return fmt.Errorf("new database: %w", err)
	}
	defer target.Close()
	if err := postgres.Migrate(ctx, target, migrations.Files); err != nil {
		return err
	}
	reports, err := legacy.Import(ctx, source, target, email, timezone, commit)
	for _, report := range reports {
		print(report)
	}
	if err != nil {
		return err
	}
	if len(reports) == 0 {
		return errors.New("no matching account in the old database")
	}
	if !commit {
		fmt.Println("\nTrial run: every balance matches and nothing was kept. Add -commit to keep it.")
	}
	return nil
}

// openSource opens the old database for reading only.
func openSource(ctx context.Context) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(os.Getenv("LEGACY_DATABASE_URL"))
	if err != nil || os.Getenv("LEGACY_DATABASE_URL") == "" {
		return nil, errors.New("LEGACY_DATABASE_URL is missing or not a valid connection string")
	}
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("old database: %w", err)
	}
	return pool, nil
}

// print writes the result of one account for a person to read.
func print(report legacy.Report) {
	if report.Skipped != "" {
		fmt.Printf("%s: skipped, %s\n", report.Email, report.Skipped)
		return
	}
	fmt.Printf("%s:\n", report.Email)
	for _, table := range slices.Sorted(maps.Keys(report.Counts)) {
		fmt.Printf("  %-18s %d\n", table, report.Counts[table])
	}
	for _, warning := range report.Warnings {
		fmt.Println("  note:", warning)
	}
}
