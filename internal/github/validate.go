package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

// Validate verifies the GitHub CLI session and read access to this repository.
// It makes no changes and reads at most one page per endpoint.
func (c *Client) Validate(ctx context.Context) error {
	if err := c.checkAuthentication(ctx); err != nil {
		return err
	}
	if err := c.checkRepositoryAccess(ctx); err != nil {
		return err
	}
	return c.checkIssueAccess(ctx)
}

func (c *Client) checkAuthentication(ctx context.Context) error {
	var user struct{ Login string }
	if err := probe(ctx, "user", &user); err != nil {
		return fmt.Errorf("check GitHub authentication: %w", err)
	}
	if user.Login == "" {
		return apperr.New(apperrcodes.InvalidResponse, "GitHub did not return an authenticated user")
	}
	return nil
}

func (c *Client) checkRepositoryAccess(ctx context.Context) error {
	var repo struct {
		FullName  string `json:"full_name"`
		HasIssues *bool  `json:"has_issues"`
	}
	if err := probe(ctx, "repos/"+c.repository, &repo); err != nil {
		return fmt.Errorf("check repository %s: %w", c.repository, err)
	}
	if repo.FullName == "" || repo.HasIssues == nil {
		return apperr.New(apperrcodes.InvalidResponse, fmt.Sprintf("incomplete repository metadata for %s", c.repository))
	}
	if !strings.EqualFold(repo.FullName, c.repository) {
		return apperr.New(apperrcodes.InvalidConfiguration, fmt.Sprintf("repository %s resolved to a different repository, check owner/name", c.repository))
	}
	if !*repo.HasIssues {
		return apperr.New(apperrcodes.InvalidConfiguration, fmt.Sprintf("issues are disabled for %s", c.repository))
	}
	return nil
}

func (c *Client) checkIssueAccess(ctx context.Context) error {
	var issues []struct{}
	if err := probe(ctx, "repos/"+c.repository+"/issues?per_page=1", &issues); err != nil {
		return fmt.Errorf("check issue read access for %s: %w", c.repository, err)
	}
	if issues == nil {
		return apperr.New(apperrcodes.InvalidResponse, fmt.Sprintf("invalid issue list for %s", c.repository))
	}
	return nil
}

func probe(ctx context.Context, path string, target any) error {
	data, err := runAPI(ctx, path)
	if err != nil {
		return err
	}
	if json.Unmarshal(data, target) != nil {
		return apperr.New(apperrcodes.InvalidResponse, "invalid GitHub response")
	}
	return nil
}
