<script lang="ts">
  import { settings } from './lib/settings.svelte'

  let { onprofile }: { onprofile: () => void } = $props()

  const OPTIONS = [
    { value: 'online', label: 'Online', hint: '' },
    { value: 'idle', label: 'Ausente', hint: '' },
    { value: 'dnd', label: 'Não perturbe', hint: 'Sem som e sem notificação de mensagem.' },
    { value: 'invisible', label: 'Invisível', hint: 'Aparece offline para os outros.' },
  ] as const
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="menu" onclick={(e) => e.stopPropagation()}>
  <label class="text">
    <span>Frase de status</span>
    <input bind:value={settings.statusText} maxlength="64" placeholder="O que você está fazendo?" />
  </label>
  {#each OPTIONS as o (o.value)}
    <button class:on={settings.status === o.value} onclick={() => (settings.status = o.value)}>
      <i class="dot {o.value}"></i>
      <span>
        <strong>{o.label}</strong>
        {#if o.hint}<small>{o.hint}</small>{/if}
      </span>
    </button>
  {/each}
  <hr />
  <button onclick={onprofile}><span><strong>Ver meu perfil</strong></span></button>
</div>

<style>
  .menu {
    width: 240px;
    padding: 8px;
    border-radius: var(--radius);
    background: var(--rail);
    box-shadow: 0 8px 24px #0007;
    animation: pop 0.12s ease-out;
  }

  .text {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 4px 4px 8px;
    font-size: 12px;
    font-weight: 700;
    text-transform: uppercase;
    color: var(--muted);
  }

  .text input {
    padding: 6px 8px;
    font-size: 14px;
    font-weight: 400;
    text-transform: none;
    background: var(--sidebar);
  }

  button {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 6px 8px;
    border-radius: 4px;
    text-align: left;
  }

  button:hover {
    background: var(--hover);
  }

  button.on strong {
    color: var(--strong);
  }

  button span {
    display: flex;
    flex-direction: column;
  }

  strong {
    font-size: 14px;
    font-weight: 500;
  }

  small {
    font-size: 12px;
    color: var(--muted);
  }

  .dot {
    flex: none;
    width: 10px;
    height: 10px;
    border-radius: 50%;
  }

  .dot.online {
    background: var(--green);
  }

  .dot.idle {
    background: #f0b232;
  }

  .dot.dnd {
    background: var(--red);
  }

  .dot.invisible {
    border: 2px solid var(--faint);
  }

  hr {
    border: 0;
    border-top: 1px solid var(--line);
  }
</style>
