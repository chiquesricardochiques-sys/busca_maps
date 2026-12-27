package busca

// Tipos de estabelecimento que a busca aceita (parâmetro tipo=).
// Vazio ou "todos" = qualquer salão/barbearia/unhas/spa.
type tipoBusca struct {
	Rotulo string   // texto usado na busca por texto
	Google []string // tipos do Google aceitos (filtro e busca por proximidade)
}

var tipos = map[string]tipoBusca{
	"salao":        {"salão de beleza", []string{"beauty_salon", "hair_salon", "hair_care"}},
	"barbearia":    {"barbearia", []string{"barber_shop"}},
	"cabeleireiro": {"cabeleireiro", []string{"hair_salon", "hair_care"}},
	"unhas":        {"manicure e esmalteria", []string{"nail_salon"}},
}

// Rotulo do tipo escolhido ("" quando não há tipo).
func rotuloTipo(t string) string { return tipos[t].Rotulo }

func tiposGoogle(t string) []string {
	if x, ok := tipos[t]; ok {
		return x.Google
	}
	return []string{"hair_salon", "barber_shop", "beauty_salon", "nail_salon"}
}

// ehDoTipo: o lugar é salão/barbearia (e do tipo pedido, se houver).
func ehDoTipo(l lugarGoogle, t string) bool {
	aceitos := map[string]bool{}
	if x, ok := tipos[t]; ok {
		for _, g := range x.Google {
			aceitos[g] = true
		}
	} else {
		aceitos = tiposBeleza
	}
	for _, g := range l.Types {
		if aceitos[g] {
			return true
		}
	}
	return false
}
