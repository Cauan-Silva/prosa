package usuarios

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Cauan-Silva/prosa/internal/api"
	"github.com/Cauan-Silva/prosa/internal/email"
)

// Quanto tempo o link de recuperação vale (o texto do e-mail diz "1 hora").
const ValidadeRecuperacao = time.Hour

// UsarRecuperacao diz por onde mandar os e-mails e qual é o endereço do site
// que vai no link (ex.: https://prosa.exemplo.com). Nunca vem do pedido: um
// cabeçalho Host falso faria o link apontar para o site de outra pessoa.
func (s *Servico) UsarRecuperacao(carteiro email.Carteiro, site string) {
	s.carteiro = carteiro
	s.site = strings.TrimRight(site, "/")
}

type pedidoEsqueci struct {
	Email string `json:"email"`
}

// EsqueciSenha manda o link de recuperação. A resposta é sempre a mesma, exista ou
// não a conta, e o e-mail sai em segundo plano: nem o texto nem o tempo da resposta
// contam a ninguém quais e-mails têm conta no Prosa.
func (s *Servico) EsqueciSenha(w http.ResponseWriter, r *http.Request) error {
	var p pedidoEsqueci
	if err := api.Ler(r, &p); err != nil {
		return err
	}
	endereco := strings.ToLower(strings.TrimSpace(p.Email))
	if len(endereco) > 160 || !emailValido(endereco) {
		return api.NovoErro(http.StatusBadRequest, "Informe um e-mail válido.")
	}
	ctx := context.WithoutCancel(r.Context())
	s.recuperando.Add(1)
	go func() {
		defer s.recuperando.Done()
		defer func() {
			// um erro no envio nunca pode derrubar o servidor
			if r := recover(); r != nil {
				slog.Error("recuperação de senha: falha inesperada", "erro", r)
			}
		}()
		s.mandarRecuperacao(ctx, endereco)
	}()
	api.Responder(w, http.StatusAccepted, map[string]string{
		"mensagem": "Se existir uma conta com esse e-mail, enviamos um link para criar uma senha nova.",
	})
	return nil
}

// EsperarRecuperacoes espera os e-mails de recuperação em andamento (usado nos testes).
func (s *Servico) EsperarRecuperacoes() { s.recuperando.Wait() }

func (s *Servico) mandarRecuperacao(ctx context.Context, endereco string) {
	ctx, cancelar := context.WithTimeout(ctx, time.Minute)
	defer cancelar()

	var id int64
	var nome string
	err := s.db.QueryRowContext(ctx, `SELECT id, nome_exibicao FROM usuarios WHERE lower(email) = $1`, endereco).Scan(&id, &nome)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		slog.Error("recuperação de senha: buscar conta", "erro", err)
		return
	}

	token, hash, err := novoCodigoRecuperacao()
	if err != nil {
		slog.Error("recuperação de senha: gerar código", "erro", err)
		return
	}
	// No máximo um e-mail a cada 2 minutos por conta (ninguém enche a caixa de outra pessoa);
	// o link novo substitui os anteriores.
	res, err := s.db.ExecContext(ctx, `
		WITH recente AS (
			SELECT 1 FROM recuperacoes_senha WHERE usuario_id = $1 AND criado_em > now() - interval '2 minutes'
		), velhos AS (
			DELETE FROM recuperacoes_senha WHERE usuario_id = $1 AND NOT EXISTS (SELECT 1 FROM recente)
		)
		INSERT INTO recuperacoes_senha (token_hash, usuario_id, expira_em)
		SELECT $2::bytea, $1, now() + make_interval(secs => $3::float8) WHERE NOT EXISTS (SELECT 1 FROM recente)`,
		id, hash, ValidadeRecuperacao.Seconds())
	if err != nil {
		slog.Error("recuperação de senha: guardar código", "erro", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}

	link := s.site + "/redefinir-senha#t=" + token
	texto := fmt.Sprintf(`Oi, %s!

Alguém pediu para trocar a senha da sua conta no Prosa. Para escolher uma senha nova, abra o link abaixo. Ele vale por 1 hora e só funciona uma vez:

%s

Se não foi você, pode ignorar este e-mail: sua senha continua a mesma.
`, nome, link)
	if err := s.carteiro.Enviar(ctx, endereco, "Crie uma senha nova no Prosa", texto); err != nil {
		slog.Error("recuperação de senha: enviar e-mail", "erro", err)
	}
}

// novoCodigoRecuperacao gera o código do link (32 bytes aleatórios) e o hash que vai para o banco.
func novoCodigoRecuperacao() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	return token, hashCodigo(token), nil
}

func hashCodigo(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

type pedidoRedefinir struct {
	Token string `json:"token"`
	Senha string `json:"senha"`
}

// RedefinirSenha troca a senha com o código do link e já deixa a pessoa logada.
func (s *Servico) RedefinirSenha(w http.ResponseWriter, r *http.Request) error {
	var p pedidoRedefinir
	if err := api.Ler(r, &p); err != nil {
		return err
	}
	invalido := api.NovoErro(http.StatusBadRequest, "Esse link de recuperação é inválido ou já venceu. Peça um novo.")
	p.Token = strings.TrimSpace(p.Token)
	if len(p.Token) != 43 {
		return invalido
	}
	if err := validarSenha(p.Senha); err != nil {
		return err
	}
	novoHash, err := s.hash(p.Senha)
	if err != nil {
		return err
	}
	// Apagar e trocar a senha num comando só: o código não serve duas vezes,
	// nem com dois pedidos chegando juntos.
	var u Usuario
	err = s.db.QueryRowContext(r.Context(), `
		WITH usado AS (
			DELETE FROM recuperacoes_senha WHERE token_hash = $1 RETURNING usuario_id, expira_em
		)
		UPDATE usuarios SET senha_hash = $2
		FROM usado WHERE usuarios.id = usado.usuario_id AND usado.expira_em > now()
		RETURNING usuarios.id, usuarios.nome_usuario, usuarios.nome_exibicao, usuarios.email, usuarios.criado_em`,
		hashCodigo(p.Token), novoHash).Scan(&u.ID, &u.NomeUsuario, &u.NomeExibicao, &u.Email, &u.CriadoEm)
	if errors.Is(err, sql.ErrNoRows) {
		return invalido
	}
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(r.Context(), `DELETE FROM recuperacoes_senha WHERE usuario_id = $1`, u.ID); err != nil {
		slog.Warn("recuperação de senha: apagar outros links", "erro", err)
	}
	return s.responderComToken(w, r, http.StatusOK, u)
}
