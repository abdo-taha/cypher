package task

import "context"

// Repository atomically records a verified snapshot and its initial queued state.
// Implementations validate the snapshot and create at most one task per Key,
// including across concurrent submissions and restarts. Enqueue returns
// (false, nil) for an existing key and preserves its snapshot and state.
type Repository interface {
	Enqueue(ctx context.Context, snapshot Snapshot) (created bool, err error)

	// Snapshot returns the original snapshot for an existing key in any state.
	// A missing or unreadable snapshot is an error.
	Snapshot(ctx context.Context, key Key) (Snapshot, error)

	// Claim atomically moves a queued task to Planning. Only the winner
	// receives the stored snapshot. A missing task or one outside Queued returns
	// a zero snapshot, false and no error.
	Claim(ctx context.Context, key Key) (snapshot Snapshot, claimed bool, err error)
}
