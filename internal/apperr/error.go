// Package apperr defines failures shared across Cypher integrations.
package apperr

import (
	"fmt"

	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

// Error pairs a stable code with a message safe to display to the user.
type Error struct {
	Code    apperrcodes.Code
	Message string
	Cause   error `json:"-"`
}

func New(code apperrcodes.Code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Wrap adds operation context while preserving the original error and code.
// Only wrap errors whose messages are safe to display.
func Wrap(err error, operation string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func (e *Error) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// Unwrap preserves safe causes for errors.Is and errors.As.
func (e *Error) Unwrap() error { return e.Cause }
