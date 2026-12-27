// Package httpx reúne helpers HTTP genéricos (JSON, middlewares, chave de API, rate limit).
package httpx

import (
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

type Middleware func(http.Handler) http.Handler

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func Erro(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, map[string]string{"erro": msg})
}

func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

func Recover() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					slog.Error("panic", "erro", rec, "stack", string(debug.Stack()))
					Erro(w, http.StatusInternalServerError, "erro interno")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(c int) {
	s.status = c
	s.ResponseWriter.WriteHeader(c)
}

func Logging() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ini := time.Now()
			sw := &statusWriter{ResponseWriter: w, status: 200}
			next.ServeHTTP(sw, r)
			slog.Info("http", "metodo", r.Method, "caminho", r.URL.Path, "status", sw.status, "ms", time.Since(ini).Milliseconds())
		})
	}
}

func CORS(origens []string) Middleware {
	permitido := func(o string) bool {
		for _, x := range origens {
			if x == "*" || x == o {
				return true
			}
		}
		return false
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			o := r.Header.Get("Origin")
			if o != "" && permitido(o) {
				w.Header().Set("Access-Control-Allow-Origin", o)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Api-Key, Authorization")
				w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// APIKey exige uma das chaves (header X-Api-Key ou Authorization: Bearer). Sem chaves configuradas:
// aberto em dev (obrigatoria=false) ou bloqueado em produção (obrigatoria=true).
func APIKey(chaves []string, obrigatoria bool) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(chaves) == 0 {
				if obrigatoria {
					Erro(w, http.StatusServiceUnavailable, "API_KEYS não configurado")
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			got := r.Header.Get("X-Api-Key")
			if got == "" {
				got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			}
			for _, c := range chaves {
				if got != "" && subtle.ConstantTimeCompare([]byte(got), []byte(c)) == 1 {
					next.ServeHTTP(w, r)
					return
				}
			}
			Erro(w, http.StatusUnauthorized, "chave de API inválida ou ausente")
		})
	}
}

func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
			return strings.TrimSpace(strings.Split(xf, ",")[0])
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

type bucket struct {
	n     int
	reset time.Time
}

// RateLimit limita requisições por IP (janela fixa, em memória, instância única).
func RateLimit(max int, janela time.Duration, trustProxy bool) Middleware {
	var mu sync.Mutex
	m := map[string]*bucket{}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if max <= 0 {
				next.ServeHTTP(w, r)
				return
			}
			ip := ClientIP(r, trustProxy)
			now := time.Now()
			mu.Lock()
			if len(m) > 20000 {
				for k, b := range m {
					if now.After(b.reset) {
						delete(m, k)
					}
				}
			}
			b := m[ip]
			if b == nil || now.After(b.reset) {
				b = &bucket{reset: now.Add(janela)}
				m[ip] = b
			}
			b.n++
			excedeu := b.n > max
			mu.Unlock()
			if excedeu {
				w.Header().Set("Retry-After", "60")
				Erro(w, http.StatusTooManyRequests, "muitas requisições, tente novamente em instantes")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
