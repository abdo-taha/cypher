package github

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

// commandError uses documented exit codes before consulting CLI diagnostics.
// Never propagate raw output, which may contain private data.
func commandError(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return apperr.New(apperrcodes.DependencyMissing, "GitHub CLI (gh) is missing from PATH")
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return apperr.New(apperrcodes.RequestFailed, "could not start gh")
	}
	switch exit.ExitCode() {
	case 2:
		return context.Canceled
	case 4:
		return authenticationError()
	default:
		return classifyFailure(string(exit.Stderr))
	}
}

// gh api prints either "gh: HTTP 404" or "gh: Not Found (HTTP 404)".
// Match complete diagnostic lines so unrelated HTTP text is ignored.
var statusLine = regexp.MustCompile(`(?m)^gh: (?:HTTP ([45][0-9]{2})|.*\(HTTP ([45][0-9]{2})\))\r?$`)

func classifyFailure(stderr string) error {
	match := statusLine.FindStringSubmatch(stderr)
	if match == nil {
		return apperr.New(apperrcodes.RequestFailed, "GitHub request failed, check connectivity and gh auth status")
	}
	// The two formats capture the status in different groups.
	status := match[1]
	if status == "" {
		status = match[2]
	}
	return httpError(status)
}

func httpError(status string) error {
	switch status {
	case "401":
		return authenticationError()
	case "403":
		return apperr.New(apperrcodes.AccessDenied, "GitHub denied the request (HTTP 403), check permissions and rate limits")
	case "404":
		return apperr.New(apperrcodes.ResourceUnavailable, "not found or inaccessible (HTTP 404), check owner/name and repository access")
	case "429":
		return apperr.New(apperrcodes.RateLimited, "GitHub rate limit reached (HTTP 429), retry later")
	}
	if status[0] == '5' {
		return apperr.New(apperrcodes.ServiceUnavailable, fmt.Sprintf("GitHub service unavailable (HTTP %s)", status))
	}
	return apperr.New(apperrcodes.RequestFailed, fmt.Sprintf("GitHub request failed (HTTP %s)", status))
}
func authenticationError() error {
	return apperr.New(apperrcodes.AuthenticationRequired, "GitHub authentication failed, run gh auth login --hostname github.com")
}
