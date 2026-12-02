<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { api } from './lib/api.svelte'

  let { to, onclose, onerror }: { to: string; onclose: (paid: boolean) => void; onerror: (err: unknown) => void } = $props()

  let pay = $state<{ id: number; code: string; image: string } | null>(null)
  let copied = $state(false)
  let poll: ReturnType<typeof setInterval> | undefined

  onMount(async () => {
    try {
      const p = await api<{ id: number; code: string; image: string }>('/api/alerts', { method: 'POST', body: { to } })
      pay = p
      // O servidor toca o alarme pelo aviso do Mercado Pago; aqui é só para mostrar que caiu.
      poll = setInterval(async () => {
        const { status } = await api<{ status: string }>(`/api/alerts/${p.id}`).catch(() => ({ status: '' }))
        if (status === 'approved') onclose(true)
        else if (status === 'rejected' || status === 'cancelled') onerror(new Error('O Pix expirou ou foi cancelado.')), onclose(false)
      }, 3000)
    } catch (err) {
      onerror(err)
      onclose(false)
    }
  })
  onDestroy(() => clearInterval(poll))

  async function copy() {
    await navigator.clipboard.writeText(pay!.code)
    copied = true
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose(false)} />

<div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose(false)}>
  <div class="modal" role="dialog" aria-labelledby="pix-title">
    <h2 id="pix-title">Alertar {to}</h2>
    <p>Pague R$ 5,00 no Pix. Assim que o pagamento cair, o alarme toca no PC de {to}, mesmo que você feche esta janela.</p>
    {#if pay}
      <img src="data:image/png;base64,{pay.image}" alt="QR Code do Pix" />
      <button class="btn ghost" onclick={copy}>{copied ? 'Copiado' : 'Copiar o Pix copia e cola'}</button>
      <small>Esperando o pagamento…</small>
    {:else}
      <small>Gerando o Pix…</small>
    {/if}
    <footer>
      <button class="btn ghost" onclick={() => onclose(false)}>Cancelar</button>
    </footer>
  </div>
</div>

<style>
  .modal {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
  }

  p {
    margin: 0 0 12px;
    color: var(--muted);
  }

  img {
    width: 220px;
    height: 220px;
    margin-bottom: 12px;
    border-radius: 8px;
    background: #fff;
  }

  small {
    margin-top: 10px;
    color: var(--muted);
  }

  footer {
    align-self: stretch;
    display: flex;
    justify-content: flex-end;
    margin-top: 16px;
  }
</style>
