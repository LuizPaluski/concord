<script lang="ts">
  import { api, mediaUrl, uploadImage, type Channel, type Guild } from './lib/api.svelte'
  import { emojis } from './lib/emojis.svelte'
  import Icon from './lib/Icon.svelte'
  import { revealed } from './lib/reveal.svelte'

  let { guild, channels, onclose, onerror }: { guild: Guild; channels: Channel[]; onclose: () => void; onerror: (err: unknown) => void } = $props()

  // Rascunho do formulário: começa com o valor salvo e não acompanha mudanças de fora.
  // svelte-ignore state_referenced_locally
  let name = $state(guild.name)
  // svelte-ignore state_referenced_locally
  let icon = $state(guild.icon)
  let names = $state<Record<number, string>>({})
  let confirming = $state(false)
  let emojiFile = $state<File | null>(null)
  let emojiName = $state('')
  let busy = $state(false)

  async function run(fn: () => Promise<unknown>) {
    busy = true
    try {
      await fn()
    } catch (err) {
      onerror(err)
    } finally {
      busy = false
    }
  }

  async function pickIcon(e: Event) {
    const input = e.currentTarget as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (file) await run(async () => (icon = await uploadImage(file, 256, 256)))
  }

  const saveServer = () => run(() => api(`/api/servers/${guild.id}`, { method: 'POST', body: { name, icon } }))

  function rename(c: Channel) {
    const next = names[c.id]?.trim()
    if (!next || next === c.name) return
    run(() => api(`/api/channels/${c.id}`, { method: 'POST', body: { name: next } }))
  }

  function remove(c: Channel) {
    if (confirm(`Apagar ${c.kind === 'text' ? '#' : ''}${c.name}? As mensagens dele somem junto.`)) run(() => api(`/api/channels/${c.id}`, { method: 'DELETE' }))
  }

  function pickEmoji(e: Event) {
    const input = e.currentTarget as HTMLInputElement
    emojiFile = input.files?.[0] ?? null
    input.value = ''
    if (emojiFile) emojiName = emojiFile.name.replace(/\.[^.]+$/, '').toLowerCase().replace(/[^a-z0-9_]+/g, '_').slice(0, 32)
  }

  // A lista se atualiza pelo evento emojis do ws.
  const addEmoji = (file: File) =>
    run(async () => {
      const media = await uploadImage(file, 64, 64)
      await api(`/api/servers/${guild.id}/emojis`, { method: 'POST', body: { name: emojiName, media } })
      emojiFile = null
    })

  const removeEmoji = (id: number, name: string) => confirm(`Apagar o emoji :${name}:?`) && run(() => api(`/api/emojis/${id}`, { method: 'DELETE' }))

  const removeServer = () => run(async () => (await api(`/api/servers/${guild.id}`, { method: 'DELETE' }), onclose()))
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />

