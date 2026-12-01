package main

import (
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// concord-audio spotify: escreve uma linha com "Artista - Música" quando muda o que o
// app do Spotify está tocando, e uma linha vazia quando para. O Spotify põe a música
// no título da janela e troca por "Spotify Premium" (ou Free) quando pausa, então
// não precisa de login nem da API deles.

var (
	enumWindows   = user32.NewProc("EnumWindows")
	getWindowText = user32.NewProc("GetWindowTextW")

	spotifyPids  map[uint32]bool
	spotifyFound string
	// Callback criado uma vez só: o Go tem limite de callbacks e não libera nenhum.
	spotifyWindow = windows.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		getWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if !spotifyPids[pid] {
			return 1
		}
		var buf [512]uint16
		n, _, _ := getWindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if title := windows.UTF16ToString(buf[:n]); strings.Contains(title, " - ") {
			spotifyFound = title
			return 0
		}
		return 1
	})
)

func spotifyTitle() string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(snap)
	spotifyPids = map[uint32]bool{}
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "Spotify.exe") {
			spotifyPids[entry.ProcessID] = true
		}
	}
	spotifyFound = ""
	if len(spotifyPids) > 0 {
		enumWindows.Call(spotifyWindow, 0)
	}
	return spotifyFound
}

func watchSpotify() {
	last := "\x00"
	for {
		if title := spotifyTitle(); title != last {
			fmt.Println(title)
			last = title
		}
		time.Sleep(5 * time.Second)
	}
}
