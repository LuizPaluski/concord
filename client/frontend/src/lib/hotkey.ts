const NAMED: Record<string, string> = {
  Space: 'Space',
  Backquote: '`',
  Minus: '-',
  Equal: '=',
  BracketLeft: '[',
  BracketRight: ']',
  Backslash: '\\',
  Semicolon: ';',
  Quote: "'",
  Comma: ',',
  Period: '.',
  Slash: '/',
  Insert: 'Insert',
  Delete: 'Delete',
  Home: 'Home',
  End: 'End',
  PageUp: 'PageUp',
  PageDown: 'PageDown',
  ArrowUp: 'Up',
  ArrowDown: 'Down',
  ArrowLeft: 'Left',
  ArrowRight: 'Right',
  Pause: 'Pause',
  ScrollLock: 'Scrolllock',
  NumpadAdd: 'numadd',
  NumpadSubtract: 'numsub',
  NumpadMultiply: 'nummult',
  NumpadDivide: 'numdiv',
  NumpadDecimal: 'numdec',
}

// Traduz a tecla física (e.code) para o nome que o globalShortcut do Electron entende.
function keyName(code: string) {
  if (/^Key[A-Z]$/.test(code)) return code.slice(3)
  if (/^Digit\d$/.test(code)) return code.slice(5)
  if (/^F\d{1,2}$/.test(code)) return code
  if (/^Numpad\d$/.test(code)) return 'num' + code.slice(6)
  return NAMED[code] ?? null
}

// Monta o atalho a partir do que foi apertado. Devolve null enquanto só há modificador
// e recusa letra, número ou espaço sozinhos, que roubariam a digitação em todo o Windows.
export function accelerator(e: KeyboardEvent): string | null {
  const key = keyName(e.code)
  if (!key) return null
  const mods = [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Super'].filter(Boolean) as string[]
  if (!mods.length && /^([A-Z0-9]|Space)$/.test(key)) return null
  return [...mods, key].join('+')
}

const VK_NAMES: Record<number, string> = {
  4: 'Botão do meio do mouse',
  5: 'Mouse 4 (lateral de trás)',
  6: 'Mouse 5 (lateral da frente)',
  8: 'Backspace',
  9: 'Tab',
  13: 'Enter',
  19: 'Pause',
  20: 'Caps Lock',
  32: 'Espaço',
  33: 'Page Up',
  34: 'Page Down',
  35: 'End',
  36: 'Home',
  37: 'Seta esquerda',
  38: 'Seta cima',
  39: 'Seta direita',
  40: 'Seta baixo',
  45: 'Insert',
  46: 'Delete',
  144: 'Num Lock',
  145: 'Scroll Lock',
  160: 'Shift esquerdo',
  161: 'Shift direito',
  162: 'Ctrl esquerdo',
  163: 'Ctrl direito',
  164: 'Alt esquerdo',
  165: 'Alt direito',
  192: '`',
  226: 'Barra invertida',
}

// Nome legível de uma tecla virtual do Windows, para mostrar o atalho do apertar para falar.
export function vkName(vk: number) {
  if ((vk >= 48 && vk <= 57) || (vk >= 65 && vk <= 90)) return String.fromCharCode(vk)
  if (vk >= 96 && vk <= 105) return `Num ${vk - 96}`
  if (vk >= 112 && vk <= 135) return `F${vk - 111}`
  return VK_NAMES[vk] ?? `Tecla ${vk}`
}
