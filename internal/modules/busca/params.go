package busca

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limites configuráveis da validação.
type Limites struct {
	Padrao int // limite quando não informado
	Max    int // teto do parâmetro limite
}

// ErroParams reúne todos os problemas encontrados (campo -> mensagem) e vira HTTP 400.
type ErroParams map[string]string

func (e ErroParams) Error() string { return "parâmetros inválidos" }

type Params struct {
	Q, Nome, Endereco, Bairro, Cidade, Estado, CEP string
	Tipo                                           string // salao | barbearia | cabeleireiro | unhas | ""
	Lat, Lng                                       *float64
	Raio                                           int
	RaioInformado                                  bool
	Limite                                         int
	Fotos                                          int
	FotoLargura                                    int
	Ordenar                                        string // "distancia" | "relevancia"
}

var (
	reCEP  = regexp.MustCompile(`^\d{5}-?\d{3}$`)
	reCtrl = regexp.MustCompile(`[\x00-\x1f\x7f]+`)
	ufs    = map[string]bool{"AC": true, "AL": true, "AP": true, "AM": true, "BA": true, "CE": true, "DF": true, "ES": true, "GO": true,
		"MA": true, "MT": true, "MS": true, "MG": true, "PA": true, "PB": true, "PR": true, "PE": true, "PI": true, "RJ": true,
		"RN": true, "RS": true, "RO": true, "RR": true, "SC": true, "SP": true, "SE": true, "TO": true}
)

func limpar(s string) string {
	s = reCtrl.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

// ParseParams valida e normaliza a query string. Devolve ErroParams com todos os erros de uma vez.
func ParseParams(v url.Values, lim Limites) (Params, error) {
	erros := ErroParams{}
	var p Params

	texto := func(campo string, max int) string {
		s := limpar(v.Get(campo))
		if utf8.RuneCountInString(s) > max {
			erros[campo] = fmt.Sprintf("máximo de %d caracteres", max)
		}
		return s
	}
	p.Q, p.Nome = texto("q", 100), texto("nome", 100)
	p.Endereco, p.Bairro, p.Cidade = texto("endereco", 150), texto("bairro", 80), texto("cidade", 80)

	if uf := strings.ToUpper(strings.TrimSpace(v.Get("estado"))); uf != "" {
		if !ufs[uf] {
			erros["estado"] = "use a sigla de um estado brasileiro (ex.: SP)"
		}
		p.Estado = uf
	}
	if cep := strings.TrimSpace(v.Get("cep")); cep != "" {
		if !reCEP.MatchString(cep) {
			erros["cep"] = "formato esperado: 13025-000"
		}
		p.CEP = cep
	}

	switch t := strings.ToLower(strings.TrimSpace(v.Get("tipo"))); t {
	case "", "todos":
	case "salao", "barbearia", "cabeleireiro", "unhas":
		p.Tipo = t
	default:
		erros["tipo"] = "use salao, barbearia, cabeleireiro, unhas ou todos"
	}

	num := func(campo string) *float64 {
		s := strings.TrimSpace(v.Get(campo))
		if s == "" {
			return nil
		}
		if !strings.Contains(s, ".") {
			s = strings.Replace(s, ",", ".", 1)
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			erros[campo] = "número inválido"
			return nil
		}
		return &f
	}
	p.Lat, p.Lng = num("lat"), num("lng")
	switch {
	case (p.Lat == nil) != (p.Lng == nil) && erros["lat"] == "" && erros["lng"] == "":
		erros["lat"] = "informe lat e lng juntos"
	case p.Lat != nil && p.Lng != nil:
		if *p.Lat < -90 || *p.Lat > 90 {
			erros["lat"] = "deve estar entre -90 e 90"
		}
		if *p.Lng < -180 || *p.Lng > 180 {
			erros["lng"] = "deve estar entre -180 e 180"
		}
	}

	inteiro := func(campo string, def, min, max int) (int, bool) {
		s := strings.TrimSpace(v.Get(campo))
		if s == "" {
			return def, false
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			erros[campo] = "deve ser um número inteiro"
			return def, true
		}
		if n < min || n > max {
			erros[campo] = fmt.Sprintf("deve estar entre %d e %d", min, max)
		}
		return n, true
	}
	if lim.Padrao <= 0 {
		lim.Padrao = 10
	}
	if lim.Max <= 0 {
		lim.Max = 60
	}
	p.Limite, _ = inteiro("limite", lim.Padrao, 1, lim.Max)
	p.Raio, p.RaioInformado = inteiro("raio", 5000, 100, 50000)
	p.Fotos, _ = inteiro("fotos", 3, 0, 8)
	p.FotoLargura, _ = inteiro("foto_largura", 600, 100, 1600)

	switch o := strings.ToLower(strings.TrimSpace(v.Get("ordenar"))); o {
	case "":
		p.Ordenar = "relevancia"
		if p.Lat != nil {
			p.Ordenar = "distancia"
		}
	case "distancia", "relevancia":
		p.Ordenar = o
		if o == "distancia" && p.Lat == nil {
			erros["ordenar"] = "ordenar por distância exige lat e lng"
		}
	default:
		erros["ordenar"] = "use distancia ou relevancia"
	}

	// precisa de contexto de lugar: geolocalização, CEP ou cidade
	temGeo := p.Lat != nil && p.Lng != nil
	if !temGeo && p.CEP == "" && p.Cidade == "" && len(erros) == 0 {
		erros["cidade"] = "informe cidade (e estado), cep ou lat/lng"
	}
	if (p.Bairro != "" || p.Endereco != "") && p.Cidade == "" && !temGeo && p.CEP == "" && erros["cidade"] == "" {
		erros["cidade"] = "bairro/endereço exigem cidade ou lat/lng"
	}

	if len(erros) > 0 {
		return p, erros
	}
	return p, nil
}

// textoBusca monta o texto enviado ao Google (ex.: "Confraria da Barba em Cambuí, Campinas - SP").
func textoBusca(p Params) string {
	base := strings.TrimSpace(p.Nome + " " + p.Q)
	if r := rotuloTipo(p.Tipo); r != "" {
		base = strings.TrimSpace(base + " " + r)
	}
	if base == "" {
		base = "salão de cabeleireiro"
	}
	var local []string
	if p.CEP != "" {
		local = append(local, "CEP "+p.CEP)
	}
	if p.Endereco != "" {
		local = append(local, p.Endereco)
	}
	if p.Bairro != "" {
		local = append(local, p.Bairro)
	}
	if p.Cidade != "" {
		c := p.Cidade
		if p.Estado != "" {
			c += " - " + p.Estado
		}
		local = append(local, c)
	}
	if len(local) == 0 {
		return base
	}
	return base + " em " + strings.Join(local, ", ")
}
