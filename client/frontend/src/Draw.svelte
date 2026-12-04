<script lang="ts">
  import { auth } from './lib/api.svelte'
  import { draw, type Stroke } from './lib/draw.svelte'
  import Avatar from './lib/Avatar.svelte'
  import Icon from './lib/Icon.svelte'
  import Name from './lib/Name.svelte'

  let { channel }: { channel: number } = $props()

  const me = auth.session!.user.name
  const COLORS = ['#1f2328', '#ffffff', '#e5484d', '#f76b15', '#ffc53d', '#30a46c', '#0d9488', '#3e63dd', '#8e4ec6', '#d6409f', '#8d5b3a', '#8b8d98']
  const SIZES = [0.004, 0.01, 0.025]
  // Tempo entre lotes de traço enviados.
  const BATCH = 50
  const ROUND = 80

  const board = $derived(draw.boards[channel])
  const game = $derived(board.game)
  const mine = $derived(game.drawer === me && !game.over)
  const playing = $derived(game.players.includes(me))
  const ranking = $derived([...game.players].sort((a, b) => game.scores[b] - game.scores[a]))
  let now = $state(Date.now())
  const left = $derived(Math.max(0, Math.ceil((board.endsAt - now) / 1000)))

  let color = $state(COLORS[0])
  let size = $state(SIZES[1])
  let text = $state('')
  let canvas = $state<HTMLCanvasElement>()
  let feedEl = $state<HTMLElement>()

  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 250)
    return () => clearInterval(t)
  })

  $effect(() => {
    board.feed.length
    feedEl?.scrollTo({ top: feedEl.scrollHeight })
  })

  // Pinta só o que chegou desde a última vez; lista nova (limpou ou trocou de rodada) repinta tudo.
  let painted: { canvas?: HTMLCanvasElement; list?: Stroke[]; n: number } = { n: 0 }
  $effect(() => {
    board.ink
    const list = draw.strokes(channel)
    const ctx = canvas?.getContext('2d')
    if (!canvas || !ctx) return
    if (painted.canvas !== canvas || painted.list !== list) {
      ctx.clearRect(0, 0, canvas.width, canvas.height)
      painted = { canvas, list, n: 0 }
    }
    for (; painted.n < list.length; painted.n++) paint(ctx, list[painted.n])
  })

  function paint(ctx: CanvasRenderingContext2D, s: Stroke) {
    const { width, height } = ctx.canvas
    ctx.strokeStyle = s.c
    ctx.lineWidth = s.w * width
    ctx.lineCap = ctx.lineJoin = 'round'
    ctx.beginPath()
    ctx.moveTo(s.p[0] * width, s.p[1] * height)
    for (let i = 0; i < s.p.length; i += 2) ctx.lineTo(s.p[i] * width, s.p[i + 1] * height)
    ctx.stroke()
  }

  // seg é o traço em andamento ainda não enviado; depois de cada lote ele recomeça
  // do último ponto, para a linha chegar emendada do outro lado.
  let seg: Stroke | null = null
  let tail = false
  let out: Stroke[] = []

  function point(e: PointerEvent) {
    const r = canvas!.getBoundingClientRect()
    const clamp = (v: number) => Math.round(Math.min(1, Math.max(0, v)) * 10000) / 10000
    return [clamp((e.clientX - r.left) / r.width), clamp((e.clientY - r.top) / r.height)]
  }

  function down(e: PointerEvent) {
    if (!mine || e.button !== 0) return
    canvas!.setPointerCapture(e.pointerId)
    seg = { c: color, w: size, p: point(e) }
    tail = false
    paint(canvas!.getContext('2d')!, seg)
  }

  function move(e: PointerEvent) {
    if (!seg) return
    const p = point(e)
    paint(canvas!.getContext('2d')!, { ...seg, p: [...seg.p.slice(-2), ...p] })
    seg.p.push(...p)
  }

  function up() {
    if (seg && (!tail || seg.p.length > 2)) out.push(seg)
    seg = null
    flush()
  }

  function flush() {
    if (seg && seg.p.length > 2) {
      out.push(seg)
      seg = { ...seg, p: seg.p.slice(-2) }
      tail = true
    }
    if (!out.length) return
    for (const s of out) draw.local(channel, s)
    draw.send(channel, { action: 'stroke', strokes: out })
    out = []
  }

  $effect(() => {
    if (!mine) return
    const t = setInterval(flush, BATCH)
    return () => clearInterval(t)
  })

  function guess(e: SubmitEvent) {
    e.preventDefault()
    if (!text.trim()) return
    draw.send(channel, { action: 'guess', text })
    text = ''
  }
</script>

