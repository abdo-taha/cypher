// Package apperrcodes defines application error codes.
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
	StorageFailed          Code = "STORAGE_FAILED"
)
