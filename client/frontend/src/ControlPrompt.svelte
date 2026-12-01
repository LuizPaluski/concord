<script lang="ts">
  import { control } from './lib/control.svelte'
  import Avatar from './lib/Avatar.svelte'
  import Name from './lib/Name.svelte'
</script>

{#if control.requests.length || control.controller}
  <aside class="prompt" aria-label="Controle remoto" aria-live="assertive">
    {#each control.requests as name (name)}
      <div class="row">
        <Avatar {name} size={28} />
        <p><Name {name} /> quer controlar o seu PC pela transmissão.</p>
        <button class="deny" onclick={() => control.deny(name)}>Recusar</button>
        <button class="allow" onclick={() => control.allow(name)}>Permitir</button>
      </div>
    {/each}
    {#if control.controller}
      <div class="row active">
        <Avatar name={control.controller} size={28} />
        <p><Name name={control.controller} /> está controlando o seu PC. <small>Ctrl+Alt+Backspace também devolve.</small></p>
        <button class="allow" onclick={() => control.revoke()}>Retomar</button>
      </div>
    {/if}
  </aside>
{/if}

<style>
  .prompt {
    position: fixed;
    left: 50%;
    bottom: 24px;
    z-index: 25;
    display: flex;
    flex-direction: column;
    gap: 8px;
    width: min(520px, calc(100vw - 32px));
    transform: translateX(-50%);
  }

  .row {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 12px;
    border-radius: var(--radius);
    background: var(--panel);
    box-shadow: 0 8px 32px #0009;
    border-left: 4px solid var(--accent);
  }

  .row.active {
    border-left-color: var(--red);
  }

  p {
    flex: 1;
    margin: 0;
    font-size: 14px;
    color: var(--text);
  }

  small {
    display: block;
    font-size: 12px;
    color: var(--muted);
  }

  button {
    padding: 6px 12px;
    border-radius: 4px;
    font-weight: 600;
  }

  .deny {
    color: var(--text);
    background: var(--active);
  }

  .allow {
    color: #fff;
    background: var(--accent);
  }

  .active .allow {
    background: var(--red);
  }
</style>
