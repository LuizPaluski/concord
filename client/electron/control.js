// Controle remoto e ponteiro de quem assiste, do lado de quem transmite a tela.
// A página decide quem pode controlar; aqui só se traduz para o monitor transmitido
// e se desenha a camada por cima da tela.
const { BrowserWindow, globalShortcut, ipcMain, screen } = require('electron')
const { spawn } = require('node:child_process')

const PANIC = 'Control+Alt+Backspace'
const POINTER_TTL = 2500

let display = null
let helperPath = ''
let helper = null
let overlay = null
let banner = ''
const pointers = new Map()
const held = { keys: new Set(), buttons: new Set() }

const OVERLAY_HTML = `<!doctype html><html><body style="margin:0;overflow:hidden;background:transparent;font:600 13px system-ui,sans-serif">
<div id="banner" style="position:fixed;top:12px;left:50%;transform:translateX(-50%);padding:6px 16px;border-radius:16px;background:#b91c1cee;color:#fff;box-shadow:0 2px 12px #0008;display:none"></div>
<div id="dots"></div>
<script>
window.render = (s) => {
  const b = document.getElementById('banner')
  b.textContent = s.banner
  b.style.display = s.banner ? 'block' : 'none'
  document.getElementById('dots').innerHTML = ''
  for (const p of s.pointers) {
    const d = document.createElement('div')
    d.style.cssText = 'position:fixed;left:' + p.x * 100 + '%;top:' + p.y * 100 + '%;transform:translate(-50%,-50%);pointer-events:none'
    d.innerHTML = '<div style="width:22px;height:22px;border-radius:50%;background:' + p.color + ';box-shadow:0 0 0 3px #fff,0 0 12px ' + p.color + '"></div>'
    const label = document.createElement('div')
    label.textContent = p.name
    label.style.cssText = 'position:absolute;left:18px;top:16px;padding:2px 8px;border-radius:8px;white-space:nowrap;color:#fff;background:' + p.color
    d.append(label)
    document.getElementById('dots').append(d)
  }
}
</script></body></html>`

function bounds() {
  return screen.getAllDisplays().find((d) => String(d.id) === display)?.bounds
}

function render() {
  const now = Date.now()
  for (const [name, p] of pointers) if (now - p.at > POINTER_TTL) pointers.delete(name)
  const area = bounds()
  if (!area || (!banner && !pointers.size)) {
    overlay?.hide()
    return
  }
  if (!overlay || overlay.isDestroyed()) {
    overlay = new BrowserWindow({
      ...area,
      transparent: true,
      frame: false,
      focusable: false,
      skipTaskbar: true,
      hasShadow: false,
      resizable: false,
      show: false,
      webPreferences: { sandbox: true },
    })
    overlay.setIgnoreMouseEvents(true)
    overlay.setAlwaysOnTop(true, 'screen-saver')
    overlay.loadURL('data:text/html;charset=utf-8,' + encodeURIComponent(OVERLAY_HTML))
  }
  overlay.setBounds(area)
  // Aparece sem roubar o foco do jogo.
  if (!overlay.isVisible()) overlay.showInactive()
  const state = { banner, pointers: [...pointers.entries()].map(([name, p]) => ({ name, ...p })) }
  const draw = () => overlay.webContents.executeJavaScript(`render(${JSON.stringify(state)})`).catch(() => {})
  overlay.webContents.isLoading() ? overlay.webContents.once('did-finish-load', draw) : draw()
}

function startHelper() {
  if (helper) return
  helper = spawn(helperPath, ['input'], { windowsHide: true })
  const h = helper
  h.on('exit', () => helper === h && (helper = null))
  h.on('error', () => helper === h && (helper = null))
}

function write(line) {
  startHelper()
  helper.stdin.write(line + '\n')
}

// Solta o que o controle deixou apertado; tecla presa depois do fim é o pior bug possível aqui.
function release() {
  for (const key of held.keys) {
    const [vk, extended] = key.split(' ')
    write(`k ${vk} 0 ${extended}`)
  }
  for (const b of held.buttons) write(`b ${b} 0`)
  held.keys.clear()
  held.buttons.clear()
}

function stop() {
  if (held.keys.size || held.buttons.size) release()
  helper?.stdin.end()
  helper = null
  banner = ''
  globalShortcut.unregister(PANIC)
  render()
}

const clamp = (v) => Math.min(1, Math.max(0, Number(v) || 0))

// Mesma conta do avatar no app, para o ponteiro ter a cor da pessoa.
function hue(name) {
  let h = 0
  for (const ch of name.toLowerCase()) h = (h * 31 + ch.charCodeAt(0)) % 360
  return h
}

// Chamado quando a página começa a transmitir: só tela inteira tem monitor para mapear.
function shared(source) {
  display = source?.id.startsWith('screen:') ? source.display_id : null
  if (!display) {
    stop()
    pointers.clear()
    render()
  }
}

module.exports = {
  shared,
  setup(send, exe) {
    helperPath = exe
    ipcMain.handle('control:available', () => !!bounds())
    ipcMain.handle('control:unshare', () => shared(null))
    ipcMain.handle('control:start', (_, name) => {
      banner = `${name} está controlando este PC · Ctrl+Alt+Backspace devolve o controle`
      globalShortcut.register(PANIC, () => send('control:panic'))
      // Abrir o helper já na autorização: o primeiro clique não espera ele subir.
      startHelper()
      render()
    })
    ipcMain.handle('control:stop', stop)
    ipcMain.on('control:pointer', (_, name, x, y) => {
      name = String(name).slice(0, 32)
      pointers.set(name, { x: clamp(x), y: clamp(y), color: `hsl(${hue(name)} 75% 50%)`, at: Date.now() })
      render()
      setTimeout(render, POINTER_TTL + 50)
    })
    ipcMain.on('control:input', (_, cmd) => {
      const area = bounds()
      if (!area || !banner) return
      if (cmd.t === 'm') {
        // Fração da imagem transmitida para pixel físico do monitor.
        const px = screen.dipToScreenRect(null, area)
        write(`m ${Math.round(px.x + clamp(cmd.x) * (px.width - 1))} ${Math.round(px.y + clamp(cmd.y) * (px.height - 1))}`)
      } else if (cmd.t === 'b' && [0, 1, 2].includes(cmd.b)) {
        cmd.d ? held.buttons.add(cmd.b) : held.buttons.delete(cmd.b)
        write(`b ${cmd.b} ${cmd.d ? 1 : 0}`)
      } else if (cmd.t === 'w') {
        write(`w ${Math.max(-1200, Math.min(1200, Math.round(Number(cmd.dy) || 0)))}`)
      } else if (cmd.t === 'k' && Number.isInteger(cmd.vk) && cmd.vk > 0 && cmd.vk < 256) {
        const key = `${cmd.vk} ${cmd.e ? 1 : 0}`
        cmd.d ? held.keys.add(key) : held.keys.delete(key)
        write(`k ${cmd.vk} ${cmd.d ? 1 : 0} ${cmd.e ? 1 : 0}`)
      }
    })
  },

  stop,
}
