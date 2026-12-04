<script lang="ts">
  import { onDestroy } from 'svelte'
  import { auth } from './lib/api.svelte'

  let end = $state(0)
  let now = $state(Date.now())
  const tick = setInterval(() => (now = Date.now()), 1000)
  onDestroy(() => clearInterval(tick))

  fetch(auth.session!.server + '/api/config')
    .then((r) => r.json())
    .then((c: { shutdownAt?: string }) => (end = c.shutdownAt ? Date.parse(c.shutdownAt) : 0), () => {})

  const left = $derived(Math.max(0, Math.floor((end - now) / 1000)))
  const pad = (n: number) => String(n).padStart(2, '0')
  const clock = $derived(`${pad(Math.floor(left / 3600))}:${pad(Math.floor(left / 60) % 60)}:${pad(left % 60)}`)
</script>

{#if end}
  <div class="bomb" class:last={left < 600} role="timer" aria-label="Tempo até o Concord desligar">
    {#if left}
      O Concord se autodestrói em <b>{clock}</b>
    {:else}
      Fim do Concord. Valeu, galera.
    {/if}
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

  @media (prefers-reduced-motion: reduce) {
    .last {
      animation: none;
    }
  }
</style>
