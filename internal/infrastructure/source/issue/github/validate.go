package github

import (
	"context"
	"fmt"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	gh "github.com/abdo-taha/cypher/internal/infrastructure/integration/github"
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
	if err := gh.Read(ctx, "user", &user); err != nil {
		return apperr.Wrap(err, "check GitHub authentication")
	}
	if user.Login == "" {
		return apperr.New(apperrcodes.InvalidResponse, "GitHub did not return an authenticated user")
	}
	return nil
}

func (c *Client) checkRepositoryAccess(ctx context.Context) error {
	repo, err := gh.ReadRepository(ctx, c.repository)
	if err != nil {
		return err
	}
	if repo.HasIssues == nil {
		return apperr.New(apperrcodes.InvalidResponse, fmt.Sprintf("incomplete repository metadata for %s", c.repository))
	}
	if !*repo.HasIssues {
		return apperr.New(apperrcodes.InvalidConfiguration, fmt.Sprintf("issues are disabled for %s", c.repository))
	}
	return nil
}

func (c *Client) checkIssueAccess(ctx context.Context) error {
	var issues []struct{}
	if err := gh.Read(ctx, "repos/"+c.repository+"/issues?per_page=1", &issues); err != nil {
		return apperr.Wrap(err, "check issue read access for "+c.repository)
	}
	if issues == nil {
		return apperr.New(apperrcodes.InvalidResponse, fmt.Sprintf("invalid issue list for %s", c.repository))
	}
	return nil
}
