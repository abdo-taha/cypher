package task

import (
	"context"
	"errors"
	"testing"

	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

func TestClaimFailures(t *testing.T) {
	tasks := &fakeTasks{claimErr: errors.New("unavailable")}
	service := &Service{tasks: tasks}
	key := task.Key{}
	if snapshot, won, err := service.Claim(context.Background(), key); err == nil || won || snapshot != (task.Snapshot{}) || tasks.claims != 0 {
		t.Fatalf("invalid key: won=%v err=%v", won, err)
	}
	key = task.Key{
		Issue:           issue.Ref{Source: "tracker", ProjectID: "project", ID: "004"},
		Repository:      repository.Ref{Source: "code", ID: "001"},
		ApprovalEventID: "evt-02",
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if snapshot, won, err := service.Claim(ctx, key); !errors.Is(err, context.Canceled) || won || snapshot != (task.Snapshot{}) || tasks.claims != 0 {
		t.Fatalf("canceled: won=%v err=%v", won, err)
	}
	if snapshot, won, err := service.Claim(context.Background(), key); !errors.Is(err, tasks.claimErr) || won || snapshot != (task.Snapshot{}) || tasks.claims != 1 {
		t.Fatalf("storage failure: won=%v err=%v", won, err)
	}
}
