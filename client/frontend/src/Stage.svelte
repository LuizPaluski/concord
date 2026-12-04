<script lang="ts">
  import type { Track } from 'livekit-client'
  import { auth, hue, type Channel, type Presence } from './lib/api.svelte'
  import { control, remote } from './lib/control.svelte'
  import Avatar from './lib/Avatar.svelte'
  import Name from './lib/Name.svelte'
  import VoiceStatus from './lib/VoiceStatus.svelte'
  import AskText from './lib/AskText.svelte'
  import WatchPlayer, { videoId, type Watch, type WatchAction } from './WatchPlayer.svelte'
  import { settings } from './lib/settings.svelte'
  import { voice } from './lib/voice.svelte'
  import Icon from './lib/Icon.svelte'

  let {
    channel,
    members,
    onerror,
    onmenu,
    onjoin,
    watch,
    onwatch,
  }: { channel: Channel; members: Presence[]; onerror: (err: unknown) => void; onmenu: (e: MouseEvent, name: string) => void; onjoin: () => void
    watch: Watch | null
    onwatch: (a: WatchAction) => void
  } = $props()

  let asking = $state(false)

  function startWatch(link: string) {
    const id = videoId(link)
    if (!id) return onerror('Link do YouTube inválido.')
    asking = false
    onwatch({ action: 'add', video: id })
  }

  const joined = $derived(voice.channel === channel.id)
  const me = auth.session!.user.name
  const watching = $derived(joined && voice.screens.length > 0)
  const hidden = $derived(watching && settings.hideTiles)
  // Foco só faz sentido com duas telas ou mais; se a pessoa parar de transmitir, volta para todas.
  const main = $derived(voice.screens.length > 1 ? voice.screens.find((s) => s.id === voice.focus) : undefined)

  function attach(el: HTMLVideoElement, track: Track) {
    track.attach(el)
    return { destroy: () => track.detach(el) }
  }
</script>

