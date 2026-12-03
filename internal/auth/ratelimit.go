package auth

import (
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

var trustedProxyNets = parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))

func parseTrustedProxies(raw string) []*net.IPNet {
	var nets []*net.IPNet
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, ipNet, err := net.ParseCIDR(entry); err == nil {
				nets = append(nets, ipNet)
			}
		} else if ip := net.ParseIP(entry); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	return nets
}

func isTrustedProxy(ipStr string) bool {
	if len(trustedProxyNets) == 0 {
		return false
	}
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	for _, n := range trustedProxyNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

type ipBucket struct {
	tokens     float64
	lastRefill time.Time
}

// RateLimiter gere limites de requisições por IP utilizando o algoritmo Token Bucket.
type RateLimiter struct {
	mu         sync.Mutex
	rate       float64 // tokens por segundo
	burst      float64 // capacidade máxima
	buckets    map[string]*ipBucket
	cleanupInt time.Duration
	stopCh     chan struct{}
	stopOnce   sync.Once
}

// NewRateLimiter inicializa um novo RateLimiter.
func NewRateLimiter(rate, burst float64) *RateLimiter {
	rl := &RateLimiter{
		rate:       rate,
		burst:      burst,
		buckets:    make(map[string]*ipBucket),
		cleanupInt: 10 * time.Minute,
		stopCh:     make(chan struct{}),
	}

	go rl.cleanupLoop()
	return rl
}

// Stop termina a goroutine de limpeza do RateLimiter.
func (rl *RateLimiter) Stop() {
	rl.stopOnce.Do(func() {
		close(rl.stopCh)
	})
}

func (rl *RateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	b, exists := rl.buckets[ip]
	if !exists {
		rl.buckets[ip] = &ipBucket{
			tokens:     rl.burst - 1,
			lastRefill: now,
		}
		return true
	}

	// Recarrega tokens baseado no tempo decorrido
	elapsed := now.Sub(b.lastRefill).Seconds()
	b.tokens += elapsed * rl.rate
	if b.tokens > rl.burst {
		b.tokens = rl.burst
	}
	b.lastRefill = now

	if b.tokens >= 1 {
		b.tokens--
		return true
	}

	return false
}

func (rl *RateLimiter) cleanupLoop() {
	ticker := time.NewTicker(rl.cleanupInt)
	defer ticker.Stop()

	for {
		select {
		case <-rl.stopCh:
			return
		case <-ticker.C:
			rl.mu.Lock()
			cutoff := time.Now().Add(-15 * time.Minute)
			for ip, b := range rl.buckets {
				if b.lastRefill.Before(cutoff) {
					delete(rl.buckets, ip)
				}
			}
			rl.mu.Unlock()
		}
	}
}

// ExtractIP extrai o IP real do cliente a partir de RemoteAddr, aceitando X-Forwarded-For/X-Real-IP apenas de TRUSTED_PROXIES.
func ExtractIP(r *http.Request) string {
	remoteHost := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		remoteHost = host
	}
	if isTrustedProxy(remoteHost) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if candidate := strings.TrimSpace(parts[0]); net.ParseIP(candidate) != nil {
				return candidate
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(xri) != nil {
			return xri
		}
	}
	return remoteHost
}

// Middleware envolve um http.Handler limitando requisições abusivas.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := ExtractIP(r)
		if !rl.allow(ip) {
			w.Header().Set("Retry-After", "5")
			http.Error(w, `{"error":"demasiadas tentativas, aguarde alguns segundos"}`, http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

