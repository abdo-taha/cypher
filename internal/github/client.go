// Package github reads issue data through the authenticated GitHub CLI.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/issue"
)

type Client struct {
	repository string
	get        func(context.Context, string) ([]byte, error)
}

var repositoryName = regexp.MustCompile("^[a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+$")

func isValidRepository(repository string) bool {
	return repositoryName.MatchString(repository) &&
		!strings.HasSuffix(repository, "/.") &&
		!strings.HasSuffix(repository, "/..")
}

// ValidateRepository checks the repository format without contacting GitHub.
func ValidateRepository(repository string) error {
	if !isValidRepository(repository) {
		return apperr.New(apperrcodes.InvalidConfiguration, "expected a GitHub repository in owner/name format")
	}
	return nil
}

func NewClient(repository string) (*Client, error) {
	if err := ValidateRepository(repository); err != nil {
		return nil, err
	}
	return &Client{repository: repository, get: fetchAllPages}, nil
}

func fetchAllPages(ctx context.Context, path string) ([]byte, error) {
	return runAPI(ctx, "--paginate", path)
}

func runAPI(ctx context.Context, args ...string) ([]byte, error) {
	args = append([]string{"api", "--hostname", "github.com", "--method", "GET"}, args...)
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

// gh api --paginate may emit one JSON array per page.
func decodePages[T any](data []byte) ([]T, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var rows []T
	for {
		var page []T
		err := decoder.Decode(&page)
		if err == io.EOF && rows != nil {
			return rows, nil
		}
		if err != nil {
			return nil, apperr.New(apperrcodes.InvalidResponse, "invalid GitHub page")
		}
		if page == nil {
			return nil, apperr.New(apperrcodes.InvalidResponse, "expected a GitHub array")
		}
		if rows == nil {
			rows = page
		} else {
			rows = append(rows, page...)
		}
	}
}

type labelResponse struct{ Name string }
type issueResponse struct {
	Number      int
	State       string
	PullRequest *struct{} `json:"pull_request"`
	Labels      []labelResponse
}

// OpenIssues returns matching issues without history. Load LabelHistory
// separately so a failed history request affects only one issue.
func (c *Client) OpenIssues(ctx context.Context, name string) ([]issue.Issue, error) {
	if name == "" {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "label is required")
	}
	path := "repos/" + c.repository + "/issues?state=open&per_page=100&labels=" + url.QueryEscape(name)
	data, err := c.get(ctx, path)
	if err != nil {
		return nil, apperr.Wrap(err, "list issues")
	}
	rows, err := decodePages[issueResponse](data)
	if err != nil {
		return nil, err
	}
	var result []issue.Issue
	for _, row := range rows {
		if row.PullRequest != nil || row.State != "open" || row.Number <= 0 {
			continue
		}
		i := issue.Issue{Number: row.Number, Open: true}
		for _, l := range row.Labels {
			i.Labels = append(i.Labels, l.Name)
		}
		if i.HasLabel(name) {
			result = append(result, i)
		}
	}
	return result, nil
}

type eventResponse struct {
	ID        int64
	Event     string
	Label     labelResponse
	Actor     struct{ ID int64 }
	CreatedAt time.Time `json:"created_at"`
}

func (e eventResponse) toLabelEvent() issue.LabelEvent {
	var actorID string
	if e.Actor.ID > 0 {
		actorID = strconv.FormatInt(e.Actor.ID, 10)
	}
	return issue.LabelEvent{
		ID:        e.ID,
		ActorID:   actorID,
		Label:     e.Label.Name,
		Action:    e.Event,
		CreatedAt: e.CreatedAt,
	}
}

func (c *Client) LabelHistory(ctx context.Context, number int) (issue.History, error) {
	if number <= 0 {
		return issue.History{}, apperr.New(apperrcodes.InvalidConfiguration, "issue number must be positive")
	}
	path := fmt.Sprintf("repos/%s/issues/%d/events?per_page=100", c.repository, number)
	data, err := c.get(ctx, path)
	if err != nil {
		return issue.History{}, apperr.Wrap(err, fmt.Sprintf("read issue #%d events", number))
	}
	rows, err := decodePages[eventResponse](data)
	if err != nil {
		return issue.History{}, err
	}
	var history issue.History
	for _, row := range rows {
		switch row.Event {
		case "":
			return issue.History{}, apperr.New(apperrcodes.InvalidResponse, "missing GitHub event type")
		case "labeled", "unlabeled":
			history.Events = append(history.Events, row.toLabelEvent())
		}
	}
	history.Complete = true
	return history, nil
}
