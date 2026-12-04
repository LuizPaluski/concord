<script lang="ts" module>
  export type Video = { id: string; title: string; author: string; by: string }
  export type Watch = { current: Video; queue: Video[] | null; playing: boolean; position: number; host: string; audio?: boolean; at: number }
  export type WatchAction =
    | { action: 'add'; video: string; audio?: boolean }
    | { action: 'skip' | 'remove' | 'top'; video: string }
    | { action: 'state'; video: string; playing: boolean; position: number }
    | { action: 'stop' }

  declare const YT: any
  let ready: Promise<void> | undefined

  // A API do player do YouTube carrega uma vez só por janela.
  function loadApi() {
    ready ??= new Promise((resolve) => {
      ;(window as any).onYouTubeIframeAPIReady = resolve
      const s = document.createElement('script')
      s.src = 'https://www.youtube.com/iframe_api'
      document.head.append(s)
    })
    return ready
  }

  // Aceita link do YouTube, do YouTube Music, youtu.be ou o id puro.
  export function videoId(link: string) {
    const m = link.trim().match(/(?:v=|youtu\.be\/|shorts\/|embed\/|live\/)([\w-]{11})/) ?? link.trim().match(/^([\w-]{11})$/)
    return m?.[1] ?? ''
  }
</script>

<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { auth } from './lib/api.svelte'
  import Icon from './lib/Icon.svelte'
  import Name from './lib/Name.svelte'

  let { watch, onaction }: { watch: Watch; onaction: (a: WatchAction) => void } = $props()

  let el = $state<HTMLDivElement>()
  let player: any
  let playerTitle = $state('')
  let volume = $state(70)
  let link = $state('')
  let linkError = $state('')
  let showQueue = $state(false)
  // Eventos do player causados por aplicar o estado remoto não podem voltar para a call.
  let applying = 0
  let beat: ReturnType<typeof setInterval>

  const position = () => player?.getCurrentTime?.() ?? 0
  const queue = $derived(watch.queue ?? [])
  const thumb = (id: string) => `https://i.ytimg.com/vi/${id}/mqdefault.jpg`

  onMount(async () => {
    await loadApi()
    player = new YT.Player(el, {
      videoId: watch.current.id,
      playerVars: { autoplay: 1, playsinline: 1, rel: 0 },
      events: {
        onReady: () => {
          player.setVolume(volume)
          apply(watch)
        },
        onStateChange: (e: { data: number }) => {
          playerTitle = player.getVideoData?.().title ?? ''
          const video = watch.current.id
          // Todo mundo avisa o fim; o servidor só pula se o vídeo citado ainda for o atual.
          if (e.data === YT.PlayerState.ENDED) return onaction({ action: 'skip', video })
          if (Date.now() - applying < 1200) return
          if (e.data === YT.PlayerState.PLAYING) onaction({ action: 'state', video, playing: true, position: position() })
          else if (e.data === YT.PlayerState.PAUSED) onaction({ action: 'state', video, playing: false, position: position() })
        },
        // Vídeo que não toca (bloqueado na região, removido depois de entrar na fila) não trava a fila.
        onError: () => onaction({ action: 'skip', video: watch.current.id }),
      },
    })
    // Quem mexeu por último manda a posição de tempos em tempos, para quem entrar depois cair no ponto certo.
    beat = setInterval(() => {
      if (watch.host === auth.session?.user.name && watch.playing) onaction({ action: 'state', video: watch.current.id, playing: true, position: position() })
    }, 5000)
  })
  onDestroy(() => {
    clearInterval(beat)
    player?.destroy?.()
  })

  function apply(w: Watch) {
    if (!player?.loadVideoById) return
    applying = Date.now()
    const target = w.position + (w.playing ? (Date.now() - w.at) / 1000 : 0)
    if (player.getVideoData?.().video_id !== w.current.id) {
      w.playing ? player.loadVideoById(w.current.id, target) : player.cueVideoById(w.current.id, target)
      return
    }
    if (Math.abs(position() - target) > 2) player.seekTo(target, true)
    if (w.playing) player.playVideo()
    else player.pauseVideo()
  }

  $effect(() => {
    if (watch.host !== auth.session?.user.name || watch.current.id !== player?.getVideoData?.().video_id) apply(watch)
  })

  $effect(() => {
    player?.setVolume?.(volume)
  })

  function add(e: SubmitEvent) {
    e.preventDefault()
    const id = videoId(link)
    if (!id) {
      linkError = 'Isso não parece um link do YouTube.'
      return
    }
    onaction({ action: 'add', video: id })
    link = linkError = ''
  }
</script>

