<script lang="ts">
  import MessageBody from './lib/MessageBody.svelte'
  import { api, type Message } from './lib/api.svelte'
  import Avatar from './lib/Avatar.svelte'
  import Icon from './lib/Icon.svelte'
  import Name from './lib/Name.svelte'

  // tick muda quando alguém fixa, desafixa, edita ou apaga no canal; com o painel aberto, busca de novo.
  let {
    channel,
    tick,
    stamp,
    onjump,
    onerror,
  }: { channel: number; tick: number; stamp: (ts: number) => string; onjump: (id: number) => void; onerror: (err: unknown) => void } = $props()

  let open = $state(false)
  let pins = $state<Message[]>([])

  $effect(() => {
    if (!open) return
    tick
    api<Message[]>(`/api/channels/${channel}/pins`).then((list) => (pins = list), onerror)
  })

  function go(id: number) {
    if (!document.getElementById(`msg-${id}`)) return
    open = false
    onjump(id)
  }
</script>

<svelte:window onclick={() => (open = false)} />

<div class="pins">
  <button class="icon-btn" class:on={open} title="Mensagens fixadas" aria-label="Mensagens fixadas" onclick={(e) => (e.stopPropagation(), (open = !open))}>
    <Icon name="pin" size={22} />
  </button>
  {#if open}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="panel" onclick={(e) => e.stopPropagation()}>
      <h4>Mensagens fixadas</h4>
      {#each pins as m (m.id)}
        <button class="item" onclick={() => go(m.id)}>
          <Avatar name={m.author} size={24} />
          <div>
            <div class="meta"><strong><Name name={m.author} /></strong> <time>{stamp(m.createdAt)}</time></div>
            <p>{#if m.body}<MessageBody body={m.body} />{:else}{m.file?.name || m.poll?.question || 'jogo'}{/if}</p>
          </div>
        </button>
      {:else}
        <p class="empty">Nenhuma mensagem fixada neste canal.</p>
      {/each}
    </div>
  {/if}
</div>

<style>
  .pins {
    position: relative;
  }

  .icon-btn.on {
    color: var(--strong);
  }

  .panel {
    position: absolute;
    top: 40px;
    right: 0;
    z-index: 20;
    width: 360px;
    max-height: 70vh;
    overflow-y: auto;
    padding: 10px 8px;
    border-radius: var(--radius);
    background: var(--rail);
    box-shadow: 0 8px 24px #0007;
  }

  h4 {
    margin: 0 8px 8px;
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted);
  }

  .item {
    display: flex;
    gap: 10px;
    width: 100%;
    padding: 8px;
    border-radius: 4px;
    text-align: left;
    color: var(--text);
  }

  .item:hover {
    background: var(--hover);
  }

  .item > div {
    min-width: 0;
  }

  .meta {
    font-size: 13px;
  }

  .meta strong {
    color: var(--strong);
  }

  time {
    font-size: 11px;
    color: var(--faint);
  }

  p {
    margin: 2px 0 0;
    font-size: 14px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    display: -webkit-box;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .empty {
    margin: 0 8px 4px;
    color: var(--muted);
  }
</style>
