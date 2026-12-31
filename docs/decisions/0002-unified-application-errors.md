# ADR-0002 — Unified application errors

**Status** — Proposed

## Context

The watcher needs to handle the same failure across providers. Checking GitHub-specific sentinel errors would couple it to one implementation. Matching diagnostic text would make its behavior depend on wording.

## Decision

Use [apperr.Error](../../internal/apperr/error.go) at integration boundaries. Its code identifies the failure across providers. Its message gives people context. Only attach a cause when exposing it through Go's error chain is safe. Preserve context cancellation and deadlines as standard Go errors.

Use stable string values for [codes](../../internal/apperr/apperrcodes/codes.go). Reuse a code when callers should take the same action. Add a new code when an existing one would lead to a wrong decision.

## Consequences

Callers can use `errors.As` to find an application error through wrapped operation context. Changing a message leaves the error code intact. Changing a published code requires a compatibility review.

Only rate limiting and service unavailability default to retryable. Unknown codes default to false. A 403 alone cannot establish rate limiting, so the GitHub adapter reports access denied and explains both possibilities. No error triggers a retry by itself.
