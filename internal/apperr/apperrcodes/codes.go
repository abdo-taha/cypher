// Package apperrcodes defines application error codes and their retry defaults.
package apperrcodes

// Code is a stable, provider-independent identifier for a failure.
type Code string

const (
	AuthenticationRequired Code = "AUTHENTICATION_REQUIRED"
	AccessDenied           Code = "ACCESS_DENIED"
	ResourceUnavailable    Code = "RESOURCE_UNAVAILABLE"
	RateLimited            Code = "RATE_LIMITED"
	ServiceUnavailable     Code = "SERVICE_UNAVAILABLE"
	InvalidConfiguration   Code = "INVALID_CONFIGURATION"
	DependencyMissing      Code = "DEPENDENCY_MISSING"
	InvalidResponse        Code = "INVALID_RESPONSE"
	RequestFailed          Code = "REQUEST_FAILED"
)

// Retryable reports whether another attempt may succeed without intervention.
// Callers must still decide whether the operation is safe to repeat.
func (c Code) Retryable() bool {
	return c == RateLimited || c == ServiceUnavailable
}
