package busca

import (
	"net/url"
	"testing"
)

func parse(q string) (Params, error) {
	v, _ := url.ParseQuery(q)
	return ParseParams(v, Limites{Padrao: 10, Max: 60})
}

func TestValidacaoAceita(t *testing.T) {
	casos := []string{
		"cidade=Campinas&estado=SP",
		"cidade=Campinas&estado=sp&bairro=Cambuí&limite=5",
		"lat=-22.9&lng=-47.06",
		"lat=-22,9&lng=-47,06&limite=20&raio=2000",
		"cep=13025-000",
		"cep=13025000&nome=Confraria da Barba",
		"cidade=Campinas&endereco=Rua Padre Almeida 238",
		"q=barbearia&cidade=Santos&fotos=0",
	}
	for _, q := range casos {
		if _, err := parse(q); err != nil {
			t.Errorf("%q deveria ser aceito: %v", q, err)
		}
	}
}

func TestValidacaoRejeita(t *testing.T) {
	casos := []struct{ q, campo string }{
		{"", "cidade"},
		{"q=barbearia", "cidade"},
		{"bairro=Cambuí", "cidade"},
		{"cidade=Campinas&limite=0", "limite"},
		{"cidade=Campinas&limite=61", "limite"},
		{"cidade=Campinas&limite=abc", "limite"},
		{"cidade=Campinas&estado=XX", "estado"},
		{"cep=1234", "cep"},
		{"lat=-22.9", "lat"},
		{"lng=-47.06", "lat"},
		{"lat=100&lng=-47", "lat"},
		{"lat=-22&lng=200", "lng"},
		{"lat=abc&lng=-47", "lat"},
		{"lat=-22&lng=-47&raio=50", "raio"},
		{"lat=-22&lng=-47&raio=99999", "raio"},
		{"cidade=Campinas&fotos=9", "fotos"},
		{"cidade=Campinas&foto_largura=50", "foto_largura"},
		{"cidade=Campinas&ordenar=perto", "ordenar"},
		{"cidade=Campinas&ordenar=distancia", "ordenar"},
		{"cidade=" + string(make([]rune, 0)) + "x" + repeat("a", 100), "cidade"},
	}
	for _, c := range casos {
		_, err := parse(c.q)
		ep, ok := err.(ErroParams)
		if !ok {
			t.Errorf("%q deveria falhar", c.q)
			continue
		}
		if _, tem := ep[c.campo]; !tem {
			t.Errorf("%q: esperava erro em %q, veio %v", c.q, c.campo, ep)
		}
	}
}

func TestValidacaoJuntaVariosErros(t *testing.T) {
	_, err := parse("cidade=Campinas&limite=99&estado=ZZ&cep=1")
	ep, _ := err.(ErroParams)
	if len(ep) != 3 {
		t.Errorf("esperava 3 erros, veio %v", ep)
	}
}

func TestPadroesENormalizacao(t *testing.T) {
	p, err := parse("cidade= Campinas  &estado=sp&lat=-22,9&lng=-47,06")
	if err != nil {
		t.Fatal(err)
	}
	if p.Cidade != "Campinas" || p.Estado != "SP" || p.Limite != 10 || p.Fotos != 3 || p.FotoLargura != 600 ||
		p.Raio != 5000 || p.RaioInformado || p.Ordenar != "distancia" || p.Lat == nil || *p.Lat != -22.9 {
		t.Errorf("padrões inesperados: %+v", p)
	}
	p, _ = parse("cidade=Campinas")
	if p.Ordenar != "relevancia" {
		t.Errorf("sem geo o padrão é relevância, veio %s", p.Ordenar)
	}
}

func TestTextoBusca(t *testing.T) {
	casos := []struct {
		q    string
		want string
	}{
		{"cidade=Campinas&estado=SP", "salão de cabeleireiro em Campinas - SP"},
		{"q=barbearia&cidade=Campinas&estado=SP&bairro=Cambuí", "barbearia em Cambuí, Campinas - SP"},
		{"nome=Confraria da Barba&cidade=Campinas&estado=SP", "Confraria da Barba em Campinas - SP"},
		{"cep=13025-000", "salão de cabeleireiro em CEP 13025-000"},
		{"cidade=Campinas&endereco=Rua Padre Almeida, 238", "salão de cabeleireiro em Rua Padre Almeida, 238, Campinas"},
		{"lat=-22.9&lng=-47", "salão de cabeleireiro"},
	}
	for _, c := range casos {
		p, err := parse(c.q)
		if err != nil {
			t.Fatalf("%q: %v", c.q, err)
		}
		if got := textoBusca(p); got != c.want {
			t.Errorf("%q → %q, esperado %q", c.q, got, c.want)
		}
	}
}

func repeat(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}
