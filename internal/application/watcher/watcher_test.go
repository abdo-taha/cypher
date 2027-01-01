package watcher

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/planning"
)

func TestWatchStartup(t *testing.T) {
	denied := apperr.New(apperrcodes.AccessDenied, "access denied")
	s := &fakeSource{validationErr: denied}
	w := testWatcher(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, interval := range []time.Duration{0, -time.Second} {
		results, err := w.Watch(ctx, interval)
		var appErr *apperr.Error
		if results != nil || !errors.As(err, &appErr) || appErr.Code != apperrcodes.InvalidConfiguration {
			t.Fatalf("invalid interval: %v", err)
		}
	}
	if results, err := w.Watch(ctx, time.Minute); results != nil || !errors.Is(err, denied) {
		t.Fatalf("validation: %v", err)
	}
	cancel()
	if results, err := w.Watch(ctx, time.Minute); results != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled startup: %v", err)
	}
	if s.validations != 1 {
		t.Fatalf("validations = %d", s.validations)
	}
}

func TestWatchContinuesAfterListFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	offline := errors.New("offline")
	scans := 0
	s := &fakeSource{list: func(context.Context, string) ([]issue.Issue, error) {
		scans++
		if scans == 1 {
			return nil, offline
		}
		return nil, nil
	}}
	results, err := testWatcher(t, s).Watch(ctx, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	first := receive(t, results)
	if !errors.Is(first.Err, offline) {
		t.Fatal(first.Err)
	}
	second := receive(t, results)
	if second.Err != nil || len(second.Candidates) != 0 {
		t.Fatalf("unexpected result: %+v", second)
	}
	cancel()
	waitForClose(t, results)
	if s.validations != 1 {
		t.Fatalf("validated %d times", s.validations)
	}
}

func TestWatchStartsImmediatelyAndStopsWithSlowReader(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	s := &fakeSource{list: func(context.Context, string) ([]issue.Issue, error) {
		close(started)
		return nil, nil
	}}
	w := testWatcher(t, s)
	results := make(chan ScanResult)
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.poll(ctx, time.Hour, results)
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first scan did not start immediately")
	}
	cancel()
	// Wait for the producer to exit before receiving anything.
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("producer waited for a receiver after cancellation")
	}
	waitForClose(t, results)
}

func TestWatchCancellationDuringScan(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &fakeSource{list: func(context.Context, string) ([]issue.Issue, error) {
		cancel()
		return nil, nil
	}}
	results, err := testWatcher(t, s).Watch(ctx, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case _, ok := <-results:
		if ok {
			t.Fatal("published a cancelled scan")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watcher did not stop")
	}
}

func receive(t *testing.T, results <-chan ScanResult) ScanResult {
	t.Helper()
	select {
	case result, ok := <-results:
		if !ok {
			t.Fatal("watcher stopped early")
		}
		return result
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for scan")
	}
	return ScanResult{}
}

func waitForClose(t *testing.T, results <-chan ScanResult) {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		select {
		case _, ok := <-results:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("watcher did not close the channel")
		}
	}
}

func testWatcher(t *testing.T, source ports.IssueSource) *Watcher {
	t.Helper()
	policy, err := planning.NewPolicy("ready", []string{"42"})
	if err != nil {
		t.Fatal(err)
	}
	w, err := New(source, policy)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestNewRejectsInvalidDependencies(t *testing.T) {
	policy, err := planning.NewPolicy("ready", []string{"42"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		source ports.IssueSource
		policy planning.Policy
	}{
		{"missing source", nil, policy},
		{"typed nil source", (*fakeSource)(nil), policy},
		{"zero policy", &fakeSource{}, planning.Policy{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w, err := New(tt.source, tt.policy)
			var failure *apperr.Error
			if w != nil || !errors.As(err, &failure) || failure.Code != apperrcodes.InvalidConfiguration {
				t.Fatalf("got watcher %v, error %v", w, err)
			}
		})
	}
}

func TestNewAcceptsValueSourceWithoutIO(t *testing.T) {
	source := &fakeSource{}
	testWatcher(t, struct{ ports.IssueSource }{source})
	if source.validations != 0 {
		t.Fatal("constructor validated the remote source before Watch")
	}
}
