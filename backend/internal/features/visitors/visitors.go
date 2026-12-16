// Package visitors counts the browsers that use the web app, once each per
// UTC day, and serves the count to facorreia.com/apps at GET
// /internal/metrics (ADR 42). Shield has no accounts, so a visitor is a
// browser on a day: a request from an allowed web origin is marked with an
// HMAC of its network address and user agent under that day's random salt.
// Neither the address nor the user agent is stored or logged; the salt and
// the marks are deleted once their day is over (internal/retention), and
// only the day's total remains.
package visitors

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"shield/internal/httpx"
	"shield/internal/server"
)

// Store keeps the salts, the marks and the daily totals.
type Store interface {
	// Salt returns day's salt, storing fresh when the day has none yet.
	Salt(ctx context.Context, day time.Time, fresh []byte) ([]byte, error)
	// Mark records a mark for day and reports whether it was new.
	Mark(ctx context.Context, day time.Time, mark []byte) (bool, error)
	// Visits sums the daily totals from since's day on.
	Visits(ctx context.Context, since time.Time) (int64, error)
}

const (
	// Window is what /internal/metrics sums: the last 30 days, today included.
	Window = 30
	// markSize is the bytes of the HMAC a mark keeps: enough that two
	// browsers never share one in a day's few thousand.
	markSize = 16
	// saltSize is the random salt's size.
	saltSize = 32
	// recordTimeout bounds the store calls one counted request makes.
	recordTimeout = 2 * time.Second
	// retryAfter is how long the counter stops asking a failing store for
	// the day's salt, so an outage costs requests nothing.
	retryAfter = time.Minute
	// seenCap bounds the marks remembered in memory; past it the store
	// still counts each browser once, at one more query per request.
	seenCap = 100_000
)

// Counter marks the visitors. It is safe for concurrent use.
type Counter struct {
	store   Store
	origins map[string]bool
	logger  *slog.Logger
	now     func() time.Time

	mu      sync.Mutex
	day     time.Time
	salt    []byte
	seen    map[string]struct{}
	retryAt time.Time
}

// NewCounter counts the requests sent from origins (the web app's
// addresses, ALLOWED_ORIGINS). Requests with no Origin, such as the Apple
// app's, MCP clients', probes' and scripts', are not counted.
func NewCounter(store Store, origins []string, logger *slog.Logger) *Counter {
	allowed := make(map[string]bool, len(origins))
	for _, o := range origins {
		allowed[o] = true
	}
	return &Counter{store: store, origins: allowed, logger: logger, now: time.Now}
}

// Middleware counts each request from an allowed origin after it is
// answered. Counting never fails or delays the answer it follows.
func (c *Counter) Middleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ec *echo.Context) error {
			err := next(ec)
			r := ec.Request()
			if r.Method != http.MethodOptions && c.origins[r.Header.Get("Origin")] {
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), recordTimeout)
				c.record(ctx, ec.RealIP(), r.UserAgent())
				cancel()
			}
			return err
		}
	}
}

func (c *Counter) record(ctx context.Context, addr, agent string) {
	day := c.now().UTC().Truncate(24 * time.Hour)
	salt, ok := c.saltFor(ctx, day)
	if !ok {
		return
	}
	mac := hmac.New(sha256.New, salt)
	_, _ = mac.Write([]byte(addr))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(agent))
	mark := mac.Sum(nil)[:markSize]

	c.mu.Lock()
	_, seen := c.seen[string(mark)]
	c.mu.Unlock()
	if seen {
		return
	}
	if _, err := c.store.Mark(ctx, day, mark); err != nil {
		c.logger.Warn("visitor count: mark", "err", err)
		return
	}
	c.mu.Lock()
	if c.day.Equal(day) && len(c.seen) < seenCap {
		c.seen[string(mark)] = struct{}{}
	}
	c.mu.Unlock()
}

// saltFor returns day's salt, loading it once a day. A failed load is not
// retried for retryAfter.
func (c *Counter) saltFor(ctx context.Context, day time.Time) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.salt != nil && c.day.Equal(day) {
		return c.salt, true
	}
	if c.now().Before(c.retryAt) {
		return nil, false
	}
	fresh := make([]byte, saltSize)
	_, _ = rand.Read(fresh)
	salt, err := c.store.Salt(ctx, day, fresh)
	if err != nil {
		c.retryAt = c.now().Add(retryAfter)
		c.logger.Warn("visitor count: salt", "err", err)
		return nil, false
	}
	c.day, c.salt, c.seen = day, salt, map[string]struct{}{}
	return salt, true
}

// Visits is the count /internal/metrics serves: visitors over the last
// Window days, a browser counted once a day.
func (c *Counter) Visits(ctx context.Context) (int64, error) {
	today := c.now().UTC().Truncate(24 * time.Hour)
	return c.store.Visits(ctx, today.AddDate(0, 0, -(Window-1)))
}

// Visits is what the feature reads.
type Visits interface {
	Visits(ctx context.Context) (int64, error)
}

// Feature serves GET /internal/metrics, facorreia.com/apps' contract:
// Authorization: Bearer METRICS_SECRET, answered {"users": N}. With no
// secret the route does not exist.
type Feature struct {
	visits Visits
	secret string
}

// New builds the feature. A nil visits or an empty secret mounts nothing.
func New(visits Visits, secret string) *Feature {
	return &Feature{visits: visits, secret: secret}
}

// Name implements server.Feature.
func (*Feature) Name() string { return "visitors" }

// Register implements server.Feature. The route is outside /v1: it is not
// part of the public API, and the board must never be rate-limited.
func (f *Feature) Register(r *server.Routes) error {
	if f.visits == nil || f.secret == "" {
		return nil
	}
	r.Root.GET("/internal/metrics", f.metrics)
	return nil
}

func (f *Feature) metrics(c *echo.Context) error {
	got := []byte(c.Request().Header.Get("Authorization"))
	if subtle.ConstantTimeCompare(got, []byte("Bearer "+f.secret)) != 1 {
		return httpx.Abort(http.StatusUnauthorized, "unauthorized")
	}
	n, err := f.visits.Visits(c.Request().Context())
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return httpx.OK(c, struct {
		Users int64 `json:"users"`
	}{n})
}
