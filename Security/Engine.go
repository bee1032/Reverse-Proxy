package engine

import (
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type Client struct {
	Limiter  *rate.Limiter
	LastSeen time.Time
}

type RateLimiter struct {
	mu      sync.Mutex
	clients map[string]*Client

	RPS   rate.Limit
	Burst int
}

func NewRateLimiter(rps rate.Limit, burst int) *RateLimiter {
	return &RateLimiter{
		clients: make(map[string]*Client),
		RPS:     rps,
		Burst:   burst,
	}
}

func (rl *RateLimiter) getLimiter(ip string) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	client, exists := rl.clients[ip]

	if !exists {
		limiter := rate.NewLimiter(rl.RPS, rl.Burst)

		rl.clients[ip] = &Client{
			Limiter:  limiter,
			LastSeen: time.Now(),
		}

		return limiter
	}

	client.LastSeen = time.Now()

	return client.Limiter
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}

		limiter := rl.getLimiter(host)

		if !limiter.Allow() {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (rl *RateLimiter) Cleanup(interval time.Duration, expiration time.Duration) {
	ticker := time.NewTicker(interval)

	go func() {
		defer ticker.Stop()

		for range ticker.C {
			rl.mu.Lock()

			for ip, client := range rl.clients {
				if time.Since(client.LastSeen) > expiration {
					delete(rl.clients, ip)
				}
			}

			rl.mu.Unlock()
		}
	}()
}
