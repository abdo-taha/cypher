package main

import (
	"context"
	"fmt"
	"io"

	"github.com/abdo-taha/cypher/internal/config"
	"github.com/abdo-taha/cypher/internal/github"
	"github.com/abdo-taha/cypher/internal/watcher"
)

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
