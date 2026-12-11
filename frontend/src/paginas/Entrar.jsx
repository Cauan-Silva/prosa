import { useEffect, useState } from 'react'
import { api } from '../servicos/api.js'
import { useSessao } from '../servicos/sessao.jsx'

// Dentro do app Android (android/), que expõe window.ProsaAndroid ao site.
const noAppAndroid = Boolean(window.ProsaAndroid)

export default function Entrar({ convite }) {
  const { entrar } = useSessao()
  const [modo, setModo] = useState('entrar')
  const [campos, setCampos] = useState({ login: '', senha: '', nomeUsuario: '', nomeExibicao: '', email: '' })
  const [erro, setErro] = useState('')
  const [enviando, setEnviando] = useState(false)
  const [dadosConvite, setDadosConvite] = useState(null)
  const [aviso, setAviso] = useState('')

  useEffect(() => {
    if (!convite) return
    api.verConvite(convite).then(setDadosConvite).catch((e) => setErro(e.message))
    setModo('cadastro')
  }, [convite])

  const mudar = (campo) => (e) => setCampos({ ...campos, [campo]: e.target.value })

  function trocarModo(novo) {
    setModo(novo)
    setErro('')
    setAviso('')
  }

  async function pedirLink(e) {
    e.preventDefault()
    setErro('')
    setEnviando(true)
    try {
      const r = await api.esqueciSenha(campos.email.trim())
      setAviso(r.mensagem)
    } catch (err) {
      setErro(err.message)
    } finally {
      setEnviando(false)
    }
  }

  async function enviar(e) {
    e.preventDefault()
    setErro('')
    setEnviando(true)
    try {
      const resposta =
        modo === 'entrar'
          ? await api.entrar(campos.login, campos.senha)
          : await api.cadastrar({
              nomeUsuario: campos.nomeUsuario.trim().toLowerCase(),
              nomeExibicao: campos.nomeExibicao.trim(),
              email: campos.email.trim(),
              senha: campos.senha,
            })
      entrar(resposta)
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
        {dadosConvite ? (
          <p className="entrada-convite">
            <strong>{dadosConvite.criadorNome}</strong> chamou você para <strong>{dadosConvite.servidorNome}</strong>.
            {modo === 'cadastro' ? ' Crie sua conta para entrar.' : ' Entre na sua conta para aceitar.'}
          </p>
        ) : (
          <p className="entrada-lema">Servidores para conversar com sua turma, por texto e por voz.</p>
        )}

        <div className="abas" role="tablist">
          <button role="tab" aria-selected={modo === 'entrar'} onClick={() => trocarModo('entrar')}>
            Entrar
          </button>
          <button role="tab" aria-selected={modo === 'cadastro'} onClick={() => trocarModo('cadastro')}>
            Criar conta
          </button>
        </div>

        {modo === 'esqueci' ? (
          <form onSubmit={pedirLink} className="formulario">
            <p className="dica">Informe o e-mail da sua conta. Vamos mandar um link para você criar uma senha nova.</p>
            <label>
              E-mail
              <input type="email" value={campos.email} onChange={mudar('email')} autoComplete="email" required autoFocus />
            </label>
            {erro && (
              <p className="erro" role="alert">
                {erro}
              </p>
            )}
            {aviso && <p role="status">{aviso}</p>}
            <button className="botao primario grande" disabled={enviando}>
              {enviando ? 'Um instante…' : aviso ? 'Mandar de novo' : 'Mandar link'}
            </button>
            <button type="button" className="link" onClick={() => trocarModo('entrar')}>
              Voltar para o login
            </button>
          </form>
        ) : (
          <form onSubmit={enviar} className="formulario">
            {modo === 'entrar' ? (
              <label>
                E-mail ou nome de usuário
                <input value={campos.login} onChange={mudar('login')} autoComplete="username" required autoFocus />
              </label>
            ) : (
              <>
                <label>
                  Nome de usuário
                  <input
                    value={campos.nomeUsuario}
                    onChange={mudar('nomeUsuario')}
                    autoComplete="username"
                    pattern="[a-zA-Z0-9_.]{3,32}"
                    title="De 3 a 32 letras, números, ponto ou sublinhado"
                    required
                    autoFocus
                  />
                  <small>Único, só letras minúsculas, números, ponto e _. Ex.: cauan.silva</small>
                </label>
                <label>
                  Como quer ser chamado
                  <input value={campos.nomeExibicao} onChange={mudar('nomeExibicao')} autoComplete="nickname" maxLength={40} required />
                </label>
                <label>
                  E-mail
                  <input type="email" value={campos.email} onChange={mudar('email')} autoComplete="email" required />
                </label>
              </>
            )}
            <label>
              Senha
              <input
                type="password"
                value={campos.senha}
                onChange={mudar('senha')}
                autoComplete={modo === 'entrar' ? 'current-password' : 'new-password'}
                minLength={modo === 'cadastro' ? 8 : undefined}
                required
              />
              {modo === 'cadastro' && <small>Pelo menos 8 caracteres.</small>}
            </label>
            {modo === 'entrar' && (
              <button type="button" className="link esqueci" onClick={() => trocarModo('esqueci')}>
                Esqueci minha senha
              </button>
            )}
            {erro && (
              <p className="erro" role="alert">
                {erro}
              </p>
            )}
            <button className="botao primario grande" disabled={enviando}>
              {enviando ? 'Um instante…' : modo === 'entrar' ? 'Entrar' : 'Criar conta'}
            </button>
            {noAppAndroid && modo === 'entrar' && (
              <>
                <button type="button" className="botao grande" onClick={() => window.ProsaAndroid.entrarPeloNavegador()}>
                  Entrar pelo navegador
                </button>
                <p className="dica">Já entrou no Prosa no Chrome? Use a conta de lá, sem digitar a senha.</p>
              </>
            )}
          </form>
        )}
      </section>
    </main>
  )
}
