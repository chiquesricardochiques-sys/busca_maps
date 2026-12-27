package busca

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------- Google falso (formato das respostas reais da Places API New) ----------

func lugarJSON(id, nome string, lat, lng float64, nFotos int) string {
	var fotos []string
	for i := 0; i < nFotos; i++ {
		fotos = append(fotos, fmt.Sprintf(`{"name":"places/%s/photos/F%d","widthPx":1080,"heightPx":810,
		 "authorAttributions":[{"displayName":"Autor %d","uri":"//maps.google.com/maps/contrib/%d","photoUri":"https://x/y"}]}`, id, i, i, i))
	}
	return fmt.Sprintf(`{"id":%q,"displayName":{"text":%q,"languageCode":"pt"},"formattedAddress":"Rua X, 1 - Cambuí, Campinas - SP",
	 "location":{"latitude":%f,"longitude":%f},
	 "addressComponents":[{"longText":"Cambuí","shortText":"Cambuí","types":["sublocality_level_1","sublocality"]},
	   {"longText":"Campinas","shortText":"Campinas","types":["administrative_area_level_2"]},
	   {"longText":"São Paulo","shortText":"SP","types":["administrative_area_level_1"]}],
	 "nationalPhoneNumber":"(19) 97163-9995","internationalPhoneNumber":"+55 19 97163-9995",
	 "websiteUri":"https://exemplo.com.br/","googleMapsUri":"https://maps.google.com/?cid=1","rating":4.9,"userRatingCount":1171,
	 "primaryTypeDisplayName":{"text":"Barbearia"},"types":["barber_shop","point_of_interest"],
	 "regularOpeningHours":{"openNow":true,"weekdayDescriptions":["segunda: 09:00–19:00"]},
	 "photos":[%s]}`, id, nome, lat, lng, strings.Join(fotos, ","))
}

// A é a mais longe e C a mais perto de quem está em (-22.9990, -47.0560).
var (
	lugarA = lugarJSON("idAAAAAAAA", "Barbearia A", -22.8895, -47.0541, 4)
	lugarB = lugarJSON("idBBBBBBBB", "Barbearia B", -22.9500, -47.0500, 1)
	lugarC = lugarJSON("idCCCCCCCC", "Barbearia C", -22.9985, -47.0560, 0)
)

type fakeGoogle struct {
	mu     sync.Mutex
	texto  []map[string]any
	perto  []map[string]any
	masks  []string
	chaves []string
	status int
}

func (f *fakeGoogle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.masks = append(f.masks, r.Header.Get("X-Goog-FieldMask"))
	f.chaves = append(f.chaves, r.Header.Get("X-Goog-Api-Key"))
	if f.status != 0 {
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(`{"error":{"message":"detalhe interno do google que não pode vazar"}}`))
		return
	}
	var corpo map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&corpo)
	}
	switch {
	case r.URL.Path == "/places:searchText":
		f.texto = append(f.texto, corpo)
		if corpo["pageToken"] == nil {
			fmt.Fprintf(w, `{"places":[%s,%s],"nextPageToken":"t2"}`, lugarA, lugarB)
		} else {
			fmt.Fprintf(w, `{"places":[%s]}`, lugarC)
		}
	case r.URL.Path == "/places:searchNearby":
		f.perto = append(f.perto, corpo)
		fmt.Fprintf(w, `{"places":[%s,%s]}`, lugarC, lugarB)
	case strings.HasSuffix(r.URL.Path, "/media"):
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("IMG"))
	case strings.HasPrefix(r.URL.Path, "/places/"):
		fmt.Fprint(w, lugarA)
	default:
		http.NotFound(w, r)
	}
}

func novo(t *testing.T, mut func(*Config)) (http.Handler, *fakeGoogle, *Service) {
	t.Helper()
	fg := &fakeGoogle{}
	srv := httptest.NewServer(fg)
	t.Cleanup(srv.Close)
	cfg := Config{GoogleKey: "chave-google", GoogleBaseURL: srv.URL, PublicBaseURL: "http://api.local", FotoSecret: "segredo",
		LimitePadrao: 10, LimiteMax: 60, RateBusca: 1000, RateFotos: 1000}
	if mut != nil {
		mut(&cfg)
	}
	svc := NewService(cfg)
	mux := http.NewServeMux()
	RegisterRoutes(mux, svc)
	return mux, fg, svc
}

func get(h http.Handler, caminho string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", caminho, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), dst); err != nil {
		t.Fatalf("JSON inválido: %v\n%s", err, w.Body.String())
	}
}

// ---------- testes ----------

