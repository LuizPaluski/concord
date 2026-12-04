<script lang="ts">
  import { api, auth, type Message } from './lib/api.svelte'
  import Attachment from './lib/Attachment.svelte'
  import Avatar from './lib/Avatar.svelte'
  import EmojiPicker from './lib/EmojiPicker.svelte'
  import { emojiUrl } from './lib/emojis.svelte'
  import Icon from './lib/Icon.svelte'
  import MessageBody from './lib/MessageBody.svelte'
  import Name from './lib/Name.svelte'
  import Poll from './lib/Poll.svelte'
  import Game from './lib/Game.svelte'
  import { revealed } from './lib/reveal.svelte'

  let {
    m,
    follow,
    canDelete,
    canPin,
    stamp,
    clock,
    onreply,
    onview,
    oncard,
    onjump,
    onerror,
  }: {
    m: Message
    follow: boolean
    canDelete: boolean
    canPin: boolean
    stamp: string
    clock: string
    onreply: (m: Message) => void
    onview: (url: string) => void
    oncard: (e: MouseEvent, name: string) => void
    onjump: (id: number) => void
    onerror: (err: unknown) => void
  } = $props()

  const me = auth.session!.user.name
  const mine = $derived(m.author === me)
  const mentioned = $derived(!mine && new RegExp(`@${me.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?![\\p{L}\\p{N}_])`, 'iu').test(m.body))

  let editing = $state(false)
  let draft = $state('')
  let picking = $state(false)

  function startEdit() {
    draft = m.body
    editing = true
  }

  async function saveEdit() {
    const body = draft.trim()
    editing = false
    if (!body || body === m.body) return
    await api(`/api/messages/${m.id}`, { method: 'POST', body: { body } }).catch(onerror)
  }

  function onEditKey(e: KeyboardEvent) {
    if (e.key === 'Escape') editing = false
    else if (e.key === 'Enter' && !e.shiftKey) (e.preventDefault(), saveEdit())
  }

  async function remove() {
    if (confirm('Apagar esta mensagem?')) await api(`/api/messages/${m.id}`, { method: 'DELETE' }).catch(onerror)
  }

  async function pin() {
    await api(`/api/messages/${m.id}/pin`, { method: 'POST', body: { pinned: !m.pinnedAt } }).catch(onerror)
  }

  async function react(emoji: string) {
    picking = false
    await api(`/api/messages/${m.id}/reactions`, { method: 'POST', body: { emoji } }).catch(onerror)
  }
</script>

<svelte:window onclick={() => (picking = false)} />

