package auth

import (
	"context"
	"errors"
	"time"
)

// ErrInteractiveLoginRequired is returned when the browser-based OAuth flow
// would be needed but non-interactive mode is enabled (--non-interactive /
// GLASP_NON_INTERACTIVE). Callers can match it with errors.Is to tell
// "the user must log in" apart from other failures.
var ErrInteractiveLoginRequired = errors.New("interactive login required but non-interactive mode is enabled")

// ErrLoginTimeout is returned when the browser-based OAuth flow does not
// receive the callback within loginTimeout.
var ErrLoginTimeout = errors.New("timed out waiting for browser authentication")

// DefaultLoginTimeout bounds how long the interactive flow waits for the
// OAuth callback, so an abandoned browser tab or an unattended run (CI, cron)
// fails instead of blocking forever. Override it per invocation with
// WithLoginTimeout (--login-timeout / GLASP_LOGIN_TIMEOUT).
const DefaultLoginTimeout = 5 * time.Minute

// MaxLoginTimeout caps any login timeout override, so a misconfigured value
// cannot keep the callback port open for hours.
const MaxLoginTimeout = 30 * time.Minute

// loginTimeout is the fallback used when the context carries no override.
// It is a variable so tests can shorten it.
var loginTimeout = DefaultLoginTimeout

type loginTimeoutKey struct{}

// WithLoginTimeout returns a context that overrides how long the browser-based
// OAuth flow waits for the callback. A non-positive d keeps the default.
func WithLoginTimeout(ctx context.Context, d time.Duration) context.Context {
	return context.WithValue(ctx, loginTimeoutKey{}, d)
}

// EffectiveLoginTimeout returns how long the browser-based OAuth flow waits
// for the callback under ctx: the WithLoginTimeout override when positive,
// otherwise the default.
func EffectiveLoginTimeout(ctx context.Context) time.Duration {
	if d, ok := ctx.Value(loginTimeoutKey{}).(time.Duration); ok && d > 0 {
		return min(d, MaxLoginTimeout)
	}
	return loginTimeout
}

type nonInteractiveKey struct{}

// WithNonInteractive returns a context that tells the auth package whether
// the browser-based OAuth flow is forbidden. When enabled, any path that would
// start the flow fails fast with ErrInteractiveLoginRequired instead.
func WithNonInteractive(ctx context.Context, enabled bool) context.Context {
	return context.WithValue(ctx, nonInteractiveKey{}, enabled)
}

// IsNonInteractive reports whether ctx forbids the browser-based OAuth flow.
func IsNonInteractive(ctx context.Context) bool {
	enabled, _ := ctx.Value(nonInteractiveKey{}).(bool)
	return enabled
}
