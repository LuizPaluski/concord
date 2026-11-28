<script lang="ts">
  import { api, auth, type Poll } from './api.svelte'

  let { id, poll, onerror }: { id: number; poll: Poll; onerror: (err: unknown) => void } = $props()

  const me = auth.session!.user.name
  const total = $derived(poll.options.reduce((n, o) => n + o.votes.length, 0))
  const vote = (option: number) => api(`/api/messages/${id}/vote`, { method: 'POST', body: { option } }).catch(onerror)
</script>

<div class="poll">
  <strong class="question">{poll.question}</strong>
  {#each poll.options as o, i (i)}
    {@const pct = total ? Math.round((o.votes.length / total) * 100) : 0}
    <button class="option" class:mine={o.votes.includes(me)} title={o.votes.join(', ') || 'Ninguém ainda'} onclick={() => vote(i)}>
      <i style:width="{pct}%"></i>
      <span>{o.text}</span>
      <em>{o.votes.length} · {pct}%</em>
    </button>
  {/each}
  <small>{total} {total === 1 ? 'voto' : 'votos'} · clique para votar, de novo para tirar</small>
</div>

<style>
  .poll {
    display: flex;
    flex-direction: column;
    gap: 6px;
    max-width: 440px;
    margin-top: 4px;
    padding: 12px;
    border-radius: var(--radius);
    background: var(--sidebar);
  }

  .question {
    margin-bottom: 4px;
    color: var(--strong);
  }

  .option {
    position: relative;
    display: flex;
    justify-content: space-between;
    gap: 12px;
    overflow: hidden;
    padding: 8px 10px;
    border-radius: 6px;
    border: 1px solid var(--line);
    text-align: left;
  }

  .option i {
    position: absolute;
    inset: 0 auto 0 0;
    background: color-mix(in srgb, var(--accent), transparent 75%);
    transition: width 0.3s;
  }

  .option.mine {
    border-color: var(--accent);
  }

  .option span,
  .option em {
    position: relative;
  }

  .option em {
    font-style: normal;
    font-size: 13px;
    color: var(--muted);
  }

  .option:hover {
    border-color: var(--muted);
  }

  small {
    font-size: 12px;
    color: var(--faint);
  }
</style>
