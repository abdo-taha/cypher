package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

func TestWrappedError(t *testing.T) {
	cause := errors.New("internal detail")
	failure := &Error{Code: apperrcodes.RateLimited, Message: "try later", Cause: cause}
	err := fmt.Errorf("read issues: %w", failure)
	var appErr *Error
	if !errors.As(err, &appErr) || appErr.Code != apperrcodes.RateLimited || !errors.Is(err, cause) {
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

func TestNew(t *testing.T) {
	err := New(apperrcodes.InvalidResponse, "invalid payload")
	if err.Code != apperrcodes.InvalidResponse || err.Message != "invalid payload" || errors.Unwrap(err) != nil {
		t.Fatal(err)
	}
}
