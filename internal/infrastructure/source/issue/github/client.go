// Package github reads issue data through the authenticated GitHub CLI.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	gh "github.com/abdo-taha/cypher/internal/infrastructure/integration/github"
)

type Client struct {
	repository string
	get        func(context.Context, string) ([]byte, error)
}

func NewClient(repository string) (*Client, error) {
	if !gh.ValidRepository(repository) {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "expected a GitHub repository in owner/name format")
	}
	return &Client{repository: repository, get: gh.FetchAllPages}, nil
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

func (row issueResponse) toIssue() issue.Issue {
	current := issue.Issue{ID: strconv.Itoa(row.Number), Open: row.State == "open", PullRequest: row.PullRequest != nil}
	for _, label := range row.Labels {
		current.Labels = append(current.Labels, label.Name)
	}
	return current
}

// OpenIssues returns matching issues without history. Load ApprovalHistory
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
		i := row.toIssue()
		if i.HasLabel(name) {
			result = append(result, i)
		}
	}
	return result, nil
}

type singleIssueResponse struct {
	issueResponse
	RepositoryURL string `json:"repository_url"`
	Title         string
	Body          json.RawMessage
}

// ReadIssue loads the issue content and tracker identity for snapshot capture.
func (c *Client) ReadIssue(ctx context.Context, id string) (issue.Issue, error) {
	if !validNumber(id) {
		return issue.Issue{}, apperr.New(apperrcodes.InvalidConfiguration, "issue number must be positive")
	}
	projectID, err := c.readProjectID(ctx)
	if err != nil {
		return issue.Issue{}, err
	}
	var row singleIssueResponse
	if err := gh.Read(ctx, "repos/"+c.repository+"/issues/"+id, &row); err != nil {
		return issue.Issue{}, apperr.Wrap(err, "read GitHub issue")
	}
	content, err := row.validatedContent(c.repository, id)
	if err != nil {
		return issue.Issue{}, err
	}
	current := row.toIssue()
	current.Source = gh.Host
	current.ProjectID = projectID
	current.Content = content
	return current, nil
}

func (c *Client) readProjectID(ctx context.Context) (string, error) {
	repo, err := gh.ReadRepository(ctx, c.repository)
	if err != nil {
		return "", err
	}
	id := githubID(repo.ID)
	if id == "" {
		return "", apperr.New(apperrcodes.InvalidResponse, "missing GitHub issue repository ID")
	}
	return id, nil
}

func (row singleIssueResponse) validatedContent(repository, id string) (issue.Content, error) {
	if githubID(int64(row.Number)) != id || !strings.EqualFold(row.RepositoryURL, "https://api.github.com/repos/"+repository) {
		return issue.Content{}, apperr.New(apperrcodes.InvalidResponse, "unexpected GitHub issue identity")
	}
	if (row.State != "open" && row.State != "closed") || row.Labels == nil || strings.TrimSpace(row.Title) == "" {
		return issue.Content{}, apperr.New(apperrcodes.InvalidResponse, "invalid GitHub issue details")
	}
	// A null body represents an empty description. A missing field is incomplete.
	var body string
	if json.Unmarshal(row.Body, &body) != nil {
		return issue.Content{}, apperr.New(apperrcodes.InvalidResponse, "invalid GitHub issue body")
	}
	return issue.Content{Title: row.Title, Body: body, AcceptanceCriteria: acceptanceCriteria(body)}, nil
}

type eventResponse struct {
	ID        int64
	Event     string
	Label     labelResponse
	Actor     struct{ ID int64 }
	CreatedAt time.Time `json:"created_at"`
}

func githubID(id int64) string {
	if id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

func (e eventResponse) toApprovalEvent(action approval.Action) approval.Event {
	return approval.Event{
		ID:        githubID(e.ID),
		ActorID:   githubID(e.Actor.ID),
		Trigger:   e.Label.Name,
		Action:    action,
		CreatedAt: e.CreatedAt,
	}
}

func validNumber(id string) bool {
	number, err := strconv.Atoi(id)
	return err == nil && number > 0 && strconv.Itoa(number) == id
}

func (c *Client) ApprovalHistory(ctx context.Context, id string) (approval.History, error) {
	if !validNumber(id) {
		return approval.History{}, apperr.New(apperrcodes.InvalidConfiguration, "issue number must be positive")
	}
	path := fmt.Sprintf("repos/%s/issues/%s/events?per_page=100", c.repository, id)
	data, err := c.get(ctx, path)
	if err != nil {
		return approval.History{}, apperr.Wrap(err, fmt.Sprintf("read issue #%s events", id))
	}
	rows, err := decodePages[eventResponse](data)
	if err != nil {
		return approval.History{}, err
	}
	var history approval.History
	for _, row := range rows {
		switch row.Event {
		case "":
			return approval.History{}, apperr.New(apperrcodes.InvalidResponse, "missing GitHub event type")
		case "unlabeled":
			history.Events = append(history.Events, row.toApprovalEvent(approval.Removed))
		case "labeled":
			history.Events = append(history.Events, row.toApprovalEvent(approval.Applied))
		}
	}
	history.Complete = true
	return history, nil
}
