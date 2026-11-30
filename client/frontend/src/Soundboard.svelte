<script lang="ts">
  import { onMount } from 'svelte'
  import { api, auth, uploadFile } from './lib/api.svelte'
  import AskText from './lib/AskText.svelte'
  import Icon from './lib/Icon.svelte'

  type Sound = { id: number; name: string; file: string; owner: string }

  let { server, owner, onplay, onstop, onerror }: { server: number; owner: boolean; onplay: (id: number) => void; onstop: () => void; onerror: (err: unknown) => void } = $props()

  let sounds = $state<Sound[]>([])
  let busy = $state(false)
  // Arquivo escolhido esperando o nome do som.
  let pending = $state<File | null>(null)
  const me = auth.session!.user.name

  const load = async () => (sounds = await api<Sound[]>(`/api/servers/${server}/sounds`))
  onMount(() => {
    load().catch(onerror)
  })

  function pick(e: Event) {
    const input = e.currentTarget as HTMLInputElement
    pending = input.files?.[0] ?? null
    input.value = ''
  }

  async function add(file: File, name: string) {
    pending = null
    busy = true
    try {
      const up = await uploadFile(file)
      await api(`/api/servers/${server}/sounds`, { method: 'POST', body: { name, file: up.id } })
      await load()
    } catch (err) {
      onerror(err)
    } finally {
      busy = false
    }
  }

  async function remove(s: Sound) {
    if (!confirm(`Apagar o som "${s.name}"?`)) return
    await api(`/api/sounds/${s.id}`, { method: 'DELETE' }).catch(onerror)
    await load().catch(onerror)
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="board" onclick={(e) => e.stopPropagation()}>
  <header>
    <strong>Soundboard</strong>
    {#if owner}<button class="stop" title="Para o som que está tocando para todo mundo na call" onclick={onstop}>Parar sons</button>{/if}
    <label class="add" title="Adicionar som (MP3, WAV ou OGG até 1 MB)">
      <Icon name="plus" size={16} /> {busy ? 'Enviando…' : 'Adicionar'}
      <input type="file" accept="audio/mpeg,audio/wav,audio/ogg,.mp3,.wav,.ogg" hidden disabled={busy} onchange={pick} />
    </label>
  </header>
  {#if pending}
    {@const file = pending}
    <div class="naming">
      <small>Nome do som</small>
      <AskText placeholder="Nome do som" value={file.name.replace(/\.[^.]+$/, '').slice(0, 32)} action="Salvar" onsubmit={(name) => add(file, name.slice(0, 32))} oncancel={() => (pending = null)} />
    </div>
  {/if}
  {#if sounds.length}
    <div class="grid">
      {#each sounds as s (s.id)}
        <div class="sound">
          <button class="play" title="Tocar para a call" onclick={() => onplay(s.id)}>{s.name}</button>
          {#if s.owner === me || owner}
            <button class="del" title="Apagar som" aria-label="Apagar {s.name}" onclick={() => remove(s)}><Icon name="close" size={12} /></button>
          {/if}
        </div>
      {/each}
    </div>
  {:else}
    <p>Nenhum som ainda. Adicione um MP3, WAV ou OGG curto, de até 1 MB.</p>
  {/if}
</div>

<style>
  .board {
    width: 300px;
    padding: 10px;
    border-radius: var(--radius);
    background: var(--rail);
    box-shadow: 0 8px 24px #0007;
    animation: pop 0.12s ease-out;
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 8px;
    color: var(--strong);
  }

  .stop {
    margin: 0 6px 0 auto;
    padding: 4px 8px;
    border-radius: 4px;
    font-size: 13px;
    color: #fff;
    background: var(--red);
  }

  .add {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 4px 8px;
    border-radius: 4px;
    font-size: 13px;
    color: var(--text);
    background: var(--active);
    cursor: pointer;
  }

  .naming {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-bottom: 8px;
  }

  .naming small {
    font-size: 12px;
    color: var(--muted);
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 6px;
    max-height: 260px;
    overflow-y: auto;
  }

  .sound {
    position: relative;
  }

  .play {
    width: 100%;
    padding: 10px 8px;
    border-radius: 6px;
    font-size: 13px;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--strong);
    background: var(--sidebar);
  }

  .play:hover {
    background: var(--accent);
    color: #fff;
  }

  .del {
    position: absolute;
    top: -4px;
    right: -4px;
    display: none;
    place-items: center;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    color: #fff;
    background: var(--red);
  }

  .sound:hover .del {
    display: grid;
  }

  p {
    margin: 0;
    font-size: 13px;
    color: var(--muted);
  }
</style>
