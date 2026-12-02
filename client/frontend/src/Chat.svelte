<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { SvelteSet } from 'svelte/reactivity'
  import { api, auth, loadPeople, mediaUrl, people, uploadFile, type Channel, type DM, type Guild, type Message, type Presence } from './lib/api.svelte'
  import { alarm, askPermission, gunshot, ping, showNotification } from './lib/notify'
  import { settings } from './lib/settings.svelte'
  import { spotify } from './lib/spotify.svelte'
  import { lastCall, voice } from './lib/voice.svelte'
  import EmojiPicker from './lib/EmojiPicker.svelte'
  import Avatar from './lib/Avatar.svelte'
  import Icon from './lib/Icon.svelte'
  import Name from './lib/Name.svelte'
  import AddServer from './AddServer.svelte'
  import MessageView from './Message.svelte'
  import ProfileCard from './ProfileCard.svelte'
  import ServerSettings from './ServerSettings.svelte'
  import Settings from './Settings.svelte'
  import SourcePicker from './SourcePicker.svelte'
  import Stage from './Stage.svelte'
  import StatusMenu from './StatusMenu.svelte'
  import PollModal from './PollModal.svelte'
  import PixAlert from './PixAlert.svelte'
  import FreeAlert from './FreeAlert.svelte'
  import GamesMenu from './GamesMenu.svelte'
  import ControlPrompt from './ControlPrompt.svelte'
  import { control } from './lib/control.svelte'
  import type { Watch, WatchAction } from './WatchPlayer.svelte'
  import { desktop } from './lib/desktop'
  import Soundboard from './Soundboard.svelte'
  import SpotifyBar from './SpotifyBar.svelte'
  import StreamPreview from './StreamPreview.svelte'
  import VoiceUserMenu from './VoiceUserMenu.svelte'
  import VoiceStatus from './lib/VoiceStatus.svelte'

  const me = auth.session!.user
  const PAGE = 50
  const SERVER_KEY = 'concord.server-id'

  let guilds = $state<Guild[]>([])
  let serverId = $state(Number(localStorage.getItem(SERVER_KEY)) || 0)
  let channels = $state<Channel[]>([])
  let memberIds = $state<number[]>([])
  let currentId = $state(0)
  let messages = $state<Message[]>([])
  let hasMore = $state(false)
  let presence = $state<Presence[]>([])
  const unread = new SvelteSet<number>()
  const unreadServers = new SvelteSet<number>()
  let draft = $state('')
  let pending = $state<{ file: File; preview: string } | null>(null)
  let sending = $state(false)
  let viewing = $state('')
  let replying = $state<Message | null>(null)
  let emojiOpen = $state(false)
  let composer = $state<HTMLTextAreaElement>()
  // Quem está digitando em cada canal; some sozinho depois de alguns segundos sem aviso novo.
  let typers = $state<Record<number, string[]>>({})
  const typerTimers = new Map<string, ReturnType<typeof setTimeout>>()
  let lastTyping = 0
  const mention = $derived(draft.match(/@([\p{L}\p{N}_.-]*)$/u)?.[1])
  const suggestions = $derived(
    mention === undefined
      ? []
      : Object.keys(people)
          .filter((n) => n !== me.name && n.toLowerCase().startsWith(mention.toLowerCase()))
          .slice(0, 6),
  )
  const MAX_FILE = 100 * 1024 * 1024
  let toast = $state('')
  let creating = $state<Channel['kind'] | null>(null)
  let newName = $state('')
  let modal = $state<'settings' | 'server' | 'add' | null>(null)
  let menu = $state(false)
  let card = $state<{ name: string; x: number; y: number } | null>(null)
  let board = $state(false)
  let statusOpen = $state(false)
  let pollOpen = $state(false)
  let gamesOpen = $state(false)

  $effect(() => {
    if (!control.notice) return
    notify(control.notice)
    control.notice = ''
  })
  let watch = $state<Watch | null>(null)
  let game = $state('')
  let music = $state('')
  let art = $state('')
  let idle = $state(false)
  if (desktop) {
    desktop.presence().then((p) => ((game = p.game), (music = p.music), (idle = p.idle)))
    desktop.onGame((g) => (game = g))
    desktop.onMusic((m) => (music = m))
    desktop.onIdle((i) => (idle = i))
  }
  const STATUS_LABEL = { online: 'Online', idle: 'Ausente', dnd: 'Não perturbe', invisible: 'Invisível' }
  let listenMenu = $state<{ name: string; x: number; y: number } | null>(null)
  let preview = $state<{ name: string; x: number; y: number } | null>(null)
  let showMembers = $state(true)
  let scroller = $state<HTMLElement>()
  // Rótulo da call atual, que pode ser de outro grupo que não o aberto.
  let voiceWhere = $state('')
  let voiceServer = $state(0)

  const guild = $derived(guilds.find((g) => g.id === serverId))
  const owner = $derived(guild?.owner === me.id)
  const current = $derived(channels.find((c) => c.id === currentId))
  const online = $derived(new Set(presence.map((p) => p.name)))
  const roster = $derived(
    memberIds
      .map((id) => Object.values(people).find((p) => p.id === id)?.name)
      .filter((n): n is string => !!n)
      .sort((a, b) => a.localeCompare(b)),
  )
  const members = (id: number) => presence.filter((p) => p.voice === id)
  const presenceOf = (name: string) => presence.find((p) => p.name === name)
  const statusOf = (name: string) => presenceOf(name)?.status ?? ''
  // Fica ausente sozinho depois de 10 min sem mexer, a não ser que tenha escolhido outro status.
  const myStatus = $derived(settings.status === 'online' && idle ? 'idle' : settings.status)
  const myMusic = $derived(settings.showMusic ? music.slice(0, 128) : '')
  const statusMessage = () => JSON.stringify({ type: 'status', presence: { status: myStatus, text: settings.statusText, game, music: myMusic, art } })
  // Jogo vem antes da música: quem joga com música de fundo está, antes de tudo, jogando.
  const activity = (p?: { game: string; music?: string }) => (p?.game ? `Jogando ${p.game}` : p?.music ? `Ouvindo ${p.music}` : '')
  // A capa vem da busca pública do iTunes, porque o título da janela do Spotify não traz imagem.
  // Só vale resultado do mesmo artista: capa de outra música é pior que nenhuma.
  $effect(() => {
    const m = myMusic
    art = ''
    if (!m) return
    fetch('https://itunes.apple.com/search?' + new URLSearchParams({ term: m.replace(' - ', ' '), entity: 'song', limit: '5', country: 'BR' }))
      .then((r) => r.json())
      .then((d: { results: { artistName: string; artworkUrl100: string }[] }) => {
        const hit = d.results.find((r) => m.toLowerCase().startsWith(r.artistName.toLowerCase().split(/[,&]/)[0].trim()))
        if (hit && myMusic === m) art = hit.artworkUrl100.replace('100x100bb', '160x160bb')
      })
      .catch(() => {})
  })
  const myLine = $derived(activity({ game, music: myMusic }) || settings.statusText || STATUS_LABEL[myStatus])

  let ws: WebSocket | undefined
  let stopped = false

  onMount(() => {
    load().then(rejoin).catch(notify)
    spotify.configure(auth.session!.server)
    connect(false)
    if (settings.notify) askPermission()
    // Botão "Pôr na fila" dos links do YouTube no chat.
    const queueLink = (e: Event) => {
      if (!voice.channel) return notify('Entre numa call para assistir junto.')
      sendWatch({ action: 'add', video: (e as CustomEvent<string>).detail })
    }
    window.addEventListener('concord:fila', queueLink)
    return () => {
      window.removeEventListener('concord:fila', queueLink)
      stopped = true
      ws?.close()
      voice.leave()
    }
  })

  // O servidor repassa a sala de voz e o estado de cada um para a lista lateral.
  const voiceState = () => JSON.stringify({ type: 'voice', channel: voice.channel || voice.target, muted: voice.muted || voice.deafened, deafened: voice.deafened, sharing: voice.sharing })
  $effect(() => {
    const state = voiceState()
    if (ws?.readyState === WebSocket.OPEN) ws.send(state)
  })

  // A música compartilhada vai pelo mesmo WebSocket e só vale dentro da call.
  spotify.send = (state) => ws?.readyState === WebSocket.OPEN && ws.send(JSON.stringify({ type: 'spotify', state }))
  $effect(() => {
    if (voice.channel) return
    spotify.leaveCall()
    watch = null
  })

  $effect(() => {
    const msg = statusMessage()
    if (ws?.readyState === WebSocket.OPEN) ws.send(msg)
  })

  const sendWatch = (a: WatchAction) => ws?.readyState === WebSocket.OPEN && ws.send(JSON.stringify({ type: 'watch', ...a }))

  $effect(() => {
    if (!voice.notice) return
    toast = voice.notice
    voice.notice = ''
  })

  $effect(() => {
    if (!toast) return
    const t = setTimeout(() => (toast = ''), 4000)
    return () => clearTimeout(t)
  })

  function notify(err: unknown) {
    toast = err instanceof Error ? err.message : String(err)
  }

  async function load() {
    const [list] = await Promise.all([api<Guild[]>('/api/servers'), loadPeople()])
    guilds = list
    const target = guilds.find((g) => g.id === serverId) ?? guilds[0]
    // Depois de reconectar, recarrega o canal aberto para trazer o que chegou no meio tempo.
    if (target) return openServer(target.id, currentId, true)
    serverId = currentId = 0
    channels = []
  }

  // Volta para a call em que eu estava quando o app fechou.
  async function rejoin() {
    const last = lastCall()
    if (!last || voice.channel || !guilds.some((g) => g.id === last.server)) return
    const chans = last.server === serverId ? channels : await api<Channel[]>(`/api/servers/${last.server}/channels`)
    if (!chans.some((c) => c.id === last.channel && c.kind === 'voice')) return
    voiceWhere = last.label
    voiceServer = last.server
    await voice.join(last.channel, last)
  }

  async function openServer(id: number, keep = 0, reload = false) {
    if (id !== serverId) (currentId = 0), (messages = [])
    serverId = id
    localStorage.setItem(SERVER_KEY, String(id))
    unreadServers.delete(id)
    menu = false
    // O "grupo" 0 são as conversas diretas: cada conversa vira um canal de texto com o nome da pessoa.
    const [chans, ids] =
      id === 0
        ? [(await api<DM[]>('/api/dms')).map((d) => ({ id: d.channel, server: 0, name: d.user, kind: 'text' as const })), []]
        : await Promise.all([api<Channel[]>(`/api/servers/${id}/channels`), api<number[]>(`/api/servers/${id}/members`)])
    if (serverId !== id) return
    channels = chans
    memberIds = ids
    const firstVoice = chans.find((c) => c.kind === 'voice')
    if (firstVoice) voice.prefetch(firstVoice.id).catch(() => {})
    const target = channels.find((c) => c.id === keep) ?? channels.find((c) => c.kind === 'text')
    if (target && ((reload && target.kind === 'text') || target.id !== currentId)) await open(target)
    else if (!target) currentId = 0
  }

  function connect(reconnecting: boolean) {
    const s = auth.session!
    const sock = new WebSocket(s.server.replace(/^http/, 'ws') + '/ws?token=' + encodeURIComponent(s.token) + '&v=' + __VERSION__)
    ws = sock
    sock.onopen = () => {
      sock.send(statusMessage())
      if (voice.channel) sock.send(voiceState())
      if (reconnecting) load().catch(notify)
    }
    sock.onmessage = (e) => handle(JSON.parse(e.data))
    sock.onclose = () => {
      if (!stopped) setTimeout(() => connect(true), 2000)
    }
  }

  async function serverChanged(id: number) {
    guilds = await api<Guild[]>('/api/servers')
    await loadPeople()
    if (!guilds.some((g) => g.id === id)) {
      if (voiceServer === id) voice.leave()
      if (id === serverId) await load()
      return
    }
    const chans = id === serverId ? (await openServer(id, currentId), channels) : voiceServer === id ? await api<Channel[]>(`/api/servers/${id}/channels`) : null
    if (chans && voiceServer === id && voice.channel && !chans.some((c) => c.id === voice.channel)) voice.leave()
  }

  function handle(ev: { type: string; [k: string]: any }) {
    if (ev.type === 'presence') presence = ev.users
    else if (ev.type === 'server') serverChanged(ev.id).catch(notify)
    else if (ev.type === 'profile') people[ev.user.name] = ev.user
    else if (ev.type === 'shot' && !voice.deafened) gunshot()
    else if (ev.type === 'alert') {
      alarm(ev.from)
      desktop?.attention()
      notify(`${ev.from} mandou um alerta para você.`)
    }
    else if (ev.type === 'alertgift') gift = { from: ev.from, until: ev.until }
    else if (ev.type === 'sound') voice.playSound(ev.file)
    else if (ev.type === 'soundstop') voice.stopSound()
    else if (ev.type === 'watch') watch = ev.watch && { ...ev.watch, at: Date.now() }
    else if (ev.type === 'watch.error') notify(ev.error)
    else if (ev.type === 'poll') {
      const m = messages.find((x) => x.id === ev.message)
      if (m) m.poll = ev.poll
    }
    else if (ev.type === 'game') {
      const m = messages.find((x) => x.id === ev.message)
      if (m) m.game = ev.game
    }
    else if (ev.type === 'spotify') spotify.onJam(ev.jam)
    else if (ev.type === 'release') window.dispatchEvent(new Event('concord:release'))
    else if (ev.type === 'message-edit') {
      const m = messages.find((x) => x.id === ev.id)
      if (m) (m.body = ev.body), (m.editedAt = ev.editedAt)
    } else if (ev.type === 'message-delete') messages = messages.filter((x) => x.id !== ev.id)
    else if (ev.type === 'reaction') {
      const m = messages.find((x) => x.id === ev.message)
      if (!m) return
      const r = m.reactions.find((x) => x.emoji === ev.emoji)
      if (ev.on) r ? r.users.push(ev.user) : m.reactions.push({ emoji: ev.emoji, users: [ev.user] })
      else if (r) {
        r.users = r.users.filter((u) => u !== ev.user)
        if (!r.users.length) m.reactions = m.reactions.filter((x) => x !== r)
      }
    } else if (ev.type === 'typing') setTyping(ev.channel, ev.user, true)
    else if (ev.type === 'message') {
      const m: Message = ev.message
      setTyping(m.channel, m.author, false)
      if (ev.server === 0 && serverId === 0 && !channels.some((c) => c.id === m.channel)) openServer(0, currentId).catch(notify)
      if (ev.server !== serverId) unreadServers.add(ev.server)
      else if (m.channel !== currentId) unread.add(m.channel)
      else if (!messages.length || m.id > messages[messages.length - 1].id) append(m)
      if (m.author !== me.name && (m.channel !== currentId || !document.hasFocus())) announce(m, ev.server)
    }
  }

  function announce(m: Message, server: number) {
    ping()
    if (document.hasFocus()) return
    const channel = channels.find((c) => c.id === m.channel)
    const where = server === 0 ? 'mensagem direta' : channel ? `#${channel.name}` : (guilds.find((g) => g.id === server)?.name ?? '')
    const text = m.body || (m.file?.mime.startsWith('video/') ? 'Enviou um vídeo' : 'Enviou uma foto')
    showNotification(`${m.author} em ${where}`, text, () => openServer(server, m.channel).catch(notify))
  }

  async function append(m: Message) {
    const stick = !scroller || scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 120 || m.author === me.name
    messages.push(m)
    if (stick) {
      await tick()
      scroller?.scrollTo({ top: scroller.scrollHeight })
    }
  }

  async function open(c: Channel) {
    currentId = c.id
    unread.delete(c.id)
    if (c.kind === 'voice') {
      voiceWhere = `${c.name} / ${guild?.name ?? ''}`
      voiceServer = serverId
      voice.join(c.id, { server: serverId, channel: c.id, label: voiceWhere }).catch(notify)
      return
    }
    messages = []
    const page = await api<Message[]>(`/api/channels/${c.id}/messages`)
    if (currentId !== c.id) return
    // Mensagens que chegaram pelo WebSocket durante o fetch ficam no fim.
    const last = page.at(-1)?.id ?? 0
    messages = [...page, ...messages.filter((m) => m.id > last)]
    hasMore = page.length === PAGE
    await tick()
    scroller?.scrollTo({ top: scroller.scrollHeight })
  }

  async function older() {
    if (!scroller || !hasMore || scroller.scrollTop > 40) return
    hasMore = false
    const id = currentId
    const page = await api<Message[]>(`/api/channels/${id}/messages?before=${messages[0].id}`)
    if (currentId !== id) return
    const height = scroller.scrollHeight
    messages = [...page, ...messages]
    hasMore = page.length === PAGE
    await tick()
    scroller.scrollTop += scroller.scrollHeight - height
  }

  function attach(file: File | undefined) {
    if (!file) return
    if (!/^(image\/(png|jpeg|gif|webp)|video\/(mp4|webm))$/.test(file.type)) return notify('Só foto (PNG, JPG, GIF, WebP) ou vídeo (MP4, WebM).')
    if (file.size > MAX_FILE) return notify('Arquivo maior que 100 MB.')
    if (pending) URL.revokeObjectURL(pending.preview)
    pending = { file, preview: URL.createObjectURL(file) }
  }

  // Foto e vídeo crescem ao carregar; quem estava no fim da conversa continua no fim.
  function keepBottom(e: Event) {
    const el = e.target as HTMLElement
    if (scroller && scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight - el.clientHeight < 150) scroller.scrollTo({ top: scroller.scrollHeight })
  }

  function unattach() {
    if (pending) URL.revokeObjectURL(pending.preview)
    pending = null
  }

  async function send() {
    const body = draft.trim()
    if ((!body && !pending) || sending) return
    sending = true
    try {
      const file = pending ? (await uploadFile(pending.file)).id : undefined
      await api(`/api/channels/${currentId}/messages`, { method: 'POST', body: { body, file, replyTo: replying?.id } })
      draft = ''
      replying = null
      unattach()
    } catch (err) {
      notify(err)
    } finally {
      sending = false
    }
  }

  function setTyping(channel: number, name: string, on: boolean) {
    const key = `${channel}:${name}`
    clearTimeout(typerTimers.get(key))
    const list = (typers[channel] ?? []).filter((n) => n !== name)
    typers[channel] = on ? [...list, name] : list
    if (on) typerTimers.set(key, setTimeout(() => setTyping(channel, name, false), 6000))
  }

  function onInput() {
    if (!draft.trim() || Date.now() - lastTyping < 3000 || ws?.readyState !== WebSocket.OPEN) return
    lastTyping = Date.now()
    ws.send(JSON.stringify({ type: 'typing', channel: currentId }))
  }

  function complete(name: string) {
    draft = draft.replace(/@[\p{L}\p{N}_.-]*$/u, `@${name} `)
    composer?.focus()
  }

  async function openDM(name: string) {
    card = null
    try {
      const d = await api<DM>('/api/dms', { method: 'POST', body: { user: name } })
      await openServer(0, d.channel)
    } catch (err) {
      notify(err)
    }
  }

  async function jump(id: number) {
    const el = document.getElementById(`msg-${id}`)
    if (!el) return notify('A mensagem original está mais acima; role para carregar.')
    el.scrollIntoView({ behavior: 'smooth', block: 'center' })
    el.animate([{ background: 'color-mix(in srgb, var(--accent), transparent 70%)' }, { background: 'transparent' }], { duration: 1500 })
  }

  function onKey(e: KeyboardEvent) {
    if (suggestions.length && (e.key === 'Tab' || e.key === 'Enter')) {
      e.preventDefault()
      complete(suggestions[0])
      return
    }
    if (e.key === 'Escape' && replying) replying = null
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      send()
    }
  }

  function toggleCreating(kind: Channel['kind']) {
    creating = creating === kind ? null : kind
    newName = ''
  }

  async function createChannel(e: SubmitEvent) {
    e.preventDefault()
    try {
      const c = await api<Channel>(`/api/servers/${serverId}/channels`, { method: 'POST', body: { name: newName, kind: creating } })
      creating = null
      if (c.kind === 'text') {
        channels.push(c)
        await open(c)
      }
    } catch (err) {
      notify(err)
    }
  }

  async function invite() {
    menu = false
    try {
      const { code } = await api<{ code: string }>(`/api/servers/${serverId}/invites`, { method: 'POST' })
      await navigator.clipboard.writeText(code)
      toast = `Convite para ${guild?.name} copiado: ${code}`
    } catch (err) {
      notify(err)
    }
  }

  async function leave() {
    menu = false
    if (!guild || !confirm(`Sair de ${guild.name}? Para voltar, só com convite novo.`)) return
    await api(`/api/servers/${guild.id}/leave`, { method: 'POST' }).catch(notify)
  }

  let lastShot = 0
  function shoot() {
    if (Date.now() - lastShot < 1500) return
    lastShot = Date.now()
    ws?.send(JSON.stringify({ type: 'shot' }))
  }

  // Alerta pago: só aparece se o servidor tiver o Mercado Pago configurado.
  let pixOn = $state(false)
  let pixTo = $state('')
  let freeUntil = $state('')
  // Mês de alerta que quem hospeda deu de presente; em segundos, como vem do servidor.
  let gift = $state<{ from: string; until: number } | null>(null)
  api<{ until: number }>('/api/alerts/free').then((g) => g.until && (gift ??= { from: '', until: g.until }), () => {})
  const freeAlerts = $derived(owner || !!freeUntil || (gift?.until ?? 0) * 1000 > Date.now())
  // Quem hospeda o Concord é o dono do primeiro grupo, e só ele dá alerta de presente.
  const host = $derived(guilds.find((g) => g.id === 1)?.owner === me.id)

  async function giveAlerts(name: string) {
    const { until } = await api<{ until: number }>('/api/alerts/gift', { method: 'POST', body: { to: name } })
    notify(`${name} ganhou alerta grátis até ${new Date(until * 1000).toLocaleDateString('pt-BR', { day: 'numeric', month: 'long' })}.`)
  }
  fetch(auth.session!.server + '/api/config')
    .then((r) => r.json())
    .then((c: { pix?: boolean; freeAlertsUntil?: string }) => ((pixOn = !!c.pix), (freeUntil = c.freeAlertsUntil ?? '')), () => {})

  let lastAlert = 0
  function sendAlert(name: string) {
    if (Date.now() - lastAlert < 5000) return notify('Espere uns segundos para alertar de novo.')
    lastAlert = Date.now()
    ws?.send(JSON.stringify({ type: 'alert', to: name }))
    notify(`Alerta enviado para ${name}.`)
  }

  function showPreview(e: MouseEvent, name: string) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    preview = { name, x: r.right, y: r.top - 40 }
  }

  function showListen(e: MouseEvent, name: string) {
    e.preventDefault()
    e.stopPropagation()
    card = null
    listenMenu = name === me.name ? null : { name, x: e.clientX, y: e.clientY }
  }

  function showCard(e: MouseEvent, name: string) {
    e.stopPropagation()
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    // Abre ao lado do clique sem sair da janela; o cartão tem ~300x400.
    const x = r.right + 316 < innerWidth ? r.right + 16 : Math.max(16, r.left - 316)
    card = card?.name === name ? null : { name, x, y: Math.min(r.top, innerHeight - 420) }
  }

  const day = (ts: number) => new Date(ts * 1000).toDateString()
  const newDay = (i: number) => i === 0 || day(messages[i].createdAt) !== day(messages[i - 1].createdAt)
  const continues = (i: number) =>
    !newDay(i) && messages[i - 1].author === messages[i].author && messages[i].createdAt - messages[i - 1].createdAt < 300

  const clock = (ts: number) => new Date(ts * 1000).toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
  const dayLabel = (ts: number) => new Date(ts * 1000).toLocaleDateString('pt-BR', { day: 'numeric', month: 'long', year: 'numeric' })

  function when(ts: number) {
    const d = new Date(ts * 1000)
    const today = new Date()
    const yesterday = new Date(today.getTime() - 86400000)
    if (d.toDateString() === today.toDateString()) return `Hoje às ${clock(ts)}`
    if (d.toDateString() === yesterday.toDateString()) return `Ontem às ${clock(ts)}`
    return `${d.toLocaleDateString('pt-BR')} ${clock(ts)}`
  }

  const initials = (name: string) =>
    name
      .split(/\s+/)
      .slice(0, 3)
      .map((w) => w[0])
      .join('')
