package busca

import (
	"context"
	"io"
	"math"
	"strings"
	"time"
)

type Config struct {
	GoogleKey     string
	GoogleBaseURL string // vazio = https://places.googleapis.com/v1 (configurável para testes)
	PublicBaseURL string // base das URLs de foto devolvidas ao site
	FotoSecret    string
	FotoTTLHoras  int
	APIKeys       []string
	Prod          bool
	LimitePadrao  int
	LimiteMax     int
	RateBusca     int // requisições/min por IP em /v1/buscar e /v1/lugar
	RateFotos     int // requisições/min por IP em /v1/foto
	TrustProxy    bool
}

type Service struct {
	cfg Config
	g   *googleClient
	ass *assinador
}

func NewService(cfg Config) *Service {
	ttl := cfg.FotoTTLHoras
	if ttl <= 0 {
		ttl = 6
	}
	return &Service{cfg: cfg, g: newGoogle(cfg.GoogleKey, cfg.GoogleBaseURL),
		ass: &assinador{secret: []byte(cfg.FotoSecret), ttl: durHoras(ttl), base: strings.TrimRight(cfg.PublicBaseURL, "/")}}
}

func (s *Service) Limites() Limites { return Limites{Padrao: s.cfg.LimitePadrao, Max: s.cfg.LimiteMax} }

func haversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371000.0
	rad := math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

// Buscar valida (já feito em ParseParams), consulta o Google e devolve os cards.
func (s *Service) Buscar(ctx context.Context, p Params) (*Resposta, error) {
	temGeo := p.Lat != nil && p.Lng != nil
	semTexto := p.Q == "" && p.Nome == "" && p.Endereco == "" && p.Bairro == "" && p.Cidade == "" && p.CEP == ""

	var lugares []lugarGoogle
	var err error
	resp := &Resposta{Limite: p.Limite, Atribuicao: atribuicao}

	if temGeo && semTexto && p.Limite <= 20 {
		resp.Modo, resp.Consulta = "proximos", "salões próximos ("+strings.Join(tiposGoogle(p.Tipo), ", ")+")"
		lugares, err = s.g.nearby(ctx, *p.Lat, *p.Lng, p.Raio, p.Limite, p.Ordenar == "distancia", p.Tipo)
	} else {
		resp.Modo, resp.Consulta = "texto", textoBusca(p)
		paginas := (p.Limite + 19) / 20
		if temGeo && p.Ordenar == "distancia" {
			paginas++ // uma página a mais para ordenar por distância com mais candidatos
		}
		if paginas > 3 {
			paginas = 3
		}
		lugares, err = s.g.textSearch(ctx, resp.Consulta, p.Lat, p.Lng, p.Raio, paginas)
	}
	if err != nil {
		return nil, err
	}

	vistos := map[string]bool{}
	cards := make([]Card, 0, len(lugares))
	for _, l := range lugares {
		if l.ID == "" || vistos[l.ID] || !ehDoTipo(l, p.Tipo) {
			continue // só salões/barbearias; descarta pizzaria, farmácia etc.
		}
		vistos[l.ID] = true
		c := s.card(l, p.Fotos, p.FotoLargura)
		if temGeo {
			d := haversineM(*p.Lat, *p.Lng, l.Location.Latitude, l.Location.Longitude)
			if resp.Modo == "texto" && p.RaioInformado && d > float64(p.Raio) {
				continue // quem informou raio quer só o que está dentro dele
			}
			di := int(math.Round(d))
			c.DistanciaM = &di
		}
		cards = append(cards, c)
	}
	if temGeo && p.Ordenar == "distancia" {
		ordenarPorDistancia(cards)
	}
	if len(cards) > p.Limite {
		cards = cards[:p.Limite]
	}
	resp.Resultados, resp.Quantidade = cards, len(cards)
	return resp, nil
}

// Lugar devolve um estabelecimento pelo place_id (ex.: página de detalhes no site).
func (s *Service) Lugar(ctx context.Context, id string, fotos, largura int) (*Card, error) {
	l, err := s.g.details(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ehSalao(*l) {
		return nil, ErrNaoSalao
	}
	c := s.card(*l, fotos, largura)
	return &c, nil
}

func (s *Service) Foto(ctx context.Context, ref string, w int) (string, io.ReadCloser, error) {
	return s.g.media(ctx, ref, w)
}

func httpsURL(u string) string {
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	return u
}

func (s *Service) card(l lugarGoogle, nFotos, largura int) Card {
	c := Card{
		PlaceID: l.ID, Nome: l.DisplayName.Text, Endereco: l.FormattedAddress,
		Latitude: l.Location.Latitude, Longitude: l.Location.Longitude,
		Telefone: l.NationalPhoneNumber, TelefoneIntl: l.InternationalPhoneNumber,
		Site: l.WebsiteURI, GoogleMapsURL: l.GoogleMapsURI, Categoria: l.PrimaryTypeDisplayName.Text,
		Avaliacao: l.Rating, TotalAvaliacoes: l.UserRatingCount,
		AbertoAgora: l.RegularOpeningHours.OpenNow, Horarios: l.RegularOpeningHours.WeekdayDescriptions,
		Fotos: []Foto{},
	}
	for _, ac := range l.AddressComponents {
		for _, t := range ac.Types {
			switch t {
			case "sublocality_level_1", "sublocality":
				if c.Bairro == "" {
					c.Bairro = ac.LongText
				}
			case "administrative_area_level_2":
				c.Cidade = ac.LongText
			case "administrative_area_level_1":
				c.Estado = ac.ShortText
			}
		}
	}
	for i, ph := range l.Photos {
		if i >= nFotos {
			break
		}
		f := Foto{URL: s.ass.URL(ph.Name, largura), Largura: ph.WidthPx, Altura: ph.HeightPx}
		for _, a := range ph.AuthorAttributions {
			f.Autores = append(f.Autores, Autor{Nome: a.DisplayName, URL: httpsURL(a.URI)})
		}
		c.Fotos = append(c.Fotos, f)
	}
	return c
}

func durHoras(h int) time.Duration { return time.Duration(h) * time.Hour }
