package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unsafe"
)

// concord-audio input: aperta teclas e mexe o mouse a pedido de quem está
// controlando a tela. Uma linha por comando na entrada padrão:
//
//	m <x> <y>            move o mouse para o pixel físico (x, y) da área de trabalho
//	b <botão> <0|1>      solta ou aperta: 0 esquerdo, 1 direito, 2 do meio
//	w <delta>            roda do mouse, 120 por dente
//	k <vk> <0|1> <0|1>   tecla virtual, apertada ou não, estendida ou não
//
// As teclas vão como scan code: jogo que lê o teclado direto só entende assim.

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseMove        = 0x0001
	mouseLeftDown    = 0x0002
	mouseLeftUp      = 0x0004
	mouseRightDown   = 0x0008
	mouseRightUp     = 0x0010
	mouseMiddleDown  = 0x0020
	mouseMiddleUp    = 0x0040
	mouseWheel       = 0x0800
	mouseVirtualDesk = 0x4000
	mouseAbsolute    = 0x8000

	keyExtended = 0x0001
	keyUp       = 0x0002
	keyScanCode = 0x0008

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	dpiAwarePerMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
)

var (
	sendInput                     = user32.NewProc("SendInput")
	getSystemMetrics              = user32.NewProc("GetSystemMetrics")
	mapVirtualKey                 = user32.NewProc("MapVirtualKeyW")
	setProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
)

// winInput é o INPUT do Windows em 64 bits: 4 bytes de tipo, 4 de alinhamento e a
// união, cujo maior membro (MOUSEINPUT) tem 32 bytes.
type winInput struct {
	kind  uint32
	_     uint32
	union [32]byte
}

type mouseInput struct {
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	extra     uintptr
}

type keyInput struct {
	vk, scan uint16
	flags    uint32
	time     uint32
	extra    uintptr
}

func send(in winInput) {
	sendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func sendMouse(m mouseInput) {
	in := winInput{kind: inputMouse}
	*(*mouseInput)(unsafe.Pointer(&in.union[0])) = m
	send(in)
}

func sendKey(k keyInput) {
	in := winInput{kind: inputKeyboard}
	*(*keyInput)(unsafe.Pointer(&in.union[0])) = k
	send(in)
}

func metric(i uintptr) int32 {
	r, _, _ := getSystemMetrics.Call(i)
	return int32(r)
}

var buttonFlags = [3][2]uint32{
	{mouseLeftUp, mouseLeftDown},
	{mouseRightUp, mouseRightDown},
	{mouseMiddleUp, mouseMiddleDown},
}

func runInput(r io.Reader) error {
	// Sem isso o Windows escala as coordenadas e o clique cai fora do lugar em tela com zoom.
	setProcessDpiAwarenessContext.Call(dpiAwarePerMonitorV2)
	lines := bufio.NewScanner(r)
	for lines.Scan() {
		f := strings.Fields(strings.TrimPrefix(lines.Text(), "\ufeff"))
		if len(f) == 0 {
			continue
		}
		n := make([]int, len(f)-1)
		for i, s := range f[1:] {
			v, err := strconv.Atoi(s)
			if err != nil {
				return fmt.Errorf("comando inválido: %q", lines.Text())
			}
			n[i] = v
		}
		switch {
		case f[0] == "m" && len(n) == 2:
			// Absoluto na área de trabalho virtual vai de 0 a 65535 em cada eixo.
			vx, vy := metric(smXVirtualScreen), metric(smYVirtualScreen)
			vw, vh := metric(smCXVirtualScreen), metric(smCYVirtualScreen)
			x := (int64(n[0]) - int64(vx)) * 65535 / int64(max(vw-1, 1))
			y := (int64(n[1]) - int64(vy)) * 65535 / int64(max(vh-1, 1))
			sendMouse(mouseInput{dx: int32(x), dy: int32(y), flags: mouseMove | mouseAbsolute | mouseVirtualDesk})
		case f[0] == "b" && len(n) == 2 && n[0] >= 0 && n[0] < 3:
			sendMouse(mouseInput{flags: buttonFlags[n[0]][min(n[1], 1)]})
		case f[0] == "w" && len(n) == 1:
			sendMouse(mouseInput{mouseData: uint32(int32(n[0])), flags: mouseWheel})
		case f[0] == "k" && len(n) == 3:
			scan, _, _ := mapVirtualKey.Call(uintptr(n[0]), 0)
			flags := uint32(keyScanCode)
			if n[1] == 0 {
				flags |= keyUp
			}
			if n[2] == 1 {
				flags |= keyExtended
			}
			sendKey(keyInput{scan: uint16(scan), flags: flags})
		default:
			return fmt.Errorf("comando inválido: %q", lines.Text())
		}
	}
	return lines.Err()
}
