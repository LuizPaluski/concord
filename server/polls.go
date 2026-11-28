package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"
)

type poll struct {
	Question string       `json:"question"`
	Options  []pollOption `json:"options"`
}

type pollOption struct {
	Text  string   `json:"text"`
	Votes []string `json:"votes"`
}

// stored é como a enquete fica na coluna messages.poll; os votos moram em poll_votes.
type storedPoll struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
}

func (p storedPoll) withoutVotes() *poll {
	out := &poll{Question: p.Question, Options: make([]pollOption, len(p.Options))}
	for i, text := range p.Options {
		out.Options[i] = pollOption{text, []string{}}
	}
	return out
}

// loadVotes preenche os votos das enquetes de um lote de mensagens já carregado.
func (s *server) loadVotes(msgs []message) error {
	index := map[int64]*message{}
	for i := range msgs {
		if msgs[i].Poll != nil {
			index[msgs[i].ID] = &msgs[i]
		}
	}
	if len(index) == 0 {
		return nil
	}
	rows, err := s.db.Query(`
		SELECT v.message_id, v.option, u.name FROM poll_votes v JOIN users u ON u.id = v.user_id
		WHERE v.message_id BETWEEN ? AND ? ORDER BY v.rowid`, msgs[0].ID, msgs[len(msgs)-1].ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var option int
		var name string
		if err := rows.Scan(&id, &option, &name); err != nil {
			return err
		}
		if m := index[id]; m != nil && option < len(m.Poll.Options) {
			m.Poll.Options[option].Votes = append(m.Poll.Options[option].Votes, name)
		}
	}
	return rows.Err()
}

func (s *server) createPoll(w http.ResponseWriter, r *http.Request, u user) {
	var in storedPoll
	if !decode(w, r, &in) {
		return
	}
	in.Question = strings.TrimSpace(in.Question)
	options := []string{}
	for _, o := range in.Options {
		if o = strings.TrimSpace(o); o != "" && utf8.RuneCountInString(o) <= 80 {
			options = append(options, o)
		}
	}
	in.Options = options
	if n := utf8.RuneCountInString(in.Question); n < 1 || n > 200 || len(options) < 2 || len(options) > 6 {
		http.Error(w, "pergunta de até 200 caracteres e de 2 a 6 opções", http.StatusBadRequest)
		return
	}
	c, owner, err := s.channelAccess(u, r.PathValue("id"))
	if err == nil && c.Kind != "text" {
		err = sql.ErrNoRows
	}
	if !gate(w, err, owner, false) {
		return
	}
	raw, _ := json.Marshal(in)
	m := message{Channel: c.ID, Author: u.Name, AuthorID: u.ID, Reactions: []reaction{}, Poll: in.withoutVotes()}
	if err := s.db.QueryRow(`INSERT INTO messages (channel_id, user_id, body, poll) VALUES (?, ?, '', ?) RETURNING id, created_at`, c.ID, u.ID, string(raw)).
		Scan(&m.ID, &m.CreatedAt); err != nil {
		fail(w, err)
		return
	}
	s.toChannel(c, map[string]any{"type": "message", "message": m})
	writeJSON(w, m)
}

// vote marca a opção de u; votar de novo na mesma opção tira o voto.
func (s *server) vote(w http.ResponseWriter, r *http.Request, u user) {
	id, _, c, _, ok := s.ownMessage(w, r, u)
	if !ok {
		return
	}
	var in struct {
		Option int `json:"option"`
	}
	if !decode(w, r, &in) {
		return
	}
	var raw sql.NullString
	if err := s.db.QueryRow(`SELECT poll FROM messages WHERE id = ?`, id).Scan(&raw); err != nil {
		fail(w, err)
		return
	}
	var stored storedPoll
	if !raw.Valid || json.Unmarshal([]byte(raw.String), &stored) != nil || in.Option < 0 || in.Option >= len(stored.Options) {
		http.Error(w, "enquete ou opção inválida", http.StatusBadRequest)
		return
	}
	var current int
	err := s.db.QueryRow(`SELECT option FROM poll_votes WHERE message_id = ? AND user_id = ?`, id, u.ID).Scan(&current)
	switch {
	case err == nil && current == in.Option:
		_, err = s.db.Exec(`DELETE FROM poll_votes WHERE message_id = ? AND user_id = ?`, id, u.ID)
	case err == nil || errors.Is(err, sql.ErrNoRows):
		_, err = s.db.Exec(`INSERT INTO poll_votes (message_id, user_id, option) VALUES (?, ?, ?)
			ON CONFLICT (message_id, user_id) DO UPDATE SET option = excluded.option`, id, u.ID, in.Option)
	}
	if err != nil {
		fail(w, err)
		return
	}
	msgs := []message{{ID: id, Poll: stored.withoutVotes()}}
	if err := s.loadVotes(msgs); err != nil {
		fail(w, err)
		return
	}
	s.toChannel(c, map[string]any{"type": "poll", "message": id, "channel": c.ID, "poll": msgs[0].Poll})
	w.WriteHeader(http.StatusNoContent)
}
