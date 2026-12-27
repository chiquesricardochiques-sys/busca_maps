package busca

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// assinador gera URLs de foto assinadas e temporárias: só quem fez uma busca consegue pedir fotos,
// evitando que o endpoint de imagens seja usado de graça por terceiros (cada foto é cobrada pelo Google).
type assinador struct {
	secret []byte
	ttl    time.Duration
	base   string
}

func (a *assinador) sig(ref string, w int, exp int64) string {
	m := hmac.New(sha256.New, a.secret)
	fmt.Fprintf(m, "%s|%d|%d", ref, w, exp)
	return hex.EncodeToString(m.Sum(nil))
}

func (a *assinador) URL(ref string, w int) string {
	exp := time.Now().Add(a.ttl).Unix()
	q := url.Values{}
	q.Set("ref", ref)
	q.Set("w", strconv.Itoa(w))
	q.Set("exp", strconv.FormatInt(exp, 10))
	q.Set("sig", a.sig(ref, w, exp))
	return a.base + "/v1/foto?" + q.Encode()
}

func (a *assinador) Valida(ref string, w int, exp int64, sig string) bool {
	if time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(a.sig(ref, w, exp)), []byte(sig))
}
