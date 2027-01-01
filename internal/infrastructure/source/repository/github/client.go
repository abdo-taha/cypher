// Package github resolves GitHub code repositories independently of issue tracking.
package github

import (
	"context"
	"strconv"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	gh "github.com/abdo-taha/cypher/internal/infrastructure/integration/github"
)

type Client struct{ name string }

func NewClient(name string) (*Client, error) {
	if !gh.ValidRepository(name) {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "expected a GitHub repository in owner/name format")
	}
	return &Client{name: name}, nil
}

// Resolve returns the stable repository identity even if issue tracking is disabled.
func (c *Client) Resolve(ctx context.Context) (repository.Ref, error) {
	repo, err := gh.ReadRepository(ctx, c.name)
	if err != nil {
		return repository.Ref{}, err
	}
	if repo.ID <= 0 {
		return repository.Ref{}, apperr.New(apperrcodes.InvalidResponse, "missing GitHub repository ID")
	}
	return repository.Ref{Source: gh.Host, ID: strconv.FormatInt(repo.ID, 10)}, nil
}
