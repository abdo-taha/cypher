package apperr

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

func TestWrappedError(t *testing.T) {
	cause := errors.New("internal detail")
	failure := &Error{Code: apperrcodes.RateLimited, Message: "try later", Cause: cause}
	err := Wrap(failure, "read issues")
	var appErr *Error
	if !errors.As(err, &appErr) || appErr.Code != apperrcodes.RateLimited || !errors.Is(err, cause) {
		t.Fatal("lost code or cause")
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

func TestWrap(t *testing.T) {
	if Wrap(nil, "scan") != nil {
		t.Fatal("wrapped nil")
	}
	for _, err := range []error{context.Canceled, context.DeadlineExceeded} {
		if !errors.Is(Wrap(err, "scan"), err) {
			t.Fatalf("lost %v", err)
		}
	}
}
