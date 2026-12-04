package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func main() {
	dbPath := env("CONCORD_DB", "concord.db")
	db, err := openDB(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	files := filepath.Join(filepath.Dir(dbPath), "files")
	if err := os.MkdirAll(files, 0o755); err != nil {
		log.Fatal(err)
	}
	s := &server{
		db:      db,
		hub:     newHub(),
		files:   files,
		spotify: os.Getenv("SPOTIFY_CLIENT_ID"),
		// 0.31.0: Concord 2.0 escondido até a virada. Subir só depois da release estar publicada.
		minClient: "0.31.0",
		// Virada para o Concord 2.0: o app conta até aqui (fingindo autodestruição) e então
		// mostra as novidades. Nome antigo mantido porque o app 0.30 já lê shutdownAt.
		shutdownAt: time.Date(2026, 12, 5, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
		yt:         oembed,
		lk:         livekit{URL: os.Getenv("LIVEKIT_URL"), Key: os.Getenv("LIVEKIT_KEY"), Secret: os.Getenv("LIVEKIT_SECRET")},
	}
	if s.lk.URL == "" || s.lk.Key == "" || s.lk.Secret == "" {
		log.Fatal("defina LIVEKIT_URL, LIVEKIT_KEY e LIVEKIT_SECRET")
	}
	code, err := s.bootstrapInvite()
	if err != nil {
		log.Fatal(err)
	}
	if code != "" {
		log.Printf("nenhum usuário cadastrado, convite inicial: %s", code)
	}
	go s.watchReleases(time.Minute)
	go s.backupDaily(filepath.Join(filepath.Dir(dbPath), "backups"))
	addr := env("CONCORD_ADDR", ":8080")
	log.Printf("concord ouvindo em %s", addr)
	log.Fatal(http.ListenAndServe(addr, s.routes()))
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
