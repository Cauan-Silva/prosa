import { useState } from 'react'
import { api } from '../servicos/api.js'
import { navegar } from '../servicos/rota.jsx'
import Entrar from './Entrar.jsx'

// Login do app pelo navegador. O app Android abre /entrar-app?desafio=...&estado=... no
// navegador; aqui a pessoa (já logada, ou depois de entrar) confirma, e o navegador devolve
// ao app um código pelo link prosa://login. O código só vale junto com um segredo que ficou
// no celular (o desafio é o SHA-256 dele), então quem pegar o link não consegue usá-lo.

const formato = /^[A-Za-z0-9_-]{16,128}$/

function lerPedido() {
  const p = new URLSearchParams(location.search)
  const desafio = p.get('desafio') || ''
  const estado = p.get('estado') || ''
  return desafio.length >= 43 && formato.test(desafio) && formato.test(estado) ? { desafio, estado } : null
}

export default function EntrarApp({ usuario }) {
  const [pedido] = useState(lerPedido)
  const [link, setLink] = useState('')
  const [erro, setErro] = useState('')
  const [enviando, setEnviando] = useState(false)

  if (!usuario) return <Entrar />

  async function confirmar() {
    setErro('')
    setEnviando(true)
    try {
      const { codigo } = await api.codigoApp(pedido.desafio)
      const destino = `prosa://login?codigo=${encodeURIComponent(codigo)}&estado=${encodeURIComponent(pedido.estado)}`
      setLink(destino)
      location.href = destino
    } catch (err) {
      setErro(err.message)
    } finally {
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

        {!pedido ? (
          <div className="formulario">
            <p className="erro" role="alert">
              Esse link de login do app está incompleto. Volte para o app e toque em “Entrar pelo navegador” de novo.
            </p>
          </div>
        ) : link ? (
          <div className="formulario">
            <p className="entrada-lema">Pronto! Volte para o app Prosa: ele já vai abrir com a sua conta.</p>
            <a className="botao primario grande" href={link}>
              Abrir o app
            </a>
            <p className="dica">O link vale por 2 minutos. Se passar disso, peça de novo pelo app.</p>
          </div>
        ) : (
          <div className="formulario">
            <p className="entrada-lema">
              Entrar no <strong>app Prosa</strong> como <strong>{usuario.nomeExibicao}</strong> (@{usuario.nomeUsuario})?
            </p>
            <p className="dica">Só confirme se foi você que tocou em “Entrar pelo navegador” no app, agora há pouco.</p>
            {erro && (
              <p className="erro" role="alert">
                {erro}
              </p>
            )}
            <button className="botao primario grande" onClick={confirmar} disabled={enviando}>
              {enviando ? 'Um instante…' : 'Entrar no app'}
            </button>
            <button type="button" className="link" onClick={() => navegar('/', { substituir: true })}>
              Agora não
            </button>
          </div>
        )}
      </section>
    </main>
  )
}
