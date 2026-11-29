// Package banco abre a conexão com o PostgreSQL e aplica as migrações.
package banco

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq" // driver do PostgreSQL
)

//go:embed migracoes/*.sql
var migracoes embed.FS

// Abrir conecta ao banco, espera ele responder e aplica as migrações pendentes.
func Abrir(ctx context.Context, url string) (*sql.DB, error) {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return nil, err
	}
	// Plano gratuito do Neon: poucas conexões bastam, e ele fecha as paradas.
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxIdleTime(4 * time.Minute)

	// O banco gratuito pode estar "dormindo": tenta por até 30 segundos.
	prazo, cancelar := context.WithTimeout(ctx, 30*time.Second)
	defer cancelar()
	for {
		if err = db.PingContext(prazo); err == nil {
			break
		}
		select {
		case <-prazo.Done():
			db.Close()
			return nil, fmt.Errorf("banco não respondeu: %w", err)
		case <-time.After(time.Second):
		}
	}

	if err := Migrar(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// trava é o número da trava das migrações no PostgreSQL (qualquer um, sempre o mesmo).
const trava = 7_303_101

// Migrar aplica, em ordem e cada uma numa transação, as migrações ainda não aplicadas.
// Os arquivos se chamam 001_nome.sql, 002_nome.sql...
//
// Várias instâncias subindo juntas (ex.: o deploy novo do Render enquanto o antigo ainda
// roda) não brigam: cada migração trava com pg_advisory_xact_lock dentro da própria
// transação, confere de novo se já foi aplicada e só então aplica. A trava de transação
// funciona também pelo pooler do Neon (PgBouncer em modo transação); a trava de sessão
// que era usada antes não funciona por ele, e dois processos chegaram a aplicar a mesma
// migração ao mesmo tempo.
func Migrar(ctx context.Context, banco *sql.DB) error {
	arquivos, err := fs.Glob(migracoes, "migracoes/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(arquivos)

	for _, arquivo := range arquivos {
		nome := strings.TrimPrefix(arquivo, "migracoes/")
		versao, err := strconv.Atoi(strings.SplitN(nome, "_", 2)[0])
		if err != nil {
			return fmt.Errorf("migração com nome inválido: %s", nome)
		}
		conteudo, err := migracoes.ReadFile(arquivo)
		if err != nil {
			return err
		}
		aplicou, err := aplicar(ctx, banco, versao, string(conteudo))
		if err != nil {
			return fmt.Errorf("migração %s: %w", nome, err)
		}
		if aplicou {
			slog.Info("migração aplicada", "arquivo", nome)
		}
	}
	return nil
}

// aplicar roda uma migração se ela ainda não foi aplicada, tudo numa transação travada.
func aplicar(ctx context.Context, banco *sql.DB, versao int, conteudo string) (bool, error) {
	tx, err := banco.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() // sem efeito depois do Commit

	// espera quem estiver migrando; a trava solta sozinha no fim da transação
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, trava); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS migracoes (
		versao INT PRIMARY KEY,
		aplicada_em TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return false, err
	}
	var existe bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM migracoes WHERE versao = $1)`, versao).Scan(&existe); err != nil {
		return false, err
	}
	if existe {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, conteudo); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO migracoes (versao) VALUES ($1)`, versao); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
