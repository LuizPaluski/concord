<script lang="ts">
  import { hue, mediaUrl, people, type Profile } from './api.svelte'

  // online aceita true ou o status (online, idle, dnd) para pintar a bolinha.
  let { name, size = 40, online = false, ring, profile }: { name: string; size?: number; online?: boolean | string; ring?: string; profile?: Profile } = $props()

  const DOT: Record<string, string> = { idle: '#f0b232', dnd: 'var(--red)', offline: 'var(--faint)' }

  const avatar = $derived((profile ?? people[name])?.avatar)
</script>

<span class="avatar" class:online={!!online} style:--dot={typeof online === 'string' ? DOT[online] : undefined} style:--h={hue(name)} style:--size="{size}px" style:--ring={ring}>
  {#if avatar}<img src={mediaUrl(avatar)} alt="" loading="lazy" />{:else}{name[0]}{/if}
</span>

<style>
  img {
    width: 100%;
    height: 100%;
    border-radius: 50%;
    object-fit: cover;
  }
</style>
