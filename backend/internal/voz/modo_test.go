package voz

import "testing"

func TestModoDaSala(t *testing.T) {
	casos := []struct {
		nome                   string
		atual                  string
		total, max             int
		tela, telaPeloServidor bool
		esperado               string
	}{
		{"sala pequena fica direto", modoDireto, 3, 5, false, true, modoDireto},
		{"passou do limite vai pro servidor", modoDireto, 6, 5, false, true, modoSFU},
		{"tela em sala pequena vai pro servidor", modoDireto, 2, 5, true, true, modoSFU},
		{"tela sem servidor alcançável fica direto", modoDireto, 2, 5, true, false, modoDireto},
		{"parou a tela: volta pro direto", modoSFU, 3, 5, false, true, modoDireto},
		{"no limite exato mantém o servidor (folga)", modoSFU, 5, 5, false, true, modoSFU},
		{"no limite exato mantém o direto", modoDireto, 5, 5, false, true, modoDireto},
		{"sem modo direto é sempre servidor", modoSFU, 1, 0, false, false, modoSFU},
	}
	for _, c := range casos {
		if got := modoPara(c.atual, c.total, c.max, c.tela, c.telaPeloServidor); got != c.esperado {
			t.Errorf("%s: veio %q, esperava %q", c.nome, got, c.esperado)
		}
	}
}
