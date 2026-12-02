const { app, BrowserWindow, desktopCapturer, globalShortcut, ipcMain, net, powerMonitor, protocol, session, shell } = require('electron')
const { autoUpdater } = require('electron-updater')
const { spawn } = require('node:child_process')
const http = require('node:http')
const os = require('node:os')
const path = require('node:path')
const { pathToFileURL } = require('node:url')
const control = require('./control')

const UI = path.join(__dirname, '..', 'frontend', 'dist')
const ALLOWED = ['media', 'notifications', 'clipboard-sanitized-write', 'display-capture']
// O loopback por processo do Windows (usado pelo concord-audio) existe do build 20348 em diante.
const PROCESS_LOOPBACK = Number(os.release().split('.')[2]) >= 20348
const AUDIO_HELPER = app.isPackaged ? path.join(process.resourcesPath, 'concord-audio.exe') : path.join(__dirname, '..', 'build', 'concord-audio.exe')

// Fonte escolhida no seletor do app, entregue ao próximo getDisplayMedia da página.
let chosenSource = null
let audioHelper = null
let win

// Uma janela só: abrir de novo foca a existente, e a atualização não esbarra num .exe preso.
if (!app.requestSingleInstanceLock()) app.exit(0)

// Quem transmite está com o jogo na frente: sem isso o Chromium joga o renderer
// para prioridade Idle e segura os timers, e a transmissão engasga.
app.commandLine.appendSwitch('disable-renderer-backgrounding')
app.commandLine.appendSwitch('disable-background-timer-throttling')

// Sem isso a notificação sai com o nome do Electron em vez de Concord.
app.setAppUserModelId('com.luizpaluski.concord')

// O RNNoise e o worklet de áudio são carregados por fetch, que não funciona em file://.
protocol.registerSchemesAsPrivileged([{ scheme: 'app', privileges: { standard: true, secure: true, supportFetchAPI: true } }])

autoUpdater.autoDownload = false

// O som da tela chega a cada ~10 ms; com a janela já destruída, send lançaria exceção.
function send(channel, ...args) {
  if (win && !win.isDestroyed()) win.webContents.send(channel, ...args)
}

