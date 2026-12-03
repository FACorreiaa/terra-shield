package agent

import (
	"net/netip"
	"sync"
	"time"
)

// limiter bounds Ask per client IP (ADR 40): one turn at a time, and so
// many an hour and a day, so a few clients cannot spend the day's budget.
// It is in memory: one API pod today; with more, each pod counts its own.
type limiter struct {
	mu      sync.Mutex
	perHour int
	perDay  int
	now     func() time.Time
	clients map[string]*client
	sweptAt time.Time
}

type client struct {
	inFlight  bool
	hourStart time.Time
	hour      int
	dayStart  time.Time
	day       int
}

func newLimiter(perHour, perDay int) *limiter {
	return &limiter{perHour: perHour, perDay: perDay, now: time.Now, clients: map[string]*client{}}
}

// clientKey is what the limits count by: the address, or for IPv6 its /64,
// which one client holds whole.
func clientKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Unmap().Is4() {
		return ip
	}
	p, err := a.WithZone("").Prefix(64)
	if err != nil {
		return ip
	}
	return p.String()
}

// verdict is why a turn may not start, and when to retry.
type verdict int

const (
	allowed verdict = iota
	busy            // a turn from this client is running
	hourly
	daily
)

// take starts a turn for ip, or says why not and how long to wait.
func (l *limiter) take(ip string) (verdict, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	c := l.clients[ip]
	if c == nil {
		c = &client{hourStart: now, dayStart: now}
		l.clients[ip] = c
	}
	if now.Sub(c.hourStart) >= time.Hour {
		c.hourStart, c.hour = now, 0
	}
	if now.Sub(c.dayStart) >= 24*time.Hour {
		c.dayStart, c.day = now, 0
	}
	switch {
	case c.inFlight:
		return busy, 5 * time.Second
	case l.perDay > 0 && c.day >= l.perDay:
		return daily, c.dayStart.Add(24 * time.Hour).Sub(now)
	case l.perHour > 0 && c.hour >= l.perHour:
		return hourly, c.hourStart.Add(time.Hour).Sub(now)
	}
	c.inFlight = true
	c.hour++
	c.day++
	return allowed, 0
}

// done ends ip's turn.
func (l *limiter) done(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c := l.clients[ip]; c != nil {
		c.inFlight = false
	}
}

// refund gives back a turn that never started (refused before streaming).
func (l *limiter) refund(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c := l.clients[ip]; c != nil {
		c.inFlight = false
		c.hour = max(0, c.hour-1)
		c.day = max(0, c.day-1)
	}
}

// sweep drops clients idle a full day, at most once an hour.
func (l *limiter) sweep(now time.Time) {
	if now.Sub(l.sweptAt) < time.Hour {
		return
	}
	l.sweptAt = now
	for ip, c := range l.clients {
		if !c.inFlight && now.Sub(c.dayStart) >= 24*time.Hour {
			delete(l.clients, ip)
		}
	}
}
