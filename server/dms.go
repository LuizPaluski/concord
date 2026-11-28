package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// As conversas diretas são canais de texto de um grupo oculto (id 0) sem membros;
// quem enxerga cada uma está em dm_members.
const dmServer = 0

type dm struct {
	Channel int64  `json:"channel"`
	User    string `json:"user"`
	Last    int64  `json:"last"`
}

func (s *server) listDMs(w http.ResponseWriter, r *http.Request, u user) {
	rows, err := s.db.Query(`
		SELECT c.id, o.name, coalesce((SELECT max(id) FROM messages WHERE channel_id = c.id), 0) AS last
		FROM dm_members me
		JOIN channels c ON c.id = me.channel_id
		JOIN dm_members other ON other.channel_id = c.id AND other.user_id != me.user_id
		JOIN users o ON o.id = other.user_id
		WHERE me.user_id = ? ORDER BY last DESC`, u.ID)
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	dms := []dm{}
	for rows.Next() {
		var d dm
		if err := rows.Scan(&d.Channel, &d.User, &d.Last); err != nil {
			fail(w, err)
			return
		}
		dms = append(dms, d)
	}
	if err := rows.Err(); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, dms)
}

// openDM devolve a conversa com a pessoa, criando na primeira vez. Só com quem divide um grupo.
func (s *server) openDM(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		User string `json:"user"`
	}
	if !decode(w, r, &in) {
		return
	}
	var other int64
	err := s.db.QueryRow(`
		SELECT u.id FROM users u WHERE u.name = ? AND u.id != ? AND EXISTS (
			SELECT 1 FROM members a JOIN members b ON a.server_id = b.server_id WHERE a.user_id = ? AND b.user_id = u.id)`,
		in.User, u.ID, u.ID).Scan(&other)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "só dá para conversar com quem está num grupo seu", http.StatusNotFound)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	name := fmt.Sprintf("dm:%d:%d", min(u.ID, other), max(u.ID, other))
	tx, err := s.db.Begin()
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	d := dm{User: in.User}
	_, err = tx.Exec(`INSERT INTO channels (server_id, name, kind) VALUES (?, ?, 'text') ON CONFLICT DO NOTHING`, dmServer, name)
	if err == nil {
		err = tx.QueryRow(`SELECT id FROM channels WHERE server_id = ? AND name = ?`, dmServer, name).Scan(&d.Channel)
	}
	if err == nil {
		_, err = tx.Exec(`INSERT OR IGNORE INTO dm_members (channel_id, user_id) VALUES (?, ?), (?, ?)`, d.Channel, u.ID, d.Channel, other)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, d)
}

// changePassword troca a senha e derruba as outras sessões abertas.
func (s *server) changePassword(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.New) < 8 || len(in.New) > 72 {
		http.Error(w, "a senha nova precisa ter de 8 a 72 caracteres", http.StatusBadRequest)
		return
	}
	var hash []byte
	if err := s.db.QueryRow(`SELECT pass FROM users WHERE id = ?`, u.ID).Scan(&hash); err != nil {
		fail(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Old)) != nil {
		http.Error(w, "senha atual incorreta", http.StatusForbidden)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.New), bcrypt.DefaultCost)
	if err != nil {
		fail(w, err)
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	tx, err := s.db.Begin()
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	_, err = tx.Exec(`UPDATE users SET pass = ? WHERE id = ?`, hash, u.ID)
	if err == nil {
		_, err = tx.Exec(`DELETE FROM sessions WHERE user_id = ? AND token != ?`, u.ID, token)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// backupDaily guarda uma cópia consistente do banco por dia (VACUUM INTO) e mantém duas semanas.
func (s *server) backupDaily(dir string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Print(err)
		return
	}
	for ; ; time.Sleep(time.Hour) {
		path := filepath.Join(dir, "concord-"+time.Now().Format("2006-01-02")+".db")
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if _, err := s.db.Exec(`VACUUM INTO ?`, path); err != nil {
			log.Print("backup: ", err)
			continue
		}
		old, _ := filepath.Glob(filepath.Join(dir, "concord-*.db"))
		for _, f := range old {
			if info, err := os.Stat(f); err == nil && time.Since(info.ModTime()) > 14*24*time.Hour {
				os.Remove(f)
			}
		}
	}
}
