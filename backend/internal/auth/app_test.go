package auth

import (
	"errors"
	"testing"
	"time"
)

const verificadorTeste = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"

func TestCodigoAppIdaEVolta(t *testing.T) {
	e := NovoEmissor([]byte("um-segredo-de-teste-com-32-caracteres!"))
	desafio := DesafioDe(verificadorTeste)
	// Exemplo do RFC 7636 (PKCE), apêndice B.
	if desafio != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("desafio errado: %s", desafio)
	}
	codigo, err := e.EmitirCodigoApp(7, desafio)
	if err != nil {
		t.Fatal(err)
	}
	id, err := e.TrocarCodigoApp(codigo, verificadorTeste)
	if err != nil || id != 7 {
		t.Fatalf("esperava o usuário 7, veio %d (%v)", id, err)
	}
}

func TestCodigoAppSemOVerificadorCertoNaoVale(t *testing.T) {
	e := NovoEmissor([]byte("um-segredo-de-teste-com-32-caracteres!"))
	codigo, _ := e.EmitirCodigoApp(7, DesafioDe(verificadorTeste))
	outro := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	if _, err := e.TrocarCodigoApp(codigo, outro); !errors.Is(err, ErrCodigoAppInvalido) {
		t.Errorf("outro verificador deveria ser recusado, veio %v", err)
	}
}

func TestCodigoAppVence(t *testing.T) {
	e := NovoEmissor([]byte("um-segredo-de-teste-com-32-caracteres!"))
	agora := time.Unix(1_700_000_000, 0)
	e.agora = func() time.Time { return agora }
	codigo, _ := e.EmitirCodigoApp(7, DesafioDe(verificadorTeste))
	agora = agora.Add(DuracaoCodigoApp)
	if _, err := e.TrocarCodigoApp(codigo, verificadorTeste); !errors.Is(err, ErrCodigoAppVencido) {
		t.Errorf("deveria ter vencido, veio %v", err)
	}
}

func TestCodigoAppETokenNaoSeMisturam(t *testing.T) {
	e := NovoEmissor([]byte("um-segredo-de-teste-com-32-caracteres!"))
	codigo, _ := e.EmitirCodigoApp(7, DesafioDe(verificadorTeste))
	if _, err := e.Conferir(codigo); err == nil {
		t.Error("o código do app não pode servir de login")
	}
	token, _ := e.Emitir(Identidade{UsuarioID: 7, Nome: "x"})
	if _, err := e.TrocarCodigoApp(token, verificadorTeste); err == nil {
		t.Error("um token de login não pode servir de código do app")
	}
	outroSegredo := NovoEmissor([]byte("outro-segredo-de-teste-com-32-caracteres"))
	if _, err := outroSegredo.TrocarCodigoApp(codigo, verificadorTeste); err == nil {
		t.Error("código assinado com outro segredo não pode valer")
	}
}

func TestDesafioComFormatoErradoNaoGeraCodigo(t *testing.T) {
	e := NovoEmissor([]byte("um-segredo-de-teste-com-32-caracteres!"))
	for _, d := range []string{"", "curto", "tem espaço e é grande o bastante para passar do limite..."} {
		if _, err := e.EmitirCodigoApp(7, d); err == nil {
			t.Errorf("desafio %q deveria ser recusado", d)
		}
	}
}
