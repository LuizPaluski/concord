<script lang="ts">
  import { onMount } from 'svelte'
  import { api, auth, type Game } from './api.svelte'
  import Avatar from './Avatar.svelte'
  import Name from './Name.svelte'

  let { id, game, author, createdAt, onerror }: { id: number; game: Game; author: string; createdAt: number; onerror: (err: unknown) => void } = $props()

  const me = auth.session!.user.name
  const PICKS = { pedra: 'Pedra', papel: 'Papel', tesoura: 'Tesoura' } as const

  // Quem estava olhando o chat vê o dado rolar; mensagem antiga já aparece parada.
  let spin = $state('')
  onMount(() => {
    if (Date.now() / 1000 - createdAt > 3 || game.kind === 'jokenpo') return
    const faces = game.kind === 'dado' ? Array.from({ length: game.sides! }, (_, i) => String(i + 1)) : game.kind === 'moeda' ? ['cara', 'coroa'] : game.pool!
    const tick = setInterval(() => (spin = faces[Math.floor(Math.random() * faces.length)]), 70)
    const stop = setTimeout(() => (clearInterval(tick), (spin = '')), 900)
    return () => (clearInterval(tick), clearTimeout(stop))
  })
  const shown = $derived(spin || game.result || '')

  const [a, b] = $derived(game.players ?? [])
  const mine = $derived(game.players?.includes(me) && !game.picks && !game.played?.includes(me))
  const play = (choice: keyof typeof PICKS) => api(`/api/messages/${id}/play`, { method: 'POST', body: { choice } }).catch(onerror)
</script>

<div class="game" class:rolling={!!spin}>
  {#if game.kind === 'dado'}
    <small>rolou um dado de {game.sides} lados</small>
    <div class="die">{shown}</div>
  {:else if game.kind === 'moeda'}
    <small>jogou uma moeda</small>
    <div class="coin" class:coroa={shown === 'coroa'}>{shown === 'cara' ? 'Cara' : 'Coroa'}</div>
  {:else if game.kind === 'sorteio'}
    <small>sorteou entre {game.pool!.join(', ')}</small>
    <div class="winner"><Avatar name={shown} size={36} /> <Name name={shown} /></div>
  {:else}
    <small><Name name={author} /> desafiou <Name name={b} /> para pedra, papel e tesoura</small>
    {#if game.picks}
      <div class="duel">
        {#each [a, b] as p (p)}
          <div class="side" class:won={game.result === p} class:lost={game.result !== p && game.result !== 'empate'}>
            <Avatar name={p} size={32} />
            <strong>{PICKS[game.picks[p] as keyof typeof PICKS]}</strong>
          </div>
          {#if p === a}<span class="vs">×</span>{/if}
        {/each}
      </div>
      <p class="outcome">{#if game.result === 'empate'}Empate!{:else}<Name name={game.result!} /> ganhou!{/if}</p>
    {:else if mine}
      <div class="choices">
        {#each Object.entries(PICKS) as [key, label] (key)}
          <button onclick={() => play(key as keyof typeof PICKS)}>{label}</button>
        {/each}
      </div>
      <p class="hint">Ninguém vê a sua escolha até os dois jogarem.</p>
    {:else}
      <p class="hint">
        {#each [a, b] as p, i (p)}{i ? ', ' : ''}<Name name={p} /> {game.played?.includes(p) ? 'já escolheu' : 'ainda não jogou'}{/each}
      </p>
    {/if}
  {/if}
</div>

<style>
  .game {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    max-width: 440px;
    margin-top: 4px;
    padding: 12px 14px;
    border-radius: var(--radius);
    background: var(--sidebar);
    border-left: 3px solid var(--accent);
  }

  small {
    font-size: 13px;
    color: var(--muted);
  }

  .die {
    display: grid;
    place-items: center;
    min-width: 56px;
    height: 56px;
    padding: 0 10px;
    border-radius: 12px;
    font-size: 26px;
    font-weight: 800;
    color: #1e1f22;
    background: #f2f3f5;
    box-shadow: inset 0 -4px 0 #0003;
  }

  .coin {
    display: grid;
    place-items: center;
    width: 64px;
    height: 64px;
    border-radius: 50%;
    font-size: 14px;
    font-weight: 800;
    color: #5a4300;
    background: radial-gradient(circle at 35% 30%, #ffe58a, #e0a800);
    box-shadow: inset 0 0 0 4px #c99400;
  }

  .coin.coroa {
    color: #3d3d3d;
    background: radial-gradient(circle at 35% 30%, #f1f1f1, #9ea3a8);
    box-shadow: inset 0 0 0 4px #858a8f;
  }

  .winner {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 18px;
    font-weight: 700;
  }

  .rolling .die,
  .rolling .coin,
  .rolling .winner {
    animation: shake 0.14s linear infinite;
  }

  @keyframes shake {
    25% {
      transform: rotate(-6deg);
    }
    75% {
      transform: rotate(6deg);
    }
  }

  .duel {
    display: flex;
    align-items: center;
    gap: 14px;
  }

  .side {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 10px;
    border-radius: 8px;
    background: var(--input);
  }

  .side.won {
    box-shadow: 0 0 0 2px var(--green);
  }

  .side.lost {
    opacity: 0.55;
  }

  .vs {
    font-weight: 800;
    color: var(--muted);
  }

  .outcome {
    margin: 0;
    font-weight: 700;
    color: var(--strong);
  }

  .choices {
    display: flex;
    gap: 8px;
  }

  .choices button {
    padding: 8px 16px;
    border-radius: 6px;
    font-weight: 700;
    color: var(--strong);
    background: var(--active);
  }

  .choices button:hover {
    color: #fff;
    background: var(--accent);
  }

  .hint {
    margin: 0;
    font-size: 13px;
    color: var(--muted);
  }

  @media (prefers-reduced-motion: reduce) {
    .rolling .die,
    .rolling .coin,
    .rolling .winner {
      animation: none;
    }
  }
</style>
