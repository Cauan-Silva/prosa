package email

import (
	"io"
	"mime/quotedprintable"
	"strings"
	"testing"
	"time"
)

func TestMontarMensagem(t *testing.T) {
	quando := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	texto := "Olá, Cauan!\nAbra o link: https://prosa.exemplo.com/redefinir-senha#t=" + strings.Repeat("a", 43) + "\n"
	msg, err := Montar("Prosa <nao-responda@exemplo.com>", "cauan@exemplo.com", "Recuperação de senha", texto, quando)
	if err != nil {
		t.Fatal(err)
	}
	cabecalhos, corpo, ok := strings.Cut(string(msg), "\r\n\r\n")
	if !ok {
		t.Fatalf("sem separação entre cabeçalho e corpo: %q", msg)
	}
	for _, esperado := range []string{
		"From: Prosa <nao-responda@exemplo.com>",
		"To: cauan@exemplo.com",
		"Subject: =?utf-8?q?Recupera=C3=A7=C3=A3o_de_senha?=",
		"Content-Type: text/plain; charset=utf-8",
	} {
		if !strings.Contains(cabecalhos, esperado) {
			t.Errorf("faltou %q em:\n%s", esperado, cabecalhos)
		}
	}
	decodificado, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(corpo)))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.ReplaceAll(string(decodificado), "\r\n", "\n"); got != texto {
		t.Errorf("corpo decodificado diferente:\n%q\n%q", got, texto)
	}
}

func TestMontarRecusaQuebraDeLinhaNoCabecalho(t *testing.T) {
	if _, err := Montar("a@exemplo.com", "b@exemplo.com\r\nBcc: c@exemplo.com", "oi", "x", time.Now()); err == nil {
		t.Error("deveria recusar um destinatário com quebra de linha")
	}
}
