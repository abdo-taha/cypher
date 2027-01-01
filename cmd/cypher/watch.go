package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/abdo-taha/cypher/internal/application/watcher"
	"github.com/abdo-taha/cypher/internal/config"
	"github.com/abdo-taha/cypher/internal/infrastructure/source/issue/github"
)

const watchUsage = `Usage: cypher watch [options]

  --config PATH  YAML configuration file (default: cypher.yaml)
  --help         Show this help`

func runWatch(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("watch", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("config", "cypher.yaml", "path to the YAML configuration file")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, watchUsage)
		return nil
	} else if err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("watch takes no positional arguments")
	}
	if *path == "" {
		return errors.New("--config requires a non-empty path")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := watch(ctx, *path, stdout, stderr)
	if ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func watch(ctx context.Context, path string, stdout, stderr io.Writer) error {
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	client, err := github.NewClient(cfg.Repository)
	if err != nil {
		return err
	}
	monitor, err := watcher.New(client, cfg.Policy)
	if err != nil {
		return err
	}
	results, err := monitor.Watch(ctx, cfg.PollInterval)
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "Watching %s\nPlanning label: %q\nPoll interval: %s\n",
		cfg.Repository, cfg.Policy.PlanningReadyLabel(), cfg.PollInterval)
	for result := range results {
		reportScan(result, stdout, stderr)
	}
	fmt.Fprintln(stdout, "Stopping Cypher...")
	return nil
}

func reportScan(result watcher.ScanResult, stdout, stderr io.Writer) {
	for _, candidate := range result.Candidates {
		fmt.Fprintf(stdout, "Issue #%d eligible for planning\n", candidate.IssueNumber)
	}
	if result.Err != nil {
		fmt.Fprintln(stderr, result.Err)
	}
}
