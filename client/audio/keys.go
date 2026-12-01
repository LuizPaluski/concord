package main

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// concord-audio keys: escreve "d <vk>" e "u <vk>" a cada tecla ou botão do mouse que
// desce e sobe, em qualquer janela. É o que o apertar para falar precisa: o atalho
// global do Electron só avisa o aperto, nunca a soltura.

const (
	whKeyboardLL  = 13
	whMouseLL     = 14
	wmKeyDown     = 0x100
	wmKeyUp       = 0x101
	wmSysKeyDown  = 0x104
	wmSysKeyUp    = 0x105
	wmMButtonDown = 0x207
	wmMButtonUp   = 0x208
	wmXButtonDown = 0x20B
	wmXButtonUp   = 0x20C
	vkMButton     = 0x04
	vkXButton1    = 0x05
	// Tecla ou clique que veio do controle remoto, não do teclado de quem está no PC.
	llkhfInjected = 0x10
	llmhfInjected = 0x01
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	setWindowsHookEx = user32.NewProc("SetWindowsHookExW")
	callNextHookEx   = user32.NewProc("CallNextHookEx")
	getMessage       = user32.NewProc("GetMessageW")
)

type kbdHook struct {
	vkCode, scanCode, flags, time uint32
	extra                         uintptr
}

type mouseHook struct {
	x, y                   int32
	mouseData, flags, time uint32
	extra                  uintptr
}

func watchKeys() error {
	out := bufio.NewWriterSize(os.Stdout, 64)
	down := map[uint32]bool{}
	emit := func(vk uint32, pressed bool) {
		// Tecla segurada repete o "desceu"; só a mudança interessa.
		if down[vk] == pressed {
			return
		}
		down[vk] = pressed
		if pressed {
			fmt.Fprintf(out, "d %d\n", vk)
		} else {
			fmt.Fprintf(out, "u %d\n", vk)
		}
		out.Flush()
	}

	keyboard := windows.NewCallback(func(code int, wParam, lParam uintptr) uintptr {
		if code >= 0 {
			k := *(**kbdHook)(unsafe.Pointer(&lParam))
			switch {
			case k.flags&llkhfInjected != 0:
			case wParam == wmKeyDown, wParam == wmSysKeyDown:
				emit(k.vkCode, true)
			case wParam == wmKeyUp, wParam == wmSysKeyUp:
				emit(k.vkCode, false)
			}
		}
		r, _, _ := callNextHookEx.Call(0, uintptr(code), wParam, lParam)
		return r
	})
	mouse := windows.NewCallback(func(code int, wParam, lParam uintptr) uintptr {
		if code >= 0 {
			m := *(**mouseHook)(unsafe.Pointer(&lParam))
			switch {
			case m.flags&llmhfInjected != 0:
			case wParam == wmMButtonDown, wParam == wmMButtonUp:
				emit(vkMButton, wParam == wmMButtonDown)
			case wParam == wmXButtonDown, wParam == wmXButtonUp:
				// O botão lateral vem na palavra alta: 1 é o de trás, 2 o da frente.
				emit(vkXButton1+m.mouseData>>16-1, wParam == wmXButtonDown)
			}
		}
		r, _, _ := callNextHookEx.Call(0, uintptr(code), wParam, lParam)
		return r
	})

	// Os ganchos de baixo nível rodam na thread que os instalou e exigem um laço de mensagens nela.
	runtime.LockOSThread()
	var module windows.Handle
	windows.GetModuleHandleEx(0, nil, &module)
	for _, h := range []struct {
		kind uintptr
		fn   uintptr
	}{{whKeyboardLL, keyboard}, {whMouseLL, mouse}} {
		if r, _, err := setWindowsHookEx.Call(h.kind, h.fn, uintptr(module), 0); r == 0 {
			return fmt.Errorf("gancho %d: %w", h.kind, err)
		}
	}
	var msg [48]byte
	for {
		if r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0); int32(r) <= 0 {
			return nil
		}
	}
}
