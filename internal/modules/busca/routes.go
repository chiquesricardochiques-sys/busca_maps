package busca

import (
	"log/slog"
	"net/http"
	"time"

	"buscaapi/internal/httpx"
)

func slogErro(err error) { slog.Error("busca", "erro", err) }

// RegisterRoutes registra as rotas do módulo no mux global.
func RegisterRoutes(mux *http.ServeMux, svc *Service) {
	h := NewHandlers(svc)
	cfg := svc.cfg
	chave := httpx.APIKey(cfg.APIKeys, cfg.Prod)
	limBusca := httpx.RateLimit(cfg.RateBusca, time.Minute, cfg.TrustProxy)
	limFotos := httpx.RateLimit(cfg.RateFotos, time.Minute, cfg.TrustProxy)

	api := func(f http.HandlerFunc) http.Handler { return limBusca(chave(f)) }
	mux.Handle("GET /v1/buscar", api(h.Buscar))
	mux.Handle("GET /v1/lugar/{place_id}", api(h.Lugar))
	mux.Handle("GET /v1/foto", limFotos(http.HandlerFunc(h.Foto))) // protegida por assinatura, não por chave
}
