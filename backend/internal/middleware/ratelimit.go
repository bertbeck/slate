package middleware

import (
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"slate/internal/common"
)

// RateLimiter is a tiny in-memory fixed-window limiter (per process).
type RateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	limit   int
	window  time.Duration
	name    string
}

type bucket struct {
	count    int
	resetsAt time.Time
}

// NewRateLimiter builds a limiter allowing `limit` requests per `window`.
func NewRateLimiter(name string, limit int, window time.Duration) *RateLimiter {
	rl := &RateLimiter{buckets: make(map[string]*bucket), limit: limit, window: window, name: name}
	go rl.reap()
	return rl
}

// Middleware enforces the limit, keyed by user id when signed in, otherwise by
// device id, otherwise by client IP.
func (rl *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := rl.key(c)
		if ok, retryIn := rl.allow(key); !ok {
			c.Writer.Header().Set("Retry-After", retryAfter(retryIn))
			common.Fail(c, common.ErrRateLimited("too many requests — try again in %s", humanize(retryIn)))
			return
		}
		c.Next()
	}
}

// IPMiddleware limits strictly by client IP (public endpoints).
func (rl *RateLimiter) IPMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if ok, retryIn := rl.allow(rl.name + "|ip|" + c.ClientIP()); !ok {
			c.Writer.Header().Set("Retry-After", retryAfter(retryIn))
			common.Fail(c, common.ErrRateLimited("too many requests — try again in %s", humanize(retryIn)))
			return
		}
		c.Next()
	}
}

func (rl *RateLimiter) key(c *gin.Context) string {
	if id := common.UserIDFrom(c); id != uuid.Nil {
		return rl.name + "|u|" + id.String()
	}
	if d := c.GetString(common.DeviceIDKey); d != "" {
		return rl.name + "|d|" + d
	}
	return rl.name + "|ip|" + c.ClientIP()
}

func (rl *RateLimiter) allow(key string) (bool, time.Duration) {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()
	b, ok := rl.buckets[key]
	if !ok || now.After(b.resetsAt) {
		rl.buckets[key] = &bucket{count: 1, resetsAt: now.Add(rl.window)}
		return true, 0
	}
	if b.count >= rl.limit {
		return false, time.Until(b.resetsAt)
	}
	b.count++
	return true, 0
}

func (rl *RateLimiter) reap() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		rl.mu.Lock()
		for k, b := range rl.buckets {
			if now.After(b.resetsAt) {
				delete(rl.buckets, k)
			}
		}
		rl.mu.Unlock()
	}
}

func humanize(d time.Duration) string {
	if d < time.Second {
		return "a moment"
	}
	if d < time.Minute {
		return d.Round(time.Second).String()
	}
	return d.Round(time.Minute).String()
}

func retryAfter(d time.Duration) string {
	secs := int(d.Seconds() + 0.999)
	if secs < 1 {
		secs = 1
	}
	return strconv.Itoa(secs)
}
