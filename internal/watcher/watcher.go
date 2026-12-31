package watcher

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/planning"
)

type Watcher struct {
	source Source
	policy planning.Policy
}

func New(source Source, policy planning.Policy) *Watcher {
	policy.TrustedLabelerIDs = slices.Clone(policy.TrustedLabelerIDs)
	return &Watcher{source: source, policy: policy}
}

// Watch validates the source once, then sends one result per scan starting
// immediately. Cancel ctx when done reading. The watcher closes the channel.
func (w *Watcher) Watch(ctx context.Context, interval time.Duration) (<-chan ScanResult, error) {
	if interval <= 0 {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "poll interval must be positive")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := w.source.Validate(ctx); err != nil {
		return nil, fmt.Errorf("validate issue source: %w", err)
	}

	results := make(chan ScanResult)
	go w.poll(ctx, interval, results)
	return results, nil
}

func (w *Watcher) poll(ctx context.Context, interval time.Duration, results chan<- ScanResult) {
	defer close(results)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		result := w.Scan(ctx)
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case results <- result:
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
