package servidor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Cauan-Silva/prosa/internal/arquivos"
	"github.com/Cauan-Silva/prosa/internal/auth"
	"github.com/Cauan-Silva/prosa/internal/eventos"
)

// carteiroFalso guarda os e-mails em vez de mandar.
type carteiroFalso struct {
	mu       sync.Mutex
	enviados []emailEnviado
}

type emailEnviado struct{ para, assunto, texto string }

func (c *carteiroFalso) Enviar(_ context.Context, para, assunto, texto string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enviados = append(c.enviados, emailEnviado{para, assunto, texto})
	return nil
}

func (c *carteiroFalso) todos() []emailEnviado {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]emailEnviado(nil), c.enviados...)
}

func codigoDoLink(t *testing.T, texto string) string {
	t.Helper()
	const marca = "https://prosa.exemplo.com/redefinir-senha#t="
	i := strings.Index(texto, marca)
	if i < 0 {
		t.Fatalf("o e-mail não tem o link: %s", texto)
	}
	return strings.Fields(texto[i+len(marca):])[0]
}

func TestRecuperarSenha(t *testing.T) {
	db := bancoDeTeste(t)
	hub := eventos.NovoHub()
	pasta, err := arquivos.NovaPasta(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	carteiro := &carteiroFalso{}
	rotas, sv := Novo(Opcoes{
		DB: db, Emissor: auth.NovoEmissor([]byte("segredo-de-teste-com-mais-de-32-caracteres")),
		Publicador: eventos.Local{Hub: hub}, Hub: hub, Armazem: pasta, MaxAnexoMB: 1, Instancia: "teste",
		Telas: http.NotFoundHandler(), LoginPorMinuto: 100,
		Carteiro: carteiro, EnderecoSite: "https://prosa.exemplo.com/",
	})
	srv := httptest.NewServer(rotas)
	t.Cleanup(srv.Close)

	ana := cadastrar(t, srv.URL, "ana")
	anonimo := &cliente{t: t, base: srv.URL}

	// E-mail sem conta: mesma resposta, nenhum e-mail.
	anonimo.esperar(202, "POST", "/api/senha/esqueci", map[string]string{"email": "ninguem@exemplo.com"}, nil)
	anonimo.esperar(400, "POST", "/api/senha/esqueci", map[string]string{"email": "isso não é e-mail"}, nil)
	sv.Usuarios.EsperarRecuperacoes()
	if n := len(carteiro.todos()); n != 0 {
		t.Fatalf("mandou %d e-mails para um endereço sem conta", n)
	}

	// Com conta (maiúsculas e espaços não importam).
	anonimo.esperar(202, "POST", "/api/senha/esqueci", map[string]string{"email": "  ANA@exemplo.com "}, nil)
	sv.Usuarios.EsperarRecuperacoes()
	enviados := carteiro.todos()
	if len(enviados) != 1 || enviados[0].para != "ana@exemplo.com" {
		t.Fatalf("esperava 1 e-mail para ana@exemplo.com, veio %+v", enviados)
	}
	codigo := codigoDoLink(t, enviados[0].texto)

	// Pedir de novo logo em seguida não manda outro e-mail (nem invalida o primeiro link).
	anonimo.esperar(202, "POST", "/api/senha/esqueci", map[string]string{"email": "ana@exemplo.com"}, nil)
	sv.Usuarios.EsperarRecuperacoes()
	if n := len(carteiro.todos()); n != 1 {
		t.Fatalf("esperava continuar com 1 e-mail, veio %d", n)
	}

	// Código errado, senha curta.
	anonimo.esperar(400, "POST", "/api/senha/redefinir", map[string]string{"token": strings.Repeat("x", 43), "senha": "senha-nova-456"}, nil)
	anonimo.esperar(400, "POST", "/api/senha/redefinir", map[string]string{"token": codigo, "senha": "curta"}, nil)

	// Código certo: troca a senha e já entra.
	var r struct {
		Token   string `json:"token"`
		Usuario struct {
			ID int64 `json:"id"`
		} `json:"usuario"`
	}
	anonimo.esperar(200, "POST", "/api/senha/redefinir", map[string]string{"token": codigo, "senha": "senha-nova-456"}, &r)
	if r.Token == "" || r.Usuario.ID != ana.id {
		t.Fatalf("resposta inesperada: %+v", r)
	}

	// O link só vale uma vez.
	anonimo.esperar(400, "POST", "/api/senha/redefinir", map[string]string{"token": codigo, "senha": "outra-senha-789"}, nil)

	// A senha antiga não entra mais; a nova entra.
	anonimo.esperar(401, "POST", "/api/entrar", map[string]string{"login": "ana", "senha": "senha-forte-123"}, nil)
	anonimo.esperar(200, "POST", "/api/entrar", map[string]string{"login": "ana", "senha": "senha-nova-456"}, nil)

	// Link vencido não serve.
	if _, err := db.Exec(`DELETE FROM recuperacoes_senha`); err != nil {
		t.Fatal(err)
	}
	anonimo.esperar(202, "POST", "/api/senha/esqueci", map[string]string{"email": "ana@exemplo.com"}, nil)
	sv.Usuarios.EsperarRecuperacoes()
	enviados = carteiro.todos()
	if len(enviados) != 2 {
		t.Fatalf("esperava o segundo e-mail, veio %d", len(enviados))
	}
	vencido := codigoDoLink(t, enviados[1].texto)
	if _, err := db.Exec(`UPDATE recuperacoes_senha SET expira_em = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	anonimo.esperar(400, "POST", "/api/senha/redefinir", map[string]string{"token": vencido, "senha": "outra-senha-789"}, nil)
}
