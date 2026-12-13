package usuarios

import (
	"errors"
	"net/http"

	"github.com/Cauan-Silva/prosa/internal/api"
	"github.com/Cauan-Silva/prosa/internal/auth"
)

// CodigoApp é chamado pelo site, já logado no navegador, quando a pessoa confirma
// "Entrar no app": devolve o código que o navegador entrega ao app pelo link prosa://login.
func (s *Servico) CodigoApp(w http.ResponseWriter, r *http.Request) error {
	var p struct {
		Desafio string `json:"desafio"`
	}
	if err := api.Ler(r, &p); err != nil {
		return err
	}
	if !auth.DesafioValido(p.Desafio) {
		return api.NovoErro(http.StatusBadRequest, "Esse link de login do app está incompleto. Tente de novo pelo app.")
	}
	codigo, err := s.emissor.EmitirCodigoApp(api.Quem(r).UsuarioID, p.Desafio)
	if err != nil {
		return err
	}
	api.Responder(w, http.StatusOK, map[string]string{"codigo": codigo})
	return nil
}

// EntrarApp é chamado pelo app com o código e o verificador: devolve um login normal.
func (s *Servico) EntrarApp(w http.ResponseWriter, r *http.Request) error {
	var p struct {
		Codigo      string `json:"codigo"`
		Verificador string `json:"verificador"`
	}
	if err := api.Ler(r, &p); err != nil {
		return err
	}
	id, err := s.emissor.TrocarCodigoApp(p.Codigo, p.Verificador)
	if errors.Is(err, auth.ErrCodigoAppVencido) {
		return api.NovoErro(http.StatusUnauthorized, "O login pelo navegador demorou demais. Tente de novo.")
	}
	if err != nil {
		return api.NovoErro(http.StatusUnauthorized, "Não deu para entrar pelo navegador. Tente de novo.")
	}
	u, err := s.Buscar(r.Context(), id)
	if err != nil {
		return err
	}
	return s.responderComToken(w, r, http.StatusOK, u)
}
