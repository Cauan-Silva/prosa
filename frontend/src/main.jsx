import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App.jsx'
import { SessaoProvider } from './servicos/sessao.jsx'
import { iniciarVersao } from './servicos/versao.js'
import { api, guardarToken } from './servicos/api.js'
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

// O app Android chama isto quando volta do navegador com o login (veja android/ e
// paginas/EntrarApp.jsx): troca o código e o verificador por um login normal.
window.__prosaEntrarApp = async (codigo, verificador) => {
  try {
    const resposta = await api.entrarApp(codigo, verificador)
    guardarToken(resposta.token)
    location.replace('/')
  } catch (erro) {
    alert(erro.message)
  }
}

// Permite instalar o Prosa como aplicativo (Chrome/Edge: ícone de instalar na barra de endereço).
if ('serviceWorker' in navigator && location.protocol === 'https:') {
  navigator.serviceWorker.register('/sw.js').catch(() => {})
}
