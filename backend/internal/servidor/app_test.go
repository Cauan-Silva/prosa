package servidor

import (
	"testing"

	"github.com/Cauan-Silva/prosa/internal/auth"
)

func TestEntrarNoAppPeloNavegador(t *testing.T) {
	srv, _ := ambiente(t)
	ana := cadastrar(t, srv.URL, "ana")
	app := &cliente{t: t, base: srv.URL}

	const verificador = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	desafio := auth.DesafioDe(verificador)

	// Sem login no navegador não sai código; desafio torto também não.
	app.esperar(401, "POST", "/api/app/codigo", map[string]string{"desafio": desafio}, nil)
	ana.esperar(400, "POST", "/api/app/codigo", map[string]string{"desafio": "curto"}, nil)

	var r struct {
		Codigo string `json:"codigo"`
	}
	ana.esperar(200, "POST", "/api/app/codigo", map[string]string{"desafio": desafio}, &r)
	if r.Codigo == "" {
		t.Fatal("veio sem código")
	}

	// Sem o verificador certo (quem só pegou o link), não entra.
	app.esperar(401, "POST", "/api/app/entrar", map[string]string{
		"codigo": r.Codigo, "verificador": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	}, nil)

	var login struct {
		Token   string `json:"token"`
		Usuario struct {
			ID int64 `json:"id"`
		} `json:"usuario"`
	}
	app.esperar(200, "POST", "/api/app/entrar", map[string]string{"codigo": r.Codigo, "verificador": verificador}, &login)
	if login.Usuario.ID != ana.id || login.Token == "" {
		t.Fatalf("esperava o login da ana (%d), veio %+v", ana.id, login)
	}
	app.token = login.Token
	app.esperar(200, "GET", "/api/eu", nil, nil)
}