<div class="msg" class:follow class:head={!follow} class:mentioned id="msg-{m.id}">
  {#if m.replyTo}
    <button class="reply" onclick={() => onjump(m.replyTo!.id)}>
      <span class="curve"></span>
      <Avatar name={m.replyTo.author} size={16} />
      <strong><Name name={m.replyTo.author} /></strong>
      <span class="excerpt">{m.replyTo.body || 'anexo'}</span>
    </button>
  {/if}
  <div class="row">
    {#if follow}
      <time>{clock}</time>
    {:else}
      <button class="pic" aria-label="Perfil de {m.author}" onclick={(e) => oncard(e, m.author)}><Avatar name={m.author} /></button>
    {/if}
    <div class="content">
      {#if !follow}
        <div class="meta">
          <button class="author" onclick={(e) => oncard(e, m.author)}><Name name={m.author} /></button>
          <time>{stamp}</time>
        </div>
      {/if}
      {#if editing}
        <!-- svelte-ignore a11y_autofocus -->
        <textarea class="edit" bind:value={draft} onkeydown={onEditKey} maxlength="4000" autofocus></textarea>
        <small class="hint">Esc para cancelar, Enter para salvar</small>
      {:else if m.body}
        <div class="body"><MessageBody body={m.body} />{#if m.editedAt}<small class="edited" title="Editada">(editada)</small>{/if}</div>
      {/if}
      {#if m.file}<Attachment file={m.file} {onview} />{/if}
      {#if m.poll}<Poll id={m.id} poll={m.poll} {onerror} />{/if}
      {#if m.game}<Game id={m.id} game={m.game} author={m.author} createdAt={m.createdAt} {onerror} />{/if}
      {#if m.reactions?.length}
        <div class="reactions">
          {#each m.reactions as r (r.emoji)}
            <button class="chip" class:on={r.users.includes(me)} title={r.users.join(', ')} onclick={() => react(r.emoji)}>{#if emojiUrl(r.emoji)}<img src={emojiUrl(r.emoji)} alt={r.emoji} />{:else}{r.emoji}{/if} <span>{r.users.length}</span></button>
          {/each}
        </div>
      {/if}
    </div>
  </div>

  {#if !editing}
    <div class="tools" class:open={picking}>
      <button title="Reagir" aria-label="Reagir" onclick={(e) => (e.stopPropagation(), (picking = !picking))}><Icon name="smile" size={18} /></button>
      <button title="Responder" aria-label="Responder" onclick={() => onreply(m)}><Icon name="reply" size={18} /></button>
      {#if canPin && revealed()}<button title={m.pinnedAt ? 'Desafixar' : 'Fixar'} aria-label={m.pinnedAt ? 'Desafixar' : 'Fixar'} onclick={pin}><Icon name="pin" size={18} /></button>{/if}
      {#if mine && m.body}<button title="Editar" aria-label="Editar" onclick={startEdit}><Icon name="pencil" size={18} /></button>{/if}
      {#if canDelete}<button class="danger" title="Apagar" aria-label="Apagar" onclick={remove}><Icon name="trash" size={18} /></button>{/if}
    </div>
    {#if picking}<div class="picker"><EmojiPicker onpick={react} /></div>{/if}
  {/if}
</div>

<style>
  .msg {
    position: relative;
    padding: 2px 48px 2px 16px;
  }

  .msg:hover {
    background: color-mix(in srgb, var(--chat), #000 6%);
  }

  .head {
    margin-top: 17px;
  }

  .mentioned {
    background: color-mix(in srgb, #f0b232, transparent 90%);
    box-shadow: inset 2px 0 0 #f0b232;
  }

  .mentioned:hover {
    background: color-mix(in srgb, #f0b232, transparent 85%);
  }

  .row {
    display: flex;
    gap: 16px;
  }

  .content {
    flex: 1;
    min-width: 0;
  }

  .pic,
  .author {
    display: block;
    height: max-content;
  }

  .pic {
    margin-top: 2px;
    border-radius: 50%;
  }

  .author {
    font-weight: 500;
    color: var(--strong);
  }

  .author:hover {
    text-decoration: underline;
  }

  .meta {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }

  .meta time {
    font-size: 12px;
    color: var(--faint);
  }

  .follow time {
    flex: none;
    width: 40px;
    padding-top: 3px;
    text-align: center;
    font-size: 11px;
    color: var(--faint);
    visibility: hidden;
  }

  .follow:hover time {
    visibility: visible;
  }

  .body {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px;
  }

  .edited {
    font-size: 11px;
    color: var(--faint);
  }

  .edit {
    width: 100%;
    margin-top: 4px;
    padding: 8px 10px;
    border: 0;
    border-radius: var(--radius);
    background: var(--input);
    resize: none;
    field-sizing: content;
    outline: none;
  }

  .hint {
    font-size: 12px;
    color: var(--faint);
  }

  .reply {
    position: relative;
    display: flex;
    align-items: center;
    gap: 4px;
    max-width: 100%;
    margin: 0 0 2px 56px;
    font-size: 13px;
    color: var(--muted);
  }

  .curve {
    position: absolute;
    left: -34px;
    top: 9px;
    width: 30px;
    height: 10px;
    border-left: 2px solid var(--line);
    border-top: 2px solid var(--line);
    border-top-left-radius: 6px;
  }

  .reply strong {
    font-weight: 600;
    white-space: nowrap;
  }

  .excerpt {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .reply:hover .excerpt {
    color: var(--text);
  }

  .reactions {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-top: 4px;
  }

  .chip {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 2px 8px;
    border-radius: 8px;
    border: 1px solid transparent;
    font-size: 15px;
    background: var(--sidebar);
  }

  .chip img {
    width: 18px;
    height: 18px;
    object-fit: contain;
  }

  .chip span {
    font-size: 12px;
    font-weight: 600;
    color: var(--muted);
  }

  .chip.on {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent), transparent 80%);
  }

  .chip:hover {
    border-color: var(--line);
  }

  .tools {
    position: absolute;
    top: -16px;
    right: 16px;
    display: none;
    padding: 2px;
    border-radius: 6px;
    background: var(--sidebar);
    box-shadow: 0 0 0 1px var(--line);
  }

  .msg:hover .tools,
  .tools.open {
    display: flex;
  }

  .tools button {
    display: grid;
    place-items: center;
    width: 32px;
    height: 30px;
    border-radius: 4px;
    color: var(--muted);
  }

  .tools button:hover {
    background: var(--hover);
    color: var(--strong);
  }

  .tools .danger:hover {
    color: var(--red);
  }

  .picker {
    position: absolute;
    top: 18px;
    right: 16px;
    z-index: 6;
  }
</style>
