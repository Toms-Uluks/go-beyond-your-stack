package advisor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"
)

// Fallback tries Primary first and falls back to Secondary. It also has an
// on/off switch for the primary, used to demo an outage without breaking the network.
type Fallback struct {
	primary   Advisor // may be nil: no API key configured
	secondary Advisor
	timeout   time.Duration
	log       *slog.Logger
	enabled   atomic.Bool
}

// NewFallback wraps primary and secondary. A nil primary means "always use secondary".
func NewFallback(primary, secondary Advisor, timeout time.Duration, log *slog.Logger) *Fallback {
	f := &Fallback{primary: primary, secondary: secondary, timeout: timeout, log: log}
	f.enabled.Store(primary != nil)
	return f
}

var _ Advisor = (*Fallback)(nil)

// Configured reports whether an LLM is configured at all.
func (f *Fallback) Configured() bool { return f.primary != nil }

// Enabled reports whether the LLM is configured and switched on.
func (f *Fallback) Enabled() bool { return f.primary != nil && f.enabled.Load() }

// SetEnabled switches the LLM on or off. It has no effect without an LLM.
func (f *Fallback) SetEnabled(on bool) { f.enabled.Store(on && f.primary != nil) }

// ResolveGoal implements Advisor.
func (f *Fallback) ResolveGoal(ctx context.Context, req GoalRequest) (GoalAnswer, error) {
	return try(ctx, f, "resolve goal",
		func(ctx context.Context, a Advisor) (GoalAnswer, error) { return a.ResolveGoal(ctx, req) },
		func(a *GoalAnswer, reason string) { a.Meta.FallbackReason = reason })
}

// ExtractSkills implements Advisor.
func (f *Fallback) ExtractSkills(ctx context.Context, req ExtractRequest) (ExtractAnswer, error) {
	return try(ctx, f, "extract skills",
		func(ctx context.Context, a Advisor) (ExtractAnswer, error) { return a.ExtractSkills(ctx, req) },
		func(a *ExtractAnswer, reason string) { a.Meta.FallbackReason = reason })
}

// Argue implements Advisor.
func (f *Fallback) Argue(ctx context.Context, req ArgueRequest) (ArgueAnswer, error) {
	return try(ctx, f, "argue",
		func(ctx context.Context, a Advisor) (ArgueAnswer, error) { return a.Argue(ctx, req) },
		func(a *ArgueAnswer, reason string) { a.Meta.FallbackReason = reason })
}

// try runs call on the primary with a timeout, then on the secondary if needed.
func try[T any](ctx context.Context, f *Fallback, task string,
	call func(context.Context, Advisor) (T, error), mark func(*T, string)) (T, error) {

	reason := ""
	switch {
	case f.primary == nil:
		reason = "no LLM configured (ANTHROPIC_API_KEY is not set)"
	case !f.enabled.Load():
		reason = "LLM switched off"
	default:
		pctx, cancel := context.WithTimeout(ctx, f.timeout)
		start := time.Now()
		ans, err := call(pctx, f.primary)
		cancel()
		if err == nil {
			f.log.Info("llm answered", "task", task, "took", time.Since(start).Round(time.Millisecond))
			return ans, nil
		}
		if ctx.Err() != nil {
			// The caller gave up (client went away); there is nobody to fall back for.
			var zero T
			return zero, ctx.Err()
		}
		reason = describe(err)
		f.log.Warn("llm failed, using rules", "task", task, "err", err)
	}

	ans, err := call(ctx, f.secondary)
	if err != nil {
		var zero T
		if errors.Is(err, ErrNeedsLLM) {
			return zero, fmt.Errorf("%w (%s)", err, reason)
		}
		return zero, err
	}
	mark(&ans, reason)
	return ans, nil
}

// describe turns an LLM error into a short, user-facing reason.
func describe(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "LLM timed out"
	case errors.Is(err, ErrInvalidOutput):
		return "LLM answer failed validation"
	case errors.Is(err, ErrNoTargets):
		return "LLM could not map the goal"
	default:
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			return fmt.Sprintf("LLM API error (HTTP %d)", apiErr.Status)
		}
		return "LLM unavailable"
	}
}
