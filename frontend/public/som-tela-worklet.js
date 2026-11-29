// Toca o som da tela que o programa para Windows grava (pedaços de 20 ms, 48 kHz,
// estéreo, 16 bits). Espera juntar 40 ms antes de começar e nunca acumula mais que
// 200 ms de atraso: se chegar demais, joga fora o mais antigo.
const ESPERA = 1920 // quadros (40 ms)
const MAXIMO = 9600 // quadros (200 ms)

class SomTela extends AudioWorkletProcessor {
  constructor() {
    super()
    this.fila = []
    this.pos = 0 // próxima amostra do primeiro pedaço da fila
    this.quadros = 0 // quadros esperando na fila
    this.tocando = false
    this.port.onmessage = (e) => {
      const pedaco = new Int16Array(e.data)
      this.fila.push(pedaco)
      this.quadros += pedaco.length / 2
      while (this.quadros > MAXIMO && this.fila.length > 1) {
        const velho = this.fila.shift()
        this.quadros -= (velho.length - this.pos) / 2
        this.pos = 0
      }
    }
  }

  process(_entradas, saidas) {
    const [esquerda, direita] = saidas[0]
    if (!this.tocando) {
      if (this.quadros < ESPERA) return true // silêncio enquanto junta
      this.tocando = true
    }
    for (let i = 0; i < esquerda.length; i++) {
      const pedaco = this.fila[0]
      if (!pedaco) {
        this.tocando = false // acabou: o resto do bloco fica em silêncio
        break
      }
      esquerda[i] = pedaco[this.pos] / 32768
      if (direita) direita[i] = pedaco[this.pos + 1] / 32768
      this.pos += 2
      this.quadros--
      if (this.pos >= pedaco.length) {
        this.fila.shift()
        this.pos = 0
      }
    }
    return true
  }
}

registerProcessor('som-tela', SomTela)
