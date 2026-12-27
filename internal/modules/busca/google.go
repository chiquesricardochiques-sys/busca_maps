package busca

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	ErrGoogleNaoConfigurado = errors.New("GOOGLE_PLACES_API_KEY não configurada")
	ErrGoogle               = errors.New("falha ao consultar o Google Maps")
	ErrNaoSalao             = errors.New("este lugar não é um salão ou barbearia")
	ErrPlaceInvalido        = errors.New("place_id inválido")
)

type googleClient struct {
	key, base string
	http      *http.Client
}

func newGoogle(key, base string) *googleClient {
	if base == "" {
		base = "https://places.googleapis.com/v1"
	}
	return &googleClient{key: key, base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: 20 * time.Second}}
}

// Campos pedidos: tudo o que o card precisa (telefone, site, nota, horários, fotos).
var camposLugar = []string{"id", "displayName", "formattedAddress", "location", "addressComponents", "primaryTypeDisplayName",
	"photos", "googleMapsUri", "nationalPhoneNumber", "internationalPhoneNumber", "websiteUri", "rating", "userRatingCount", "regularOpeningHours", "types"}

func mascara(prefixo string, extra ...string) string {
	var cs []string
	for _, c := range camposLugar {
		cs = append(cs, prefixo+c)
	}
	return strings.Join(append(cs, extra...), ",")
}

type lugarGoogle struct {
	ID          string `json:"id"`
	DisplayName struct {
		Text string `json:"text"`
	} `json:"displayName"`
	FormattedAddress string `json:"formattedAddress"`
	Location         struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"location"`
	AddressComponents []struct {
		LongText  string   `json:"longText"`
		ShortText string   `json:"shortText"`
		Types     []string `json:"types"`
	} `json:"addressComponents"`
	NationalPhoneNumber      string   `json:"nationalPhoneNumber"`
	InternationalPhoneNumber string   `json:"internationalPhoneNumber"`
	WebsiteURI               string   `json:"websiteUri"`
	GoogleMapsURI            string   `json:"googleMapsUri"`
	Types                    []string `json:"types"`
	Rating                   float64  `json:"rating"`
	UserRatingCount          int      `json:"userRatingCount"`
	PrimaryTypeDisplayName   struct {
		Text string `json:"text"`
	} `json:"primaryTypeDisplayName"`
	Photos []struct {
		Name               string `json:"name"`
		WidthPx            int    `json:"widthPx"`
		HeightPx           int    `json:"heightPx"`
		AuthorAttributions []struct {
			DisplayName string `json:"displayName"`
			URI         string `json:"uri"`
		} `json:"authorAttributions"`
	} `json:"photos"`
	RegularOpeningHours struct {
		OpenNow             *bool    `json:"openNow"`
		WeekdayDescriptions []string `json:"weekdayDescriptions"`
	} `json:"regularOpeningHours"`
}

func (g *googleClient) chamar(ctx context.Context, metodo, caminho string, corpo any, mask string, dst any) error {
	if g.key == "" {
		return ErrGoogleNaoConfigurado
	}
	var rd io.Reader
	if corpo != nil {
		b, err := json.Marshal(corpo)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, g.base+caminho, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", g.key)
	req.Header.Set("X-Goog-FieldMask", mask)
	resp, err := g.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrGoogle, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		t := string(b)
		if len(t) > 300 {
			t = t[:300]
		}
		return fmt.Errorf("%w: status %d: %s", ErrGoogle, resp.StatusCode, t)
	}
	return json.Unmarshal(b, dst)
}

// textSearch busca por texto (com viés de localização opcional), paginando até "paginas" páginas.
func (g *googleClient) textSearch(ctx context.Context, texto string, lat, lng *float64, raio int, paginas int) ([]lugarGoogle, error) {
	var out []lugarGoogle
	token := ""
	for i := 0; i < paginas; i++ {
		corpo := map[string]any{"textQuery": texto, "languageCode": "pt-BR", "regionCode": "BR", "pageSize": 20}
		if token != "" {
			corpo["pageToken"] = token
		}
		if lat != nil && lng != nil {
			corpo["locationBias"] = map[string]any{"circle": map[string]any{
				"center": map[string]float64{"latitude": *lat, "longitude": *lng}, "radius": float64(raio)}}
		}
		var r struct {
			Places        []lugarGoogle `json:"places"`
			NextPageToken string        `json:"nextPageToken"`
		}
		if err := g.chamar(ctx, http.MethodPost, "/places:searchText", corpo, mascara("places.", "nextPageToken"), &r); err != nil {
			if i == 0 {
				return nil, err
			}
			break // devolve o que já veio
		}
		out = append(out, r.Places...)
		if token = r.NextPageToken; token == "" {
			break
		}
	}
	return out, nil
}

// nearby: salões num raio, já ordenados pelo Google (distância ou popularidade). Máximo 20.
func (g *googleClient) nearby(ctx context.Context, lat, lng float64, raio, max int, porDistancia bool, tipo string) ([]lugarGoogle, error) {
	rank := "POPULARITY"
	if porDistancia {
		rank = "DISTANCE"
	}
	corpo := map[string]any{
		"includedTypes":  tiposGoogle(tipo),
		"maxResultCount": max, "rankPreference": rank, "languageCode": "pt-BR", "regionCode": "BR",
		"locationRestriction": map[string]any{"circle": map[string]any{
			"center": map[string]float64{"latitude": lat, "longitude": lng}, "radius": float64(raio)}},
	}
	var r struct {
		Places []lugarGoogle `json:"places"`
	}
	if err := g.chamar(ctx, http.MethodPost, "/places:searchNearby", corpo, mascara("places."), &r); err != nil {
		return nil, err
	}
	return r.Places, nil
}

var reID = regexp.MustCompile(`^[A-Za-z0-9_\-]{8,255}$`)

func (g *googleClient) details(ctx context.Context, id string) (*lugarGoogle, error) {
	if !reID.MatchString(id) {
		return nil, ErrPlaceInvalido
	}
	var l lugarGoogle
	if err := g.chamar(ctx, http.MethodGet, "/places/"+id+"?languageCode=pt-BR&regionCode=BR", nil, mascara(""), &l); err != nil {
		return nil, err
	}
	return &l, nil
}

var reFoto = regexp.MustCompile(`^places/[A-Za-z0-9_\-]+/photos/[A-Za-z0-9_\-]+$`)

// media busca a imagem (a chave nunca vai para o navegador). O chamador fecha o corpo.
func (g *googleClient) media(ctx context.Context, ref string, largura int) (string, io.ReadCloser, error) {
	if g.key == "" {
		return "", nil, ErrGoogleNaoConfigurado
	}
	u := fmt.Sprintf("%s/%s/media?maxWidthPx=%d", g.base, ref, largura)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("X-Goog-Api-Key", g.key)
	resp, err := g.http.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("%w: %v", ErrGoogle, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return "", nil, fmt.Errorf("%w: foto status %d", ErrGoogle, resp.StatusCode)
	}
	return resp.Header.Get("Content-Type"), resp.Body, nil
}

// tiposBeleza: só estes tipos do Google contam como salão/barbearia.
// Sem isso, a busca por texto devolve qualquer coisa ("pizza", "farmácia"...).
var tiposBeleza = map[string]bool{
	"hair_salon": true, "hair_care": true, "barber_shop": true,
	"beauty_salon": true, "nail_salon": true, "spa": true,
}

func ehSalao(l lugarGoogle) bool {
	for _, t := range l.Types {
		if tiposBeleza[t] {
			return true
		}
	}
	return false
}
