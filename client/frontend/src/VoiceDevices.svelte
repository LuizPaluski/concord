<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { desktop } from './lib/desktop'
  import { vkName } from './lib/hotkey'
  import { settings } from './lib/settings.svelte'
  import { voice } from './lib/voice.svelte'

  let devices = $state<MediaDeviceInfo[]>([])
  let level = $state(0)
  let testing = $state(false)
  let stopTest = () => {}

  const of = (kind: MediaDeviceKind) => devices.filter((d) => d.kind === kind && d.deviceId !== 'default' && d.deviceId !== 'communications')

  async function refresh() {
    devices = await navigator.mediaDevices.enumerateDevices()
    // Sem permissão de microfone o Chromium esconde o nome dos aparelhos.
    if (devices.some((d) => d.kind === 'audioinput' && !d.label)) {
      const s = await navigator.mediaDevices.getUserMedia({ audio: true }).catch(() => null)
      s?.getTracks().forEach((t) => t.stop())
      devices = await navigator.mediaDevices.enumerateDevices()
    }
  }

  onMount(() => {
    refresh()
    navigator.mediaDevices.addEventListener('devicechange', refresh)
    return () => navigator.mediaDevices.removeEventListener('devicechange', refresh)
  })
  onDestroy(() => {
    stopTest()
    voice.keyCapture = null
  })

  function pick(kind: MediaDeviceKind, id: string) {
    if (kind === 'audioinput') settings.micId = id
    else if (kind === 'audiooutput') settings.speakerId = id
    else settings.camId = id
    voice.switchDevice(kind, id).catch(() => {})
    if (kind === 'audioinput' && testing) (stopTest(), test())
  }

  // Medidor: só lê o volume do microfone escolhido, sem mandar para ninguém.
  async function test() {
    if (testing) return stopTest()
    const stream = await navigator.mediaDevices.getUserMedia({ audio: { deviceId: settings.micId || undefined } })
    const ctx = new AudioContext()
    const analyser = ctx.createAnalyser()
    analyser.fftSize = 512
    ctx.createMediaStreamSource(stream).connect(analyser)
    const data = new Float32Array(analyser.fftSize)
    let frame = 0
    const loop = () => {
      analyser.getFloatTimeDomainData(data)
      const rms = Math.sqrt(data.reduce((s, x) => s + x * x, 0) / data.length)
      level = Math.min(1, rms * 6)
      frame = requestAnimationFrame(loop)
    }
    loop()
    testing = true
    stopTest = () => {
      cancelAnimationFrame(frame)
      stream.getTracks().forEach((t) => t.stop())
      ctx.close()
      testing = false
      level = 0
      stopTest = () => {}
    }
  }

  function captureKey() {
    voice.keyCapture = (vk) => {
      voice.keyCapture = null
      if (vk === 27) return
      settings.pttKey = vk
      settings.pttLabel = vkName(vk)
    }
  }
</script>

<section>
  {#each [{ kind: 'audioinput', label: 'Microfone' }, { kind: 'audiooutput', label: 'Saída de áudio' }, { kind: 'videoinput', label: 'Câmera' }] as const as d (d.kind)}
    <label class="row">
      <span><strong>{d.label}</strong></span>
      <select
        value={d.kind === 'audioinput' ? settings.micId : d.kind === 'audiooutput' ? settings.speakerId : settings.camId}
        onchange={(e) => pick(d.kind, e.currentTarget.value)}
      >
        <option value="">Padrão do Windows</option>
        {#each of(d.kind) as dev (dev.deviceId)}
          <option value={dev.deviceId}>{dev.label || 'Aparelho sem nome'}</option>
        {/each}
      </select>
    </label>
  {/each}
  <div class="row">
    <span>
      <strong>Testar microfone</strong>
      <small>Fale e veja a barra mexer. Ninguém escuta este teste.</small>
    </span>
    <button class="btn" onclick={() => test().catch(() => {})}>{testing ? 'Parar' : 'Testar'}</button>
  </div>
  {#if testing}<div class="meter"><i style:width="{level * 100}%"></i></div>{/if}
</section>

<h3>Modo de entrada</h3>
<section>
  <div class="row">
    <span>
      <strong>{settings.voiceMode === 'ptt' ? 'Apertar para falar' : 'Detecção de voz'}</strong>
      <small>{settings.voiceMode === 'ptt' ? 'O microfone só abre enquanto a tecla estiver apertada, mesmo com o jogo aberto.' : 'O microfone fica aberto e o filtro corta o barulho.'}</small>
    </span>
    <div class="choices" role="group" aria-label="Modo de entrada">
      <button aria-pressed={settings.voiceMode === 'voice'} class:on={settings.voiceMode === 'voice'} onclick={() => (settings.voiceMode = 'voice')}>Voz</button>
      <button aria-pressed={settings.voiceMode === 'ptt'} class:on={settings.voiceMode === 'ptt'} disabled={!desktop} onclick={() => (settings.voiceMode = 'ptt')}>Apertar</button>
    </div>
  </div>
  {#if settings.voiceMode === 'ptt'}
    <div class="row">
      <span>
        <strong>Tecla de falar</strong>
        <small>Pode ser tecla do teclado ou botão lateral do mouse. Esc cancela.</small>
      </span>
      <button class="keycap" class:recording={!!voice.keyCapture} onclick={captureKey}>
        {voice.keyCapture ? 'Aperte a tecla…' : settings.pttLabel || 'Escolher tecla'}
      </button>
    </div>
  {/if}
</section>

<h3>Soundboard</h3>
<section>
  <label class="row">
    <span><strong>Volume dos sons</strong><small>Sons do soundboard e o tiro.</small></span>
    <input type="range" min="0" max="100" step="5" bind:value={settings.soundVolume} />
  </label>
</section>

<style>
  section {
    border-bottom: 1px solid var(--line);
  }

  h3 {
    margin: 24px 0 8px;
    font-size: 12px;
    font-weight: 700;
    text-transform: uppercase;
    color: var(--muted);
  }

  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 12px 0;
  }

  .row span {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .row strong {
    font-weight: 500;
    color: var(--strong);
  }

  .row small {
    color: var(--muted);
    font-size: 13px;
  }

  select {
    max-width: 320px;
    padding: 8px;
    border: 0;
    border-radius: 4px;
    color: var(--text);
    background: var(--rail);
  }

  input[type='range'] {
    width: 200px;
    padding: 0;
    background: none;
    accent-color: var(--accent);
  }

  .meter {
    height: 8px;
    margin-bottom: 12px;
    overflow: hidden;
    border-radius: 4px;
    background: var(--rail);
  }

  .meter i {
    display: block;
    height: 100%;
    background: var(--green);
    transition: width 0.05s linear;
  }

  .choices {
    display: flex;
    flex: none;
    padding: 3px;
    border-radius: 6px;
    background: var(--rail);
  }

  .choices button {
    min-width: 64px;
    padding: 5px 10px;
    border-radius: 4px;
    font-size: 14px;
    font-weight: 500;
    color: var(--muted);
  }

  .choices button.on {
    color: #fff;
    background: var(--accent);
  }

  .keycap {
    min-width: 160px;
    padding: 8px 12px;
    border-radius: 4px;
    font-size: 14px;
    font-weight: 600;
    color: var(--strong);
    background: var(--rail);
    border: 1px solid var(--line);
  }

  .keycap.recording {
    color: var(--red);
    border-color: var(--red);
  }
</style>
