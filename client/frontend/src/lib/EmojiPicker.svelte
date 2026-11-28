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
  let { onpick }: { onpick: (emoji: string) => void } = $props()
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="picker" onclick={(e) => e.stopPropagation()}>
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

  button:hover {
    background: var(--hover);
  }
</style>
