<script lang="ts">
  import { hue, mediaUrl, people, type Profile } from './api.svelte'
  import { settings } from './settings.svelte'

  // online aceita true ou o status (online, idle, dnd) para pintar a bolinha.
  let { name, size = 40, online = false, ring, profile }: { name: string; size?: number; online?: boolean | string; ring?: string; profile?: Profile } = $props()

  const DOT: Record<string, string> = { idle: '#f0b232', dnd: 'var(--red)', offline: 'var(--faint)' }

  const avatar = $derived((profile ?? people[name])?.avatar)
</script>

<span class="avatar" class:online={!!online} style:--dot={typeof online === 'string' ? DOT[online] : undefined} style:--h={hue(name)} style:--size="{size}px" style:--ring={ring}>
  {#if avatar}<img src={mediaUrl(avatar)} alt="" loading="lazy" />{:else}{name[0]}{/if}
  {#if settings.theme === 'natal'}
    <svg class="hat" viewBox="0 0 32 28" aria-hidden="true">
      <path d="M4 22 C6 10 14 2 24 4 C28 5 29 10 27 14 C25 10 22 9 19 11 C16 14 15 18 15 22 Z" fill="#d42b2b" />
      <rect x="2" y="20" width="16" height="6" rx="3" fill="#f5f5f5" />
      <circle cx="27" cy="15" r="3.2" fill="#f5f5f5" />
    </svg>
  {/if}
</span>

<style>
  /* Gorro de Papai Noel no tema de natal, inclinado no canto de cima da foto. */
  .hat {
    position: absolute;
    left: -14%;
    top: -34%;
    width: 78%;
    transform: rotate(-18deg);
    pointer-events: none;
    filter: drop-shadow(0 1px 1px #0006);
  }

  img {
    width: 100%;
    height: 100%;
    border-radius: 50%;
    object-fit: cover;
  }
</style>
