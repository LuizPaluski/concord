<script lang="ts">
  import Icon from './lib/Icon.svelte'

  let { until, from = '' }: { until: string; from?: string } = $props()

  // Aparece uma vez por promoção: a chave leva a data em que ela acaba.
  const key = $derived(`concord.alerta-gratis-${until}`)
  let seen = $state(false)
  $effect(() => {
    seen = !!localStorage.getItem(key)
  })
  // O prazo é meia-noite do dia seguinte; o último dia que vale é o anterior.
  const last = $derived(new Date(Date.parse(until) - 1).toLocaleDateString('pt-BR', { day: 'numeric', month: 'long' }))

  function close() {
    localStorage.setItem(key, '1')
    seen = true
  }
</script>

<svelte:window onkeydown={(e) => !seen && e.key === 'Escape' && close()} />

{#if !seen}
  <div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && close()}>
    <div class="modal" role="dialog" aria-labelledby="free-title">
      <div class="bell"><Icon name="bell" size={34} /></div>
      {#if from}
        <h2 id="free-title">{from} te deu um mês de alerta</h2>
        <p class="lead">Até {last}, você pode alertar qualquer pessoa do grupo, sem pagar nada.</p>
      {:else}
        <h2 id="free-title">Alerta liberado de graça</h2>
        <p class="lead">Até {last}, qualquer pessoa do grupo pode alertar qualquer outra, sem pagar nada.</p>
      {/if}
      <ol>
        <li>Clique no nome de alguém do grupo</li>
        <li>Aperte <b>Alertar</b> no perfil</li>
        <li>Uma sirene toca no PC da pessoa, mesmo fora da call</li>
      </ol>
      <button class="btn" onclick={close}>Bora acordar a galera</button>
    </div>
  </div>
{/if}

<style>
  .modal {
    display: flex;
    flex-direction: column;
    align-items: center;
  }

  .bell {
    display: grid;
    place-items: center;
    width: 72px;
    height: 72px;
    margin-bottom: 16px;
    border-radius: 50%;
    color: #fff;
    background: var(--red);
    animation: ring 1.6s ease-in-out infinite;
  }

  @keyframes ring {
    0%, 60%, 100% { transform: rotate(0); box-shadow: 0 0 0 0 color-mix(in srgb, var(--red) 60%, transparent); }
    10% { transform: rotate(-14deg); }
    20% { transform: rotate(12deg); }
    30% { transform: rotate(-8deg); }
    40% { transform: rotate(4deg); box-shadow: 0 0 0 18px transparent; }
  }

  ol {
    align-self: stretch;
    margin: 0 0 20px;
    padding: 14px 14px 14px 34px;
    border-radius: 8px;
    background: var(--sidebar);
    line-height: 1.9;
  }

  .btn {
    align-self: stretch;
    background: var(--red);
  }

  @media (prefers-reduced-motion: reduce) {
    .bell {
      animation: none;
    }
  }
</style>
