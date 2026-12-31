package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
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
		return errors.New("GitHub did not return an authenticated user")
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
		return fmt.Errorf("incomplete repository metadata for %s", c.repository)
	}
	if !strings.EqualFold(repo.FullName, c.repository) {
		return fmt.Errorf("repository %s resolved to a different repository, check owner/name", c.repository)
	}
	if !*repo.HasIssues {
		return fmt.Errorf("issues are disabled for %s", c.repository)
	}
	return nil
}

func (c *Client) checkIssueAccess(ctx context.Context) error {
	var issues []struct{}
	if err := probe(ctx, "repos/"+c.repository+"/issues?per_page=1", &issues); err != nil {
		return fmt.Errorf("check issue read access for %s: %w", c.repository, err)
	}
	if issues == nil {
		return fmt.Errorf("invalid issue list for %s", c.repository)
	}
	return nil
}

func probe(ctx context.Context, path string, target any) error {
	cmd := exec.CommandContext(ctx, "gh", "api", "--hostname", "github.com", "--method", "GET", path)
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return validationError(err)
	}
	if json.Unmarshal(data, target) != nil {
		return errors.New("invalid GitHub response")
	}
	return nil
}

var httpStatus = regexp.MustCompile(`\(HTTP ([0-9]{3})\)`)

// Report actionable errors without printing raw command output or credentials.
func validationError(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("GitHub CLI (gh) is missing from PATH")
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return fmt.Errorf("could not run gh: %w", err)
	}
	stderr := string(exit.Stderr)
	if match := httpStatus.FindStringSubmatch(stderr); match != nil {
		switch match[1] {
		case "401":
			return errors.New("authentication failed, run gh auth login --hostname github.com")
		case "403":
			return errors.New("GitHub denied access (HTTP 403), check token permissions and rate limits")
		case "404":
			return errors.New("not found or inaccessible (HTTP 404), check owner/name and repository access")
		case "429":
			return errors.New("GitHub rate limit reached, retry later")
		default:
			return fmt.Errorf("GitHub returned HTTP %s", match[1])
		}
	}
	if strings.Contains(stderr, "gh auth login") {
		return errors.New("sign in with gh auth login --hostname github.com")
	}
	return errors.New("GitHub request failed, check connectivity and gh auth status")
}
