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
  import AskText from './AskText.svelte'
  import { api, auth, mediaUrl, uploadImage } from './api.svelte'
  import { emojis } from './emojis.svelte'
  import { revealed } from './reveal.svelte'

  let { onpick }: { onpick: (emoji: string) => void } = $props()

  // Qualquer membro sobe emoji daqui; a tela do grupo só abre para o dono.
  let file = $state<File | null>(null)
  let error = $state('')

  function choose(e: Event) {
    const input = e.currentTarget as HTMLInputElement
    file = input.files?.[0] ?? null
    input.value = ''
    error = ''
  }

  // Quem subiu apaga daqui; o dono do grupo apaga qualquer um nas configurações.
  async function remove(id: number, name: string) {
    if (!confirm(`Apagar o emoji :${name}:?`)) return
    await api(`/api/emojis/${id}`, { method: 'DELETE' }).catch((err) => (error = err instanceof Error ? err.message : String(err)))
  }

  async function add(name: string) {
    try {
      const media = await uploadImage(file!, 64, 64)
      await api(`/api/servers/${emojis.server}/emojis`, { method: 'POST', body: { name, media } })
      file = null
    } catch (err) {
      error = err instanceof Error ? err.message : String(err)
    }
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="picker" onclick={(e) => e.stopPropagation()}>
  {#if revealed() && emojis.server}
    <small>Do grupo</small>
    {#each emojis.list as e (e.id)}
      <button
        title={e.owner === auth.session?.user.name ? `:${e.name}: (botão direito apaga)` : `:${e.name}:`}
        onclick={() => onpick(`:${e.name}:`)}
        oncontextmenu={(ev) => e.owner === auth.session?.user.name && (ev.preventDefault(), remove(e.id, e.name))}><img src={mediaUrl(e.media)} alt=":{e.name}:" /></button>
    {/each}
    {#if emojis.list.length < 50}
      <label class="add" title="Adicionar emoji ao grupo">+<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden onchange={choose} /></label>
    {/if}
    {#if file}
      <div class="ask">
        <AskText
          placeholder="nome_do_emoji"
          value={file.name.replace(/\.[^.]+$/, '').toLowerCase().replace(/[^a-z0-9_]+/g, '_').slice(0, 32)}
          action="Salvar"
          onsubmit={add}
          oncancel={() => (file = null)} />
      </div>
    {/if}
    {#if error}<small class="error">{error}</small>{/if}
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

  .add {
    display: grid;
    place-items: center;
    height: 36px;
    border: 1px dashed var(--muted);
    border-radius: 4px;
    font-size: 20px;
    color: var(--muted);
    cursor: pointer;
  }

  .ask {
    grid-column: 1 / -1;
  }

  .error {
    color: var(--red);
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
