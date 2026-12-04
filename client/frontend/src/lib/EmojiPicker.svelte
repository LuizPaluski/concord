<script lang="ts" module>
  const EMOJIS = [
    '😂', '🤣', '😭', '😅', '😊', '😍', '🥰', '😘', '😎', '🤩', '🥳', '😏', '🤔', '🤨', '😐', '🙄',
    '😴', '🤤', '😬', '🤐', '😳', '🥺', '😢', '😡', '🤬', '😱', '🤯', '🥶', '🤢', '💀', '👻', '🤡',
    '👍', '👎', '👏', '🙌', '🙏', '💪', '👀', '🫡', '🤝', '✌️', '🤙', '👋', '🫶', '🖕', '☝️', '👌',
    '❤️', '🧡', '💛', '💚', '💙', '💜', '🖤', '💔', '🔥', '✨', '⭐', '💯', '✅', '❌', '⚠️', '❓',
    '🎉', '🎮', '🕹️', '🏆', '⚽', '🍺', '🍕', '🍔', '☕', '🎵', '🎧', '📸', '💰', '🚀', '🐐', '🗿',
  ]
</script>

<script lang="ts">
  import { mediaUrl } from './api.svelte'
  import { emojis } from './emojis.svelte'
  import { revealed } from './reveal.svelte'

  let { onpick }: { onpick: (emoji: string) => void } = $props()
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="picker" onclick={(e) => e.stopPropagation()}>
  {#if revealed() && emojis.list.length}
    <small>Do grupo</small>
    {#each emojis.list as e (e.id)}
      <button title=":{e.name}:" onclick={() => onpick(`:${e.name}:`)}><img src={mediaUrl(e.media)} alt=":{e.name}:" /></button>
    {/each}
    <small>Padrão</small>
  {/if}
  {#each EMOJIS as emoji (emoji)}
    <button title={emoji} onclick={() => onpick(emoji)}>{emoji}</button>
  {/each}
</div>

<style>
  .picker {
    display: grid;
    grid-template-columns: repeat(8, 36px);
    gap: 2px;
    max-height: 240px;
    overflow-y: auto;
    padding: 8px;
    border-radius: var(--radius);
    background: var(--rail);
    box-shadow: 0 8px 24px #0007;
    animation: pop 0.12s ease-out;
  }

  button {
    height: 36px;
    border-radius: 4px;
    font-size: 22px;
    line-height: 1;
  }

  small {
    grid-column: 1 / -1;
    padding: 4px 2px 0;
    font-size: 12px;
    font-weight: 600;
    color: var(--muted);
  }

  img {
    width: 26px;
    height: 26px;
    object-fit: contain;
  }

  button:hover {
    background: var(--hover);
  }
</style>