<section class="draw" class:over={game.over}>
  <header>
    <span class="tag"><Icon name="pencil" size={16} /> Desenho</span>
    {#if game.turn > 0 && !game.over}
      <span class="round">Rodada {game.turn} de {game.turns}</span>
      <div class="word" aria-label={mine ? `Sua palavra: ${board.word}` : `Palavra com ${[...game.hint].filter((c) => c === '_').length} letras`}>
        {#if mine}
          <span class="label">Desenhe</span><strong>{board.word}</strong>
        {:else}
          {#each [...game.hint] as ch, i (i)}<span class="slot" class:gap={ch === ' '}>{ch === '_' ? '' : ch}</span>{/each}
        {/if}
      </div>
      <span class="clock" class:low={left <= 10}>{left}s</span>
    {/if}
  </header>
  {#if game.turn > 0 && !game.over}
    <div class="bar"><div style="width: {(left / ROUND) * 100}%"></div></div>
  {/if}

  {#if game.over}
    <div class="final">
      <h3>Fim de jogo</h3>
      {#if game.last}<p class="muted">A última palavra era "{game.last}".</p>{/if}
      <ol>
        {#each ranking as name, i (name)}
          <li class="place-{i + 1}">
            <span class="pos">{i + 1}º</span>
            <Avatar {name} size={i === 0 ? 40 : 28} />
            <Name {name} />
            <span class="pts">{game.scores[name]} pts</span>
          </li>
        {/each}
      </ol>
      <button class="primary" onclick={() => draw.dismiss(channel)}>Fechar</button>
    </div>
  {:else if game.turn === 0}
    <div class="lobby">
      <h3>Desenhe e adivinhe</h3>
      <p class="muted">Cada um desenha uma vez por volta, são 3 voltas de 80 segundos por desenho. Quem acerta antes ganha mais pontos.</p>
      <div class="chips">
        {#each game.players as name (name)}
          <span class="chip"><Avatar {name} size={22} /> <Name {name} /></span>
        {/each}
      </div>
      {#if !playing}
        <button class="primary" onclick={() => draw.send(channel, { action: 'join' })}>Entrar no jogo</button>
      {:else}
        <button class="primary" disabled={game.players.length < 2} onclick={() => draw.send(channel, { action: 'go' })}>
          {game.players.length < 2 ? 'Esperando mais gente entrar' : 'Começar'}
        </button>
      {/if}
    </div>
  {:else}
    <div class="body">
      <div class="stage">
        <canvas
          bind:this={canvas}
          width="800"
          height="600"
          class:mine
          onpointerdown={down}
          onpointermove={move}
          onpointerup={up}
          onpointercancel={up}
        ></canvas>
        {#if mine}
          <div class="tools">
            <div class="swatches">
              {#each COLORS as c (c)}
                <button class="swatch" class:on={color === c} style="background: {c}" title={c === '#ffffff' ? 'Borracha' : c} aria-label={c === '#ffffff' ? 'Borracha' : `Cor ${c}`} onclick={() => (color = c)}></button>
              {/each}
            </div>
            <div class="sizes">
              {#each SIZES as s (s)}
                <button class="size" class:on={size === s} aria-label="Espessura" onclick={() => (size = s)}><span style="width: {s * 400}px; height: {s * 400}px"></span></button>
              {/each}
            </div>
            <button class="clear" title="Limpar o desenho" onclick={() => draw.clear(channel)}><Icon name="trash" size={16} /> Limpar</button>
          </div>
        {:else}
          <p class="who"><Name name={game.drawer} /> está desenhando</p>
        {/if}
      </div>

      <aside>
        <ol class="scores">
          {#each ranking as name (name)}
            <li class:drawer={name === game.drawer} class:hit={game.guessed.includes(name)}>
              <Avatar {name} size={24} />
              <span class="name"><Name {name} /></span>
              {#if name === game.drawer}<Icon name="pencil" size={14} />{/if}
              <span class="pts">{game.scores[name]}</span>
            </li>
          {/each}
        </ol>
        <div class="feed" bind:this={feedEl}>
          {#each board.feed as g, i (i)}
            {#if !g.user}
              <p class="sys">{g.text}</p>
            {:else if g.hit}
              <p class="hit"><strong><Name name={g.user} /></strong> acertou!</p>
            {:else}
              <p><strong><Name name={g.user} /></strong> {g.text}</p>
            {/if}
          {/each}
        </div>
        <form onsubmit={guess}>
          <input
            bind:value={text}
            maxlength="60"
            disabled={mine || !playing || game.guessed.includes(me)}
            placeholder={mine ? 'Você está desenhando' : !playing ? 'Você está só assistindo' : game.guessed.includes(me) ? 'Você acertou!' : 'Seu palpite'}
          />
        </form>
      </aside>
    </div>
  {/if}
</section>

<style>
  .draw {
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
    max-height: 72%;
    margin: 12px 16px 0;
    border-radius: 12px;
    background: var(--panel);
    box-shadow: 0 0 0 1px var(--line), 0 8px 24px #0004;
    overflow: hidden;
  }

  header {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 14px;
    border-bottom: 1px solid var(--line);
  }

  .tag {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    font-weight: 800;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--accent);
  }

  .round {
    font-size: 12px;
    color: var(--muted);
  }

  .word {
    flex: 1;
    display: flex;
    justify-content: center;
    align-items: baseline;
    gap: 5px;
    font-size: 20px;
    font-weight: 800;
    color: var(--strong);
  }

  .word .label {
    font-size: 12px;
    font-weight: 600;
    color: var(--muted);
  }

  .word strong {
    text-transform: uppercase;
    letter-spacing: 0.08em;
  }

  .slot {
    display: inline-block;
    width: 14px;
    height: 22px;
    border-bottom: 3px solid var(--strong);
    text-align: center;
  }

  .slot.gap {
    width: 10px;
    border: none;
  }

  .clock {
    min-width: 44px;
    padding: 3px 8px;
    border-radius: 999px;
    font-weight: 800;
    font-variant-numeric: tabular-nums;
    text-align: center;
    color: var(--strong);
    background: var(--active);
  }

  .clock.low {
    color: #fff;
    background: var(--red);
    animation: pulse 1s ease-in-out infinite;
  }

  @keyframes pulse {
    50% {
      transform: scale(1.08);
    }
  }

  .bar {
    height: 3px;
    background: var(--line);
  }

  .bar div {
    height: 100%;
    background: var(--accent);
    transition: width 0.25s linear;
  }

  .body {
    display: flex;
    gap: 12px;
    min-height: 0;
    padding: 12px;
  }

  .stage {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    min-width: 0;
    min-height: 0;
  }

  canvas {
    max-width: 100%;
    max-height: 46vh;
    aspect-ratio: 4 / 3;
    border-radius: 8px;
    background: #fff;
    box-shadow: 0 2px 10px #0005;
    touch-action: none;
  }

  canvas.mine {
    cursor: crosshair;
  }

  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 12px;
  }

  .swatches,
  .sizes {
    display: flex;
    gap: 4px;
  }

  .swatch {
    width: 22px;
    height: 22px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1px #0003;
  }

  .swatch.on {
    box-shadow: 0 0 0 2px var(--panel), 0 0 0 4px var(--accent);
  }

  .size {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 6px;
    background: var(--active);
  }

  .size span {
    min-width: 3px;
    min-height: 3px;
    border-radius: 50%;
    background: var(--strong);
  }

  .size.on {
    box-shadow: 0 0 0 2px var(--accent);
  }

  .clear {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 5px 10px;
    border-radius: 6px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text);
    background: var(--active);
  }

  .clear:hover {
    color: #fff;
    background: var(--red);
  }

  .who {
    margin: 0;
    font-size: 13px;
    color: var(--muted);
  }

  aside {
    display: flex;
    flex-direction: column;
    gap: 8px;
    width: 220px;
    min-height: 0;
  }

  .scores {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .scores li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 8px;
    border-radius: 6px;
    font-size: 14px;
    color: var(--muted);
  }

  .scores li.drawer {
    background: var(--hover);
    color: var(--strong);
  }

  .scores li.hit {
    color: var(--strong);
    background: color-mix(in srgb, var(--green), transparent 82%);
  }

  .scores .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .pts {
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    color: var(--strong);
  }

  .feed {
    flex: 1;
    min-height: 60px;
    overflow-y: auto;
    padding: 6px 8px;
    border-radius: 6px;
    font-size: 13px;
    background: var(--chat);
  }

  .feed p {
    margin: 2px 0;
    overflow-wrap: anywhere;
  }

  .feed .hit {
    font-weight: 600;
    color: var(--green);
  }

  .feed .sys {
    font-style: italic;
    color: var(--muted);
  }

  input {
    width: 100%;
    padding: 8px 10px;
    border: none;
    border-radius: 6px;
    font: inherit;
    font-size: 14px;
    color: var(--text);
    background: var(--input);
    outline: none;
  }

  input:focus {
    box-shadow: 0 0 0 2px var(--accent);
  }

  input:disabled {
    opacity: 0.6;
  }

  .lobby,
  .final {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
    padding: 20px 16px;
    text-align: center;
  }

  h3 {
    margin: 0;
    font-size: 18px;
    color: var(--strong);
  }

  .muted {
    max-width: 420px;
    margin: 0;
    font-size: 13px;
    color: var(--muted);
  }

  .chips {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 6px;
  }

  .chip {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 3px 10px 3px 3px;
    border-radius: 999px;
    font-size: 13px;
    background: var(--active);
  }

  .primary {
    padding: 8px 18px;
    border-radius: 6px;
    font-weight: 700;
    color: #fff;
    background: var(--accent);
  }

  .primary:hover:not(:disabled) {
    background: var(--accent-hover);
  }

  .primary:disabled {
    opacity: 0.5;
  }

  .final ol {
    display: flex;
    flex-direction: column;
    gap: 6px;
    width: min(320px, 100%);
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .final li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 12px;
    border-radius: 8px;
    background: var(--hover);
  }

  .final li .pts {
    margin-left: auto;
  }

  .pos {
    width: 24px;
    font-weight: 800;
    color: var(--muted);
  }

  .place-1 {
    box-shadow: 0 0 0 2px #e6b422;
  }

  .place-1 .pos {
    color: #e6b422;
  }

  .place-2 .pos {
    color: #a8b0b9;
  }

  .place-3 .pos {
    color: #c07a42;
  }

  @media (prefers-reduced-motion: reduce) {
    .clock.low {
      animation: none;
    }

    .bar div {
      transition: none;
    }
  }
</style>