<div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <div class="modal wide" role="dialog" aria-modal="true" aria-labelledby="server-title">
    <header>
      <h2 id="server-title">Configurações do grupo</h2>
      <button class="icon-btn" title="Fechar" aria-label="Fechar" onclick={onclose}><Icon name="close" /></button>
    </header>

    <div class="overview">
      <label class="pic" title="Trocar ícone">
        {#if icon}<img src={mediaUrl(icon)} alt="" />{:else}<span>{name[0] ?? '?'}</span>{/if}
        <em>Trocar</em>
        <input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden onchange={pickIcon} />
      </label>
      <div class="grow">
        <span class="label">Nome do grupo</span>
        <input bind:value={name} maxlength="32" />
        <div class="row-actions">
          {#if icon}<button class="btn ghost" onclick={() => (icon = '')}>Remover ícone</button>{/if}
          <button class="btn" disabled={busy || !name.trim() || (name === guild.name && icon === guild.icon)} onclick={saveServer}>Salvar</button>
        </div>
      </div>
    </div>

    <span class="label">Canais</span>
    <ul class="channels">
      {#each channels as c (c.id)}
        <li>
          <Icon name={c.kind === 'text' ? 'hash' : 'volume'} size={18} />
          <input
            value={names[c.id] ?? c.name}
            maxlength="32"
            aria-label="Nome do canal {c.name}"
            oninput={(e) => (names[c.id] = e.currentTarget.value)}
            onblur={() => rename(c)}
            onkeydown={(e) => e.key === 'Enter' && e.currentTarget.blur()}
          />
          <button class="icon-btn" title="Apagar canal" aria-label="Apagar canal {c.name}" disabled={busy} onclick={() => remove(c)}><Icon name="trash" size={18} /></button>
        </li>
      {/each}
    </ul>
    <small class="hint">Clique no nome para renomear. Para criar canal, use o + ao lado da categoria.</small>

    {#if revealed()}
      <span class="label">Emojis ({emojis.list.length}/50)</span>
      <ul class="emojis">
        {#each emojis.list as e (e.id)}
          <li>
            <img src={mediaUrl(e.media)} alt="" />
            <span class="grow">:{e.name}: <small>de {e.owner}</small></span>
            <button class="icon-btn" title="Apagar emoji" aria-label="Apagar emoji {e.name}" disabled={busy} onclick={() => removeEmoji(e.id, e.name)}><Icon name="trash" size={18} /></button>
          </li>
        {/each}
      </ul>
      {#if emojiFile}
        {@const file = emojiFile}
        <form class="new-emoji" onsubmit={(e) => (e.preventDefault(), addEmoji(file))}>
          <input bind:value={emojiName} maxlength="32" pattern={'[a-z0-9_]{2,32}'} aria-label="Nome do emoji" />
          <button class="btn ghost" type="button" onclick={() => (emojiFile = null)}>Cancelar</button>
          <button class="btn" disabled={busy}>Salvar</button>
        </form>
      {:else}
        <label class="btn ghost add-emoji">
          Adicionar emoji
          <input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden onchange={pickEmoji} />
        </label>
      {/if}
      <small class="hint">Nome com letras minúsculas, números e _. No chat, escreva :nome: para usar.</small>
    {/if}

    <div class="danger-zone">
      {#if confirming}
        <p>Apagar <strong>{guild.name}</strong> remove todos os canais e mensagens. Não tem volta.</p>
        <div class="row-actions">
          <button class="btn ghost" onclick={() => (confirming = false)}>Cancelar</button>
          <button class="btn danger" disabled={busy} onclick={removeServer}>Apagar grupo</button>
        </div>
      {:else}
        <button class="btn danger" onclick={() => (confirming = true)}>Apagar grupo</button>
      {/if}
    </div>
  </div>
</div>

<style>
  .wide {
    width: min(560px, calc(100% - 32px));
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 16px;
  }

  header h2 {
    margin: 0;
    text-align: left;
  }

  .overview {
    display: flex;
    gap: 20px;
    align-items: flex-start;
  }

  .pic {
    position: relative;
    flex: none;
    display: grid;
    place-items: center;
    width: 96px;
    height: 96px;
    margin-top: 16px;
    overflow: hidden;
    border-radius: 50%;
    background: var(--accent);
    color: #fff;
    font-size: 36px;
    font-weight: 700;
    cursor: pointer;
  }

  .pic img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .pic em {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    font-size: 12px;
    font-style: normal;
    font-weight: 700;
    text-transform: uppercase;
    background: #0009;
    opacity: 0;
    transition: opacity 0.15s;
  }

  .pic:hover em {
    opacity: 1;
  }

  .grow {
    flex: 1;
  }

  .row-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 12px;
  }

  .channels {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .channels li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 2px 4px 2px 10px;
    border-radius: 4px;
    color: var(--muted);
  }

  .channels li:hover {
    background: var(--hover);
  }

  .channels input {
    padding: 6px;
    background: none;
  }

  .channels input:focus {
    background: var(--rail);
  }

  .hint {
    display: block;
    margin-top: 8px;
    font-size: 13px;
    color: var(--faint);
  }

  .emojis {
    margin: 0;
    padding: 0;
    list-style: none;
    max-height: 200px;
    overflow-y: auto;
  }

  .emojis li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 2px 4px 2px 10px;
    border-radius: 4px;
  }

  .emojis li:hover {
    background: var(--hover);
  }

  .emojis img {
    width: 28px;
    height: 28px;
    object-fit: contain;
  }

  .emojis small {
    color: var(--faint);
  }

  .new-emoji {
    display: flex;
    gap: 8px;
    margin-top: 8px;
  }

  .add-emoji {
    display: inline-block;
    margin-top: 8px;
    cursor: pointer;
  }

  .danger-zone {
    margin-top: 24px;
    padding: 16px;
    border: 1px solid color-mix(in srgb, var(--red), transparent 50%);
    border-radius: var(--radius);
  }

  .danger-zone p {
    margin: 0;
  }
</style>
