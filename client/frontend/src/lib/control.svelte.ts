import { desktop } from './desktop'
import { ping, showNotification } from './notify'
import { voice } from './voice.svelte'

// Controle remoto pela transmissão. Quem assiste manda mouse e teclado direto para
// quem transmite, pelo canal de dados do LiveKit, onde a identidade vem do token
// assinado pelo servidor. Quem transmite só repassa ao Windows o que vier da pessoa
// que ele autorizou.
type Msg =
  | { t: 'req' | 'rel' | 'ok' | 'end' }
  | { t: 'no'; why: string }
  | { t: 'pt' | 'm'; x: number; y: number }
  | { t: 'b'; b: number; d: boolean }
  | { t: 'w'; dy: number }
  | { t: 'k'; vk: number; d: boolean; e: boolean }

class Control {
  // Lado de quem transmite.
  requests = $state<string[]>([])
  controller = $state('')
  // Lado de quem assiste.
  asking = $state('')
  controlling = $state('')
  pointing = $state('')
  notice = $state('')

  receive(from: string, m: Msg) {
    switch (m.t) {
      case 'pt':
        if (voice.sharing) desktop?.controlPointer(from, m.x, m.y)
        break
      case 'req':
        this.#request(from)
        break
      case 'rel':
        if (from === this.controller) this.revoke()
        break
      case 'm':
      case 'b':
      case 'w':
      case 'k':
        if (from === this.controller) desktop?.controlInput(m)
        break
      case 'ok':
        if (from === this.asking) (this.controlling = from), (this.asking = '')
        break
      case 'no':
        if (from === this.asking) (this.asking = ''), (this.notice = `${from} não liberou o controle: ${m.why}.`)
        break
      case 'end':
        if (from === this.controlling) (this.controlling = ''), (this.notice = `${from} retomou o controle.`)
        break
    }
  }

  async #request(from: string) {
    if (!desktop || !voice.sharing || !(await desktop.controlAvailable())) {
      voice.sendData(from, { t: 'no', why: 'só dá para controlar quem transmite a tela inteira' })
      return
    }
    if (!this.requests.includes(from)) this.requests = [...this.requests, from]
    ping()
    showNotification('Pedido de controle', `${from} quer controlar o seu PC pela transmissão.`, () => {})
  }

  allow(name: string) {
    this.requests = this.requests.filter((n) => n !== name)
    this.revoke()
    this.controller = name
    desktop?.controlStart(name)
    voice.sendData(name, { t: 'ok' })
  }

  deny(name: string) {
    this.requests = this.requests.filter((n) => n !== name)
    voice.sendData(name, { t: 'no', why: 'recusou o pedido' })
  }

  revoke() {
    const name = this.controller
    if (!name) return
    this.controller = ''
    desktop?.controlStop()
    voice.sendData(name, { t: 'end' })
  }

  ask(streamer: string) {
    this.notice = ''
    this.asking = streamer
    voice.sendData(streamer, { t: 'req' })
    // App antigo do outro lado nem responde; o pedido não fica pendurado.
    setTimeout(() => {
      if (this.asking !== streamer) return
      this.asking = ''
      this.notice = `${streamer} não respondeu ao pedido de controle.`
    }, 30_000)
  }

  release() {
    const streamer = this.controlling
    this.controlling = ''
    if (streamer) voice.sendData(streamer, { t: 'rel' })
  }

  send(m: Msg, reliable = true) {
    if (this.controlling) voice.sendData(this.controlling, m, reliable)
  }
}

export const control = new Control()

voice.onData = (from, m) => control.receive(from, m)
voice.onLeft = (name) => {
  if (name === control.controller) {
    control.controller = ''
    desktop?.controlStop()
  }
  control.requests = control.requests.filter((n) => n !== name)
  if (name === control.controlling || name === control.asking) control.controlling = control.asking = ''
  if (name === control.pointing) control.pointing = ''
}
voice.onUnshare = () => {
  control.revoke()
  control.requests = []
  desktop?.controlUnshare()
}
desktop?.onControlPanic(() => control.revoke())

