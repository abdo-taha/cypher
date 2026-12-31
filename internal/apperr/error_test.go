package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestWrappedError(t *testing.T) {
	cause := errors.New("internal detail")
	failure := &Error{Code: RateLimited, Message: "try later", Cause: cause}
	err := fmt.Errorf("read issues: %w", failure)
	var appErr *Error
	if !errors.As(err, &appErr) || appErr.Code != RateLimited || !errors.Is(err, cause) {
		t.Fatal("lost code or cause")
	}
	if !appErr.Retryable() {
		t.Fatal("wrapped rate limit should permit retry")
	}
	if got := err.Error(); got != "read issues: [RATE_LIMITED] try later" {
		t.Fatal(got)
	}
	data, err := json.Marshal(failure)
	if err != nil || strings.Contains(string(data), cause.Error()) {
		t.Fatalf("unexpected error payload %s: %v", data, err)
	}
}

func TestRetryDefaults(t *testing.T) {
	for _, c := range []Code{RateLimited, ServiceUnavailable} {
		if !New(c, "temporary failure").Retryable() {
			t.Errorf("%s should permit retry", c)
		}
	}
	for _, c := range []Code{AuthenticationRequired, AccessDenied, ResourceUnavailable, InvalidConfiguration, DependencyMissing, InvalidResponse, RequestFailed, "UNKNOWN", ""} {
		if New(c, "failure").Retryable() {
			t.Errorf("%s should require an explicit retry decision", c)
		}
	}
}

func TestNew(t *testing.T) {
	err := New(InvalidResponse, "invalid payload")
	if err.Code != InvalidResponse || err.Message != "invalid payload" || errors.Unwrap(err) != nil {
		t.Fatal(err)
	}
}
