// Package router monta o roteador global; cada módulo registra suas próprias rotas.
package router

import (
	"net/http"

	"buscaapi/internal/httpx"
	"buscaapi/internal/modules/busca"
)

func New(corsOrigens []string, svc *busca.Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /saude", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	busca.RegisterRoutes(mux, svc)
	return httpx.Chain(mux, httpx.Recover(), httpx.Logging(), httpx.CORS(corsOrigens))
}
