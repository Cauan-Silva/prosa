import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App.jsx'
import { SessaoProvider } from './servicos/sessao.jsx'
import { iniciarVersao } from './servicos/versao.js'
// A fonte vem junto com o site (mesmo endereço, cache longo) em vez do Google Fonts:
// menos duas conexões e nenhum CSS de fora travando a primeira pintura da tela.
import '@fontsource-variable/schibsted-grotesk/wght.css'
import '@fontsource-variable/schibsted-grotesk/wght-italic.css'
import './estilos.css'

createRoot(document.getElementById('raiz')).render(
  <StrictMode>
    <SessaoProvider>
      <App />
    </SessaoProvider>
  </StrictMode>,
)

iniciarVersao()

// Permite instalar o Prosa como aplicativo (Chrome/Edge: ícone de instalar na barra de endereço).
if ('serviceWorker' in navigator && location.protocol === 'https:') {
  navigator.serviceWorker.register('/sw.js').catch(() => {})
}
