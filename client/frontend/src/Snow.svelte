<script lang="ts">
  import { onMount } from 'svelte'

  // Neve leve num canvas por cima de tudo: não pega clique e para quando a janela some.
  let canvas = $state<HTMLCanvasElement>()

  onMount(() => {
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const ctx = canvas!.getContext('2d')!
    let w = 0
    let h = 0
    const resize = () => {
      w = canvas!.width = innerWidth
      h = canvas!.height = innerHeight
    }
    resize()
    addEventListener('resize', resize)

    const flakes = Array.from({ length: 70 }, () => ({
      x: Math.random() * w,
      y: Math.random() * h,
      r: 1 + Math.random() * 2.2,
      speed: 0.3 + Math.random() * 0.8,
      drift: Math.random() * Math.PI * 2,
    }))

    let frame = 0
    let last = performance.now()
    const tick = (now: number) => {
      // Passo limitado: depois de minimizar, a neve não dá um salto.
      const dt = Math.min(50, now - last) / 16
      last = now
      ctx.clearRect(0, 0, w, h)
      ctx.fillStyle = 'rgba(255, 255, 255, 0.75)'
      for (const f of flakes) {
        f.y += f.speed * dt
        f.drift += 0.01 * dt
        f.x += Math.sin(f.drift) * 0.4 * dt
        if (f.y > h + 4) (f.y = -4), (f.x = Math.random() * w)
        ctx.beginPath()
        ctx.arc(f.x, f.y, f.r, 0, Math.PI * 2)
        ctx.fill()
      }
      frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => {
      cancelAnimationFrame(frame)
      removeEventListener('resize', resize)
    }
  })
</script>

<canvas bind:this={canvas} aria-hidden="true"></canvas>

<style>
  canvas {
    position: fixed;
    inset: 0;
    z-index: 9;
    pointer-events: none;
  }
</style>