function createWindow() {
  win = new BrowserWindow({
    width: 1200,
    height: 780,
    minWidth: 760,
    minHeight: 500,
    frame: false,
    show: false,
    backgroundColor: '#1e1f22',
    webPreferences: { preload: path.join(__dirname, 'preload.js'), sandbox: true },
  })
  win.once('ready-to-show', () => win.show())
  win.on('maximize', () => send('window:maximized', true))
  win.on('unmaximize', () => send('window:maximized', false))
  win.on('closed', stopScreenAudio)
  // Página recarregada ou travada perde o fio do áudio; o concord-audio não pode ficar órfão.
  win.webContents.on('did-start-loading', stopScreenAudio)
  win.webContents.on('render-process-gone', stopScreenAudio)
  // Link clicado no chat abre no navegador, nunca dentro do app.
  win.webContents.setWindowOpenHandler(({ url }) => {
    if (/^https?:\/\//.test(url)) shell.openExternal(url)
    return { action: 'deny' }
  })
  win.webContents.on('will-navigate', (e) => e.preventDefault())
  win.loadURL('app://concord/index.html')
}

function stopScreenAudio() {
  // Fechar a entrada é o sinal para o concord-audio encerrar sozinho.
  audioHelper?.stdin.end()
  audioHelper = null
}

app.on('second-instance', () => {
  if (!win) return
  if (win.isMinimized()) win.restore()
  win.focus()
})

app.whenReady().then(() => {
  protocol.handle('app', (req) => {
    const file = path.join(UI, decodeURIComponent(new URL(req.url).pathname))
    if (!file.startsWith(UI)) return new Response('', { status: 403 })
    return net.fetch(pathToFileURL(file).toString())
  })

  // O player embutido do YouTube recusa tocar (erro 153) sem Referer, e páginas app:// não mandam um.
  session.defaultSession.webRequest.onBeforeSendHeaders({ urls: ['https://www.youtube.com/*'] }, (details, done) => {
    details.requestHeaders.Referer = 'https://concord.app/'
    done({ requestHeaders: details.requestHeaders })
  })
  watchPresence()
  session.defaultSession.setPermissionRequestHandler((_, permission, done) => done(ALLOWED.includes(permission)))
  session.defaultSession.setPermissionCheckHandler((_, permission) => ALLOWED.includes(permission))

  // Captura pela API do Electron: sem a barra "está compartilhando sua tela" do Chromium.
  session.defaultSession.setDisplayMediaRequestHandler(async (req, done) => {
    const id = chosenSource
    chosenSource = null
    const sources = await desktopCapturer.getSources({ types: ['screen', 'window'], thumbnailSize: { width: 0, height: 0 } })
    const video = sources.find((s) => s.id === id)
    if (!video) return done({})
    control.shared(video)
    // Com loopback por processo, o som vem do concord-audio. Sem ele (Windows antigo),
    // sobra o loopback do Electron, que falha com saída USB (electron/electron#41697).
    done(req.audioRequested && !PROCESS_LOOPBACK ? { video, audio: 'loopback' } : { video })
  })

  createWindow()
  control.setup(send, AUDIO_HELPER)
})

app.on('window-all-closed', () => app.quit())
app.on('before-quit', stopScreenAudio)
app.on('before-quit', control.stop)

ipcMain.on('window:minimize', () => win.minimize())
ipcMain.on('window:toggle-maximize', () => (win.isMaximized() ? win.unmaximize() : win.maximize()))
ipcMain.on('window:close', () => win.close())
// Alerta do dono do grupo: pisca na barra de tarefas até a pessoa abrir a janela.
ipcMain.on('window:attention', () => {
  if (win.isFocused()) return
  win.flashFrame(true)
  win.once('focus', () => win.flashFrame(false))
})
ipcMain.handle('window:is-maximized', () => win.isMaximized())

ipcMain.handle('screen:sources', async () => {
  const sources = await desktopCapturer.getSources({ types: ['screen', 'window'], thumbnailSize: { width: 320, height: 180 }, fetchWindowIcons: true })
  return sources.map((s) => ({
    id: s.id,
    name: s.name,
    screen: s.id.startsWith('screen:'),
    thumbnail: s.thumbnail.toDataURL(),
    icon: s.appIcon?.toDataURL() ?? null,
  }))
})

ipcMain.handle('screen:choose', (_, id) => {
  chosenSource = id
})

ipcMain.handle('screen:native-audio', () => PROCESS_LOOPBACK)

// PCM 16 bits estéreo: cada quadro tem 4 bytes.
const FRAME_BYTES = 4

ipcMain.handle('screen:audio-start', (_, id) => {
  stopScreenAudio()
  // Janela: só o som do programa dela. Tela inteira: tudo menos o próprio Concord,
  // senão quem assiste ouve a call de volta.
  const [kind, handle] = id.split(':')
  const args = kind === 'window' ? ['window', handle] : ['exclude', String(process.pid)]
  const helper = spawn(AUDIO_HELPER, args, { windowsHide: true })
  audioHelper = helper
  let rest = Buffer.alloc(0)
  helper.stdout.on('data', (chunk) => {
    // Só quadros inteiros atravessam, senão o estéreo sai trocado.
    const pending = Buffer.concat([rest, chunk])
    const whole = pending.length - (pending.length % FRAME_BYTES)
    rest = pending.subarray(whole)
    if (whole) send('screen:audio', pending.subarray(0, whole))
  })
  let stderr = ''
  helper.stderr.on('data', (text) => (stderr += text))
  helper.on('exit', (code) => {
    if (code && helper === audioHelper) send('screen:audio-error', stderr.trim() || `código ${code}`)
  })
  helper.on('error', (err) => send('screen:audio-error', err.message))
})

ipcMain.handle('screen:audio-stop', stopScreenAudio)

// "Jogando X": olha os processos abertos atrás de jogos conhecidos, e marca ausente depois de 10 min parado.
const GAMES = {
  'valorant-win64-shipping.exe': 'Valorant',
  'cs2.exe': 'Counter-Strike 2',
  'league of legends.exe': 'League of Legends',
  'fortniteclient-win64-shipping.exe': 'Fortnite',
  'rocketleague.exe': 'Rocket League',
  'gta5.exe': 'GTA V',
  'gta5_enhanced.exe': 'GTA V',
  'minecraft.windows.exe': 'Minecraft',
  'robloxplayerbeta.exe': 'Roblox',
  'r5apex.exe': 'Apex Legends',
  'r5apex_dx12.exe': 'Apex Legends',
  'overwatch.exe': 'Overwatch 2',
  'dota2.exe': 'Dota 2',
  'eldenring.exe': 'Elden Ring',
  'cyberpunk2077.exe': 'Cyberpunk 2077',
  'rdr2.exe': 'Red Dead Redemption 2',
  'fc25.exe': 'EA FC 25',
  'fc26.exe': 'EA FC 26',
  'rainbowsix.exe': 'Rainbow Six Siege',
  'rainbowsix_vulkan.exe': 'Rainbow Six Siege',
  'tslgame.exe': 'PUBG',
  'destiny2.exe': 'Destiny 2',
  'warframe.x64.exe': 'Warframe',
  'rustclient.exe': 'Rust',
  'deadbydaylight-win64-shipping.exe': 'Dead by Daylight',
  'marvel-win64-shipping.exe': 'Marvel Rivals',
  'fallguys_client_game.exe': 'Fall Guys',
  'among us.exe': 'Among Us',
  'terraria.exe': 'Terraria',
  'stardew valley.exe': 'Stardew Valley',
  'palworld-win64-shipping.exe': 'Palworld',
  'hogwartslegacy.exe': 'Hogwarts Legacy',
  'bg3.exe': "Baldur's Gate 3",
  'bg3_dx11.exe': "Baldur's Gate 3",
  'lethal company.exe': 'Lethal Company',
  'phasmophobia.exe': 'Phasmophobia',
  'helldivers2.exe': 'Helldivers 2',
  'cod.exe': 'Call of Duty',
  'valheim.exe': 'Valheim',
  'efootball.exe': 'eFootball',
  'discovery.exe': 'The Finals',
  'repo.exe': 'R.E.P.O.',
  'deltaforceclient-win64-shipping.exe': 'Delta Force',
  'wuthering waves.exe': 'Wuthering Waves',
  'genshinimpact.exe': 'Genshin Impact',
  'zenlesszonezero.exe': 'Zenless Zone Zero',
  'pathofexile_x64steam.exe': 'Path of Exile',
  'pathofexile2.exe': 'Path of Exile 2',
  'factorio.exe': 'Factorio',
  'sekiro.exe': 'Sekiro',
  'monsterhunterwilds.exe': 'Monster Hunter Wilds',
}
let lastGame = ''
let lastMusic = ''
let lastIdle = false

function watchPresence() {
  const tick = () => {
    const idle = powerMonitor.getSystemIdleTime() >= 600
    if (idle !== lastIdle) send('presence:idle', (lastIdle = idle))
    const list = spawn('tasklist', ['/fo', 'csv', '/nh'], { windowsHide: true })
    let out = ''
    list.stdout.on('data', (d) => (out += d))
    list.on('close', () => {
      const names = out.split('\n').map((line) => line.split('","')[0].replace(/^"/, '').toLowerCase())
      const game = names.map((n) => GAMES[n]).find(Boolean) ?? ''
      if (game !== lastGame) send('presence:game', (lastGame = game))
    })
    list.on('error', () => {})
  }
  tick()
  setInterval(tick, 20_000)

  // "Ouvindo X": o concord-audio avisa quando muda a música do app do Spotify.
  const spotify = spawn(AUDIO_HELPER, ['spotify'], { windowsHide: true })
  let pending = ''
  spotify.stdout.setEncoding('utf8')
  spotify.stdout.on('data', (text) => {
    const lines = (pending + text).split('\n')
    pending = lines.pop()
    for (const line of lines) send('presence:music', (lastMusic = line.trim()))
  })
  spotify.on('error', () => {})
}

ipcMain.handle('presence:current', () => ({ game: lastGame, music: lastMusic, idle: lastIdle }))

// Apertar para falar: o concord-audio lê teclas e botões do mouse do Windows inteiro,
// porque o atalho global do Electron não avisa quando a tecla é solta.
let keyHelper = null

function watchKeys(on) {
  if (!on) {
    keyHelper?.stdin.end()
    keyHelper = null
    return
  }
  if (keyHelper) return
  const helper = spawn(AUDIO_HELPER, ['keys'], { windowsHide: true })
  keyHelper = helper
  let pending = ''
  helper.stdout.setEncoding('utf8')
  helper.stdout.on('data', (chunk) => {
    pending += chunk
    let end
    while ((end = pending.indexOf('\n')) >= 0) {
      const [kind, vk] = pending.slice(0, end).split(' ')
      pending = pending.slice(end + 1)
      send('keys:event', kind === 'd', Number(vk))
    }
  })
  helper.on('exit', () => keyHelper === helper && (keyHelper = null))
  helper.on('error', () => keyHelper === helper && (keyHelper = null))
}

ipcMain.handle('keys:watch', (_, on) => watchKeys(on))
app.on('before-quit', () => watchKeys(false))

// Atalho global de mutar: funciona com o jogo em primeiro plano. O Windows entrega a
// combinação só para o Concord, então ela deixa de chegar nos outros programas.
// Só o atalho de mutar sai daqui: a tecla de pânico do controle remoto é outra.
let muteAccelerator = ''
ipcMain.handle('hotkey:set', (_, accelerator) => {
  if (muteAccelerator) globalShortcut.unregister(muteAccelerator)
  muteAccelerator = ''
  if (!accelerator) return true
  try {
    if (!globalShortcut.register(accelerator, () => send('hotkey:mute'))) return false
    muteAccelerator = accelerator
    return true
  } catch {
    return false
  }
})

app.on('will-quit', () => globalShortcut.unregisterAll())

// Login do Spotify: o navegador volta para este endereço com o código de autorização.
// O Spotify só aceita 127.0.0.1 (não localhost) e a porta precisa ser a cadastrada no app.
const SPOTIFY_PORT = 43821
let spotifyLogin = null

ipcMain.handle('spotify:login', (_, url) => {
  spotifyLogin?.close()
  return new Promise((resolve, reject) => {
    const server = http.createServer((req, res) => {
      const query = new URL(req.url, `http://127.0.0.1:${SPOTIFY_PORT}`).searchParams
      if (!query.has('code') && !query.has('error')) return res.writeHead(404).end()
      res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
      res.end('<body style="font-family:sans-serif;background:#1e1f22;color:#fff;display:grid;place-items:center;height:90vh"><h2>Pronto, pode voltar para o Concord.</h2></body>')
      server.close()
      win?.focus()
      resolve(Object.fromEntries(query))
    })
    server.on('error', reject)
    server.on('close', () => spotifyLogin === server && (spotifyLogin = null))
    server.listen(SPOTIFY_PORT, '127.0.0.1', () => shell.openExternal(url))
    spotifyLogin = server
    setTimeout(() => {
      if (!server.listening) return
      server.close()
      reject(new Error('o login do Spotify demorou demais'))
    }, 5 * 60 * 1000)
  })
})

// Troca e renovação de token feitas aqui para não depender do CORS do Spotify com a origem app://.
ipcMain.handle('spotify:token', async (_, form) => {
  const res = await net.fetch('https://accounts.spotify.com/api/token', {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams(form).toString(),
  })
  return { ok: res.ok, body: await res.json() }
})

ipcMain.handle('update:check', async () => {
  if (!app.isPackaged) return null
  const check = await autoUpdater.checkForUpdates()
  return check?.isUpdateAvailable ? { version: check.updateInfo.version } : null
})

ipcMain.handle('update:install', async () => {
  await autoUpdater.downloadUpdate()
  // Instala calado e abre o Concord de novo no fim.
  autoUpdater.quitAndInstall(true, true)
})
