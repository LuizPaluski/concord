export type ScreenSource = { id: string; name: string; screen: boolean; thumbnail: string; icon: string | null }

type Desktop = {
  minimize(): void
  toggleMaximize(): void
  close(): void
  attention(): void
  isMaximized(): Promise<boolean>
  onMaximized(fn: (maximized: boolean) => void): void
  screenSources(): Promise<ScreenSource[]>
  chooseScreen(id: string): Promise<void>
  nativeScreenAudio(): Promise<boolean>
  startScreenAudio(id: string, onChunk: (pcm: Uint8Array) => void, onError: (message: string) => void): Promise<void>
  stopScreenAudio(): Promise<void>
  setMuteKey(accelerator: string): Promise<boolean>
  presence(): Promise<{ game: string; music: string; idle: boolean }>
  onGame(fn: (game: string) => void): void
  onIdle(fn: (idle: boolean) => void): void
  onMusic(fn: (music: string) => void): void
  watchKeys(on: boolean): Promise<void>
  onKeyEvent(fn: (down: boolean, vk: number) => void): void
  onMuteKey(fn: () => void): void
  spotifyLogin(url: string): Promise<Record<string, string>>
  spotifyToken(form: Record<string, string>): Promise<{ ok: boolean; body: any }>
  checkUpdate(): Promise<{ version: string } | null>
  installUpdate(): Promise<void>
  controlAvailable(): Promise<boolean>
  controlUnshare(): Promise<void>
  controlStart(name: string): Promise<void>
  controlStop(): Promise<void>
  controlPointer(name: string, x: number, y: number): void
  controlInput(cmd: object): void
  onControlPanic(fn: () => void): void
}

// Vem do preload do Electron. No navegador (testes, vite dev) não existe.
export const desktop = (window as { desktop?: Desktop }).desktop
