package config

import "testing"

func TestValorEnv(t *testing.T) {
	casos := map[string]string{
		"dev                         # dev | prod (prod exige API_KEYS)": "dev",
		"AIzaSyABC--xyz   # chave do Google":                             "AIzaSyABC--xyz",
		"*   # em produção: https://site.com.br":                         "*",
		`"com # dentro"  # fora`:                                         "com # dentro",
		"'aspas simples'":                                                "aspas simples",
		"http://localhost:8100/#frag":                                    "http://localhost:8100/#frag",
		"false # atrás de proxy":                                         "false",
		"   # só comentário":                                             "",
		"":                                                               "",
	}
	for in, esperado := range casos {
		if got := valorEnv(in); got != esperado {
			t.Errorf("valorEnv(%q) = %q, esperado %q", in, got, esperado)
		}
	}
}
