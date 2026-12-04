package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
)

// Emojis do grupo: :nome: na mensagem vira a imagem, que mora na tabela media.

type emoji struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Media string `json:"media"`
	Owner string `json:"owner"`
}

const maxEmojis = 50

var emojiName = regexp.MustCompile(`^[a-z0-9_]{2,32}$`)

func (s *server) listEmojis(w http.ResponseWriter, r *http.Request, u user) {
	owner, err := s.membership(u, r.PathValue("id"))
	if !gate(w, err, owner, false) {
		return
	}
	rows, err := s.db.Query(`SELECT e.id, e.name, e.media_id, u.name FROM emojis e JOIN users u ON u.id = e.user_id WHERE e.server_id = ? ORDER BY e.name`, pathID(r))
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	emojis := []emoji{}
	for rows.Next() {
		var x emoji
		if err := rows.Scan(&x.ID, &x.Name, &x.Media, &x.Owner); err != nil {
			fail(w, err)
			return
		}
		emojis = append(emojis, x)
	}
	if err := rows.Err(); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, emojis)
}

func (s *server) addEmoji(w http.ResponseWriter, r *http.Request, u user) {
	owner, err := s.membership(u, r.PathValue("id"))
	if !gate(w, err, owner, false) {
		return
	}
	var in emoji
	if !decode(w, r, &in) {
		return
	}
	if !emojiName.MatchString(in.Name) {
		http.Error(w, "nome do emoji de 2 a 32 letras minúsculas, números ou _", http.StatusBadRequest)
		return
	}
	var total, taken int
	err = s.db.QueryRow(`SELECT count(*), coalesce(sum(name = ?), 0) FROM emojis WHERE server_id = ?`, in.Name, pathID(r)).Scan(&total, &taken)
	if err != nil {
		fail(w, err)
		return
	}
	if taken > 0 {
		http.Error(w, "já existe um emoji com esse nome no grupo", http.StatusConflict)
		return
	}
	if total >= maxEmojis {
		http.Error(w, fmt.Sprintf("o grupo já tem %d emojis", maxEmojis), http.StatusBadRequest)
		return
	}
	var one int
	err = s.db.QueryRow(`SELECT 1 FROM media WHERE id = ?`, in.Media).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "imagem não encontrada", http.StatusBadRequest)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	x := emoji{Name: in.Name, Media: in.Media, Owner: u.Name}
	// O limite e o nome são conferidos de novo no próprio INSERT: dois envios ao mesmo
	// tempo passariam juntos pelas checagens de cima.
	err = s.db.QueryRow(`INSERT INTO emojis (server_id, name, media_id, user_id)
		SELECT ?, ?, ?, ? WHERE (SELECT count(*) FROM emojis WHERE server_id = ?) < ?
		ON CONFLICT DO NOTHING RETURNING id`,
		pathID(r), in.Name, in.Media, u.ID, pathID(r), maxEmojis).Scan(&x.ID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "o emoji não coube: nome repetido ou grupo cheio", http.StatusConflict)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	s.notifyEmojis(pathID(r))
	writeJSON(w, x)
}

// Apaga quem subiu o emoji ou o dono do grupo.
func (s *server) deleteEmoji(w http.ResponseWriter, r *http.Request, u user) {
	var serverID, uploader int64
	err := s.db.QueryRow(`SELECT server_id, user_id FROM emojis WHERE id = ?`, pathID(r)).Scan(&serverID, &uploader)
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
	if _, err := s.db.Exec(`DELETE FROM emojis WHERE id = ?`, pathID(r)); err != nil {
		fail(w, err)
		return
	}
	s.notifyEmojis(serverID)
	w.WriteHeader(http.StatusNoContent)
}

// notifyEmojis avisa os membros para recarregarem a lista, sem refazer o grupo inteiro.
func (s *server) notifyEmojis(serverID int64) {
	ids, err := s.memberIDs(serverID)
	if err != nil {
		log.Print(err)
		return
	}
	s.hub.sendTo(ids, map[string]any{"type": "emojis", "server": serverID})
}
