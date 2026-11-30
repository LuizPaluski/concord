<script lang="ts">
  import { auth } from './lib/api.svelte'
  import { desktop } from './lib/desktop'
  import Chat from './Chat.svelte'
  import Login from './Login.svelte'
  import TitleBar from './TitleBar.svelte'
  import Updater from './Updater.svelte'
  import Snow from './Snow.svelte'
  import { settings } from './lib/settings.svelte'

  const natal = $derived(settings.theme === 'natal')
  const BULBS = 48
</script>

<div class="app" class:desktop={!!desktop}>
  {#if desktop}<TitleBar />{/if}
  <div class="view">
    {#if auth.session}
      <Chat />
    {:else}
      <Login />
    {/if}
  </div>
</div>
<Updater />
{#if natal}
  <div class="lights" class:below-bar={!!desktop} aria-hidden="true">
    {#each { length: BULBS } as _, i (i)}<i style:--d="{(i % 6) * 0.35}s"></i>{/each}
  </div>
  {#if settings.snow}<Snow />{/if}
{/if}

<style>
  .app {
    height: 100%;
    display: grid;
    grid-template-rows: 1fr;
  }

  .app.desktop {
    grid-template-rows: 24px 1fr;
  }

  .view {
    min-height: 0;
  }

  /* Pisca-pisca de natal pendurado no topo da janela, sem pegar clique. */
  .lights {
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    z-index: 9;
    display: flex;
    justify-content: space-between;
    padding: 0 6px;
    height: 12px;
    pointer-events: none;
    background: radial-gradient(ellipse 18px 6px at 50% 0, transparent 70%, #0a3d1f 72%, transparent 80%) 0 -2px / 28px 10px repeat-x;
  }

  .lights.below-bar {
    top: 24px;
  }

  .lights i {
    width: 6px;
    height: 9px;
    margin-top: 2px;
    border-radius: 50% 50% 45% 45%;
    animation: blink 2.1s ease-in-out var(--d) infinite;
  }

  .lights i:nth-child(4n + 1) {
    --c: #ff3b3b;
  }

  .lights i:nth-child(4n + 2) {
    --c: #ffd23f;
  }

  .lights i:nth-child(4n + 3) {
    --c: #3ddc84;
  }

  .lights i:nth-child(4n + 4) {
    --c: #4aa8ff;
  }

  .lights i {
    background: var(--c);
    box-shadow: 0 0 6px 1px var(--c);
  }

  @keyframes blink {
    50% {
      opacity: 0.25;
      box-shadow: none;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .lights i {
      animation: none;
    }
  }
</style>
