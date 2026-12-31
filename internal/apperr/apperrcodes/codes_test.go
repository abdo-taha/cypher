package apperrcodes

import "testing"

func TestRetryDefaults(t *testing.T) {
	for _, c := range []Code{RateLimited, ServiceUnavailable} {
		if !c.Retryable() {
			t.Errorf("%s should permit retry", c)
		}
	}
	for _, c := range []Code{AuthenticationRequired, AccessDenied, ResourceUnavailable, InvalidConfiguration, DependencyMissing, InvalidResponse, RequestFailed, "UNKNOWN", ""} {
		if c.Retryable() {
			t.Errorf("%s should require an explicit retry decision", c)
		}
	}
}