func TestBuscaPorTextoDevolveCardsCompletos(t *testing.T) {
	h, fg, _ := novo(t, nil)
	w := get(h, "/v1/buscar?q=barbearia&cidade=Campinas&estado=SP&bairro=Cambuí&limite=2")
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var r Resposta
	decode(t, w, &r)
	if r.Modo != "texto" || r.Consulta != "barbearia em Cambuí, Campinas - SP" || r.Quantidade != 2 || r.Limite != 2 || len(r.Resultados) != 2 {
		t.Fatalf("resposta inesperada: modo=%s consulta=%q qtd=%d", r.Modo, r.Consulta, r.Quantidade)
	}
	c := r.Resultados[0]
	if c.PlaceID != "idAAAAAAAA" || c.Nome != "Barbearia A" || c.Telefone != "(19) 97163-9995" || c.TelefoneIntl != "+55 19 97163-9995" ||
		c.Site == "" || c.GoogleMapsURL == "" || c.Avaliacao != 4.9 || c.Bairro != "Cambuí" || c.Cidade != "Campinas" || c.Estado != "SP" ||
		c.AbertoAgora == nil || !*c.AbertoAgora || len(c.Horarios) != 1 || c.Categoria != "Barbearia" {
		t.Errorf("card incompleto: %+v", c)
	}
	if len(c.Fotos) != 3 { // padrão fotos=3, o lugar A tem 4
		t.Fatalf("esperava 3 fotos, veio %d", len(c.Fotos))
	}
	if c.Fotos[0].Autores[0].URL != "https://maps.google.com/maps/contrib/0" || !strings.HasPrefix(c.Fotos[0].URL, "http://api.local/v1/foto?") {
		t.Errorf("foto/atribuição incorreta: %+v", c.Fotos[0])
	}
	if r.Atribuicao.Texto == "" {
		t.Error("atribuição ausente")
	}
	if len(fg.texto) != 1 || fg.texto[0]["textQuery"] != "barbearia em Cambuí, Campinas - SP" || fg.chaves[0] != "chave-google" {
		t.Errorf("chamada ao Google incorreta: %+v", fg.texto)
	}
	if !strings.Contains(fg.masks[0], "places.nationalPhoneNumber") || !strings.Contains(fg.masks[0], "places.photos") {
		t.Errorf("máscara sem telefone/fotos: %s", fg.masks[0])
	}
}

func TestFotoAssinadaFunciona(t *testing.T) {
	h, _, _ := novo(t, nil)
	var r Resposta
	decode(t, get(h, "/v1/buscar?cidade=Campinas&estado=SP&limite=1&fotos=1&foto_largura=300"), &r)
	u, err := url.Parse(r.Resultados[0].Fotos[0].URL)
	if err != nil || u.Query().Get("w") != "300" {
		t.Fatalf("url de foto: %v %v", u, err)
	}
	w := get(h, u.RequestURI())
	if w.Code != 200 || w.Body.String() != "IMG" || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("foto: %d %q %s", w.Code, w.Body.String(), w.Header().Get("Content-Type"))
	}
	// assinatura adulterada, largura trocada e link expirado
	q := u.Query()
	q.Set("sig", strings.Repeat("0", 64))
	if w := get(h, "/v1/foto?"+q.Encode()); w.Code != 403 {
		t.Errorf("assinatura falsa deveria dar 403, deu %d", w.Code)
	}
	q = u.Query()
	q.Set("w", "1600")
	if w := get(h, "/v1/foto?"+q.Encode()); w.Code != 403 {
		t.Errorf("largura alterada deveria dar 403, deu %d", w.Code)
	}
	if w := get(h, "/v1/foto?ref=../../etc/passwd&w=300&exp=9999999999&sig=x"); w.Code != 400 {
		t.Errorf("ref inválida deveria dar 400, deu %d", w.Code)
	}
}

func TestFotoExpirada(t *testing.T) {
	h, _, svc := novo(t, nil)
	ref := "places/idAAAAAAAA/photos/F0"
	exp := time.Now().Add(-time.Minute).Unix()
	w := get(h, fmt.Sprintf("/v1/foto?ref=%s&w=300&exp=%d&sig=%s", url.QueryEscape(ref), exp, svc.ass.sig(ref, 300, exp)))
	if w.Code != 403 {
		t.Errorf("link expirado deveria dar 403, deu %d", w.Code)
	}
}

