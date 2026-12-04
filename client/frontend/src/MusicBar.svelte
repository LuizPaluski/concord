<script lang="ts">
  import AskText from './lib/AskText.svelte'
  import WatchPlayer, { videoId, type Watch, type WatchAction } from './WatchPlayer.svelte'

  let { watch, onaction, onerror }: { watch: Watch | null; onaction: (a: WatchAction) => void; onerror: (err: unknown) => void } = $props()

  let asking = $state(false)

  function play(link: string) {
    const id = videoId(link)
    if (!id) return onerror('Link do YouTube inválido.')
    asking = false
    onaction({ action: 'add', video: id, audio: true })
  }
</script>

<!-- Fica no painel da call para a música seguir tocando enquanto a pessoa anda pelos canais de texto. -->
{#if watch?.audio}
  <WatchPlayer {watch} {onaction} />
{:else if asking}
  <div class="music">
    <AskText placeholder="Link do YouTube" action="Tocar" onsubmit={play} oncancel={() => (asking = false)} />
  </div>
{:else}
  <div class="music">
    <button class="pill" title="Toca um link do YouTube para toda a call" onclick={() => (asking = true)}>Tocar música</button>
  </div>
{/if}

<style>
  .music {
    padding: 8px;
    background: var(--panel);
    border-bottom: 1px solid #ffffff0f;
  }

  .pill {
    width: 100%;
    padding: 6px 10px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text);
    background: var(--active);
  }

  .pill:hover {
    color: #fff;
    background: var(--accent);
  }
</style>