<div class="watch" class:audio={watch.audio}>
  <div class="frame"><div bind:this={el}></div></div>
  <div class="bar">
    {#if watch.audio}<img src={thumb(watch.current.id)} alt="" />{/if}
    <div class="now">
      <span class="title">{watch.current.title || playerTitle || 'YouTube'}</span>
      <small>
        {watch.current.author ? watch.current.author + ' · ' : ''}pedido por <Name name={watch.current.by} />
      </small>
    </div>
    {#if watch.audio}
      <button title={watch.playing ? 'Pausar para todo mundo' : 'Continuar para todo mundo'} onclick={() => (watch.playing ? player?.pauseVideo() : player?.playVideo())}>
        {watch.playing ? 'Pausar' : 'Tocar'}
      </button>
      <button class:on={showQueue} onclick={() => (showQueue = !showQueue)}>Fila{queue.length ? ' · ' + queue.length : ''}</button>
    {/if}
    <input type="range" min="0" max="100" bind:value={volume} title="Volume (só para você)" aria-label="Volume do vídeo" />
    <button title={queue.length ? 'Tocar o próximo da fila' : 'A fila está vazia: pular encerra'} onclick={() => onaction({ action: 'skip', video: watch.current.id })}>Pular</button>
    <button class="stop" title="Parar o vídeo e limpar a fila" onclick={() => onaction({ action: 'stop' })}>Parar</button>
  </div>

  <section class="queue" class:closed={watch.audio && !showQueue}>
    <form onsubmit={add}>
      <input bind:value={link} placeholder="Cole um link do YouTube para pôr na fila" aria-label="Link do YouTube" />
      <button class="btn" disabled={!link.trim()}><Icon name="plus" size={14} /> Pôr na fila</button>
    </form>
    {#if linkError}<p class="error">{linkError}</p>{/if}
    {#if queue.length}
      <h3>Próximos · {queue.length}</h3>
      <ol>
        {#each queue as v, i (v.id)}
          <li>
            <img src={thumb(v.id)} alt="" loading="lazy" />
            <div class="info">
              <span class="title">{v.title || v.id}</span>
              <small>{v.author ? v.author + ' · ' : ''}<Name name={v.by} /></small>
            </div>
            {#if i > 0}
              <button class="icon up" title="Tocar em seguida" aria-label="Tocar {v.title} em seguida" onclick={() => onaction({ action: 'top', video: v.id })}>
                <Icon name="chevron" size={14} />
              </button>
            {/if}
            <button class="icon" title="Tirar da fila" aria-label="Tirar {v.title} da fila" onclick={() => onaction({ action: 'remove', video: v.id })}>
              <Icon name="close" size={14} />
            </button>
          </li>
        {/each}
      </ol>
    {:else}
      <p class="empty">A fila está vazia. Quando o vídeo acabar, o player fecha.</p>
    {/if}
  </section>
</div>

<style>
  .watch {
    display: flex;
    flex-direction: column;
    overflow: hidden;
    border-radius: var(--radius);
    background: #111214;
  }

  .frame {
    aspect-ratio: 16 / 9;
    max-height: 60vh;
  }

  /* Na música o player some da tela, mas continua com o tamanho mínimo que o YouTube aceita para tocar. */
  .audio .frame {
    position: fixed;
    right: 0;
    bottom: 0;
    width: 200px;
    height: 200px;
    opacity: 0;
    pointer-events: none;
    z-index: -1;
  }

  .audio {
    border-radius: 0;
    background: var(--panel);
    border-bottom: 1px solid #ffffff0f;
  }

  .audio .bar {
    flex-wrap: wrap;
    gap: 6px;
    padding: 8px;
  }

  .audio .bar button {
    padding: 4px 8px;
  }

  .audio .bar img {
    width: 44px;
    height: 44px;
    flex: none;
    border-radius: 4px;
    object-fit: cover;
  }

  .audio .now {
    flex-basis: calc(100% - 52px);
  }

  .audio .bar input[type='range'] {
    flex: 1 0 100%;
    order: 1;
  }

  .audio .queue {
    padding: 8px;
  }

  .queue.closed {
    display: none;
  }

  .audio li img {
    width: 56px;
  }

  button.on {
    color: #fff;
    background: var(--accent);
  }

  .frame :global(iframe) {
    width: 100%;
    height: 100%;
    border: 0;
  }

  .bar {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 12px;
    font-size: 13px;
    color: var(--muted);
  }

  .now,
  .info {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-width: 0;
  }

  .title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
    color: var(--strong);
  }

  small {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 12px;
    color: var(--muted);
  }

  input[type='range'] {
    width: 90px;
    padding: 0;
    background: none;
    accent-color: var(--accent);
  }

  button {
    padding: 4px 10px;
    border-radius: 4px;
    font-weight: 600;
    color: var(--text);
    background: var(--active);
  }

  .stop:hover {
    background: var(--red);
    color: #fff;
  }

  .queue {
    padding: 8px 12px 12px;
    border-top: 1px solid #ffffff12;
  }

  form {
    display: flex;
    gap: 8px;
  }

  form input {
    flex: 1;
    min-width: 0;
    padding: 6px 10px;
    border-radius: 4px;
    font-size: 13px;
    color: var(--text);
    background: var(--input);
  }

  form .btn {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 4px 10px;
    font-size: 13px;
    color: #fff;
    background: var(--accent);
  }

  form .btn:disabled {
    opacity: 0.5;
  }

  h3 {
    margin: 12px 0 6px;
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted);
  }

  ol {
    display: flex;
    flex-direction: column;
    gap: 4px;
    max-height: 220px;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 4px;
    border-radius: 4px;
    font-size: 13px;
  }

  li:hover {
    background: #ffffff0d;
  }

  li img {
    width: 80px;
    aspect-ratio: 16 / 9;
    flex: none;
    border-radius: 3px;
    object-fit: cover;
    background: #000;
  }

  .icon {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    padding: 0;
    color: var(--muted);
    background: none;
    opacity: 0;
  }

  li:hover .icon,
  .icon:focus-visible {
    opacity: 1;
  }

  .icon:hover {
    color: var(--strong);
    background: var(--active);
  }

  /* O chevron aponta para baixo; para "subir na fila" ele vira para cima. */
  .up :global(svg) {
    transform: rotate(180deg);
  }

  .empty,
  .error {
    margin: 8px 0 0;
    font-size: 12px;
    color: var(--muted);
  }

  .error {
    color: var(--red);
  }
</style>
