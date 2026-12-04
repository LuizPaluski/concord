<script lang="ts">
  import { onMount } from 'svelte'
  import { reveal, revealed, watchReveal } from './lib/reveal.svelte'

  onMount(watchReveal)

  const left = $derived(Math.max(0, Math.floor((reveal.at - reveal.now) / 1000)))
  const pad = (n: number) => String(n).padStart(2, '0')
  const clock = $derived(`${pad(Math.floor(left / 3600))}:${pad(Math.floor(left / 60) % 60)}:${pad(left % 60)}`)

  // A tela da virada aparece uma vez para cada data de revelação.
  const key = $derived(`concord.revelacao-${reveal.at}`)
  let seen = $state(false)
  $effect(() => {
    seen = !!localStorage.getItem(key)
  })
  function close() {
    localStorage.setItem(key, '1')
    seen = true
  }
</script>

<svelte:window onkeydown={(e) => revealed() && !seen && e.key === 'Escape' && close()} />

{#if reveal.at && !revealed()}
  <div class="bomb" class:last={left < 600} role="timer" aria-label="Tempo até o Concord se autodestruir">
    O Concord se autodestrói em <b>{clock}</b>
  </div>
{:else if reveal.at && !seen}
  <div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && close()}>
    <div class="modal reveal" role="dialog" aria-labelledby="reveal-title">
      <p class="kicker">Pegadinha. O Concord não morreu.</p>
      <h2 id="reveal-title">Concord 2.0</h2>
      <ul>
        <li><b>Jogo de desenhar</b><span>Um desenha, o resto adivinha no chat.</span></li>
        <li><b>Música na call</b><span>Cola um link do YouTube e toca para todo mundo.</span></li>
        <li><b>Emojis do grupo</b><span>Suba os seus e use com :nome:.</span></li>
        <li><b>Mensagens fixadas</b><span>O que importa fica no topo do canal.</span></li>
      </ul>
      <button class="btn" onclick={close}>Bora</button>
    </div>
  </div>
{/if}

<style>
  .bomb {
    position: fixed;
    top: 40px;
    left: 50%;
    z-index: 15;
    transform: translateX(-50%);
    padding: 6px 16px;
    border-radius: 999px;
    font-size: 14px;
    color: #fff;
    background: var(--red);
    box-shadow: 0 4px 16px #0006;
    pointer-events: none;
  }

  b {
    font-variant-numeric: tabular-nums;
    letter-spacing: 1px;
  }

  .last {
    animation: blink 1s steps(2, start) infinite;
  }

  @keyframes blink {
    to {
      background: #000;
    }
  }

  .reveal {
    text-align: center;
    animation: boom 0.5s cubic-bezier(0.2, 1.6, 0.4, 1);
  }

  @keyframes boom {
    from {
      transform: scale(0.3) rotate(-8deg);
      opacity: 0;
    }
  }

  .kicker {
    margin: 0 0 4px;
    color: var(--muted);
  }

  .reveal h2 {
    font-size: 34px;
    background: linear-gradient(90deg, var(--red), var(--accent));
    background-clip: text;
    color: transparent;
  }

  ul {
    margin: 16px 0 20px;
    padding: 0;
    list-style: none;
    text-align: left;
  }

  li {
    display: flex;
    flex-direction: column;
    padding: 10px 12px;
    border-radius: 8px;
    background: var(--sidebar);
  }

  li + li {
    margin-top: 6px;
  }

  li span {
    color: var(--muted);
    font-size: 14px;
  }

  .reveal .btn {
    width: 100%;
  }

  @media (prefers-reduced-motion: reduce) {
    .last,
    .reveal {
      animation: none;
    }
  }
</style>
