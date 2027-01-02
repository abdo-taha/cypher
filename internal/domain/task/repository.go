package task

import (
	"context"
	"time"
)

// Repository atomically records a verified snapshot and its initial queued state.
// Implementations validate the snapshot and create at most one task per Key,
// including across concurrent submissions and restarts. Enqueue returns
// (false, nil) for an existing key and preserves its snapshot and state.
type Repository interface {
	Enqueue(ctx context.Context, snapshot Snapshot) (created bool, err error)

	// Snapshot returns the original snapshot for an existing key in any state.
	// A missing or unreadable snapshot is an error.
	Snapshot(ctx context.Context, key Key) (Snapshot, error)

	// QueuedSnapshot reads the original input for a lease acquired from this
	// repository. A nonqueued task or lost ownership returns false.
	QueuedSnapshot(ctx context.Context, lease Lease) (Snapshot, bool, error)

	// Lock attempts to lease an existing task in any state. A missing task
	// or a live lease returns nil, false, nil. The duration must be positive.
	Lock(ctx context.Context, key Key, ttl time.Duration) (lease Lease, acquired bool, err error)
}

// Lease grants temporary exclusive access among workers using the same task key.
// Renew and Release return false without error when ownership has been lost.
// Stop protected work on expiry, failed renewal or release.
type Lease interface {
	// ExpiresAt returns the last confirmed deadline, not proof of ownership.
	ExpiresAt() time.Time
	// Renew sets a new deadline using the original duration from now.
	Renew(ctx context.Context) (bool, error)
	Release(ctx context.Context) (bool, error)
}
