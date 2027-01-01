package watcher

import (
	"context"
	"errors"
	"fmt"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/domain/issue"
)

// Candidate identifies an eligible issue and the event that authorized it.
// Subsequent scans may report the same event until the label changes.
type Candidate struct {
	IssueNumber int
	Event       issue.LabelEvent
}

// ScanResult can contain both candidates and errors from other issues.
type ScanResult struct {
	Candidates []Candidate
	Err        error
}

// Scan evaluates one snapshot from the source. Callers running a single scan
// should validate the source first. Watch does that once at startup.
func (w *Watcher) Scan(ctx context.Context) ScanResult {
	if err := ctx.Err(); err != nil {
		return ScanResult{Err: err}
	}
	issues, err := w.source.OpenIssues(ctx, w.policy.PlanningReadyLabel())
	if err != nil {
		return ScanResult{Err: apperr.Wrap(err, "scan issues")}
	}

	var candidates []Candidate
	var failures []error
	for _, current := range issues {
		if err := ctx.Err(); err != nil {
			return ScanResult{Err: err}
		}
		history, err := w.source.LabelHistory(ctx, current.Number)
		if err != nil {
			failures = append(failures, apperr.Wrap(err, fmt.Sprintf("issue #%d", current.Number)))
			continue
		}
		current.History = history
		event, eligible := w.policy.Evaluate(current)
		if eligible {
			candidates = append(candidates, Candidate{IssueNumber: current.Number, Event: event})
		}
	}
	if err := ctx.Err(); err != nil {
		return ScanResult{Err: err}
	}
	return ScanResult{Candidates: candidates, Err: errors.Join(failures...)}
}
