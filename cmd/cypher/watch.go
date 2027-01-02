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

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/task"
	"github.com/abdo-taha/cypher/internal/application/watcher"
	"github.com/abdo-taha/cypher/internal/bootstrap"
	"github.com/abdo-taha/cypher/internal/config"
)

const watchUsage = `Usage: cypher watch [options]

By default, watch saves verified issue snapshots locally in SQLite.
Configure repository and storage, or disable queueing for read-only monitoring.

  --config PATH    YAML configuration file (default: cypher.yaml)
  --enqueue=false  Report eligible issues without opening storage
  --help           Show this help`

type watchOptions struct {
	path    string
	enqueue bool
}

func runWatch(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("watch", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var options watchOptions
	flags.StringVar(&options.path, "config", "cypher.yaml", "path to the YAML configuration file")
	flags.BoolVar(&options.enqueue, "enqueue", true, "save verified tasks locally")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, watchUsage)
		return nil
	} else if err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("watch takes no positional arguments")
	}
	if options.path == "" {
		return errors.New("--config requires a non-empty path")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := watch(ctx, options, stdout, stderr)
	if ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func watch(ctx context.Context, options watchOptions, stdout, stderr io.Writer) (err error) {
	cfg, err := config.Load(options.path)
	if err != nil {
		return err
	}
	providers, err := bootstrap.New(cfg)
	if err != nil {
		return err
	}
	monitor, err := watcher.New(providers.Issues, cfg.Policy)
	if err != nil {
		return err
	}
	var tasks *task.Service
	if options.enqueue {
		if cfg.Repository.Type == "" || cfg.Storage.Type == "" {
			return apperr.New(apperrcodes.InvalidConfiguration, "watch requires repository and storage settings to queue tasks, use --enqueue=false for read-only monitoring")
		}
		storage, openErr := providers.Storage.Open(ctx)
		if openErr != nil {
			return openErr
		}
		defer func() { err = errors.Join(err, storage.Close()) }()
		tasks, err = task.New(providers.Issues, providers.Repository, cfg.Policy, storage.Tasks())
		if err != nil {
			return err
		}
	}
	results, err := monitor.Watch(ctx, cfg.PollInterval)
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "Watching %s\nPlanning label: %q\nPoll interval: %s\n",
		cfg.IssueSource.Repository, cfg.Policy.PlanningReadyLabel(), cfg.PollInterval)
	for result := range results {
		processScan(ctx, result, tasks, stdout, stderr)
	}
	fmt.Fprintln(stdout, "Stopping Cypher...")
	return nil
}

func processScan(ctx context.Context, result watcher.ScanResult, tasks *task.Service, stdout, stderr io.Writer) {
	for _, candidate := range result.Candidates {
		if ctx.Err() != nil {
			return
		}
		if tasks == nil {
			fmt.Fprintf(stdout, "Issue #%s eligible for planning\n", candidate.IssueID)
			continue
		}
		outcome, err := tasks.Enqueue(ctx, candidate)
		if err != nil {
			if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
				return
			}
			fmt.Fprintf(stderr, "Issue #%s: %v\n", candidate.IssueID, err)
			continue
		}
		fmt.Fprintf(stdout, "Issue #%s %s\n", candidate.IssueID, outcome)
	}
	if result.Err != nil {
		fmt.Fprintln(stderr, result.Err)
	}
}
