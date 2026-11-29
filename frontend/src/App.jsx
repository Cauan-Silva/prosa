import { useEffect } from 'react'
import Entrar from './paginas/Entrar.jsx'
import RedefinirSenha from './paginas/RedefinirSenha.jsx'
import Aplicativo from './paginas/Aplicativo.jsx'
import { EstadoProvider } from './servicos/estado.jsx'
import { VozProvider } from './servicos/voz.jsx'
import { navegar, useCaminho } from './servicos/rota.jsx'
import { useSessao } from './servicos/sessao.jsx'
import { iniciarAparencia } from './servicos/aparencia.js'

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

  if (redefinindo) return <RedefinirSenha />
  if (carregando) return <div className="carregando-tela" aria-label="Carregando" />
  if (!usuario) return <Entrar convite={convite} />
  return (
    <EstadoProvider key={usuario.id}>
      <VozProvider>
        <Aplicativo caminho={caminho} />
      </VozProvider>
    </EstadoProvider>
  )
}
