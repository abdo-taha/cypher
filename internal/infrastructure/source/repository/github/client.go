// Package github resolves GitHub code repositories independently of issue tracking.
package github

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	gh "github.com/abdo-taha/cypher/internal/infrastructure/integration/github"
)

type Client struct{ name, branch string }

func NewClient(name, branch string) (*Client, error) {
	if !gh.ValidRepository(name) {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "expected a GitHub repository in owner/name format")
	}
	if branch != "" && !validBranch(branch) {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "invalid repository.branch")
	}
	return &Client{name: name, branch: branch}, nil
}

// Reject malformed branch names locally. GitHub verifies existence at capture.
func validBranch(branch string) bool {
	if strings.TrimSpace(branch) == "" || branch == "HEAD" || strings.HasPrefix(branch, "-") || strings.HasSuffix(branch, ".") ||
		strings.Contains(branch, "..") || strings.Contains(branch, "@{") || strings.ContainsAny(branch, "~^:?*[\\") {
		return false
	}
	for _, r := range branch {
		if r <= ' ' || r == 127 {
			return false
		}
	}
	for _, part := range strings.Split(branch, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

// Resolve returns the stable repository identity even if issue tracking is disabled.
func (c *Client) Resolve(ctx context.Context) (repository.Ref, error) {
	repo, err := gh.ReadRepository(ctx, c.name)
	if err != nil {
		return repository.Ref{}, err
	}
	return repositoryRef(repo)
}

func repositoryRef(repo gh.Repository) (repository.Ref, error) {
	if repo.ID <= 0 {
		return repository.Ref{}, apperr.New(apperrcodes.InvalidResponse, "missing GitHub repository ID")
	}
	return repository.Ref{Source: gh.Host, ID: strconv.FormatInt(repo.ID, 10)}, nil
}

var commitSHA = regexp.MustCompile("^[0-9a-f]{40}$")

func (c *Client) TargetRevision(ctx context.Context) (repository.Revision, error) {
	repo, err := gh.ReadRepository(ctx, c.name)
	if err != nil {
		return repository.Revision{}, err
	}
	ref, err := repositoryRef(repo)
	if err != nil {
		return repository.Revision{}, err
	}
	branch := c.branch
	if branch == "" {
		branch = repo.DefaultBranch
	}
	if !validBranch(branch) {
		return repository.Revision{}, apperr.New(apperrcodes.InvalidResponse, "invalid GitHub target branch")
	}
	var row struct {
		Name   string
		Commit struct{ SHA string }
	}
	path := "repos/" + c.name + "/branches/" + url.PathEscape(branch)
	if err := gh.Read(ctx, path, &row); err != nil {
		return repository.Revision{}, apperr.Wrap(err, "read GitHub target branch")
	}
	if row.Name != branch || !commitSHA.MatchString(row.Commit.SHA) {
		return repository.Revision{}, apperr.New(apperrcodes.InvalidResponse, "invalid GitHub branch revision")
	}
	return repository.Revision{Ref: ref, TargetBranch: branch, ID: row.Commit.SHA}, nil
}
