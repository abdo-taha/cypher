package github

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	gh "github.com/abdo-taha/cypher/internal/infrastructure/integration/github"
)

type detailsResponse struct {
	issueResponse
	RepositoryURL string `json:"repository_url"`
	Title         string
	Body          json.RawMessage
}

func (c *Client) ReadIssue(ctx context.Context, id string) (issue.Details, error) {
	if !validNumber(id) {
		return issue.Details{}, apperr.New(apperrcodes.InvalidConfiguration, "issue number must be positive")
	}
	repo, err := gh.ReadRepository(ctx, c.repository)
	if err != nil {
		return issue.Details{}, err
	}
	if repo.ID <= 0 {
		return issue.Details{}, apperr.New(apperrcodes.InvalidResponse, "missing GitHub issue repository ID")
	}
	var row detailsResponse
	if err := gh.Read(ctx, "repos/"+c.repository+"/issues/"+id, &row); err != nil {
		return issue.Details{}, apperr.Wrap(err, "read GitHub issue")
	}
	var body string
	if githubID(int64(row.Number)) != id || !strings.EqualFold(row.RepositoryURL, "https://api.github.com/repos/"+c.repository) ||
		(row.State != "open" && row.State != "closed") || row.Labels == nil || strings.TrimSpace(row.Title) == "" || json.Unmarshal(row.Body, &body) != nil {
		return issue.Details{}, apperr.New(apperrcodes.InvalidResponse, "invalid GitHub issue details")
	}
	return issue.Details{
		Issue:     row.toIssue(),
		Source:    gh.Host,
		ProjectID: githubID(repo.ID),
		Content:   issue.Content{Title: row.Title, Body: body, AcceptanceCriteria: acceptanceCriteria(body)},
	}, nil
}

// acceptanceCriteria reads the first explicit ATX section, including subheadings.
// Keep examples in fenced code from starting or ending the section.
func acceptanceCriteria(body string) string {
	lines := strings.Split(body, "\n")
	start, level := 0, 0
	var fence string
	for i, line := range lines {
		line = strings.TrimRight(line, " \t\r")
		if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			continue
		}
		line = strings.TrimLeft(line, " ")
		if fence != "" {
			if strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fence = line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
			continue
		}
		text := strings.TrimLeft(line, "#")
		depth := len(line) - len(text)
		if depth == 0 || depth > 6 || (text != "" && text[0] != ' ' && text[0] != '\t') {
			continue
		}
		if level != 0 {
			if depth <= level {
				return strings.TrimSpace(strings.Join(lines[start:i], "\n"))
			}
			continue
		}
		if strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(text), ":"), "acceptance criteria") {
			start, level = i+1, depth
		}
	}
	if level == 0 {
		return ""
	}
	return strings.TrimSpace(strings.Join(lines[start:], "\n"))
}