func TestGeolocalizacaoOrdenaPorDistanciaEPagina(t *testing.T) {
	h, fg, _ := novo(t, nil)
	var r Resposta
	w := get(h, "/v1/buscar?q=barbearia&cidade=Campinas&estado=SP&lat=-22.9990&lng=-47.0560&limite=3")
	decode(t, w, &r)
	if w.Code != 200 || r.Quantidade != 3 {
		t.Fatalf("status %d qtd %d: %s", w.Code, r.Quantidade, w.Body)
	}
	ids := []string{r.Resultados[0].PlaceID, r.Resultados[1].PlaceID, r.Resultados[2].PlaceID}
	if ids[0] != "idCCCCCCCC" || ids[1] != "idBBBBBBBB" || ids[2] != "idAAAAAAAA" {
		t.Errorf("ordem por distância incorreta: %v", ids)
	}
	if r.Resultados[0].DistanciaM == nil || *r.Resultados[0].DistanciaM > 200 || *r.Resultados[0].DistanciaM >= *r.Resultados[1].DistanciaM {
		t.Errorf("distâncias incorretas: %v %v", *r.Resultados[0].DistanciaM, *r.Resultados[1].DistanciaM)
	}
	if len(fg.texto) != 2 { // limite 3 → 1 página + 1 extra para ordenar por distância
		t.Errorf("esperava 2 páginas, foram %d", len(fg.texto))
	}
	if fg.texto[0]["locationBias"] == nil {
		t.Error("deveria enviar locationBias com a geolocalização")
	}
}

func TestRaioInformadoFiltra(t *testing.T) {
	h, _, _ := novo(t, nil)
	var r Resposta
	decode(t, get(h, "/v1/buscar?q=barbearia&cidade=Campinas&estado=SP&lat=-22.9990&lng=-47.0560&raio=2000&limite=10"), &r)
	if r.Quantidade != 1 || r.Resultados[0].PlaceID != "idCCCCCCCC" {
		t.Errorf("com raio=2000 só o C está perto: %+v", r.Quantidade)
	}
}

func TestSoGeolocalizacaoUsaBuscaPorProximidade(t *testing.T) {
	h, fg, _ := novo(t, nil)
	var r Resposta
	w := get(h, "/v1/buscar?lat=-22.9990&lng=-47.0560&limite=5")
	decode(t, w, &r)
	if w.Code != 200 || r.Modo != "proximos" || r.Quantidade != 2 {
		t.Fatalf("modo=%s qtd=%d status=%d %s", r.Modo, r.Quantidade, w.Code, w.Body)
	}
	if len(fg.perto) != 1 || fg.perto[0]["rankPreference"] != "DISTANCE" || fg.perto[0]["maxResultCount"] != float64(5) || len(fg.texto) != 0 {
		t.Errorf("chamada nearby incorreta: %+v", fg.perto)
	}
	// acima de 20 o nearby não atende: cai na busca por texto com viés
	h2, fg2, _ := novo(t, nil)
	var r2 Resposta
	decode(t, get(h2, "/v1/buscar?lat=-22.9990&lng=-47.0560&limite=30"), &r2)
	if r2.Modo != "texto" || r2.Consulta != "salão de cabeleireiro" || len(fg2.perto) != 0 {
		t.Errorf("limite 30 deveria usar texto: modo=%s consulta=%q", r2.Modo, r2.Consulta)
	}
}

func TestValidacaoRetornaDetalhesSemChamarGoogle(t *testing.T) {
	h, fg, _ := novo(t, nil)
	w := get(h, "/v1/buscar?cidade=Campinas&limite=999&estado=ZZ")
	var r struct {
		Erro     string            `json:"erro"`
		Detalhes map[string]string `json:"detalhes"`
	}
	decode(t, w, &r)
	if w.Code != 400 || r.Detalhes["limite"] == "" || r.Detalhes["estado"] == "" {
		t.Errorf("esperava 400 com detalhes: %d %+v", w.Code, r)
	}
	if len(fg.texto)+len(fg.perto) != 0 {
		t.Error("não deveria consultar o Google com parâmetros inválidos")
	}
}

func TestChaveDeAPI(t *testing.T) {
	h, _, _ := novo(t, func(c *Config) { c.APIKeys = []string{"k1", "k2"} })
	if w := get(h, "/v1/buscar?cidade=Campinas"); w.Code != 401 {
		t.Errorf("sem chave: %d", w.Code)
	}
	if w := get(h, "/v1/buscar?cidade=Campinas", "X-Api-Key", "errada"); w.Code != 401 {
		t.Errorf("chave errada: %d", w.Code)
	}
	if w := get(h, "/v1/buscar?cidade=Campinas", "X-Api-Key", "k2"); w.Code != 200 {
		t.Errorf("chave certa: %d", w.Code)
	}
	if w := get(h, "/v1/buscar?cidade=Campinas", "Authorization", "Bearer k1"); w.Code != 200 {
		t.Errorf("bearer: %d", w.Code)
	}
	hp, _, _ := novo(t, func(c *Config) { c.Prod = true })
	if w := get(hp, "/v1/buscar?cidade=Campinas"); w.Code != 503 {
		t.Errorf("prod sem chaves deveria dar 503: %d", w.Code)
	}
}

