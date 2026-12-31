package github

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
)

var (
	ErrCLINotFound            = errors.New("GitHub CLI (gh) is missing from PATH")
	ErrAuthenticationRequired = errors.New("GitHub authentication failed")
	ErrForbidden              = errors.New("GitHub denied the request")
	ErrNotFoundOrInaccessible = errors.New("not found or inaccessible")
	ErrRateLimited            = errors.New("GitHub rate limit reached")
	ErrServiceUnavailable     = errors.New("GitHub service unavailable")
	ErrRequestFailed          = errors.New("GitHub request failed")
)

// commandError uses documented exit codes before consulting CLI diagnostics.
// Never propagate raw output, which may contain private data.
func commandError(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return ErrCLINotFound
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return fmt.Errorf("%w: could not start gh", ErrRequestFailed)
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
		return fmt.Errorf("%w: check connectivity and gh auth status", ErrRequestFailed)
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
		return fmt.Errorf("%w (HTTP 403), check permissions and rate limits", ErrForbidden)
	case "404":
		return fmt.Errorf("%w (HTTP 404), check owner/name and repository access", ErrNotFoundOrInaccessible)
	case "429":
		return fmt.Errorf("%w (HTTP 429), retry later", ErrRateLimited)
	}
	if status[0] == '5' {
		return fmt.Errorf("%w (HTTP %s)", ErrServiceUnavailable, status)
	}
	return fmt.Errorf("%w (HTTP %s)", ErrRequestFailed, status)
}

func authenticationError() error {
	return fmt.Errorf("%w, run gh auth login --hostname github.com", ErrAuthenticationRequired)
}
