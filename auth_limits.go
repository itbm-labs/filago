package filago

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.laravel.com/rate"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/wire"
)

// attemptLimit is one limit on the attempts for a form.
type attemptLimit struct {
	key       string
	perMinute int
}

// authLimits limits the attempts of one IP address for account, and the attempts of all IP
// addresses for account together.
func (p *Panel) authLimits(r *web.Request, flow, account string, perIP, perAccount int) []attemptLimit {
	return []attemptLimit{
		{key: p.attemptKey(flow, account, r.IP()), perMinute: perIP},
		{key: p.attemptKey(flow+"_acct", account, ""), perMinute: perAccount},
	}
}

func (p *Panel) attemptKey(flow, account, ip string) string {
	return fmt.Sprintf("filago:auth:%s:%s:%s|%s", p.id, flow, strings.ToLower(strings.TrimSpace(account)), ip)
}

// tooManyAttempts returns an error when one of the limits is used up. It uses the limiter in
// memory when the rate store fails, so that a store failure never removes the limit.
func (p *Panel) tooManyAttempts(ctx context.Context, limits []attemptLimit) *rate.TooManyAttemptsError {
	for _, l := range limits {
		var tooMany *rate.TooManyAttemptsError
		stored := withRateStore(func() error {
			_, err := rate.Check(ctx, l.key, rate.PerMinute(l.perMinute))
			if errors.As(err, &tooMany) {
				return nil
			}
			return err
		})
		if !stored {
			tooMany = p.memoryLimiter.check(l)
		}
		if tooMany != nil {
			return tooMany
		}
	}
	return nil
}

func (p *Panel) hitAttempts(ctx context.Context, limits []attemptLimit) {
	for _, l := range limits {
		if !withRateStore(func() error { return rate.Hit(ctx, l.key, rate.PerMinute(l.perMinute)) }) {
			p.memoryLimiter.hit(l.key)
		}
	}
}

func (p *Panel) clearAttempts(ctx context.Context, limits []attemptLimit) {
	for _, l := range limits {
		if !withRateStore(func() error { return rate.Clear(ctx, l.key) }) {
			p.memoryLimiter.clear(l.key)
		}
	}
}

// withRateStore runs fn, which uses go.laravel.com/rate. It reports false when fn fails, or
// when the context has no rate store, because that package panics then.
func withRateStore(fn func() error) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return fn() == nil
}

// memoryRateLimiter counts the attempts of the last minute in this process.
type memoryRateLimiter struct {
	mu      sync.Mutex
	entries map[string]attemptCount
	// sweepAt is the number of entries at which the next new key first removes old entries.
	sweepAt int
}

const memoryRateLimiterSweepSize = 1024

type attemptCount struct {
	count   int
	resetAt time.Time
}

func newMemoryRateLimiter() *memoryRateLimiter {
	return &memoryRateLimiter{entries: make(map[string]attemptCount), sweepAt: memoryRateLimiterSweepSize}
}

func (m *memoryRateLimiter) check(l attemptLimit) *rate.TooManyAttemptsError {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := m.entries[l.key]
	wait := time.Until(entry.resetAt)
	if wait <= 0 || entry.count < l.perMinute {
		return nil
	}
	return &rate.TooManyAttemptsError{Limit: l.perMinute, RetryAfter: wait}
}

func (m *memoryRateLimiter) hit(key string) {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[key]
	if ok && now.Before(entry.resetAt) {
		entry.count++
		m.entries[key] = entry
		return
	}
	if len(m.entries) >= m.sweepAt {
		maps.DeleteFunc(m.entries, func(_ string, entry attemptCount) bool { return !now.Before(entry.resetAt) })
		m.sweepAt = max(memoryRateLimiterSweepSize, 2*len(m.entries))
	}
	m.entries[key] = attemptCount{count: 1, resetAt: now.Add(time.Minute)}
}

func (m *memoryRateLimiter) clear(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, key)
}

// throttled returns a 429 JSON response that shows the wait time at field.
func (p *Panel) throttled(tooMany *rate.TooManyAttemptsError, field string) *web.Response {
	message := p.throttleMessage(tooMany)
	return web.JSON(map[string]any{
		"wire_version": wire.Version,
		"error":        message,
		"errors":       map[string][]string{field: {message}},
	}).WithStatus(http.StatusTooManyRequests)
}

func (p *Panel) throttleMessage(tooMany *rate.TooManyAttemptsError) string {
	return p.message("auth.throttled", map[string]any{"seconds": int(tooMany.RetryAfter.Seconds()) + 1})
}

// throttledForm returns the throttled response for a form that a browser can also submit
// without JavaScript.
func (p *Panel) throttledForm(r *web.Request, tooMany *rate.TooManyAttemptsError, field, email string) *web.Response {
	if wantsPlainJSON(r) {
		return p.throttled(tooMany, field)
	}
	return p.authFailure(r, map[string][]string{field: {p.throttleMessage(tooMany)}}, email)
}
