package trade

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// hostLimiter: token bucket com teto estático que só desce — calibração pelos
// headers X-Rate-Limit* + backoff em 429 (ADR-3). O formato dos headers
// (hits:period:restricted) não revela o máximo, então restricted>0/429 é o
// sinal; um parse quebrado é ignorado e o fallback estático governa
// (fail-safe = mais lento, nunca mais rápido). Reforço: nunca acelera sozinho.
type hostLimiter struct {
	mu           sync.Mutex
	rate         float64 // req/s — teto estático inicial
	floor        float64
	burst        float64
	tokens       float64
	last         time.Time
	backoffUntil time.Time
	fails        int
	now          func() time.Time
}

func newHostLimiter(rate, burst float64) *hostLimiter {
	return &hostLimiter{
		rate: rate, floor: rate / 4, burst: burst,
		tokens: burst, last: time.Now(), now: time.Now,
	}
}

func (l *hostLimiter) wait(ctx context.Context) error {
	for {
		l.mu.Lock()
		now := l.now()
		if now.Before(l.backoffUntil) {
			d := l.backoffUntil.Sub(now)
			l.mu.Unlock()
			select {
			case <-time.After(d):
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		}
		elapsed := now.Sub(l.last).Seconds()
		l.last = now
		l.tokens = math.Min(l.burst, l.tokens+elapsed*l.rate)
		if l.tokens >= 1 {
			l.tokens--
			l.mu.Unlock()
			return nil
		}
		wait := (1 - l.tokens) / l.rate
		l.mu.Unlock()
		select {
		case <-time.After(time.Duration(wait * float64(time.Second))):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// observe aplica o resultado: limitado ⇒ backoff exponencial (1..64s, ou o
// reset dos headers se maior) + teto reduzido pela metade (com piso).
// Nunca aumenta a taxa acima do teto estático.
func (l *hostLimiter) observe(reset time.Duration, limited bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if limited {
		l.fails++
		backoff := time.Duration(1<<min(l.fails, 6)) * time.Second
		if reset > backoff {
			backoff = reset
		}
		if until := l.now().Add(backoff); until.After(l.backoffUntil) {
			l.backoffUntil = until
		}
		l.rate = math.Max(l.floor, l.rate/2)
	} else {
		l.fails = 0
	}
}

// observeResponse interpreta os headers documentados na seção Rate Limits,
// distinguindo os dois formatos (verificado ao vivo em 2026-11-27):
//
//	x-rate-limit-ip:        5:10:60,...      policy  = max:window:ban
//	x-rate-limit-ip-state:  1:10:0,...       state   = hits:window:restricted
//
// policy ⇒ calibra o teto para ≤70% do máximo observado (NFR-5); state com
// restricted>0 ⇒ estamos pagando a pena agora ⇒ backoff. Confundir os dois
// (ler o ban da policy como restricted) armou um backoff de 1h — bug corrigido.
// Headers ilegíveis ⇒ ignorados ⇒ fallback estático (ADR-3).
func (l *hostLimiter) observeResponse(resp *http.Response) {
	if resp == nil {
		return
	}
	limited := resp.StatusCode == http.StatusTooManyRequests
	var reset time.Duration
	for key, vals := range resp.Header {
		lk := strings.ToLower(key)
		if !strings.HasPrefix(lk, "x-rate-limit") {
			continue
		}
		isState := strings.Contains(lk, "state")
		for _, v := range vals {
			for _, policy := range strings.Split(v, ",") {
				parts := strings.Split(strings.TrimSpace(policy), ":")
				if len(parts) != 3 {
					continue
				}
				a, err1 := strconv.Atoi(parts[0])
				b, err2 := strconv.Atoi(parts[1])
				c, err3 := strconv.Atoi(parts[2])
				if err1 != nil || err2 != nil || err3 != nil || b <= 0 {
					continue
				}
				if isState {
					if c > 0 { // restricted ativo
						limited = true
						if d := time.Duration(c) * time.Second; d > reset {
							reset = d
						}
					}
				} else if rate := 0.7 * float64(a) / float64(b); rate > 0 {
					l.calibrate(rate)
				}
			}
		}
	}
	if ra := resp.Header.Get("Retry-After"); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil {
			limited = true
			if d := time.Duration(secs) * time.Second; d > reset {
				reset = d
			}
		}
	}
	l.observe(reset, limited)
}

// calibrate reduz (nunca aumenta) o teto estático para ≤70% do limite
// observado na policy — e arrasta o piso junto, para o backoff não
// "reacelerar" acima do calibrado.
func (l *hostLimiter) calibrate(rate float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if rate < l.rate {
		l.rate = rate
	}
	if l.rate/4 < l.floor {
		l.floor = l.rate / 4
	}
}
