// Package github shares read-only GitHub CLI access across source adapters.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

const Host = "github.com"

var repositoryName = regexp.MustCompile("^[a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+$")

func ValidRepository(repository string) bool {
	return repositoryName.MatchString(repository) &&
		!strings.HasSuffix(repository, "/.") &&
		!strings.HasSuffix(repository, "/..")
}

func FetchAllPages(ctx context.Context, path string) ([]byte, error) {
	return runAPI(ctx, "--paginate", path)
}

func runAPI(ctx context.Context, args ...string) ([]byte, error) {
	args = append([]string{"api", "--hostname", Host, "--method", "GET"}, args...)
	cmd := exec.CommandContext(ctx, "gh", args...)
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, commandError(err)
	}
	return data, nil
}

func Read(ctx context.Context, path string, target any) error {
	data, err := runAPI(ctx, path)
	if err != nil {
		return err
	}
	if json.Unmarshal(data, target) != nil {
		return apperr.New(apperrcodes.InvalidResponse, "invalid GitHub response")
	}
	return nil
}

// Repository contains the metadata needed by the two GitHub adapters.
type Repository struct {
	ID            int64
	HasIssues     *bool
	DefaultBranch string
}

func ReadRepository(ctx context.Context, name string) (Repository, error) {
	var row struct {
		ID            int64
		FullName      string `json:"full_name"`
		HasIssues     *bool  `json:"has_issues"`
		DefaultBranch string `json:"default_branch"`
	}
	if err := Read(ctx, "repos/"+name, &row); err != nil {
		return Repository{}, apperr.Wrap(err, "check repository "+name)
	}
	if row.FullName == "" {
		return Repository{}, apperr.New(apperrcodes.InvalidResponse, fmt.Sprintf("incomplete repository metadata for %s", name))
	}
	if !strings.EqualFold(row.FullName, name) {
		return Repository{}, apperr.New(apperrcodes.InvalidConfiguration, fmt.Sprintf("repository %s resolved to a different repository, check owner/name", name))
	}
	return Repository{ID: row.ID, HasIssues: row.HasIssues, DefaultBranch: row.DefaultBranch}, nil
}