func TestErrosDoGoogleNaoVazam(t *testing.T) {
	h, fg, _ := novo(t, nil)
	fg.status = 500
	w := get(h, "/v1/buscar?cidade=Campinas")
	if w.Code != 502 || strings.Contains(w.Body.String(), "detalhe interno") {
		t.Errorf("deveria dar 502 sem vazar detalhe: %d %s", w.Code, w.Body)
	}
	hs, _, _ := novo(t, func(c *Config) { c.GoogleKey = "" })
	if w := get(hs, "/v1/buscar?cidade=Campinas"); w.Code != 503 {
		t.Errorf("sem chave do Google: %d", w.Code)
	}
}

func TestLugarPorPlaceID(t *testing.T) {
	h, _, _ := novo(t, nil)
	var r struct {
		Resultado Card `json:"resultado"`
	}
	w := get(h, "/v1/lugar/idAAAAAAAA?fotos=2")
	decode(t, w, &r)
	if w.Code != 200 || r.Resultado.Nome != "Barbearia A" || len(r.Resultado.Fotos) != 2 {
		t.Errorf("lugar: %d %+v", w.Code, r.Resultado)
	}
	if w := get(h, "/v1/lugar/a%2Fb"); w.Code != 400 && w.Code != 404 {
		t.Errorf("id inválido deveria falhar: %d", w.Code)
	}
	if w := get(h, "/v1/lugar/idAAAAAAAA?fotos=99"); w.Code != 400 {
		t.Errorf("fotos=99 deveria dar 400: %d", w.Code)
	}
	_ = io.Discard
}

func TestRateLimit(t *testing.T) {
	h, _, _ := novo(t, func(c *Config) { c.RateBusca = 2 })
	codigos := []int{}
	for i := 0; i < 3; i++ {
		codigos = append(codigos, get(h, "/v1/buscar?cidade=Campinas&limite=1").Code)
	}
	if codigos[0] != 200 || codigos[1] != 200 || codigos[2] != 429 {
		t.Errorf("rate limit: %v", codigos)
	}
}

func TestSoSaloes(t *testing.T) {
	pizzaria := strings.Replace(lugarJSON("idPIZZAAAA", "Pizzaria X", -22.95, -47.05, 0),
		`"types":["barber_shop","point_of_interest"]`, `"types":["restaurant","food"]`, 1)

	// busca por texto: pizzaria é descartada
	fg := &fakeGoogle{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/places:searchText":
			fmt.Fprintf(w, `{"places":[%s,%s]}`, pizzaria, lugarB)
		case strings.HasPrefix(r.URL.Path, "/places/"):
			fmt.Fprint(w, pizzaria)
		default:
			fg.ServeHTTP(w, r)
		}
	}))
	defer srv.Close()

	svc := NewService(Config{GoogleKey: "k", GoogleBaseURL: srv.URL, PublicBaseURL: "http://api.local", FotoSecret: "segredo",
		LimitePadrao: 10, LimiteMax: 60, RateBusca: 1000, RateFotos: 1000})
	p, _ := ParseParams(url.Values{"cidade": {"Campinas"}, "nome": {"pizza"}}, svc.Limites())
	r, err := svc.Buscar(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Quantidade != 1 || r.Resultados[0].Nome != "Barbearia B" {
		t.Fatalf("esperava só a barbearia, veio %+v", r.Resultados)
	}
	if _, err := svc.Lugar(context.Background(), "idPIZZAAAA", 0, 100); !errors.Is(err, ErrNaoSalao) {
		t.Fatalf("lugar que não é salão deveria dar ErrNaoSalao, deu %v", err)
	}
}

func TestTipo(t *testing.T) {
	p, err := ParseParams(url.Values{"cidade": {"Campinas"}, "tipo": {"barbearia"}, "nome": {"Confraria"}}, Limites{})
	if err != nil {
		t.Fatal(err)
	}
	if got := textoBusca(p); got != "Confraria barbearia em Campinas" {
		t.Fatalf("texto: %q", got)
	}
	if _, err := ParseParams(url.Values{"cidade": {"Campinas"}, "tipo": {"pizza"}}, Limites{}); err == nil {
		t.Fatal("tipo inválido deveria dar erro")
	}
	barbeiro := lugarGoogle{Types: []string{"barber_shop"}}
	if !ehDoTipo(barbeiro, "barbearia") || ehDoTipo(barbeiro, "unhas") || !ehDoTipo(barbeiro, "") {
		t.Fatal("filtro por tipo errado")
	}
}

func TestEhSalao(t *testing.T) {
	if ehSalao(lugarGoogle{Types: []string{"restaurant"}}) || ehSalao(lugarGoogle{}) {
		t.Fatal("não deveria ser salão")
	}
	if !ehSalao(lugarGoogle{Types: []string{"food", "hair_salon"}}) {
		t.Fatal("deveria ser salão")
	}
}
