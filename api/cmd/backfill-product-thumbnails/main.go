// Command backfill-product-thumbnails génère séquentiellement les variantes
// Product 320 déjà prévues par le Storage FoodShop.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/productimagebackfill"
	"foodshop/api/internal/storage"
)

const allowBackfillEnvironment = "FOODSHOP_ALLOW_THUMBNAIL_BACKFILL"

type options struct {
	dryRun       bool
	report       string
	storageRoot  string
	databaseName string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(runCLI(ctx, os.Args[1:], os.Stdout))
}

func runCLI(ctx context.Context, arguments []string, output io.Writer) int {
	if err := config.LoadDotEnvOptional(); err != nil {
		fmt.Fprintln(output, "thumbnail backfill: configuration environment unavailable")
		return 2
	}
	cfg := config.Load()
	option, err := parseOptions(arguments, cfg, os.Getenv(allowBackfillEnvironment))
	if err != nil {
		fmt.Fprintln(output, "thumbnail backfill:", err)
		return 2
	}
	if err := requireExistingDirectory(option.storageRoot); err != nil {
		fmt.Fprintln(output, "thumbnail backfill: storage root unavailable")
		return 2
	}

	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		fmt.Fprintln(output, "thumbnail backfill: PostgreSQL connection failed")
		return 1
	}
	defer pool.Close()
	store, err := storage.NewLocalImageStore(option.storageRoot)
	if err != nil {
		fmt.Fprintln(output, "thumbnail backfill: storage initialization failed")
		return 1
	}
	backfill := productimagebackfill.New(productimagebackfill.NewPostgresRepository(pool), store)
	result, runErr := backfill.Run(ctx, option.dryRun)
	if err := productimagebackfill.WriteReport(option.report, result); err != nil {
		fmt.Fprintln(output, "thumbnail backfill: report publication failed")
		return 1
	}
	fmt.Fprintf(output, "thumbnail backfill: total=%d generated=%d skipped=%d would_generate=%d would_skip=%d failed=%d dry_run=%t duration=%s\n",
		result.Total, result.Generated, result.Skipped, result.WouldGenerate, result.WouldSkip, result.Failed, result.DryRun, result.Duration)
	if runErr != nil {
		if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
			fmt.Fprintln(output, "thumbnail backfill: cancelled")
		} else {
			fmt.Fprintln(output, "thumbnail backfill: execution failed")
		}
		return 1
	}
	if result.Failed > 0 {
		return 1
	}
	return 0
}

func parseOptions(arguments []string, cfg config.Config, optIn string) (options, error) {
	flags := flag.NewFlagSet("backfill-product-thumbnails", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var option options
	flags.BoolVar(&option.dryRun, "dry-run", false, "inspect without writing thumbnails")
	flags.StringVar(&option.report, "report", "", "path of the JSON report")
	flags.StringVar(&option.storageRoot, "storage-root", "", "expected configured storage root")
	flags.StringVar(&option.databaseName, "database-name", "", "expected configured database name")
	if err := flags.Parse(arguments); err != nil || flags.NArg() != 0 {
		return options{}, errors.New("invalid arguments")
	}
	if optIn != "1" {
		return options{}, fmt.Errorf("set %s=1 explicitly", allowBackfillEnvironment)
	}
	if option.report == "" || option.storageRoot == "" || option.databaseName == "" {
		return options{}, errors.New("report, storage-root and database-name are required")
	}
	if option.databaseName != cfg.DBName || cfg.DBName == "" {
		return options{}, errors.New("database-name does not match DB_NAME")
	}
	configuredRoot, err := filepath.Abs(filepath.Clean(cfg.StorageRoot))
	if err != nil || cfg.StorageRoot == "" {
		return options{}, errors.New("configured storage root is invalid")
	}
	confirmedRoot, err := filepath.Abs(filepath.Clean(option.storageRoot))
	if err != nil || confirmedRoot != configuredRoot {
		return options{}, errors.New("storage-root does not match STORAGE_ROOT")
	}
	reportPath, err := filepath.Abs(filepath.Clean(option.report))
	if err != nil {
		return options{}, errors.New("report path is invalid")
	}
	relative, err := filepath.Rel(configuredRoot, reportPath)
	if err != nil || relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
		return options{}, errors.New("report must be outside storage root")
	}
	option.storageRoot, option.report = configuredRoot, reportPath
	return option, nil
}

func requireExistingDirectory(path string) error {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return errors.New("storage root is not an existing directory")
	}
	return nil
}
