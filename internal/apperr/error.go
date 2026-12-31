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

func (e *Error) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// Retryable reports the default retry policy for this error's code.
func (e *Error) Retryable() bool {
	return e.Code.Retryable()
}

// Unwrap preserves safe causes for errors.Is and errors.As.
func (e *Error) Unwrap() error { return e.Cause }