</script>

<svelte:window onclick={() => ((card = listenMenu = null), (menu = false), (emojiOpen = false), (board = false), (statusOpen = false), (gamesOpen = false))} onkeydown={(e) => e.key === 'Escape' && ((card = listenMenu = null), (menu = false))} />

<div class="shell" class:no-members={!showMembers || current?.kind !== 'text' || serverId === 0}>
  <nav class="rail" aria-label="Grupos">
    <button class="server home" class:active={serverId === 0} class:unread={unreadServers.has(0)} aria-label="Mensagens diretas" onclick={() => openServer(0).catch(notify)}>
      <Icon name="message" size={22} />
      <span class="tip">Mensagens diretas</span>
    </button>
    <hr />
    {#each guilds as g (g.id)}
      <button class="server" class:active={g.id === serverId} class:unread={unreadServers.has(g.id)} aria-label={g.name} onclick={() => openServer(g.id).catch(notify)}>
        {#if g.icon}<img src={mediaUrl(g.icon)} alt="" />{:else}<span>{initials(g.name)}</span>{/if}
        <span class="tip">{g.name}</span>
      </button>
    {/each}
    <hr />
    <button class="server add" aria-label="Criar ou entrar em um grupo" onclick={() => (modal = 'add')}>
      <Icon name="plus" size={24} />
      <span class="tip">Criar ou entrar em um grupo</span>
    </button>
  </nav>

  <aside class="sidebar">
    {#if guild}
      <header class="server-name">
        <button class="menu-btn" aria-expanded={menu} onclick={(e) => (e.stopPropagation(), (menu = !menu))}>
          <span>{guild.name}</span>
          <Icon name={menu ? 'close' : 'chevron'} size={18} />
        </button>
        {#if menu}
          <div class="menu" role="menu">
            <button role="menuitem" class="accent" onclick={invite}>Convidar pessoas <Icon name="invite" size={18} /></button>
            {#if owner}
              <button role="menuitem" onclick={() => ((modal = 'server'), (menu = false))}>Configurações do grupo <Icon name="gear" size={18} /></button>
            {:else}
              <button role="menuitem" class="danger" onclick={leave}>Sair do grupo <Icon name="leave" size={18} /></button>
            {/if}
          </div>
        {/if}
      </header>

      <div class="channels">
        {#each [{ kind: 'text', label: 'Canais de texto' }, { kind: 'voice', label: 'Canais de voz' }] as const as section}
          <div class="category">
            <span>{section.label}</span>
            {#if owner}<button title="Criar canal" onclick={() => toggleCreating(section.kind)}><Icon name="plus" size={16} /></button>{/if}
          </div>
          {#if creating === section.kind}
            <form class="new" onsubmit={createChannel}>
              <!-- svelte-ignore a11y_autofocus -->
              <input bind:value={newName} placeholder="novo-canal" maxlength="32" autofocus onkeydown={(e) => e.key === 'Escape' && toggleCreating(section.kind)} />
            </form>
          {/if}
          {#each channels.filter((c) => c.kind === section.kind) as c (c.id)}
            <div class="channel-row">
              <button
                class="channel"
                class:active={c.id === currentId}
                class:unread={unread.has(c.id)}
                onclick={() => open(c).catch(notify)}
                onmouseenter={() => c.kind === 'voice' && voice.prefetch(c.id).catch(() => {})}
              >
                <Icon name={c.kind === 'text' ? 'hash' : 'volume'} size={20} />
                <span>{c.name}</span>
              </button>
              {#if owner}<button class="edit" title="Editar canais" aria-label="Editar canais" onclick={() => (modal = 'server')}><Icon name="gear" size={14} /></button>{/if}
            </div>
            {#if c.kind === 'voice'}
              {#each members(c.id) as p (p.name)}
                <div role="group" onmouseenter={(e) => p.sharing && showPreview(e, p.name)} onmouseleave={() => (preview = null)}>
                  <button class="voice-member" class:speaking={voice.speaking.includes(p.name)} onclick={(e) => showCard(e, p.name)} oncontextmenu={(e) => showListen(e, p.name)}>
                    <Avatar name={p.name} size={24} />
                    <Name name={p.name} />
                    <VoiceStatus {p} />
                  </button>
                  {#if preview?.name === p.name && p.sharing}
                    <StreamPreview {...preview} onwatch={() => ((preview = null), (voice.focus = p.name), open(c).catch(notify))} />
                  {/if}
                </div>
              {/each}
            {/if}
          {/each}
        {/each}
      </div>
    {:else if serverId === 0}
      <header class="server-name dm-title">Mensagens diretas</header>
      <div class="channels">
        {#each channels as c (c.id)}
          <button class="channel dm" class:active={c.id === currentId} class:unread={unread.has(c.id)} onclick={() => open(c).catch(notify)}>
            <Avatar name={c.name} size={32} online={statusOf(c.name)} ring="var(--sidebar)" />
            <span><Name name={c.name} /></span>
          </button>
        {:else}
          <p class="dm-empty">Clique no nome de alguém e em <strong>Enviar mensagem</strong> para começar uma conversa.</p>
        {/each}
      </div>
    {:else}
      <div class="no-server">
        <p>Você ainda não está em nenhum grupo.</p>
        <button class="btn" onclick={() => (modal = 'add')}>Criar ou entrar</button>
      </div>
    {/if}

    {#if voice.channel && spotify.available}<SpotifyBar />{/if}
    {#if voice.channel || voice.connecting}
      <div class="voice-panel">
        <div class="voice-status">
          <strong class:connecting={voice.connecting}>{voice.connecting ? 'Conectando…' : 'Voz conectada'}</strong>
          <small>{voiceWhere}</small>
        </div>
        <button class="icon-btn" title="Desconectar" onclick={() => voice.leave()}><Icon name="leave" size={20} /></button>
        <div class="voice-actions">
          <button class="icon-btn" class:on={voice.sharing} title={voice.sharing ? 'Parar transmissão' : 'Compartilhar tela'} onclick={() => voice.toggleScreen().catch(notify)}>
            <Icon name="screen" size={20} />
          </button>
          <button class="icon-btn" class:on={voice.camera} title={voice.camera ? 'Desligar câmera' : 'Ligar câmera'} onclick={() => voice.toggleCamera().catch(notify)}>
            <Icon name="camera" size={20} />
          </button>
          <button class="icon-btn" class:on={board} title="Soundboard" onclick={(e) => (e.stopPropagation(), (board = !board))}><Icon name="music" size={20} /></button>
          {#if guilds.find((g) => g.id === voiceServer)?.owner === me.id}
            <button class="icon-btn" title="Tiro (toca para a call toda)" onclick={shoot}><Icon name="target" size={20} /></button>
          {/if}
          {#if board && voiceServer}
            <div class="board-pop">
              <Soundboard
                server={voiceServer}
                owner={guilds.find((g) => g.id === voiceServer)?.owner === me.id}
                onplay={(id) => ws?.send(JSON.stringify({ type: 'sound', sound: id }))}
                onstop={() => ws?.send(JSON.stringify({ type: 'soundstop' }))}
                onerror={notify}
              />
            </div>
          {/if}
        </div>
      </div>
    {/if}

    <footer class="me">
      <button class="who" onclick={(e) => (e.stopPropagation(), (statusOpen = !statusOpen))}>
        <Avatar name={me.name} size={32} online={myStatus === 'invisible' ? 'offline' : myStatus} ring="var(--panel)" />
        <span>
          <strong><Name name={me.name} /></strong>
          <small title={myLine}>{myLine}</small>
        </span>
      </button>
      {#if statusOpen}
        <div class="status-pop">
          <StatusMenu onprofile={() => ((statusOpen = false), (card = { name: me.name, x: 80, y: innerHeight - 480 }))} />
        </div>
      {/if}
      <button class="icon-btn" class:off={voice.muted} title={voice.muted ? 'Ativar microfone' : 'Silenciar'} onclick={() => voice.toggleMute().catch(notify)}>
        <Icon name={voice.muted ? 'micOff' : 'mic'} size={20} />
      </button>
      <button class="icon-btn" class:off={voice.deafened} title={voice.deafened ? 'Ativar áudio' : 'Desativar áudio'} onclick={() => voice.toggleDeafen().catch(notify)}>
        <Icon name={voice.deafened ? 'headphonesOff' : 'headphones'} size={20} />
      </button>
      <button class="icon-btn" title="Configurações" onclick={() => (modal = 'settings')}><Icon name="gear" size={20} /></button>
    </footer>
  </aside>

  {#if current?.kind === 'voice'}
    <Stage channel={current} members={members(current.id)} onerror={notify} onmenu={showListen} onjoin={() => open(current).catch(notify)} {watch} onwatch={sendWatch} />
  {:else if current}
    <main class="chat" ondragover={(e) => e.preventDefault()} ondrop={(e) => (e.preventDefault(), attach(e.dataTransfer?.files[0]))}>
      <header class="topbar">
        {#if serverId === 0}
          <Avatar name={current.name} size={24} />
          <h1><Name name={current.name} /></h1>
        {:else}
          <Icon name="hash" size={22} />
          <h1>{current.name}</h1>
        {/if}
        {#if serverId !== 0}<button class="icon-btn members-toggle" class:on={showMembers} title={showMembers ? 'Ocultar membros' : 'Mostrar membros'} onclick={() => (showMembers = !showMembers)}>
          <Icon name="users" size={22} />
        </button>{/if}
      </header>

      <div class="messages" bind:this={scroller} onscroll={() => older().catch(notify)} onloadcapture={keepBottom} onloadedmetadatacapture={keepBottom}>
        <div class="spacer"></div>
        {#if !hasMore}
          <div class="welcome">
            {#if serverId === 0}
              <Avatar name={current.name} size={80} />
              <h2><Name name={current.name} /></h2>
              <p>Este é o começo da sua conversa direta com {current.name}.</p>
            {:else}
              <div class="welcome-icon"><Icon name="hash" size={40} /></div>
              <h2>Bem-vindo a #{current.name}!</h2>
              <p>Este é o começo do canal #{current.name}.</p>
            {/if}
          </div>
        {/if}
        {#each messages as m, i (m.id)}
          {#if newDay(i)}
            <div class="divider"><span>{dayLabel(m.createdAt)}</span></div>
          {/if}
          <MessageView
            {m}
            follow={continues(i)}
            canDelete={m.author === me.name || owner}
            stamp={when(m.createdAt)}
            clock={clock(m.createdAt)}
            onreply={(r) => ((replying = r), composer?.focus())}
            onview={(url) => (viewing = url)}
            oncard={showCard}
            onjump={jump}
            onerror={notify}
          />
        {/each}
        <div class="end"></div>
      </div>

      <form class="composer" onsubmit={(e) => (e.preventDefault(), send())}>
        {#if pending}
          <div class="pending">
            {#if pending.file.type.startsWith('video/')}
              <!-- svelte-ignore a11y_media_has_caption -->
              <video src={pending.preview} muted></video>
            {:else}
              <img src={pending.preview} alt="" />
            {/if}
            <span>{sending ? 'Enviando…' : pending.file.name}</span>
            <button type="button" class="icon-btn" title="Remover anexo" aria-label="Remover anexo" disabled={sending} onclick={unattach}><Icon name="trash" size={18} /></button>
          </div>
        {/if}
        {#if replying}
          <div class="replying">
            <span>Respondendo a <strong><Name name={replying.author} /></strong></span>
            <button type="button" class="icon-btn" title="Cancelar resposta" aria-label="Cancelar resposta" onclick={() => (replying = null)}><Icon name="close" size={16} /></button>
          </div>
        {/if}
        {#if suggestions.length}
          <div class="suggest" role="listbox">
            {#each suggestions as name (name)}
              <button type="button" role="option" aria-selected="false" onclick={() => complete(name)}><Avatar {name} size={24} /> <Name {name} /></button>
            {/each}
          </div>
        {/if}
        <div class="compose-row">
          <button type="button" class="attach poll-btn" title="Jogos: dado, moeda, sorteio e pedra, papel e tesoura" aria-label="Jogos" onclick={(e) => (e.stopPropagation(), (gamesOpen = !gamesOpen))}><Icon name="dice" size={22} /></button>
          {#if gamesOpen && current}
            <div class="games-pop">
              <GamesMenu
                rivals={serverId === 0 ? [current.name] : roster.filter((n) => n !== me.name)}
                pool={voice.channel ? members(voice.channel).map((p) => p.name) : serverId === 0 ? [me.name, current.name] : roster.filter((n) => online.has(n))}
                poolLabel={voice.channel ? 'quem está na call' : serverId === 0 ? 'vocês dois' : 'quem está online'}
                onstart={(g) => {
                  gamesOpen = false
                  api(`/api/channels/${currentId}/games`, { method: 'POST', body: g }).catch(notify)
                }}
              />
            </div>
          {/if}
          <button type="button" class="attach poll-btn" title="Criar enquete" aria-label="Criar enquete" onclick={() => (pollOpen = true)}><Icon name="chart" size={22} /></button>
          <label class="attach" title="Enviar foto ou vídeo">
            <Icon name="plusCircle" size={22} />
            <input type="file" accept="image/png,image/jpeg,image/gif,image/webp,video/mp4,video/webm" hidden onchange={(e) => (attach(e.currentTarget.files?.[0]), (e.currentTarget.value = ''))} />
          </label>
          <textarea
            bind:this={composer}
            bind:value={draft}
            onkeydown={onKey}
            oninput={onInput}
            onpaste={(e) => {
              const file = e.clipboardData?.files[0]
              if (file) (e.preventDefault(), attach(file))
            }}
            rows="1"
            maxlength="4000"
            placeholder={serverId === 0 ? `Conversar com @${current.name}` : `Conversar em #${current.name}`}
          ></textarea>
          <button type="button" class="attach emoji-btn" title="Emoji" aria-label="Emoji" onclick={(e) => (e.stopPropagation(), (emojiOpen = !emojiOpen))}><Icon name="smile" size={22} /></button>
          {#if emojiOpen}
            <div class="emoji-pop"><EmojiPicker onpick={(emoji) => ((draft += emoji), (emojiOpen = false), composer?.focus())} /></div>
          {/if}
        </div>
        {#if typers[currentId]?.length}
          <div class="typing">
            <span class="dots"><i></i><i></i><i></i></span>
            <strong>{typers[currentId].join(', ')}</strong>
            {typers[currentId].length > 1 ? 'estão digitando…' : 'está digitando…'}
          </div>
        {/if}
      </form>
    </main>

    {#if showMembers && serverId !== 0}
      <aside class="members">
        {#each [{ label: 'Online', list: roster.filter((n) => online.has(n)) }, { label: 'Offline', list: roster.filter((n) => !online.has(n)) }] as group (group.label)}
          {#if group.list.length}
            <h3>{group.label} · {group.list.length}</h3>
            {#each group.list as name (name)}
              <button class="member" class:away={group.label === 'Offline'} onclick={(e) => showCard(e, name)}>
                <Avatar {name} size={32} online={statusOf(name)} />
                <span class="name">
                  <Name {name} />
                  {#if activity(presenceOf(name)) || presenceOf(name)?.text}
                    <small>{activity(presenceOf(name)) || presenceOf(name)?.text}</small>
                  {/if}
                </span>
                {#if presence.find((p) => p.name === name)?.voice}<span class="in-voice" title="Em canal de voz"><Icon name="volume" size={16} /></span>{/if}
                {#if guild?.owner === people[name]?.id}<span class="crown" title="Dono do grupo"><Icon name="crown" size={14} /></span>{/if}
              </button>
            {/each}
          {/if}
        {/each}
      </aside>
    {/if}
  {:else}
    <main class="chat empty-chat">
      <p>{guild ? 'Nenhum canal de texto por aqui.' : ''}</p>
    </main>
  {/if}

  {#if card && people[card.name]}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="popout" style:left="{card.x}px" style:top="{card.y}px" onclick={(e) => e.stopPropagation()}>
      <ProfileCard
        profile={people[card.name]}
        online={card.name === me.name ? myStatus : statusOf(card.name)}
        status={card.name === me.name ? { text: settings.statusText, game, music: myMusic, art } : presenceOf(card.name)}
       onmessage={card.name !== me.name ? () => openDM(card!.name) : undefined}
        paidAlert={!freeAlerts}
        ongift={host && card.name !== me.name ? () => giveAlerts(card!.name).catch(notify) : undefined}
        onalert={card.name !== me.name && roster.includes(card.name) && (freeAlerts || pixOn) ? () => (freeAlerts ? sendAlert(card!.name) : ((pixTo = card!.name), (card = null))) : undefined} />
    </div>
  {/if}

  {#if listenMenu}<VoiceUserMenu {...listenMenu} />{/if}
  {#if viewing}
    <div class="backdrop viewer" role="presentation" onclick={() => (viewing = '')}>
      <img src={viewing} alt="" />
    </div>
  {/if}
  {#if toast}<div class="toast" role="status">{toast}</div>{/if}
  {#if modal === 'settings'}<Settings onclose={() => (modal = null)} onerror={notify} />{/if}
  {#if modal === 'server' && guild}<ServerSettings {guild} {channels} onclose={() => (modal = null)} onerror={notify} />{/if}
  {#if modal === 'add'}<AddServer onclose={() => (modal = null)} ondone={(id) => ((modal = null), serverChanged(id).then(() => openServer(id)).catch(notify))} />{/if}
  {#if voice.picking}<SourcePicker onerror={notify} />{/if}
  <ControlPrompt />
  {#if freeUntil}<FreeAlert until={freeUntil} />{/if}
  {#if gift?.from}<FreeAlert until={new Date(gift.until * 1000).toISOString()} from={gift.from} />{/if}
  {#if pixTo}
    <PixAlert
      to={pixTo}
      onerror={notify}
      onclose={(paid) => {
        if (paid) notify(`Pix recebido. Alerta enviado para ${pixTo}.`)
        pixTo = ''
      }} />
  {/if}
  {#if pollOpen}<PollModal channel={currentId} onclose={() => (pollOpen = false)} onerror={notify} />{/if}
</div>

<style>
  .shell {
    height: 100%;
    display: grid;
    grid-template-columns: 72px 240px 1fr 240px;
  }

  .shell.no-members {
    grid-template-columns: 72px 240px 1fr;
  }

  .rail {
    display: flex;
    flex-direction: column;
    align-items: center;
    padding-top: 12px;
    background: var(--rail);
  }

  .server {
    position: relative;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 16px;
    font-weight: 700;
  }

  .sidebar {
    display: flex;
    flex-direction: column;
    min-height: 0;
    background: var(--sidebar);
  }

  .server-name {
    display: flex;
    align-items: center;
    justify-content: space-between;
    height: 48px;
    padding: 0 8px 0 16px;
    font-weight: 600;
    color: var(--strong);
    box-shadow: 0 1px 0 #0003, 0 2px 0 #0000000d;
  }

  .channels {
    flex: 1;
    overflow-y: auto;
    padding: 8px;
  }

  .category {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 16px 4px 4px 8px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.02em;
    color: var(--muted);
  }

  .category:hover {
    color: var(--text);
  }

  .category button {
    display: grid;
    color: var(--muted);
    opacity: 0;
  }

  .category:hover button,
  .category button:focus-visible {
    opacity: 1;
  }

  .category button:hover {
    color: var(--text);
  }

  .new input {
    margin: 2px 0 4px;
    padding: 6px 8px;
  }

  .channel {
    position: relative;
    width: 100%;
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 1px 0;
    padding: 6px 8px;
    border-radius: 4px;
    color: var(--faint);
    text-align: left;
    font-weight: 500;
  }

  .channel span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .channel:hover {
    background: var(--hover);
    color: var(--text);
  }

  .channel.active {
    background: var(--active);
    color: var(--strong);
  }

  .channel.unread {
    color: var(--strong);
    font-weight: 600;
  }

  .channel.unread::before {
    content: '';
    position: absolute;
    left: -8px;
    width: 4px;
    height: 8px;
    border-radius: 0 4px 4px 0;
    background: var(--strong);
  }

  .voice-member {
    width: 100%;
    border-radius: 4px;
    text-align: left;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 8px 4px 34px;
    font-size: 14px;
    color: var(--muted);
  }

  .voice-member :global(.avatar) {
    transition: box-shadow 0.15s;
  }

  .voice-member:hover {
    background: var(--hover);
  }

  .voice-member.speaking :global(.avatar) {
    box-shadow: 0 0 0 2px var(--sidebar), 0 0 0 4px var(--green);
  }

  .status-pop {
    position: absolute;
    left: 8px;
    bottom: 60px;
    z-index: 8;
  }

  .poll-btn {
    margin-top: 9px;
  }

  .games-pop {
    position: absolute;
    left: 0;
    bottom: calc(100% + 8px);
    z-index: 8;
  }

  .board-pop {
    position: absolute;
    left: 8px;
    bottom: calc(100% + 8px);
    z-index: 8;
  }

  .voice-panel {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px;
    padding: 8px;
    background: var(--panel);
    border-bottom: 1px solid #ffffff0f;
  }

  /* Os botões da call ficam numa fileira própria para não espremer o "Voz conectada". */
  .voice-actions {
    display: flex;
    flex-basis: 100%;
    gap: 6px;
    margin-top: 6px;
  }

  .voice-actions .icon-btn {
    flex: 1;
    height: 32px;
    border-radius: 6px;
    background: var(--hover);
  }

  .voice-actions .icon-btn:hover {
    background: var(--active);
  }

  .voice-status {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-width: 0;
    padding-left: 4px;
  }

  .voice-status strong {
    font-size: 14px;
    color: var(--green);
  }

  .voice-status strong.connecting {
    color: #f0b232;
  }

  .voice-status small {
    color: var(--muted);
    font-size: 12px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .icon-btn.on {
    color: var(--green);
  }

  .me {
    position: relative;
    display: flex;
    align-items: center;
    gap: 2px;
    height: 52px;
    padding: 0 8px;
    background: var(--panel);
  }

  .who {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    padding: 4px;
    margin-right: 4px;
    border-radius: 4px;
    text-align: left;
    line-height: 1.2;
  }

  .who:hover {
    background: var(--hover);
  }

  .who > span {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .who strong {
    font-size: 14px;
    color: var(--strong);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .who small {
    font-size: 12px;
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .chat {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--chat);
  }

  .topbar {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 48px;
    padding: 0 16px;
    color: var(--faint);
    box-shadow: 0 1px 0 #0003, 0 2px 0 #0000000d;
  }

  .topbar h1 {
    flex: 1;
    margin: 0;
    font-size: 16px;
    color: var(--strong);
  }

  .members-toggle.on {
    color: var(--strong);
  }

  .messages {
    flex: 1;
    display: flex;
    flex-direction: column;
    overflow-y: auto;
    overflow-anchor: none;
  }

  /* Empurra as mensagens para baixo enquanto o canal não enche a tela. */
  .spacer {
    flex: 1;
  }

  .welcome {
    padding: 16px 16px 8px;
  }

  .welcome-icon {
    display: grid;
    place-items: center;
    width: 68px;
    height: 68px;
    border-radius: 50%;
    background: var(--active);
    color: var(--strong);
  }

  .welcome h2 {
    margin: 8px 0;
    font-size: 32px;
    color: var(--strong);
  }

  .welcome p {
    margin: 0;
    color: var(--muted);
  }

  .divider {
    display: flex;
    align-items: center;
    margin: 24px 16px 8px;
    border-top: 1px solid var(--line);
  }

  .divider span {
    margin: -9px auto 0;
    padding: 0 4px;
    font-size: 12px;
    font-weight: 600;
    color: var(--faint);
    background: var(--chat);
  }

  .end {
    flex-shrink: 0;
    height: 24px;
  }

  .composer {
    margin: 0 16px 24px;
    padding: 0 16px;
    border-radius: var(--radius);
    background: var(--input);
  }

  .compose-row {
    position: relative;
    display: flex;
    align-items: flex-start;
    gap: 12px;
  }

  .attach {
    display: grid;
    margin-top: 9px;
    color: var(--muted);
    cursor: pointer;
  }

  .attach:hover {
    color: var(--strong);
  }

  .emoji-btn {
    margin-top: 9px;
  }

  .emoji-pop {
    position: absolute;
    right: 0;
    bottom: 48px;
    z-index: 6;
  }

  .replying {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin: 0 -16px;
    padding: 4px 8px 4px 16px;
    border-radius: var(--radius) var(--radius) 0 0;
    font-size: 13px;
    color: var(--muted);
    background: var(--sidebar);
  }

  .suggest {
    position: absolute;
    left: 0;
    right: 0;
    bottom: calc(100% + 8px);
    z-index: 6;
    padding: 6px;
    border-radius: var(--radius);
    background: var(--sidebar);
    box-shadow: 0 8px 24px #0006;
  }

  .suggest button {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 6px 8px;
    border-radius: 4px;
  }

  .suggest button:hover,
  .suggest button:first-child {
    background: var(--hover);
  }

  .typing {
    position: absolute;
    left: 16px;
    bottom: -20px;
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: 12px;
    color: var(--muted);
  }

  .typing strong {
    color: var(--text);
  }

  .dots {
    display: flex;
    gap: 2px;
    margin-right: 4px;
  }

  .dots i {
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--muted);
    animation: bounce 1.2s infinite;
  }

  .dots i:nth-child(2) {
    animation-delay: 0.15s;
  }

  .dots i:nth-child(3) {
    animation-delay: 0.3s;
  }

  @keyframes bounce {
    30% {
      transform: translateY(-3px);
    }
  }

  .dm {
    gap: 12px;
    padding: 6px 8px;
  }

  .server-name.dm-title {
    padding: 0 16px;
  }

  .dm-empty {
    margin: 16px 8px;
    font-size: 13px;
    color: var(--muted);
  }

  .pending {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 0;
    border-bottom: 1px solid var(--line);
  }

  .pending img,
  .pending video {
    width: 96px;
    height: 72px;
    object-fit: cover;
    border-radius: 4px;
    background: var(--rail);
  }

  .pending span {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 14px;
  }

  .viewer {
    cursor: zoom-out;
  }

  .viewer img {
    max-width: 90vw;
    max-height: 90vh;
    border-radius: 4px;
  }

  .composer textarea {
    width: 100%;
    max-height: 50vh;
    padding: 11px 0;
    border: 0;
    outline: none;
    background: none;
    resize: none;
    field-sizing: content;
    line-height: 1.375;
  }

  .composer textarea::placeholder {
    color: var(--faint);
  }

  .members {
    overflow-y: auto;
    padding: 0 8px;
    background: var(--sidebar);
  }

  .members h3 {
    margin: 24px 8px 4px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.02em;
    color: var(--muted);
  }

  .member {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 6px 8px;
    border-radius: 4px;
    color: var(--text);
  }

  .member:hover {
    background: var(--hover);
  }

  .member .name small {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
    font-size: 12px;
    color: var(--muted);
  }

  .member .name {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .in-voice {
    display: grid;
    color: var(--green);
  }

  .toast {
    position: fixed;
    left: 50%;
    bottom: 88px;
    z-index: 20;
    transform: translateX(-50%);
    padding: 10px 16px;
    border-radius: var(--radius);
    color: var(--strong);
    background: var(--rail);
    box-shadow: 0 8px 24px #0008;
  }

  .rail {
    gap: 8px;
    overflow-y: auto;
    padding-bottom: 12px;
  }

  .rail hr {
    width: 32px;
    margin: 0;
    border: 0;
    border-top: 2px solid var(--line);
  }

  .server {
    border-radius: 50%;
    background: var(--sidebar);
    color: var(--strong);
    font-size: 16px;
    transition:
      border-radius 0.2s,
      background 0.2s;
  }

  .server img {
    width: 100%;
    height: 100%;
    border-radius: inherit;
    object-fit: cover;
  }

  .server:hover,
  .server.active {
    border-radius: 16px;
    background: var(--accent);
    color: #fff;
  }

  .server::before {
    content: '';
    position: absolute;
    left: -12px;
    width: 4px;
    height: 0;
    border-radius: 0 4px 4px 0;
    background: var(--strong);
    transition: height 0.2s;
  }

  .server.unread::before {
    height: 8px;
  }

  .server:hover::before {
    height: 20px;
  }

  .server.active::before {
    height: 40px;
  }

  .server.add {
    color: var(--green);
  }

  .server.add:hover {
    background: var(--green);
    color: #fff;
  }

  .tip {
    position: fixed;
    left: 80px;
    z-index: 30;
    padding: 6px 10px;
    border-radius: 6px;
    font-size: 14px;
    font-weight: 600;
    white-space: nowrap;
    color: var(--strong);
    background: var(--rail);
    box-shadow: 0 4px 16px #0006;
    pointer-events: none;
    opacity: 0;
    transform: translateX(-4px);
    transition:
      opacity 0.1s,
      transform 0.1s;
  }

  .server:hover .tip {
    opacity: 1;
    transform: none;
  }

  .server-name {
    position: relative;
    padding: 0;
  }

  .menu-btn {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    height: 100%;
    padding: 0 12px 0 16px;
    font-weight: 600;
    color: var(--strong);
  }

  .menu-btn span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .menu-btn:hover {
    background: var(--hover);
  }

  .menu {
    position: absolute;
    top: 52px;
    left: 10px;
    right: 10px;
    z-index: 5;
    padding: 6px 8px;
    border-radius: var(--radius);
    background: var(--rail);
    box-shadow: 0 8px 24px #0007;
    animation: pop 0.12s ease-out;
  }

  .menu button {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: 8px;
    border-radius: 4px;
    font-size: 14px;
    font-weight: 500;
    color: var(--text);
  }

  .menu button:hover {
    background: var(--accent);
    color: #fff;
  }

  .menu .accent {
    color: color-mix(in srgb, var(--accent), #fff 35%);
  }

  .menu .danger {
    color: var(--red);
  }

  .menu .danger:hover {
    background: var(--red);
  }

  .channel-row {
    position: relative;
  }

  .edit {
    position: absolute;
    right: 6px;
    top: 50%;
    display: grid;
    padding: 3px;
    color: var(--muted);
    opacity: 0;
    transform: translateY(-50%);
  }

  .channel-row:hover .edit,
  .edit:focus-visible {
    opacity: 1;
  }

  .edit:hover {
    color: var(--strong);
  }

  .no-server {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 12px;
    padding: 16px;
    text-align: center;
    color: var(--muted);
  }

  .member {
    width: 100%;
    text-align: left;
  }

  .member.away {
    opacity: 0.45;
  }

  .member.away:hover {
    opacity: 1;
  }

  .crown {
    display: grid;
    color: #f0b232;
  }

  .popout {
    position: fixed;
    z-index: 15;
    animation: pop 0.15s ease-out;
  }

  .empty-chat {
    display: grid;
    place-items: center;
    color: var(--muted);
  }

  @media (max-width: 960px) {
    .shell,
    .shell.no-members {
      grid-template-columns: 72px 240px 1fr;
    }

    .members {
      display: none;
    }
  }
</style>