{#snippet tools(id: string)}
  {#if id !== me}
    <div class="remote">
      <button class:on={control.pointing === id} title="Mostra o seu cursor na tela de {id}, sem controlar nada" onclick={() => (control.pointing = control.pointing === id ? '' : id)}>
        {control.pointing === id ? 'Parar de apontar' : 'Apontar'}
      </button>
      {#if control.controlling === id}
        <button class="on" onclick={() => control.release()}>Soltar controle</button>
      {:else}
        <button disabled={!!control.asking} title="Pede para usar o mouse e o teclado de {id}" onclick={() => control.ask(id)}>
          {control.asking === id ? 'Esperando resposta…' : 'Pedir controle'}
        </button>
      {/if}
    </div>
  {/if}
{/snippet}

<main class="stage">
  <header class="topbar">
    <Icon name="volume" size={22} />
    <h1>{channel.name}</h1>
  </header>

  <div class="content">
    {#if joined && watch && !watch.audio}<WatchPlayer {watch} onaction={onwatch} />{/if}
    {#if joined && voice.screens.length}
      {#if main}
        <div class="screens single" class:full={hidden}>
          <figure>
            <button class="all" onclick={() => (voice.focus = '')}>Ver todas as telas</button>
            {#key main.track.sid}
              <video use:attach={main.track} use:remote={main.id} class:controlled={control.controlling === main.id} autoplay playsinline muted ondblclick={(e) => e.currentTarget.requestFullscreen()}></video>
            {/key}
            {@render tools(main.id)}
            <figcaption><Icon name="screen" size={14} /> {main.name}</figcaption>
          </figure>
        </div>
        <div class="thumbs">
          {#each voice.screens.filter((s) => s !== main) as s (s.track.sid)}
            <button class="thumb" title="Focar em {s.name}" onclick={() => (voice.focus = s.id)}>
              <video use:attach={s.track} autoplay playsinline muted></video>
              <span>{s.name}</span>
            </button>
          {/each}
        </div>
      {:else}
        <div class="screens" class:single={voice.screens.length === 1} class:full={hidden}>
          {#each voice.screens as s (s.track.sid)}
            <figure class:pickable={voice.screens.length > 1}>
              <video
                use:attach={s.track}
                use:remote={s.id}
                class:controlled={control.controlling === s.id}
                autoplay
                playsinline
                muted
                title={voice.screens.length > 1 ? 'Clique para focar' : undefined}
                onclick={() => voice.screens.length > 1 && (voice.focus = s.id)}
                ondblclick={(e) => e.currentTarget.requestFullscreen()}
              ></video>
              {@render tools(s.id)}
              <figcaption><Icon name="screen" size={14} /> {s.name}</figcaption>
            </figure>
          {/each}
        </div>
      {/if}
    {/if}

    {#if watching}
      <button class="tab" onclick={() => (settings.hideTiles = !settings.hideTiles)}>
        <span class="chev" class:up={hidden}><Icon name="chevron" size={16} /></span>
        {hidden ? 'Mostrar participantes' : 'Ocultar participantes'}
      </button>
    {/if}

    {#if members.length && !hidden}
      <div class="tiles" class:compact={joined && voice.screens.length > 0}>
        {#each members as p (p.name)}
          <div class="tile" role="listitem" class:speaking={voice.speaking.includes(p.name)} style:--h={hue(p.name)} oncontextmenu={(e) => onmenu(e, p.name)}>
            {#if voice.cameras[p.name]}
              <video class="cam" use:attach={voice.cameras[p.name]} autoplay playsinline muted></video>
            {:else}
              <Avatar name={p.name} size={joined && voice.screens.length ? 44 : 80} />
            {/if}
            <span class="label"><Name name={p.name} /> <VoiceStatus {p} /></span>
          </div>
        {/each}
      </div>
    {:else if !members.length}
      <div class="empty">
        <h2>{channel.name}</h2>
        <p>Ninguém por aqui ainda.</p>
      </div>
    {/if}
  </div>

  {#if asking}
    <div class="ask-link">
      <AskText placeholder="Cole o link do YouTube ou do YouTube Music" action="Assistir" onsubmit={startWatch} oncancel={() => (asking = false)} />
    </div>
  {/if}
  <footer class="controls">
    {#if joined}
      <button class="round" class:off={voice.muted} title={voice.muted ? 'Ativar microfone' : 'Silenciar'} onclick={() => voice.toggleMute().catch(onerror)}>
        <Icon name={voice.muted ? 'micOff' : 'mic'} size={22} />
      </button>
      <button class="round" class:on={voice.camera} title={voice.camera ? 'Desligar câmera' : 'Ligar câmera'} onclick={() => voice.toggleCamera().catch(onerror)}>
        <Icon name="camera" size={22} />
      </button>
      <button class="round" class:on={voice.sharing} title={voice.sharing ? 'Parar transmissão' : 'Compartilhar tela'} onclick={() => voice.toggleScreen().catch(onerror)}>
        <Icon name="screen" size={22} />
      </button>
      <button class="round" class:on={!!watch} title="Assistir YouTube junto" onclick={() => (asking = !asking)}>
        <Icon name="play" size={22} />
      </button>
      <button class="round leave" title="Desconectar" onclick={() => voice.leave()}><Icon name="leave" size={22} /></button>
    {:else}
      <button class="btn join" disabled={voice.connecting} onclick={onjoin}>
        {voice.connecting ? 'Conectando…' : 'Entrar na sala de voz'}
      </button>
    {/if}
  </footer>
</main>

<style>
  .stage {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: #000;
  }

  .topbar {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 48px;
    padding: 0 16px;
    color: var(--faint);
  }

  .topbar h1 {
    margin: 0;
    font-size: 16px;
    color: var(--strong);
  }

  .content {
    flex: 1;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 12px;
    padding: 8px 16px;
  }

  .screens {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(420px, 1fr));
    gap: 8px;
  }

  .screens.single {
    grid-template-columns: 1fr;
  }

  figure {
    position: relative;
    margin: 0;
    border-radius: var(--radius);
    overflow: hidden;
    background: #111214;
  }

  video {
    display: block;
    width: 100%;
    max-height: 68vh;
    object-fit: contain;
  }

  .remote {
    position: absolute;
    top: 8px;
    right: 8px;
    display: flex;
    gap: 6px;
    opacity: 0;
    transition: opacity 0.15s;
  }

  figure:hover .remote,
  .remote:focus-within,
  .remote:has(.on) {
    opacity: 1;
  }

  .remote button {
    padding: 4px 10px;
    border-radius: 4px;
    font-size: 12px;
    font-weight: 600;
    color: var(--strong);
    background: #000b;
  }

  .remote button:hover:not(:disabled),
  .remote button.on {
    color: #fff;
    background: var(--accent);
  }

  .remote button:disabled {
    opacity: 0.6;
  }

  video.controlled {
    outline: 3px solid var(--accent);
    outline-offset: -3px;
    cursor: crosshair;
  }

  figcaption {
    position: absolute;
    left: 8px;
    bottom: 8px;
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 8px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 500;
    color: var(--strong);
    background: #000b;
  }

  .pickable video {
    cursor: pointer;
  }

  .pickable:hover {
    outline: 2px solid var(--accent);
  }

  .all {
    position: absolute;
    top: 8px;
    right: 8px;
    padding: 6px 10px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 600;
    color: var(--strong);
    background: #000b;
    opacity: 0;
    transition: opacity 0.15s;
  }

  figure:hover .all,
  .all:focus-visible {
    opacity: 1;
  }

  .thumbs {
    display: flex;
    justify-content: center;
    gap: 8px;
  }

  .thumb {
    position: relative;
    width: 200px;
    overflow: hidden;
    border-radius: var(--radius);
    background: #111214;
  }

  .thumb:hover {
    outline: 2px solid var(--accent);
  }

  .thumb video {
    max-height: 112px;
  }

  .thumb span {
    position: absolute;
    left: 6px;
    bottom: 6px;
    padding: 2px 6px;
    border-radius: 4px;
    font-size: 12px;
    color: var(--strong);
    background: #000b;
  }

  .screens.full video {
    max-height: calc(100vh - 190px);
  }

  .ask-link {
    width: min(560px, calc(100% - 32px));
    margin: 0 auto 8px;
  }

  .tab {
    align-self: center;
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 4px 12px;
    border-radius: 999px;
    font-size: 12px;
    font-weight: 600;
    color: var(--muted);
    background: #ffffff14;
    opacity: 0.7;
    transition: opacity 0.15s;
  }

  .tab:hover {
    opacity: 1;
    color: var(--strong);
  }

  .chev {
    display: grid;
    transition: transform 0.2s;
  }

  .chev.up {
    transform: rotate(180deg);
  }

  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(240px, 320px));
    justify-content: center;
    gap: 8px;
  }

  .tiles.compact {
    grid-template-columns: repeat(auto-fit, 160px);
  }

  .tile {
    position: relative;
    display: grid;
    place-items: center;
    aspect-ratio: 16 / 9;
    border-radius: var(--radius);
    background: hsl(var(--h) 30% 22%);
    outline: 2px solid transparent;
    outline-offset: -2px;
    transition: outline-color 0.15s;
  }

  .cam {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    max-height: none;
    object-fit: cover;
    border-radius: inherit;
  }

  .tile.speaking {
    outline-color: var(--green);
  }

  .label {
    display: flex;
    align-items: center;
    gap: 6px;
    position: absolute;
    left: 8px;
    bottom: 8px;
    padding: 2px 8px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 500;
    color: var(--strong);
    background: #0009;
  }

  .empty {
    text-align: center;
  }

  .empty h2 {
    margin: 0 0 4px;
    font-size: 24px;
    color: var(--strong);
  }

  .empty p {
    margin: 0;
    color: var(--muted);
  }

  .controls {
    display: flex;
    justify-content: center;
    gap: 12px;
    padding: 16px 0 24px;
  }

  .round {
    display: grid;
    place-items: center;
    width: 56px;
    height: 56px;
    border-radius: 50%;
    color: var(--strong);
    background: var(--sidebar);
    transition: background 0.15s;
  }

  .round:hover {
    background: #3a3c42;
  }

  .round.off {
    color: var(--red);
    background: #fff;
  }

  .round.on {
    color: #fff;
    background: var(--green);
  }

  .round.leave {
    background: var(--red);
  }

  .round.leave:hover {
    background: #c03537;
  }

  .join {
    padding: 12px 24px;
    font-size: 15px;
  }
</style>
