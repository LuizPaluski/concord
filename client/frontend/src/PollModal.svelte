<script lang="ts">
  import { api } from './lib/api.svelte'

  let { channel, onclose, onerror }: { channel: number; onclose: () => void; onerror: (err: unknown) => void } = $props()

  let question = $state('')
  let options = $state(['', ''])
  let busy = $state(false)

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    try {
      await api(`/api/channels/${channel}/polls`, { method: 'POST', body: { question, options } })
      onclose()
    } catch (err) {
      onerror(err)
    } finally {
      busy = false
    }
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />

<div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <form class="modal" aria-labelledby="poll-title" onsubmit={submit}>
    <h2 id="poll-title">Criar enquete</h2>
    <label><span class="label">Pergunta</span><input bind:value={question} maxlength="200" required placeholder="Qual jogo hoje?" /></label>
    <span class="label">Opções</span>
    {#each options as _, i (i)}
      <div class="opt">
        <input bind:value={options[i]} maxlength="80" placeholder="Opção {i + 1}" required={i < 2} />
        {#if options.length > 2}<button type="button" class="link" onclick={() => options.splice(i, 1)}>Tirar</button>{/if}
      </div>
    {/each}
    {#if options.length < 6}<button type="button" class="link add" onclick={() => options.push('')}>+ Adicionar opção</button>{/if}
    <footer>
      <button type="button" class="btn ghost" onclick={onclose}>Cancelar</button>
      <button class="btn" disabled={busy}>Publicar</button>
    </footer>
  </form>
</div>

<style>
  .opt {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-bottom: 6px;
  }

  .link {
    font-size: 13px;
    color: var(--text);
  }

  .link:hover {
    text-decoration: underline;
  }

  .add {
    margin-top: 2px;
  }

  footer {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }
</style>
