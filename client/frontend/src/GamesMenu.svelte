<script lang="ts">
  import Avatar from './lib/Avatar.svelte'
  import Name from './lib/Name.svelte'
  import { revealed } from './lib/reveal.svelte'

  type Start = { kind: 'dado'; sides: number } | { kind: 'moeda' } | { kind: 'sorteio'; pool: string[] } | { kind: 'jokenpo'; opponent: string }

  // pool: quem entra no sorteio (a call, ou quem está online); poolLabel diz de onde veio.
  let { rivals, pool, poolLabel, onstart, ondraw }: { rivals: string[]; pool: string[]; poolLabel: string; onstart: (g: Start) => void; ondraw?: () => void } = $props()
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="menu" onclick={(e) => e.stopPropagation()}>
  <h4>Dado</h4>
  <div class="row">
    {#each [6, 20, 100] as sides (sides)}
      <button onclick={() => onstart({ kind: 'dado', sides })}>D{sides}</button>
    {/each}
    <button onclick={() => onstart({ kind: 'moeda' })}>Moeda</button>
  </div>

  <h4>Sorteio</h4>
  <button class="wide" disabled={pool.length < 2} title={pool.join(', ')} onclick={() => onstart({ kind: 'sorteio', pool })}>
    {pool.length < 2 ? 'Precisa de pelo menos duas pessoas' : `Sortear entre ${poolLabel} (${pool.length})`}
  </button>

  <h4>Pedra, papel e tesoura</h4>
  {#if rivals.length}
    <div class="rivals">
      {#each rivals as name (name)}
        <button class="rival" onclick={() => onstart({ kind: 'jokenpo', opponent: name })}><Avatar {name} size={22} /> <Name {name} /></button>
      {/each}
    </div>
  {:else}
    <p>Ninguém para desafiar aqui.</p>
  {/if}

  {#if revealed() && ondraw}
    <h4>Desenho</h4>
    <button class="wide" onclick={ondraw}>Desenhe e adivinhe com o canal</button>
  {/if}
</div>

<style>
  .menu {
    width: 280px;
    padding: 10px 12px 12px;
    border-radius: var(--radius);
    background: var(--rail);
    box-shadow: 0 8px 24px #0007;
  }

  h4 {
    margin: 8px 0 6px;
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted);
  }

  h4:first-child {
    margin-top: 0;
  }

  .row {
    display: flex;
    gap: 6px;
  }

  button {
    padding: 6px 10px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text);
    background: var(--active);
  }

  button:hover:not(:disabled) {
    color: #fff;
    background: var(--accent);
  }

  button:disabled {
    opacity: 0.5;
  }

  .wide {
    width: 100%;
    text-align: left;
  }

  .rivals {
    display: flex;
    flex-direction: column;
    gap: 2px;
    max-height: 180px;
    overflow-y: auto;
  }

  .rival {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--text);
    background: none;
  }

  p {
    margin: 0;
    font-size: 13px;
    color: var(--muted);
  }
</style>
