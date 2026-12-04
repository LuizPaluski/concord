<script lang="ts">
  import { people } from './api.svelte'
  import { videoId } from '../WatchPlayer.svelte'
  import { emojiUrl } from './emojis.svelte'

  let { body }: { body: string } = $props()

  // Link vira <a>, @nome de alguém conhecido ganha destaque e :nome: do grupo vira imagem; o resto é texto puro (sem {@html}).
  const parts = $derived(
    body.split(/(https?:\/\/[^\s<]+|@[\p{L}\p{N}_.-]+|:[a-z0-9_]{2,32}:)/u).map((text) => {
      if (/^https?:\/\//.test(text)) return { kind: 'link', text, video: /youtube\.com|youtu\.be/.test(text) ? videoId(text) : '' }
      const src = emojiUrl(text)
      if (src) return { kind: 'emoji', text, src }
      const name = text.startsWith('@') && Object.keys(people).find((n) => n.toLowerCase() === text.slice(1).toLowerCase())
      return name ? { kind: 'mention', text: '@' + name } : { kind: 'text', text }
    }),
  )
  // Como no Discord: mensagem só de emojis do grupo mostra eles grandes.
  const jumbo = $derived(parts.some((p) => p.kind === 'emoji') && parts.every((p) => p.kind === 'emoji' || !p.text.trim()))
</script>

<p class:jumbo>{#each parts as part, i (i)}{#if part.kind === 'link'}<a href={part.text} target="_blank" rel="noreferrer">{part.text}</a>{#if part.video}<button class="queue" title="Pôr esse vídeo na fila do YouTube da call" onclick={() => window.dispatchEvent(new CustomEvent('concord:fila', { detail: part.video }))}>Pôr na fila</button>{/if}{:else if part.kind === 'emoji'}<img class="emoji" src={part.src} alt={part.text} title={part.text} />{:else if part.kind === 'mention'}<span class="mention">{part.text}</span>{:else}{part.text}{/if}{/each}</p>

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

  .emoji {
    width: 22px;
    height: 22px;
    object-fit: contain;
    vertical-align: -0.3em;
  }

  .jumbo .emoji {
    width: 48px;
    height: 48px;
  }

  .mention {
    padding: 0 2px;
    border-radius: 3px;
    font-weight: 500;
    color: color-mix(in srgb, var(--accent), #fff 45%);
    background: color-mix(in srgb, var(--accent), transparent 70%);
  }
</style>
