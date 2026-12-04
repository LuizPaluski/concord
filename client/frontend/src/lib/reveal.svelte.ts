import { auth } from './api.svelte'

// Virada para o Concord 2.0. O servidor manda a hora (shutdownAt, nome da pegadinha
// da autodestruição); antes dela as novidades ficam escondidas. Sem hora, tudo aparece.
export const reveal = $state({ at: 0, loaded: false, now: Date.now() })

export const revealed = () => reveal.loaded && (!reveal.at || reveal.now >= reveal.at)

function load() {
  fetch(auth.session!.server + '/api/config')
    .then((r) => r.json())
    .then((c: { shutdownAt?: string }) => {
      reveal.at = c.shutdownAt ? Date.parse(c.shutdownAt) : 0
      reveal.loaded = true
    }, () => {})
}

// Pergunta de novo a cada minuto: o servidor pode ter subido depois do app abrir.
export function watchReveal() {
  load()
  const tick = setInterval(() => (reveal.now = Date.now()), 1000)
  const poll = setInterval(load, 60_000)
  return () => (clearInterval(tick), clearInterval(poll))
}
