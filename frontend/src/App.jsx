import { lazy, Suspense, useEffect } from 'react'
import { lerToken } from './servicos/api.js'
import { navegar, useCaminho } from './servicos/rota.jsx'
import { useSessao } from './servicos/sessao.jsx'
import { iniciarAparencia } from './servicos/aparencia.js'

// Cada tela é um pedaço separado do JavaScript. Com um login salvo, o pedaço do aplicativo
// começa a baixar já, junto com a consulta da conta, em vez de esperar ela responder.
const carregarLogado = () => import('./paginas/Logado.jsx')
if (lerToken()) carregarLogado()
const Logado = lazy(carregarLogado)
const Entrar = lazy(() => import('./paginas/Entrar.jsx'))
const RedefinirSenha = lazy(() => import('./paginas/RedefinirSenha.jsx'))

const carregandoTela = <div className="carregando-tela" aria-label="Carregando" />

export default function App() {
  const { usuario, carregando } = useSessao()
  const caminho = useCaminho()

  useEffect(() => iniciarAparencia(), [])

  // Guarda o convite aberto antes do login para aceitar depois de entrar.
  const convite = caminho.match(/^\/convite\/([\w-]+)/)?.[1]

  // O link do e-mail de recuperar a senha abre mesmo com alguém logado neste navegador.
  const redefinindo = caminho === '/redefinir-senha'

  useEffect(() => {
    if (redefinindo) return
    if (!carregando && !usuario && caminho !== '/entrar' && !convite) navegar('/entrar', { substituir: true })
    if (usuario && caminho === '/entrar') navegar('/', { substituir: true })
  }, [usuario, carregando, caminho, convite, redefinindo])

  if (carregando) return carregandoTela
  return (
    <Suspense fallback={carregandoTela}>
      {redefinindo ? (
        <RedefinirSenha />
      ) : !usuario ? (
        <Entrar convite={convite} />
      ) : (
        <Logado usuario={usuario} caminho={caminho} />
      )}
    </Suspense>
  )
}
