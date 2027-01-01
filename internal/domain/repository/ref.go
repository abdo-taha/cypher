// Package repository identifies the codebase targeted by a planning run.
package repository

// Ref identifies a repository independently of its name and current revision.
type Ref struct {
	Source string // Stable host installation identifier.
	ID     string
}
