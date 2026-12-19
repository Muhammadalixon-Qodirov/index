package httpapi

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// limiter — mijoz bo'yicha token bucket. Soatlik chegara L uchun tezlik L/3600 so'rov/s,
// to'plash hajmi L/20 (kamida 30) — qisqa portlashlarga ruxsat beradi.
type limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	now     func() time.Time
	lastGC  time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
	limit  int
}

func newLimiter() *limiter {
	return &limiter{buckets: map[string]*bucket{}, now: time.Now}
}

func burst(limit int) float64 {
	return math.Max(30, float64(limit)/20)
}

// allow bitta so'rovni yechadi; qolgan tokenlar va kutish vaqtini qaytaradi.
func (l *limiter) allow(key string, hourly int) (bool, int, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastGC) > 10*time.Minute {
		for k, b := range l.buckets {
			if now.Sub(b.last) > time.Hour {
				delete(l.buckets, k)
			}
		}
		l.lastGC = now
	}
	rate := float64(hourly) / 3600
	b, ok := l.buckets[key]
	if !ok || b.limit != hourly {
		b = &bucket{tokens: burst(hourly), last: now, limit: hourly}
		l.buckets[key] = b
	}
	b.tokens = math.Min(burst(hourly), b.tokens+now.Sub(b.last).Seconds()*rate)
	b.last = now
	if b.tokens < 1 {
		wait := time.Duration((1 - b.tokens) / rate * float64(time.Second))
		return false, 0, wait
	}
	b.tokens--
	return true, int(b.tokens), 0
}

// Ro'yxatdan o'tgan foydalanuvchi sessiyasi uchun soatlik chegara.
const sessionHourlyLimit = 20000

func (s *Server) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.limiter == nil || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" || s.fromOwnWeb(r) {
			next.ServeHTTP(w, r)
			return
		}
		key, limit := "ip:"+s.clientIP(r), s.anonLimit
		if p := principal(r.Context()); p != nil {
			key, limit = "user:"+strconv.FormatInt(p.UserID, 10), sessionHourlyLimit
			if p.Via == "api_key" {
				key, limit = "key:"+strconv.FormatInt(p.KeyID, 10), p.KeyLimit
			}
		}
		ok, remaining, wait := s.limiter.allow(key, limit)
		w.Header().Set("RateLimit-Limit", strconv.Itoa(limit))
		w.Header().Set("RateLimit-Remaining", strconv.Itoa(remaining))
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
			writeProblem(w, r, http.StatusTooManyRequests, "rate-limited",
				"So'rovlar chegarasi oshdi. Retry-After soniyadan keyin qayta urinib ko'ring")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// fromOwnWeb — shu serverdagi sayt sahifa yig'ish uchun yuborgan anonim so'rov: nginx orqali kelgan har bir
// so'rovda X-Forwarded-For bor, bunda esa yo'q. Aks holda barcha tashrif buyuruvchilar bitta chegarani bo'lishardi.
func (s *Server) fromOwnWeb(r *http.Request) bool {
	if !s.trustProxy || principal(r.Context()) != nil || r.Header.Get("X-Forwarded-For") != "" {
		return false
	}
	ip := net.ParseIP(s.clientIP(r))
	return ip != nil && ip.IsLoopback()
}
