package github

import (
	"errors"
	"strings"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

func TestClassifyFailure(t *testing.T) {
	tests := []struct {
		name, stderr string
		want         apperrcodes.Code
	}{
		{"credentials", "gh: Bad credentials (HTTP 401)", apperrcodes.AuthenticationRequired},
		{"permissions or rate limit", "gh: HTTP 403", apperrcodes.AccessDenied},
		{"hidden or missing", "gh: Not Found (HTTP 404)\nCheck your permissions.", apperrcodes.ResourceUnavailable},
		{"plain status", "gh: HTTP 404\r\n", apperrcodes.ResourceUnavailable},
		{"rate limit", "gh: Too Many Requests (HTTP 429)", apperrcodes.RateLimited},
		{"server failure", "gh: HTTP 503", apperrcodes.ServiceUnavailable},
		{"other client failure", "gh: HTTP 422", apperrcodes.RequestFailed},
		{"connection failure", "error connecting to api.github.com", apperrcodes.RequestFailed},
		{"incidental text", "warning: try gh auth login (HTTP 401)", apperrcodes.RequestFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := classifyFailure("secret\n" + tt.stderr)
			var appErr *apperr.Error
			if !errors.As(err, &appErr) || appErr.Code != tt.want || strings.Contains(err.Error(), "secret") {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}
