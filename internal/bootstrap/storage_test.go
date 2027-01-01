package bootstrap

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/abdo-taha/cypher/internal/application/ports"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

type countingProvider struct {
	opens    atomic.Int32
	closes   atomic.Int32
	closeErr error
}

func (p *countingProvider) Open(context.Context) (ports.Storage, error) {
	p.opens.Add(1)
	return &countingStore{provider: p}, nil
}

type countingStore struct {
	task.Queue
	provider *countingProvider
}

func (s *countingStore) Close() error {
	s.provider.closes.Add(1)
	return s.provider.closeErr
}

func TestCommandStorageLifetime(t *testing.T) {
	provider := &countingProvider{closeErr: errors.New("close failed")}
	p := &Providers{storage: provider}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if queue, err := p.Queue(context.Background()); err != nil || queue == nil {
				t.Errorf("queue=%v err=%v", queue, err)
			}
		}()
	}
	wg.Wait()
	if err := p.Close(); !errors.Is(err, provider.closeErr) {
		t.Fatalf("lost close error: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if queue, err := p.Queue(context.Background()); queue != nil || err == nil {
		t.Fatal("reopened a closed command")
	}
	if provider.opens.Load() != 1 || provider.closes.Load() != 1 {
		t.Fatalf("opens=%d closes=%d", provider.opens.Load(), provider.closes.Load())
	}
}

func TestCloseUnusedStorage(t *testing.T) {
	provider := &countingProvider{}
	p := &Providers{storage: provider}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if provider.opens.Load() != 0 || provider.closes.Load() != 0 {
		t.Fatal("unused storage was accessed")
	}
}
