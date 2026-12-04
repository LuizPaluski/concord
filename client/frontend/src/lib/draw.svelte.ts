// Jogo de desenhar de cada canal de texto. O servidor manda o estado inteiro a cada
// mudança; os traços vêm à parte, em lotes, e ficam fora do $state porque são muitos.
export type Stroke = { c: string; w: number; p: number[] }
export type DrawGame = {
  channel: number
  players: string[]
  scores: Record<string, number>
  turn: number
  turns: number
  drawer: string
  hint: string
  left: number
  guessed: string[]
  last: string
  over: boolean
}
export type Guess = { user: string; text?: string; hit?: boolean }
type Board = { game: DrawGame; word: string; endsAt: number; feed: Guess[]; ink: number }

class Draw {
  boards = $state<Record<number, Board>>({})
  #strokes = new Map<number, Stroke[]>()
  send: (channel: number, draw: object) => boolean = () => false

  strokes = (channel: number) => this.#strokes.get(channel) ?? []

  on(ev: { type: string; [k: string]: any }) {
    const b = this.boards[ev.channel]
    if (ev.type === 'draw') {
      const g: DrawGame = ev.game
      if (!b || b.game.turn !== g.turn || ev.strokes) this.#strokes.set(ev.channel, ev.strokes ?? [])
      const word = b && b.game.turn === g.turn && !ev.word ? b.word : (ev.word ?? '')
      const feed = b && b.game.turn === g.turn ? b.feed : []
      if (b && g.last && b.game.turn !== g.turn) feed.push({ user: '', text: `A palavra era "${g.last}".` })
      this.boards[ev.channel] = { game: g, word, endsAt: Date.now() + g.left * 1000, feed, ink: (b?.ink ?? 0) + 1 }
    } else if (!b) return
    else if (ev.type === 'draw.stroke') {
      this.#strokes.get(ev.channel)?.push(...ev.strokes)
      b.ink++
    } else if (ev.type === 'draw.clear') {
      this.#strokes.set(ev.channel, [])
      b.ink++
    } else if (ev.type === 'draw.guess') b.feed = [...b.feed.slice(-50), { user: ev.user, text: ev.text, hit: ev.hit }]
  }

  // O próprio traço entra direto na tela; o servidor só repassa para os outros.
  local(channel: number, s: Stroke) {
    this.#strokes.get(channel)?.push(s)
    this.boards[channel].ink++
  }

  clear(channel: number) {
    this.#strokes.set(channel, [])
    this.boards[channel].ink++
    this.send(channel, { action: 'clear' })
  }

  // Fecha o placar final, que o servidor já esqueceu.
  dismiss(channel: number) {
    delete this.boards[channel]
    this.#strokes.delete(channel)
  }

  sync(channel: number) {
    if (!this.send(channel, { action: 'sync' })) setTimeout(() => this.sync(channel), 1000)
  }
}

export const draw = new Draw()
