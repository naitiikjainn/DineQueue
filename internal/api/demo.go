package api

import (
	"context"
	"net/http"

	"sync"
	"time"

	"github.com/naitiikjainn/DineQueue/internal/queue"
)

type roomKey struct{}

func (h handler) room(r *http.Request) *queue.Store {
	if s, ok := r.Context().Value(roomKey{}).(*queue.Store); ok {
		return s
	}
	return h.store
}

// Fixed windows cap memory as well as work. The shared budget also covers
// visitors who discard their cookie or submit a different value each time.
type budget struct {
	mu      sync.Mutex
	until   time.Time
	total   int
	clients map[string]int
}

func (b *budget) allow(token string, now time.Time) (allowed, cleanup bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !now.Before(b.until) {
		b.until = now.Add(time.Minute)
		b.clients = make(map[string]int)
		b.total = 0
		cleanup = true
	}
	if b.total >= 600 || b.clients[token] >= 90 {
		return false, false
	}
	b.total++
	b.clients[token]++
	return true, cleanup
}

// NewDemo never routes API calls to the shared local room.
func NewDemo(store *queue.Store, secure bool) http.Handler {
	name := "dinequeue"
	if secure {
		name = "__Host-dinequeue"
	}
	limits := new(budget)
	next := routes(store, true)
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		switch r.URL.Path {
		case "/", "/style.css", "/host.js", "/healthz", "/favicon.ico":
			next.ServeHTTP(w, r)
			return
		}

		var token string
		if c, err := r.Cookie(name); err == nil && len(c.Value) <= 64 {
			token = c.Value
		}
		allowed, purge := limits.allow(token, time.Now())
		if !allowed {
			w.Header().Set("Retry-After", "60")
			problem(w, 429, "Too many requests. Try again in a minute.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if purge {
			if err := store.Purge(ctx); err != nil {
				fail(w, err)
				return
			}
		}
		room, key, expires, err := store.Demo(ctx, token)
		if err != nil {
			fail(w, err)
			return
		}
		if token != key {
			http.SetCookie(w, &http.Cookie{Name: name, Value: key, Path: "/", HttpOnly: true, Secure: secure,
				SameSite: http.SameSiteStrictMode, MaxAge: int(queue.DemoLifetime.Seconds())})
		}
		w.Header().Set("X-Demo-Expires", expires.UTC().Format(time.RFC3339))
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, roomKey{}, room)))
	}))
}

func (h handler) reset(w http.ResponseWriter, r *http.Request) {
	sample := r.Pattern == "POST /api/demo/sample"
	if err := h.room(r).Reset(r.Context(), sample); err != nil {
		fail(w, err)
		return
	}
	h.board(w, r)
}
