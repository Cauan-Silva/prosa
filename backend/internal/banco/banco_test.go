package banco

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"sync"
	"testing"
)

// Precisa de um PostgreSQL (como os testes de ponta a ponta):
//
//	PROSA_TESTE_BANCO="postgres://postgres@localhost:5432/postgres?sslmode=disable" go test ./...
func TestVariasInstanciasMigrandoJuntas(t *testing.T) {
	base := os.Getenv("PROSA_TESTE_BANCO")
	if base == "" {
		t.Skip("defina PROSA_TESTE_BANCO para rodar os testes com banco")
	}
	admin, err := sql.Open("postgres", base)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	nome := fmt.Sprintf("prosa_teste_migrar_%d", os.Getpid())
	_, _ = admin.Exec("DROP DATABASE IF EXISTS " + nome + " WITH (FORCE)")
	if _, err := admin.Exec("CREATE DATABASE " + nome); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP DATABASE IF EXISTS " + nome + " WITH (FORCE)") })
	u, _ := url.Parse(base)
	u.Path = "/" + nome

	// Seis "instâncias", cada uma com o próprio pool de conexões, sobem juntas num banco vazio.
	const instancias = 6
	var wg sync.WaitGroup
	erros := make(chan error, instancias)
	for i := 0; i < instancias; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			db, err := sql.Open("postgres", u.String())
			if err != nil {
				erros <- err
				return
			}
			defer db.Close()
			erros <- Migrar(context.Background(), db)
		}()
	}
	wg.Wait()
	close(erros)
	for err := range erros {
		if err != nil {
			t.Fatalf("uma instância falhou: %v", err)
		}
	}

	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	arquivos, _ := fs.Glob(migracoes, "migracoes/*.sql")
	var aplicadas int
	if err := db.QueryRow(`SELECT count(*) FROM migracoes`).Scan(&aplicadas); err != nil {
		t.Fatal(err)
	}
	if aplicadas != len(arquivos) {
		t.Errorf("aplicadas %d de %d migrações", aplicadas, len(arquivos))
	}
	// rodar de novo não faz nada
	if err := Migrar(context.Background(), db); err != nil {
		t.Errorf("segunda vez: %v", err)
	}
}
