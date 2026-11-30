<script lang="ts">
  // Campo de texto na própria tela: o prompt() do navegador não existe no Electron.
  let {
    placeholder,
    value = '',
    action,
    onsubmit,
    oncancel,
  }: { placeholder: string; value?: string; action: string; onsubmit: (text: string) => void; oncancel: () => void } = $props()

  // svelte-ignore state_referenced_locally
  let text = $state(value)
</script>

<form class="ask" onsubmit={(e) => (e.preventDefault(), text.trim() && onsubmit(text.trim()))}>
  <!-- svelte-ignore a11y_autofocus -->
  <input bind:value={text} {placeholder} maxlength="300" autofocus onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), oncancel())} />
  <button class="ok" disabled={!text.trim()}>{action}</button>
  <button type="button" class="no" onclick={oncancel}>Cancelar</button>
</form>

<style>
  .ask {
    display: flex;
    gap: 6px;
    align-items: center;
    width: 100%;
  }

  input {
    flex: 1;
    min-width: 0;
    padding: 7px 10px;
    font-size: 14px;
    background: var(--rail);
  }

  button {
    flex: none;
    padding: 6px 10px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 600;
  }

  .ok {
    color: #fff;
    background: var(--accent);
  }

  .ok:disabled {
    opacity: 0.5;
  }

  .no {
    color: var(--text);
    background: var(--active);
  }
</style>
