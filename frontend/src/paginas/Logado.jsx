// Tudo o que só existe com alguém logado (estado em tempo real, voz e o aplicativo).
// Fica num arquivo à parte para a tela de login não precisar baixar nada disso.
import Aplicativo from './Aplicativo.jsx'
import { EstadoProvider } from '../servicos/estado.jsx'
import { VozProvider } from '../servicos/voz.jsx'

export default function Logado({ usuario, caminho }) {
  return (
    <EstadoProvider key={usuario.id}>
      <VozProvider>
        <Aplicativo caminho={caminho} />
      </VozProvider>
    </EstadoProvider>
  )
}
