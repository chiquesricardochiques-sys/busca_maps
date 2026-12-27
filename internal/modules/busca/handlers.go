package busca

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"buscaapi/internal/httpx"
)

type Handlers struct{ svc *Service }

func NewHandlers(svc *Service) *Handlers { return &Handlers{svc: svc} }

func (h *Handlers) erro(w http.ResponseWriter, err error) {
	var ep ErroParams
	switch {
	case errors.As(err, &ep):
		httpx.JSON(w, http.StatusBadRequest, map[string]any{"erro": "parâmetros inválidos", "detalhes": ep})
	case errors.Is(err, ErrPlaceInvalido):
		httpx.Erro(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrNaoSalao):
		httpx.Erro(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrGoogleNaoConfigurado):
		httpx.Erro(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, ErrGoogle):
		slogErro(err)
		httpx.Erro(w, http.StatusBadGateway, "o Google Maps não respondeu como esperado, tente novamente")
	default:
		slogErro(err)
		httpx.Erro(w, http.StatusInternalServerError, "erro interno")
	}
}

// GET /v1/buscar
func (h *Handlers) Buscar(w http.ResponseWriter, r *http.Request) {
	p, err := ParseParams(r.URL.Query(), h.svc.Limites())
	if err != nil {
		h.erro(w, err)
		return
	}
	resp, err := h.svc.Buscar(r.Context(), p)
	if err != nil {
		h.erro(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// GET /v1/lugar/{place_id}
func (h *Handlers) Lugar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	erros := ErroParams{}
	fotos, largura := 8, 800
	if s := q.Get("fotos"); s != "" {
		if n, err := strconv.Atoi(s); err != nil || n < 0 || n > 8 {
			erros["fotos"] = "deve estar entre 0 e 8"
		} else {
			fotos = n
		}
	}
	if s := q.Get("foto_largura"); s != "" {
		if n, err := strconv.Atoi(s); err != nil || n < 100 || n > 1600 {
			erros["foto_largura"] = "deve estar entre 100 e 1600"
		} else {
			largura = n
		}
	}
	if len(erros) > 0 {
		h.erro(w, erros)
		return
	}
	c, err := h.svc.Lugar(r.Context(), r.PathValue("place_id"), fotos, largura)
	if err != nil {
		h.erro(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"resultado": c, "atribuicao": atribuicao})
}

// GET /v1/foto — só serve URLs assinadas (geradas pelas respostas de busca).
func (h *Handlers) Foto(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ref := q.Get("ref")
	largura, e1 := strconv.Atoi(q.Get("w"))
	exp, e2 := strconv.ParseInt(q.Get("exp"), 10, 64)
	if e1 != nil || e2 != nil || largura < 100 || largura > 1600 || !reFoto.MatchString(ref) {
		httpx.Erro(w, http.StatusBadRequest, "parâmetros de foto inválidos")
		return
	}
	if !h.svc.ass.Valida(ref, largura, exp, q.Get("sig")) {
		httpx.Erro(w, http.StatusForbidden, "link de foto inválido ou expirado: faça a busca novamente")
		return
	}
	ct, body, err := h.svc.Foto(r.Context(), ref, largura)
	if err != nil {
		h.erro(w, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = io.Copy(w, io.LimitReader(body, 8<<20))
}