$effect.root(() => {
  // Saí da call: nada do que eu controlava ou apontava vale mais.
  $effect(() => {
    if (!voice.channel) control.controlling = control.asking = control.pointing = ''
  })
})

// Teclas que pedem a flag de "estendida" no Windows; sem ela a seta vira número do teclado numérico.
const EXTENDED = /^(Arrow|Insert|Delete|Home|End|Page|NumpadEnter|NumpadDivide|ControlRight|AltRight|MetaLeft|MetaRight|ContextMenu)/

// use:remote no <video> de uma tela: ponteiro e controle quando ligados para ela.
export function remote(video: HTMLVideoElement, id: string) {
  let screen = id
  // Tecla apertada -> se é estendida, para soltar a mesma tecla depois.
  const held = new Map<number, boolean>()
  let last = 0

  // Posição relativa à imagem, descontando as faixas pretas do object-fit: contain.
  // Vídeo que ainda não carregou não tem tamanho, e aí não há posição para mandar.
  const at = (e: MouseEvent) => {
    if (!video.videoWidth) return null
    const r = video.getBoundingClientRect()
    const scale = Math.min(r.width / video.videoWidth, r.height / video.videoHeight)
    const w = video.videoWidth * scale
    const h = video.videoHeight * scale
    const x = (e.clientX - r.left - (r.width - w) / 2) / w
    const y = (e.clientY - r.top - (r.height - h) / 2) / h
    return { x: Math.min(1, Math.max(0, x)), y: Math.min(1, Math.max(0, y)) }
  }
  const mine = () => control.controlling === screen

  const move = (e: MouseEvent) => {
    const now = performance.now()
    const p = at(e)
    if (!p) return
    if (mine() && now - last > 16) {
      last = now
      control.send({ t: 'm', ...p }, false)
    } else if (control.pointing === screen && now - last > 50) {
      last = now
      voice.sendData(screen, { t: 'pt', ...p }, false)
    }
  }
  // Botões do navegador: 0 esquerdo, 1 meio, 2 direito. No concord-audio, 1 é o direito.
  const button = (e: MouseEvent, d: boolean) => {
    if (!mine() || e.button > 2) return
    e.preventDefault()
    video.focus()
    const p = at(e)
    if (p) control.send({ t: 'm', ...p })
    control.send({ t: 'b', b: [0, 2, 1][e.button], d })
  }
  const down = (e: MouseEvent) => button(e, true)
  const up = (e: MouseEvent) => button(e, false)
  const wheel = (e: WheelEvent) => {
    if (!mine()) return
    e.preventDefault()
    control.send({ t: 'w', dy: -Math.sign(e.deltaY) * 120 })
  }
  const key = (e: KeyboardEvent, d: boolean) => {
    if (!mine() || !e.keyCode) return
    e.preventDefault()
    const extended = EXTENDED.test(e.code)
    d ? held.set(e.keyCode, extended) : held.delete(e.keyCode)
    control.send({ t: 'k', vk: e.keyCode, d, e: extended })
  }
  const keydown = (e: KeyboardEvent) => key(e, true)
  const keyup = (e: KeyboardEvent) => key(e, false)
  // Trocar de janela no meio de uma tecla apertada deixaria ela presa do outro lado.
  const blur = () => {
    for (const [vk, extended] of held) control.send({ t: 'k', vk, d: false, e: extended })
    held.clear()
  }
  const menu = (e: Event) => mine() && e.preventDefault()

  video.tabIndex = 0
  const events = { mousemove: move, mousedown: down, mouseup: up, wheel, keydown, keyup, blur, contextmenu: menu } as const
  for (const [name, fn] of Object.entries(events)) video.addEventListener(name, fn as EventListener, { passive: false })
  return {
    update: (next: string) => (screen = next),
    destroy: () => {
      blur()
      for (const [name, fn] of Object.entries(events)) video.removeEventListener(name, fn as EventListener)
    },
  }
}
