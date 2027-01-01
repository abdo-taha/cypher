// Package watcher polls an issue source for planning candidates.
package watcher

import (
	"context"
	"reflect"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
	"github.com/abdo-taha/cypher/internal/domain/planning"
)

type Watcher struct {
	source ports.IssueSource
	policy planning.Policy
}

func New(source ports.IssueSource, policy planning.Policy) (*Watcher, error) {
	if missingSource(source) {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "issue source is required")
	}
	if policy.PlanningReadyLabel() == "" {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "planning policy is required")
	}
	return &Watcher{source: source, policy: policy}, nil
}

// A ports.IssueSource interface can hold a typed nil, such as a nil *github.Client.
func missingSource(source ports.IssueSource) bool {
	value := reflect.ValueOf(source)
	switch value.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return value.IsNil()
	default:
		return false
	}
}

// Watch validates the source once, then sends one result per scan starting
// immediately. Cancel ctx when done reading. The watcher closes the channel.
func (w *Watcher) Watch(ctx context.Context, interval time.Duration) (<-chan ScanResult, error) {
	if err := w.validateStartup(ctx, interval); err != nil {
		return nil, err
	}

	results := make(chan ScanResult)
	go w.poll(ctx, interval, results)
	return results, nil
}

func (w *Watcher) validateStartup(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		return apperr.New(apperrcodes.InvalidConfiguration, "poll interval must be positive")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return apperr.Wrap(w.source.Validate(ctx), "validate issue source")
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
