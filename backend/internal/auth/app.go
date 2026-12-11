package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

// Login do app pelo navegador: o app abre o site no navegador, a pessoa (já logada lá)
// confirma, e o site devolve ao app um código curto. O código só vale com o "verificador",
// um segredo que nunca sai do celular (o site só vê o desafio, que é o SHA-256 dele, como
// no PKCE do OAuth). Assim, outro app que pegue o link prosa://login não consegue usá-lo.

// DuracaoCodigoApp é quanto tempo o código vale depois de a pessoa confirmar.
const DuracaoCodigoApp = 2 * time.Minute

// Prefixo próprio: um código nunca passa por token de login, nem o contrário.
const prefixoCodigoApp = "app1"

var (
	ErrCodigoAppInvalido = errors.New("código do app inválido")
	ErrCodigoAppVencido  = errors.New("código do app vencido")

	// Desafio e verificador em base64url sem "=": 43 caracteres são 32 bytes.
	base64urlValido = regexp.MustCompile(`^[A-Za-z0-9_-]{43,128}$`)
)

type dadosCodigoApp struct {
	Sub     int64  `json:"sub"`
	Desafio string `json:"des"`
	Exp     int64  `json:"exp"`
}

// DesafioValido confere o formato do desafio mandado pelo app.
func DesafioValido(desafio string) bool { return base64urlValido.MatchString(desafio) }

// DesafioDe calcula o desafio de um verificador: base64url(SHA-256(verificador)).
func DesafioDe(verificador string) string {
	soma := sha256.Sum256([]byte(verificador))
	return b64url.EncodeToString(soma[:])
}

// EmitirCodigoApp cria o código que o navegador entrega ao app.
func (e *Emissor) EmitirCodigoApp(usuarioID int64, desafio string) (string, error) {
	if usuarioID <= 0 || !DesafioValido(desafio) {
		return "", ErrCodigoAppInvalido
	}
	corpo, err := json.Marshal(dadosCodigoApp{
		Sub:     usuarioID,
		Desafio: desafio,
		Exp:     e.agora().Add(DuracaoCodigoApp).Unix(),
	})
	if err != nil {
		return "", err
	}
	semAssinatura := prefixoCodigoApp + "." + b64url.EncodeToString(corpo)
	return semAssinatura + "." + e.assinar(semAssinatura), nil
}

// TrocarCodigoApp confere o código e o verificador e devolve de quem é o login.
func (e *Emissor) TrocarCodigoApp(codigo, verificador string) (int64, error) {
	partes := strings.Split(codigo, ".")
	if len(partes) != 3 || partes[0] != prefixoCodigoApp || !base64urlValido.MatchString(verificador) {
		return 0, ErrCodigoAppInvalido
	}
	esperada := e.assinar(partes[0] + "." + partes[1])
	if !hmac.Equal([]byte(esperada), []byte(partes[2])) {
		return 0, ErrCodigoAppInvalido
	}
	corpo, err := b64url.DecodeString(partes[1])
	if err != nil {
		return 0, ErrCodigoAppInvalido
	}
	var d dadosCodigoApp
	if err := json.Unmarshal(corpo, &d); err != nil || d.Sub <= 0 {
		return 0, ErrCodigoAppInvalido
	}
	if e.agora().Unix() >= d.Exp {
		return 0, ErrCodigoAppVencido
	}
	if subtle.ConstantTimeCompare([]byte(DesafioDe(verificador)), []byte(d.Desafio)) != 1 {
		return 0, ErrCodigoAppInvalido
	}
	return d.Sub, nil
}
