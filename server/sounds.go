package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Soundboard: cada grupo tem seus sons curtos, que qualquer um na call toca para todos.

type sound struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	File  string `json:"file"`
	Owner string `json:"owner"`
}

const maxSound = 1 << 20

var soundMIME = []string{"audio/mpeg", "audio/wave", "application/ogg"}

func (s *server) listSounds(w http.ResponseWriter, r *http.Request, u user) {
	owner, err := s.membership(u, r.PathValue("id"))
	if !gate(w, err, owner, false) {
		return
	}
	rows, err := s.db.Query(`SELECT s.id, s.name, s.file_id, u.name FROM sounds s JOIN users u ON u.id = s.user_id WHERE s.server_id = ? ORDER BY s.id`, pathID(r))
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	sounds := []sound{}
	for rows.Next() {
		var x sound
		if err := rows.Scan(&x.ID, &x.Name, &x.File, &x.Owner); err != nil {
			fail(w, err)
			return
		}
		sounds = append(sounds, x)
	}
	if err := rows.Err(); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, sounds)
}

func (s *server) addSound(w http.ResponseWriter, r *http.Request, u user) {
	owner, err := s.membership(u, r.PathValue("id"))
	if !gate(w, err, owner, false) {
		return
	}
	var in sound
	if !decode(w, r, &in) {
		return
	}
	name, ok := validName(in.Name)
	if !ok {
		http.Error(w, "nome do som de 1 a 32 caracteres", http.StatusBadRequest)
		return
	}
	var mime string
	var size int64
	err = s.db.QueryRow(`SELECT mime, size FROM files WHERE id = ? AND user_id = ?`, in.File, u.ID).Scan(&mime, &size)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !strings.HasPrefix(mime, "audio/") && mime != "application/ogg") {
		http.Error(w, "envie um áudio MP3, WAV ou OGG", http.StatusBadRequest)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	if size > maxSound {
		http.Error(w, "som maior que 1 MB; use um trecho curto", http.StatusBadRequest)
		return
	}
	x := sound{Name: name, File: in.File, Owner: u.Name}
	if err := s.db.QueryRow(`INSERT INTO sounds (server_id, name, file_id, user_id) VALUES (?, ?, ?, ?) RETURNING id`, pathID(r), name, in.File, u.ID).Scan(&x.ID); err != nil {
		fail(w, err)
		return
	}
	s.notifyServer(pathID(r))
	writeJSON(w, x)
}

// Apaga quem subiu o som ou o dono do grupo.
func (s *server) deleteSound(w http.ResponseWriter, r *http.Request, u user) {
	var serverID, uploader int64
	err := s.db.QueryRow(`SELECT server_id, user_id FROM sounds WHERE id = ?`, pathID(r)).Scan(&serverID, &uploader)
	var owner bool
	if err == nil {
		owner, err = s.membership(u, strconv.FormatInt(serverID, 10))
	}
	if !gate(w, err, owner, false) {
		return
	}
	if uploader != u.ID && !owner {
		http.Error(w, "só quem subiu ou o dono do grupo apaga", http.StatusForbidden)
		return
	}
	if _, err := s.db.Exec(`DELETE FROM sounds WHERE id = ?`, pathID(r)); err != nil {
		fail(w, err)
		return
	}
	s.notifyServer(serverID)
	w.WriteHeader(http.StatusNoContent)
}

// playSound toca o som para a call de quem pediu, se o som for do grupo dessa call.
func (s *server) playSound(c *client, soundID int64) {
	channel := s.hub.voiceOf(c)
	if channel == 0 || !s.hub.soundAllowed(c, 1500*time.Millisecond) {
		return
	}
	ch, _, err := s.channelAccess(c.user, strconv.FormatInt(channel, 10))
	if err != nil {
		return
	}
	var file string
	if err := s.db.QueryRow(`SELECT file_id FROM sounds WHERE id = ? AND server_id = ?`, soundID, ch.Server).Scan(&file); err != nil {
		return
	}
	s.hub.sendVoice(channel, map[string]any{"type": "sound", "file": file, "from": c.user.Name})
}
