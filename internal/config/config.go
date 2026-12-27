// Package config carrega a configuração por variáveis de ambiente (e um .env opcional).
package config

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"buscaapi/internal/modules/busca"
)

type Config struct {
	Porta       string
	Env         string
	CORSOrigens []string
	Busca       busca.Config
}

func carregarDotEnv(caminho string) {
	f, err := os.Open(caminho)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), valorEnv(v)
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return n
	}
	return def
}

func envBool(k string, def bool) bool {
	if b, err := strconv.ParseBool(os.Getenv(k)); err == nil {
		return b
	}
	return def
}

func lista(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func Carregar() Config {
	carregarDotEnv(".env")
	appEnv := env("APP_ENV", "dev")
	porta := env("PORT", "8100")

	secret := env("FOTO_SECRET", "")
	if secret == "" {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		secret = hex.EncodeToString(b)
		slog.Warn("FOTO_SECRET vazio: gerado aleatoriamente; links de foto deixam de valer ao reiniciar")
	}
	return Config{
		Porta:       porta,
		Env:         appEnv,
		CORSOrigens: lista(env("CORS_ORIGENS", "*")),
		Busca: busca.Config{
			GoogleKey:     env("GOOGLE_PLACES_API_KEY", ""),
			GoogleBaseURL: env("GOOGLE_BASE_URL", ""),
			PublicBaseURL: env("PUBLIC_BASE_URL", "http://localhost:"+porta),
			FotoSecret:    secret,
			FotoTTLHoras:  envInt("FOTO_URL_TTL_HORAS", 6),
			APIKeys:       lista(env("API_KEYS", "")),
			Prod:          appEnv == "prod",
			LimitePadrao:  envInt("LIMITE_PADRAO", 10),
			LimiteMax:     envInt("LIMITE_MAX", 60),
			RateBusca:     envInt("RATE_LIMIT_BUSCA_POR_MIN", 60),
			RateFotos:     envInt("RATE_LIMIT_FOTOS_POR_MIN", 600),
			TrustProxy:    envBool("TRUST_PROXY", false),
		},
	}
}

// valorEnv devolve o valor de uma linha do .env sem aspas e sem comentário no fim da linha
// ("dev   # comentário" -> "dev"). O # só começa um comentário quando vem depois de espaço.
func valorEnv(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 0 && (v[0] == '"' || v[0] == '\'') {
		if i := strings.IndexByte(v[1:], v[0]); i >= 0 {
			return v[1 : 1+i]
		}
		return strings.Trim(v, `"'`)
	}
	for i := 0; i < len(v); i++ {
		if v[i] == '#' && (i == 0 || v[i-1] == ' ' || v[i-1] == '\t') {
			v = v[:i]
			break
		}
	}
	return strings.TrimSpace(v)
}
