// Package busca é a API de busca de estabelecimentos no Google Maps (Places API New).
// Recebe filtros, valida, consulta o Google ao vivo e devolve cards prontos para o site. Não guarda nada.
package busca

import "sort"

type Autor struct {
	Nome string `json:"nome"`
	URL  string `json:"url,omitempty"`
}

type Foto struct {
	URL     string  `json:"url"` // assinada e temporária: use direto no <img src>
	Largura int     `json:"largura,omitempty"`
	Altura  int     `json:"altura,omitempty"`
	Autores []Autor `json:"autores,omitempty"` // crédito obrigatório: exiba sob a foto
}

type Card struct {
	PlaceID         string   `json:"place_id"`
	Nome            string   `json:"nome"`
	Endereco        string   `json:"endereco"`
	Bairro          string   `json:"bairro,omitempty"`
	Cidade          string   `json:"cidade,omitempty"`
	Estado          string   `json:"estado,omitempty"`
	Latitude        float64  `json:"latitude"`
	Longitude       float64  `json:"longitude"`
	DistanciaM      *int     `json:"distancia_m,omitempty"`
	Telefone        string   `json:"telefone,omitempty"`
	TelefoneIntl    string   `json:"telefone_internacional,omitempty"`
	Site            string   `json:"site,omitempty"`
	GoogleMapsURL   string   `json:"google_maps_url,omitempty"`
	Categoria       string   `json:"categoria,omitempty"`
	Avaliacao       float64  `json:"avaliacao,omitempty"`
	TotalAvaliacoes int      `json:"total_avaliacoes,omitempty"`
	AbertoAgora     *bool    `json:"aberto_agora,omitempty"`
	Horarios        []string `json:"horarios,omitempty"`
	Fotos           []Foto   `json:"fotos"`
}

type Atribuicao struct {
	Texto string `json:"texto"`
	Aviso string `json:"aviso"`
}

type Resposta struct {
	Quantidade int        `json:"quantidade"`
	Limite     int        `json:"limite"`
	Modo       string     `json:"modo"`     // "texto" ou "proximos"
	Consulta   string     `json:"consulta"` // texto efetivamente enviado ao Google
	Resultados []Card     `json:"resultados"`
	Atribuicao Atribuicao `json:"atribuicao"`
}

var atribuicao = Atribuicao{
	Texto: "Dados e fotos: Google Maps",
	Aviso: "Exiba a atribuição ao Google Maps e o crédito do autor sob cada foto. Não armazene este conteúdo (somente o place_id).",
}

func ordenarPorDistancia(cs []Card) {
	sort.SliceStable(cs, func(i, j int) bool {
		a, b := cs[i].DistanciaM, cs[j].DistanciaM
		if a == nil || b == nil {
			return a != nil
		}
		return *a < *b
	})
}
