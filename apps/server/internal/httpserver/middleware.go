package httpserver

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"simo/server/internal/apperr"
)

const maxBodyBytes = 1 << 20

// Observe assigns a request id and logs one line per request. Bodies, query strings
// and amounts are never logged.
func Observe(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		id := uuid.NewString()
		c.Set(requestIDKey, id)
		c.Header("X-Request-ID", id)
		c.Next()
		attributes := []any{
			"request_id", id, "method", c.Request.Method, "route", c.FullPath(),
			"status", c.Writer.Status(), "duration_ms", time.Since(started).Milliseconds(),
		}
		if value, ok := c.Get(actorKey); ok {
			attributes = append(attributes, "user_id", value.(interface{ ID() string }).ID())
		}
		if failure, ok := c.Get(errorKey); ok {
			logger.Error("request failed", append(attributes, "error", failure)...)
			return
		}
		logger.Info("request", attributes...)
	}
}

// Recover turns a panic into a 500 so that one request cannot stop the server.
func Recover(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if value := recover(); value != nil {
				logger.Error("request panicked", "panic", value, "stack", string(debug.Stack()))
				Fail(c, fmt.Errorf("panic: %v", value))
			}
		}()
		c.Next()
	}
}

// Harden sets security headers and limits the body size. Routes listed in larger
// (keyed by "METHOD /full/path") use their custom limit instead of maxBodyBytes.
func Harden(larger map[string]int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cache-Control", "no-store")
		limit := int64(maxBodyBytes)
		if custom, ok := larger[c.Request.Method+" "+c.FullPath()]; ok && custom > 0 {
			limit = custom
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}

// Timeout cancels ordinary requests that take too long. Streams must not use it.
func Timeout(limit time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), limit)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// Limiter is an in-memory token bucket per key.
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    float64
	burst   float64
	now     func() time.Time
	swept   time.Time
}

type bucket struct {
	tokens float64
	seen   time.Time
}

// NewLimiter allows perMinute events per key, with bursts up to the same number.
func NewLimiter(perMinute int) *Limiter {
	return &Limiter{buckets: map[string]*bucket{}, rate: float64(perMinute) / 60, burst: float64(perMinute), now: time.Now}
}

// Allow takes one token. When none is left it returns how long to wait.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.swept) > time.Minute {
		// A bucket idle for a minute is full again, so forgetting it changes nothing.
		for name, entry := range l.buckets {
			if now.Sub(entry.seen) > time.Minute {
				delete(l.buckets, name)
			}
		}
		l.swept = now
	}
	entry := l.buckets[key]
	if entry == nil {
		entry = &bucket{tokens: l.burst, seen: now}
		l.buckets[key] = entry
	}
	entry.tokens = min(l.burst, entry.tokens+now.Sub(entry.seen).Seconds()*l.rate)
	entry.seen = now
	if entry.tokens < 1 {
		return false, time.Duration((1 - entry.tokens) / l.rate * float64(time.Second))
	}
	entry.tokens--
	return true, 0
}

// Limit rejects requests above the limiter's rate. key picks what is counted.
func Limit(limiter *Limiter, key func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if allowed, wait := limiter.Allow(key(c)); !allowed {
			c.Header("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			Fail(c, apperr.New(apperr.RateLimited, "Too many requests."))
			return
		}
		c.Next()
	}
}

// ByUser counts requests per authenticated user.
func ByUser(c *gin.Context) string { return Actor(c).UserID.String() }

// ByIP counts requests per client address.
func ByIP(c *gin.Context) string { return c.ClientIP() }
