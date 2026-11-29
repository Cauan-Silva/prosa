package config

import (
	"strings"
	"testing"
)

// base deixa o mínimo para Ler funcionar e limpa o que os testes mexem.
func base(t *testing.T) {
	t.Helper()
	t.Setenv("AMBIENTE", "producao")
	t.Setenv("JWT_SEGREDO", strings.Repeat("s", 40))
	for _, v := range []string{"SMTP_HOST", "SMTP_PORTA", "SMTP_USUARIO", "SMTP_SENHA", "SMTP_REMETENTE", "ENDERECO_SITE", "ENDERECO_PUBLICO", "RENDER_EXTERNAL_URL"} {
		t.Setenv(v, "")
	}
}

func TestEmailBemConfigurado(t *testing.T) {
	base(t)
	t.Setenv("SMTP_HOST", "smtp.gmail.com")
	t.Setenv("SMTP_USUARIO", "prosa@exemplo.com")
	t.Setenv("RENDER_EXTERNAL_URL", "https://prosa.onrender.com/")
	c, err := Ler()
	if err != nil {
		t.Fatal(err)
	}
	if !c.TemSMTP() || c.SMTPPorta != 587 || c.SMTPRemetente != "prosa@exemplo.com" || c.EnderecoSite != "https://prosa.onrender.com" {
		t.Errorf("configuração inesperada: %+v", c)
	}
	if len(c.AvisosEmail) != 0 {
		t.Errorf("não esperava avisos: %v", c.AvisosEmail)
	}
}

func TestErroNoEmailNaoDerrubaOServidor(t *testing.T) {
	casos := map[string]map[string]string{
		"porta inválida usa 587": {"SMTP_HOST": "smtp.gmail.com", "SMTP_USUARIO": "a@exemplo.com", "ENDERECO_SITE": "https://p.com", "SMTP_PORTA": "587 "},
		"porta com texto":        {"SMTP_HOST": "smtp.gmail.com", "SMTP_USUARIO": "a@exemplo.com", "ENDERECO_SITE": "https://p.com", "SMTP_PORTA": "porta"},
		"sem remetente":          {"SMTP_HOST": "smtp.gmail.com", "ENDERECO_SITE": "https://p.com"},
		"remetente inválido":     {"SMTP_HOST": "smtp.gmail.com", "SMTP_REMETENTE": "Prosa sem email", "ENDERECO_SITE": "https://p.com"},
		"sem endereço do site":   {"SMTP_HOST": "smtp.gmail.com", "SMTP_USUARIO": "a@exemplo.com"},
	}
	for nome, vars := range casos {
		t.Run(nome, func(t *testing.T) {
			base(t)
			for k, v := range vars {
				t.Setenv(k, v)
			}
			c, err := Ler()
			if err != nil {
				t.Fatalf("o servidor não pode parar por causa do e-mail: %v", err)
			}
			if c.SMTPPorta != 587 {
				t.Errorf("porta: %d", c.SMTPPorta)
			}
			if nome != "porta inválida usa 587" && len(c.AvisosEmail) == 0 {
				t.Error("esperava um aviso no log")
			}
		})
	}
}
