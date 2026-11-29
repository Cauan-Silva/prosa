package servidor

import "testing"

func TestTrocarNomeDeUsuario(t *testing.T) {
	srv, _ := ambiente(t)
	ana := cadastrar(t, srv.URL, "ana")
	bia := cadastrar(t, srv.URL, "bia")

	var eu struct {
		NomeUsuario string `json:"nomeUsuario"`
	}
	ana.esperar(200, "PATCH", "/api/eu", map[string]string{"nomeUsuario": " @Ana.Souza "}, &eu)
	if eu.NomeUsuario != "ana.souza" {
		t.Fatalf("nome de usuário: %q", eu.NomeUsuario)
	}

	ana.esperar(409, "PATCH", "/api/eu", map[string]string{"nomeUsuario": "BIA"}, nil)
	ana.esperar(400, "PATCH", "/api/eu", map[string]string{"nomeUsuario": "a"}, nil)
	ana.esperar(400, "PATCH", "/api/eu", map[string]string{"nomeUsuario": "ana..souza"}, nil)
	ana.esperar(400, "PATCH", "/api/eu", map[string]string{"nomeUsuario": "com espaço"}, nil)

	// O login aceita o nome novo, e o antigo fica livre para outra pessoa.
	anonimo := &cliente{t: t, base: srv.URL}
	anonimo.esperar(200, "POST", "/api/entrar", map[string]string{"login": "ana.souza", "senha": "senha-forte-123"}, nil)
	anonimo.esperar(401, "POST", "/api/entrar", map[string]string{"login": "ana", "senha": "senha-forte-123"}, nil)
	bia.esperar(200, "PATCH", "/api/eu", map[string]string{"nomeUsuario": "ana"}, nil)
}
