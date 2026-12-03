import { settings } from './settings.svelte'

let ctx: AudioContext | undefined
const buffers = new Map<string, Promise<AudioBuffer>>()

// Sons em public/sounds (créditos em CREDITOS.txt). Ficam decodificados na
// memória depois do primeiro uso, para tocar sem atraso.
export type Sound = 'entrou' | 'saiu' | 'mutou' | 'desmutou' | 'tela-on' | 'tela-off' | 'mensagem' | 'tiro'

const NATAL: Sound[] = ['entrou', 'saiu', 'mensagem']

export function play(name: Sound, volume = 0.5) {
  ctx ??= new AudioContext()
  const audio = ctx
  audio.resume()
  // No tema de natal, entrar, sair e mensagem viram guizos e sinos; o resto segue igual.
  const file = settings.theme === 'natal' && NATAL.includes(name) ? `natal-${name}.wav` : name === 'tiro' ? 'tiro.wav' : `${name}.ogg`
  if (!buffers.has(file)) {
    const decoded = fetch(`/sounds/${file}`).then((r) => r.arrayBuffer()).then((b) => audio.decodeAudioData(b))
    decoded.catch(() => buffers.delete(file))
    buffers.set(file, decoded)
  }
  buffers.get(file)!.then((buffer) => {
    const src = audio.createBufferSource()
    const gain = audio.createGain()
    src.buffer = buffer
    gain.gain.value = volume
    src.connect(gain).connect(audio.destination)
    src.start()
  }, () => {})
}

export function ping() {
  if (settings.sound && settings.status !== 'dnd') play('mensagem', 0.45)
}

export function callSound(kind: 'join' | 'leave') {
  if (settings.callSound) play(kind === 'join' ? 'entrou' : 'saiu', 0.45)
}

export function muteSound(on: boolean) {
  if (settings.callSound) play(on ? 'mutou' : 'desmutou', 0.4)
}

export function screenSound(on: boolean) {
  if (settings.callSound) play(on ? 'tela-on' : 'tela-off', 0.4)
}

export function gunshot() {
  play('tiro', settings.soundVolume / 100)
}

export function showNotification(title: string, body: string, onclick: () => void) {
  if (!settings.notify || settings.status === 'dnd' || !('Notification' in window) || Notification.permission !== 'granted') return
  const n = new Notification(title, { body, silent: true })
  n.onclick = () => {
    window.focus()
    onclick()
  }
}

export function askPermission() {
  if ('Notification' in window && Notification.permission === 'default') Notification.requestPermission()
}
