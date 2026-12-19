package web

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limits es el cupo de peticiones POST por IP (token bucket). Crear salas
// tiene su propio cupo, mucho mas bajo que el de las acciones de juego.
type Limits struct {
	CreatePerMinute  float64 // salas nuevas por minuto (0 -> 6)
	CreateBurst      int     // rafaga de salas (0 -> 5)
	ActionsPerSecond float64 // resto de POST por segundo (0 -> 10)
	ActionsBurst     int     // rafaga de acciones (0 -> 40)
}

func (l Limits) withDefaults() Limits {
	if l.CreatePerMinute <= 0 {
		l.CreatePerMinute = 6
	}
	if l.CreateBurst <= 0 {
		l.CreateBurst = 5
	}
	if l.ActionsPerSecond <= 0 {
		l.ActionsPerSecond = 10
	}
	if l.ActionsBurst <= 0 {
		l.ActionsBurst = 40
	}
	return l
}

type ipBuckets struct {
	create, actions *rate.Limiter
	seen            time.Time
}

// limiter guarda un par de buckets por IP; los que llevan 10 min sin uso se
// descartan al pasar (no crece sin limite).
type limiter struct {
	lim   Limits
	mu    sync.Mutex
	ips   map[string]*ipBuckets
	sweep time.Time
}

func newLimiter(l Limits) *limiter {
	return &limiter{lim: l, ips: map[string]*ipBuckets{}}
}

const limiterIdle = 10 * time.Minute

// allow consume un token del bucket que toca; si no hay, devuelve cuanto
// esperar.
func (l *limiter) allow(ip string, create bool, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.sweep) > limiterIdle {
		for k, b := range l.ips {
			if now.Sub(b.seen) > limiterIdle {
				delete(l.ips, k)
			}
		}
		l.sweep = now
	}
	b := l.ips[ip]
	if b == nil {
		b = &ipBuckets{
			create:  rate.NewLimiter(rate.Limit(l.lim.CreatePerMinute/60), l.lim.CreateBurst),
			actions: rate.NewLimiter(rate.Limit(l.lim.ActionsPerSecond), l.lim.ActionsBurst),
		}
		l.ips[ip] = b
	}
	b.seen = now
	bucket := b.actions
	if create {
		bucket = b.create
	}
	r := bucket.ReserveN(now, 1)
	if d := r.DelayFrom(now); d > 0 {
		r.CancelAt(now)
		return false, d
	}
	return true, 0
}

// clientIP es la IP del cliente: RemoteAddr, o con TrustProxy la primera de
// X-Forwarded-For (o X-Real-IP).
func (s *Server) clientIP(r *http.Request) string {
	if s.opts.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			if ip := strings.TrimSpace(first); ip != "" {
				return ip
			}
		}
		if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimit aplica el cupo a los POST. Pasado el cupo responde 429 con
// Retry-After; a htmx, ademas, el aviso en #flash.
func (s *Server) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		ok, wait := s.limits.allow(s.clientIP(r), r.URL.Path == "/rooms", time.Now())
		if ok {
			next.ServeHTTP(w, r)
			return
		}
		s.metrics.rateLimited.Inc()
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		if isHTMX(r) {
			s.flash(w, r, http.StatusTooManyRequests, msgTooFast)
			return
		}
		http.Error(w, msgTooFast, http.StatusTooManyRequests)
	})
}
