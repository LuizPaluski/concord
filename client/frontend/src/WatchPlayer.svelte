<script lang="ts" module>
  export type WatchState = { video: string; playing: boolean; position: number }
  export type Watch = { host: string; state: WatchState; at: number }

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
    const m = link.trim().match(/(?:v=|youtu\.be\/|shorts\/|embed\/)([\w-]{11})/) ?? link.trim().match(/^([\w-]{11})$/)
    return m?.[1] ?? ''
  }
</script>

<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { auth } from './lib/api.svelte'
  import AskText from './lib/AskText.svelte'
  import Icon from './lib/Icon.svelte'
  import Name from './lib/Name.svelte'

  let { watch, onchange }: { watch: Watch; onchange: (state: WatchState | null) => void } = $props()

  let el = $state<HTMLDivElement>()
  let player: any
  let title = $state('')
  let volume = $state(70)
  // Eventos do player causados por aplicar o estado remoto não podem voltar para a call.
  let applying = 0
  let beat: ReturnType<typeof setInterval>

  const position = () => player?.getCurrentTime?.() ?? 0

  onMount(async () => {
    await loadApi()
    player = new YT.Player(el, {
      videoId: watch.state.video,
      playerVars: { autoplay: 1, playsinline: 1, rel: 0 },
      events: {
        onReady: () => {
          player.setVolume(volume)
          apply(watch)
        },
        onStateChange: (e: { data: number }) => {
          title = player.getVideoData?.().title ?? ''
          if (Date.now() - applying < 1200) return
          if (e.data === YT.PlayerState.PLAYING) onchange({ video: watch.state.video, playing: true, position: position() })
          else if (e.data === YT.PlayerState.PAUSED) onchange({ video: watch.state.video, playing: false, position: position() })
        },
      },
    })
    // Quem mexeu por último manda a posição de tempos em tempos, para quem entrar depois cair no ponto certo.
    beat = setInterval(() => {
      if (watch.host === auth.session?.user.name && watch.state.playing) onchange({ ...watch.state, position: position() })
    }, 5000)
  })
  onDestroy(() => {
    clearInterval(beat)
    player?.destroy?.()
  })

  function apply(w: Watch) {
    if (!player?.loadVideoById) return
    applying = Date.now()
    const target = w.state.position + (w.state.playing ? (Date.now() - w.at) / 1000 : 0)
    if (player.getVideoData?.().video_id !== w.state.video) {
      w.state.playing ? player.loadVideoById(w.state.video, target) : player.cueVideoById(w.state.video, target)
      return
    }
    if (Math.abs(position() - target) > 2) player.seekTo(target, true)
    if (w.state.playing) player.playVideo()
    else player.pauseVideo()
  }

  $effect(() => {
    if (watch.host !== auth.session?.user.name || watch.state.video !== player?.getVideoData?.().video_id) apply(watch)
  })

  $effect(() => {
    player?.setVolume?.(volume)
  })

  let asking = $state(false)

  function change(link: string) {
    const id = videoId(link)
    if (!id) return
    asking = false
    onchange({ video: id, playing: true, position: 0 })
  }
</script>

<div class="watch">
  <div class="frame"><div bind:this={el}></div></div>
  <div class="bar">
    {#if asking}
      <AskText placeholder="Link do próximo vídeo" action="Trocar" onsubmit={change} oncancel={() => (asking = false)} />
    {:else}
      <Icon name="screen" size={16} />
      <span class="title">{title || 'YouTube'}</span>
      <small>por <Name name={watch.host} /></small>
      <input type="range" min="0" max="100" bind:value={volume} title="Volume (só para você)" aria-label="Volume do vídeo" />
      <button onclick={() => (asking = true)}>Trocar vídeo</button>
      <button class="stop" onclick={() => onchange(null)}>Parar</button>
    {/if}
  </div>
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

  .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
    color: var(--strong);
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
</style>
