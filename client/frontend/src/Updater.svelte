<script lang="ts">
  import { onMount } from 'svelte'
  import { desktop } from './lib/desktop'

  let update = $state<{ version: string } | null>(null)
  let dismissed = $state(false)
  let installing = $state(false)
  let error = $state('')
  // O servidor recusou esta versão: sem "Depois", e baixa sozinho.
  let forced = $state(false)

  onMount(() => {
    if (!desktop) return
    const app = desktop
    // Sem internet ou com a API do GitHub limitada, tenta de novo na próxima rodada.
    const check = () =>
      app.checkUpdate().then(
        (u) => {
          update = u
          if (u && forced && !installing) install()
        },
        () => {},
      )
    // O servidor avisa na hora que sai release; checa de novo um minuto depois
    // porque o GitHub às vezes demora para apontar "latest" para a versão nova.
    const onRelease = () => {
      dismissed = false
      check()
      setTimeout(check, 60 * 1000)
    }
    const onForced = () => {
      if (forced) return
      forced = true
      onRelease()
    }
    check()
    const timer = setInterval(check, 30 * 60 * 1000)
    window.addEventListener('concord:release', onRelease)
    window.addEventListener('concord:obrigatorio', onForced)
    return () => {
      clearInterval(timer)
      window.removeEventListener('concord:release', onRelease)
      window.removeEventListener('concord:obrigatorio', onForced)
    }
  })

  async function install() {
    installing = true
    error = ''
    try {
      await desktop!.installUpdate()
    } catch (err) {
      error = String(err)
      installing = false
    }
  }
</script>

{#if forced}<div class="shield"></div>{/if}
{#if forced || (update && !dismissed)}
  <aside class="update" class:forced role="status">
    <strong>{forced ? 'Atualização obrigatória' : 'Atualização disponível'}</strong>
    {#if update}
      <p>A versão {update.version} do Concord está pronta. O app fecha, atualiza e abre de novo sozinho.</p>
    {:else}
      <p>Essa versão não funciona mais com o servidor. Procurando a nova…</p>
    {/if}
    {#if error}<p class="fail">Não deu para atualizar: {error}</p>{/if}
    <div class="actions">
      {#if !forced}<button class="later" disabled={installing} onclick={() => (dismissed = true)}>Depois</button>{/if}
      <button class="btn" disabled={installing || !update} onclick={install}>{installing ? 'Baixando…' : 'Atualizar e reiniciar'}</button>
    </div>
  </aside>
{/if}

<style>
  .update {
    position: fixed;
    right: 16px;
    bottom: 16px;
    z-index: 30;
    width: 340px;
    padding: 16px;
    border-radius: var(--radius);
    background: var(--panel);
    box-shadow: 0 8px 32px #0009;
    border-left: 4px solid var(--green);
    animation: slide 0.25s ease-out;
  }

  .shield {
    position: fixed;
    inset: 0;
    z-index: 29;
    background: #000a;
  }

  .update.forced {
    right: 50%;
    bottom: 50%;
    transform: translate(50%, 50%);
    animation: none;
  }

  strong {
    color: var(--strong);
  }

  p {
    margin: 6px 0 0;
    font-size: 14px;
    color: var(--muted);
  }

  .fail {
    color: var(--red);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 14px;
  }

  .later {
    padding: 0 12px;
    color: var(--text);
    font-size: 14px;
  }

  .later:hover {
    text-decoration: underline;
  }

  .actions .btn {
    background: var(--green);
  }

  .actions .btn:hover {
    background: #1a8a4a;
  }

  @keyframes slide {
    from {
      transform: translateY(16px);
      opacity: 0;
    }
  }
</style>
