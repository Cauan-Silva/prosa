// Package email manda e-mails de texto simples (por enquanto, só o de recuperar a senha).
package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Carteiro entrega um e-mail de texto.
type Carteiro interface {
	Enviar(ctx context.Context, para, assunto, texto string) error
}

// Log não manda nada: só anota no log. Em desenvolvimento (MostrarTexto) o texto inteiro
// vai para o log, para dar para clicar no link sem um servidor de e-mail.
type Log struct {
	MostrarTexto bool
}

func (l Log) Enviar(_ context.Context, para, assunto, texto string) error {
	if l.MostrarTexto {
		slog.Info("e-mail (sem SMTP configurado, só no log)", "para", para, "assunto", assunto, "texto", texto)
		return nil
	}
	slog.Warn("e-mail não enviado: configure SMTP_HOST", "assunto", assunto)
	return nil
}

// SMTP manda pelo servidor de e-mail configurado (Brevo, Resend, Gmail, Amazon SES...).
// Na porta 465 a conexão já começa criptografada; nas outras é obrigatório o STARTTLS.
type SMTP struct {
	Host      string
	Porta     int
	Usuario   string
	Senha     string
	Remetente string // "Prosa <nao-responda@exemplo.com>" ou só o endereço
}

func (s SMTP) Enviar(ctx context.Context, para, assunto, texto string) error {
	de, err := mail.ParseAddress(s.Remetente)
	if err != nil {
		return fmt.Errorf("SMTP_REMETENTE inválido: %w", err)
	}
	mensagem, err := Montar(de.String(), para, assunto, texto, time.Now())
	if err != nil {
		return err
	}

	endereco := net.JoinHostPort(s.Host, strconv.Itoa(s.Porta))
	discador := &net.Dialer{Timeout: 15 * time.Second}
	tlsCfg := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if s.Porta == 465 {
		conn, err = (&tls.Dialer{NetDialer: discador, Config: tlsCfg}).DialContext(ctx, "tcp", endereco)
	} else {
		conn, err = discador.DialContext(ctx, "tcp", endereco)
	}
	if err != nil {
		return err
	}
	if prazo, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(prazo)
	} else {
		_ = conn.SetDeadline(time.Now().Add(time.Minute))
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()

	if s.Porta != 465 {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("o servidor SMTP não oferece STARTTLS")
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return err
		}
	}
	if s.Usuario != "" {
		if err := c.Auth(smtp.PlainAuth("", s.Usuario, s.Senha, s.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(de.Address); err != nil {
		return err
	}
	if err := c.Rcpt(para); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(mensagem); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// Montar escreve a mensagem (cabeçalhos + corpo em UTF-8 quoted-printable, linhas com CRLF).
func Montar(de, para, assunto, texto string, quando time.Time) ([]byte, error) {
	if strings.ContainsAny(de+para+assunto, "\r\n") {
		return nil, errors.New("quebra de linha num cabeçalho do e-mail")
	}
	var b bytes.Buffer
	cabecalho := func(nome, valor string) { b.WriteString(nome + ": " + valor + "\r\n") }
	cabecalho("From", de)
	cabecalho("To", para)
	cabecalho("Subject", mime.QEncoding.Encode("utf-8", assunto))
	cabecalho("Date", quando.Format(time.RFC1123Z))
	cabecalho("MIME-Version", "1.0")
	cabecalho("Content-Type", "text/plain; charset=utf-8")
	cabecalho("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(texto)); err != nil {
		return nil, err
	}
	if err := qp.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
