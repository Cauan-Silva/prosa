// Ponte com o programa para Windows (Tauri). Dentro do programa, o site ganha
// window.__TAURI__: o "pressionar para falar" passa a funcionar com o Prosa em segundo
// plano (até com jogo em tela cheia) e dá para abrir o Prosa junto com o Windows.
// No navegador comum, nada aqui faz efeito.

const tauri = typeof window !== 'undefined' ? window.__TAURI__ : undefined

export const noDesktop = !!tauri?.core?.invoke

const invocar = (cmd, args) => tauri.core.invoke(cmd, args)

/** Pede ao programa para vigiar a tecla (código do KeyboardEvent, ex.: "KeyV"); "" desliga. */
export async function definirPttGlobal(codigo) {
  if (!noDesktop) return false
  try {
    return await invocar('definir_ptt', { codigo: codigo || '' })
  } catch {
    return false
  }
}

/** Avisa quando a tecla do "pressionar para falar" é apertada ou solta (em qualquer janela). */
export function aoPttGlobal(fn) {
  if (!noDesktop || !tauri.event?.listen) return () => {}
  let desligar = null
  let vivo = true
  tauri.event.listen('prosa-ptt', (e) => fn(!!e.payload)).then((u) => (vivo ? (desligar = u) : u()))
  return () => {
    vivo = false
    desligar?.()
  }
}

/** "Sair da sala de voz" no menu do ícone ao lado do relógio. */
export function aoSairDaVozDesktop(fn) {
  if (!noDesktop || !tauri.event?.listen) return () => {}
  let desligar = null
  let vivo = true
  tauri.event.listen('prosa-sair-voz', () => fn()).then((u) => (vivo ? (desligar = u) : u()))
  return () => {
    vivo = false
    desligar?.()
  }
}

export const inicioAutomatico = {
  ligado: () => invocar('plugin:autostart|is_enabled'),
  mudar: (ligar) => invocar(ligar ? 'plugin:autostart|enable' : 'plugin:autostart|disable'),
}

/** Programas com som aberto agora: [{ executavel: "chrome.exe", tocando: true }]. */
export const programasComSom = () => (noDesktop ? invocar('programas_com_som').catch(() => []) : Promise.resolve([]))

// Os executáveis do Discord (normal, PTB e Canary).
const DISCORD = ['discord.exe', 'discordptb.exe', 'discordcanary.exe']

// O canal do Tauri entrega os bytes como ArrayBuffer, como array tipado ou (em pedaços
// pequenos) como lista de números, dependendo da versão: aceita os três.
function paraArrayBuffer(dados) {
  if (dados instanceof ArrayBuffer) return dados
  if (ArrayBuffer.isView(dados)) return dados.buffer.slice(dados.byteOffset, dados.byteOffset + dados.byteLength)
  if (Array.isArray(dados)) return new Uint8Array(dados).buffer
  return null
}

/**
 * Som da tela gravado pelo programa para Windows, sem o Discord e sem as vozes da
 * própria sala do Prosa. `programa` (ex.: "jogo.exe") grava só esse programa.
 * Devolve uma faixa de áudio comum; parar a faixa encerra a gravação.
 */
export async function somDaTelaDesktop({ programa = '' } = {}) {
  const ctx = new AudioContext({ sampleRate: 48000 })
  try {
    await ctx.audioWorklet.addModule('/som-tela-worklet.js')
    const no = new AudioWorkletNode(ctx, 'som-tela', { numberOfInputs: 0, numberOfOutputs: 1, outputChannelCount: [2] })
    const destino = ctx.createMediaStreamDestination()
    no.connect(destino)
    const canal = new tauri.core.Channel()
    canal.onmessage = (dados) => {
      const b = paraArrayBuffer(dados)
      if (b) no.port.postMessage(b, [b])
    }
    await invocar('iniciar_som_tela', { so: programa || null, excluir: DISCORD, canal })
    await ctx.resume()
    const faixa = destino.stream.getAudioTracks()[0]
    // Quem para a faixa (ao parar de compartilhar ou sair da sala) também para a gravação.
    const pararFaixa = faixa.stop.bind(faixa)
    let parado = false
    faixa.stop = () => {
      pararFaixa()
      if (parado) return
      parado = true
      invocar('parar_som_tela').catch(() => {})
      ctx.close().catch(() => {})
    }
    return faixa
  } catch (erro) {
    ctx.close().catch(() => {})
    throw erro
  }
}

export const versaoDesktop = () => (noDesktop ? invocar('versao_desktop').catch(() => '') : Promise.resolve(''))

export const LINK_DOWNLOAD = 'https://github.com/Cauan-Silva/prosa/releases/latest'
