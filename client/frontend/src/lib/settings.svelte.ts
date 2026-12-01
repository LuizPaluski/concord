const KEY = 'concord.settings'

export const RESOLUTIONS = { 720: [1280, 720], 1080: [1920, 1080], 1440: [2560, 1440] } as const
export const FRAME_RATES = [15, 30, 60] as const
export const THEMES = {
  escuro: 'Escuro',
  'meia-noite': 'Meia-noite',
  claro: 'Claro',
  ameixa: 'Ameixa',
  oceano: 'Oceano',
  floresta: 'Floresta',
  brasa: 'Brasa',
  natal: 'Natal',
} as const

type Settings = {
  noise: boolean
  notify: boolean
  sound: boolean
  callSound: boolean
  screenRes: keyof typeof RESOLUTIONS
  screenFps: (typeof FRAME_RATES)[number]
  screenAudio: boolean
  theme: keyof typeof THEMES
  // Ajustes que cada um faz só para si sobre o áudio dos outros, por nome.
  listen: Record<string, Listen>
  hideTiles: boolean
  // Atalho no formato do Electron (ex.: "Ctrl+Shift+M"); vazio é sem atalho.
  muteKey: string
  micId: string
  speakerId: string
  camId: string
  // Apertar para falar: tecla virtual do Windows (vk) e o nome mostrado na tela.
  voiceMode: 'voice' | 'ptt'
  pttKey: number
  pttLabel: string
  soundVolume: number
  status: 'online' | 'idle' | 'dnd' | 'invisible'
  statusText: string
  snow: boolean
  showMusic: boolean
}

export type Listen = { volume: number; muted: boolean; screenVolume: number; screenMuted: boolean }
export const DEFAULT_LISTEN: Listen = { volume: 100, muted: false, screenVolume: 100, screenMuted: false }

export const settings = $state<Settings>({
  noise: true,
  notify: true,
  sound: true,
  callSound: true,
  screenRes: 1080,
  screenFps: 60,
  screenAudio: true,
  theme: 'escuro',
  listen: {},
  hideTiles: false,
  muteKey: '',
  micId: '',
  speakerId: '',
  camId: '',
  voiceMode: 'voice',
  pttKey: 0,
  pttLabel: '',
  soundVolume: 60,
  status: 'online',
  statusText: '',
  snow: true,
  showMusic: true,
  ...JSON.parse(localStorage.getItem(KEY) ?? '{}'),
})

// Natal de 2026: todo mundo vai para o tema de natal uma vez; quem trocar depois não é forçado de novo.
const NATAL = 'concord.natal-2026'
if (!localStorage.getItem(NATAL)) {
  settings.theme = 'natal'
  localStorage.setItem(NATAL, '1')
}

$effect.root(() => {
  $effect(() => localStorage.setItem(KEY, JSON.stringify(settings)))
  $effect(() => {
    document.documentElement.dataset.theme = settings.theme
  })
})
