<script lang="ts">
  import { people } from './api.svelte'
  import { videoId } from '../WatchPlayer.svelte'

  let { body }: { body: string } = $props()

  // Link vira <a> e @nome de alguém conhecido ganha destaque; o resto é texto puro (sem {@html}).
  const parts = $derived(
    body.split(/(https?:\/\/[^\s<]+|@[\p{L}\p{N}_.-]+)/u).map((text) => {
      if (/^https?:\/\//.test(text)) return { kind: 'link', text, video: /youtube\.com|youtu\.be/.test(text) ? videoId(text) : '' }
      const name = text.startsWith('@') && Object.keys(people).find((n) => n.toLowerCase() === text.slice(1).toLowerCase())
      return name ? { kind: 'mention', text: '@' + name } : { kind: 'text', text }
    }),
  )
</script>

<p>{#each parts as part, i (i)}{#if part.kind === 'link'}<a href={part.text} target="_blank" rel="noreferrer">{part.text}</a>{#if part.video}<button class="queue" title="Pôr esse vídeo na fila do YouTube da call" onclick={() => window.dispatchEvent(new CustomEvent('concord:fila', { detail: part.video }))}>Pôr na fila</button>{/if}{:else if part.kind === 'mention'}<span class="mention">{part.text}</span>{:else}{part.text}{/if}{/each}</p>

<style>
  p {
    margin: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color: var(--text);
  }

  a {
    color: #00a8fc;
  }

  a:hover {
    text-decoration: underline;
  }

  .queue {
    margin-left: 6px;
    padding: 1px 8px;
    border-radius: 10px;
    font-size: 12px;
    font-weight: 600;
    color: var(--text);
    background: var(--active);
    white-space: nowrap;
  }

  .queue:hover {
    color: #fff;
    background: var(--accent);
  }

  .mention {
    padding: 0 2px;
    border-radius: 3px;
    font-weight: 500;
    color: color-mix(in srgb, var(--accent), #fff 45%);
    background: color-mix(in srgb, var(--accent), transparent 70%);
  }
</style>
