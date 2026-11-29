import { useEffect, useState } from 'react'
import { api } from '../servicos/api.js'
import { navegar } from '../servicos/rota.jsx'
import { useSessao } from '../servicos/sessao.jsx'

// O código vem depois do # (/redefinir-senha#t=...): essa parte do endereço nunca é
// mandada ao servidor, então não fica em logs. Tiramos da barra de endereço logo ao abrir.
const lerCodigo = () => new URLSearchParams(location.hash.slice(1)).get('t') || ''

export default function RedefinirSenha() {
  const { entrar } = useSessao()
  const [codigo] = useState(lerCodigo)
  const [senha, setSenha] = useState('')
  const [confirmacao, setConfirmacao] = useState('')
  const [erro, setErro] = useState('')
  const [enviando, setEnviando] = useState(false)

  useEffect(() => {
    if (location.hash) history.replaceState(null, '', location.pathname)
  }, [])

  async function enviar(e) {
    e.preventDefault()
    if (senha !== confirmacao) {
      setErro('As duas senhas não são iguais.')
      return
    }
    setErro('')
    setEnviando(true)
    try {
      entrar(await api.redefinirSenha(codigo, senha))
      navegar('/', { substituir: true })
    } catch (err) {
      setErro(err.message)
      setEnviando(false)
    }
  }

  return (
    <main className="entrada">
      <div className="entrada-arte" aria-hidden="true">
        <img
          src="/capa.webp"
          srcSet="/capa-pequena.webp 512w, /capa.webp 1024w"
          sizes="(max-width: 820px) 100vw, calc(100vw - 460px)"
          alt=""
          fetchPriority="high"
        />
      </div>
      <section className="entrada-cartao">
        <h1 className="marca">
          <img src="/icone-64.png" alt="" width="44" height="44" /> Prosa
        </h1>
        <p className="entrada-lema">Crie uma senha nova para a sua conta.</p>

        {!codigo ? (
          <div className="formulario">
            <p className="erro" role="alert">
              Esse link está incompleto. Abra de novo o link do e-mail ou peça outro.
            </p>
            <button type="button" className="botao primario grande" onClick={() => navegar('/entrar', { substituir: true })}>
              Voltar para o login
            </button>
          </div>
        ) : (
          <form onSubmit={enviar} className="formulario">
            <label>
              Senha nova
              <input
                type="password"
                value={senha}
                onChange={(e) => setSenha(e.target.value)}
                autoComplete="new-password"
                minLength={8}
                required
                autoFocus
              />
              <small>Pelo menos 8 caracteres.</small>
            </label>
            <label>
              Repita a senha nova
              <input
                type="password"
                value={confirmacao}
                onChange={(e) => setConfirmacao(e.target.value)}
                autoComplete="new-password"
                minLength={8}
                required
              />
            </label>
            {erro && (
              <p className="erro" role="alert">
                {erro}
              </p>
            )}
            <button className="botao primario grande" disabled={enviando}>
              {enviando ? 'Um instante…' : 'Salvar senha e entrar'}
            </button>
            <button type="button" className="link" onClick={() => navegar('/entrar', { substituir: true })}>
              Voltar para o login
            </button>
          </form>
        )}
      </section>
    </main>
  )
}
