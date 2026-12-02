<script lang="ts">
  import { hue, mediaUrl, type Profile } from './lib/api.svelte'
  import Avatar from './lib/Avatar.svelte'
  import Name from './lib/Name.svelte'

  let {
    profile,
    online = false,
    status,
    onmessage,
    onalert,
    paidAlert = false,
    ongift,
  }: { profile: Profile; online?: boolean | string; status?: { text: string; game: string; music?: string; art?: string }; onmessage?: () => void; onalert?: () => void; paidAlert?: boolean; ongift?: () => void } = $props()

  const bannerColor = $derived(profile.color || `hsl(${hue(profile.name)} 45% 45%)`)
</script>

<article class="card" style:--banner={bannerColor} style:--banner2={profile.color2 || bannerColor}>
  <div class="banner">
    {#if profile.banner}<img src={mediaUrl(profile.banner)} alt="" />{/if}
  </div>
  <div class="pic"><Avatar name={profile.name} {profile} size={80} {online} ring="var(--panel)" /></div>
  <div class="body">
    <h3><Name name={profile.name} {profile} /></h3>
    {#if status?.text}<p class="status">{status.text}</p>{/if}
    {#if status?.game}<p class="game">Jogando <strong>{status.game}</strong></p>{/if}
    {#if status?.music}
      {@const [artist, ...song] = status.music.split(' - ')}
      <div class="music">
        {#if status.art}<img src={status.art} alt="" />{/if}
        <span>
          <small>Ouvindo no Spotify</small>
          <strong>{song.join(' - ')}</strong>
          {artist}
        </span>
      </div>
    {/if}
    {#if profile.bio}
      <div class="about">
        <h4>Sobre mim</h4>
        <p>{profile.bio}</p>
      </div>
    {/if}
    {#if onmessage}<button class="btn send" onclick={onmessage}>Enviar mensagem</button>{/if}
    {#if onalert}<button class="btn send alert" title="Toca um alarme no PC da pessoa, mesmo fora da call" onclick={onalert}>{paidAlert ? 'Alertar por R$ 5 no Pix' : 'Alertar'}</button>{/if}
    {#if ongift}<button class="btn send ghost gift" title="A pessoa pode alertar sem Pix por 30 dias; se já tiver, soma" onclick={ongift}>Dar 1 mês de alerta</button>{/if}
  </div>
</article>

<style>
  .card {
    width: 300px;
    overflow: hidden;
    border-radius: var(--radius);
    background: var(--panel);
    box-shadow: 0 8px 24px #0006;
  }

  .banner {
    height: 106px;
    background: linear-gradient(135deg, var(--banner), var(--banner2));
  }

  .banner img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .pic {
    margin: -44px 0 0 16px;
    width: max-content;
    padding: 6px;
    border-radius: 50%;
    background: var(--panel);
  }

  .body {
    margin: 8px 12px 12px;
    padding: 12px;
    border-radius: var(--radius);
    background: var(--rail);
  }

  h3 {
    margin: 0;
    font-size: 20px;
    font-weight: 700;
    color: var(--strong);
  }

  .about {
    margin-top: 12px;
    padding-top: 12px;
    border-top: 1px solid var(--line);
  }

  h4 {
    margin: 0 0 6px;
    font-size: 12px;
    font-weight: 700;
    text-transform: uppercase;
    color: var(--strong);
  }

  .status,
  .game {
    margin-top: 4px;
    color: var(--muted);
  }

  .game strong {
    color: var(--strong);
  }

  .music {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 10px;
    font-size: 13px;
    color: var(--muted);
  }

  .music img {
    width: 56px;
    height: 56px;
    border-radius: 6px;
    flex-shrink: 0;
  }

  .music span {
    display: flex;
    flex-direction: column;
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .music small {
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
  }

  .music strong {
    color: var(--strong);
  }

  .send {
    width: 100%;
    margin-top: 12px;
    padding: 8px;
    font-size: 14px;
  }

  .alert {
    margin-top: 8px;
    background: var(--red);
  }

  .gift {
    margin-top: 4px;
  }

  p {
    margin: 0;
    font-size: 14px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
