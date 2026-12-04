import { api, mediaUrl } from './api.svelte'
import { revealed } from './reveal.svelte'

export type Emoji = { id: number; name: string; media: string; owner: string }

// Emojis do grupo aberto. O chat só mostra mensagens dele, então basta uma lista.
export const emojis = $state<{ server: number; list: Emoji[] }>({ server: 0, list: [] })

export async function loadEmojis(server: number) {
  if (server !== emojis.server) (emojis.server = server), (emojis.list = [])
  const list = server ? await api<Emoji[]>(`/api/servers/${server}/emojis`) : []
  if (emojis.server === server) emojis.list = list
}

// URL da imagem de ":nome:", ou vazio se não for emoji do grupo.
export function emojiUrl(token: string) {
  const e = revealed() && /^:[a-z0-9_]{2,32}:$/.test(token) && emojis.list.find((x) => x.name === token.slice(1, -1))
  return e ? mediaUrl(e.media) : ''
}
