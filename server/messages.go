package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type message struct {
	ID        int64       `json:"id"`
	Channel   int64       `json:"channel"`
	Author    string      `json:"author"`
	AuthorID  int64       `json:"authorId"`
	Body      string      `json:"body"`
	File      *attachment `json:"file"`
	ReplyTo   *reply      `json:"replyTo"`
	EditedAt  int64       `json:"editedAt,omitempty"`
	Reactions []reaction  `json:"reactions"`
	Poll      *poll       `json:"poll,omitempty"`
	Game      *game       `json:"game,omitempty"`
	PinnedAt  int64       `json:"pinnedAt,omitempty"`
	CreatedAt int64       `json:"createdAt"`
}

// reply é o trecho da mensagem respondida que aparece em cima da resposta.
type reply struct {
	ID     int64  `json:"id"`
	Author string `json:"author"`
	Body   string `json:"body"`
}

type reaction struct {
	Emoji string   `json:"emoji"`
	Users []string `json:"users"`
}

func excerpt(body string) string {
	if r := []rune(body); len(r) > 100 {
		return string(r[:100]) + "…"
	}
	return body
}

// audience é quem recebe os eventos do canal: membros do grupo ou as duas pessoas da conversa direta.
func (s *server) audience(c channel) ([]int64, error) {
	if c.Server != dmServer {
		return s.memberIDs(c.Server)
	}
	rows, err := s.db.Query(`SELECT user_id FROM dm_members WHERE channel_id = ?`, c.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *server) toChannel(c channel, event map[string]any) {
	ids, err := s.audience(c)
	if err != nil {
		log.Print(err)
		return
	}
	event["server"] = c.Server
	s.hub.sendTo(ids, event)
}

const selectMessages = `
	SELECT m.id, m.channel_id, u.name, u.id, m.body, m.created_at, coalesce(m.edited_at, 0),
		f.id, f.mime, f.name, f.size, p.id, pu.name, p.body, m.poll, m.game, coalesce(m.pinned_at, 0)
	FROM messages m
	JOIN users u ON u.id = m.user_id
	LEFT JOIN files f ON f.id = m.file_id
	LEFT JOIN messages p ON p.id = m.reply_to
	LEFT JOIN users pu ON pu.id = p.user_id
	`

func (s *server) queryMessages(where string, args ...any) ([]message, error) {
	rows, err := s.db.Query(selectMessages+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	msgs := []message{}
	for rows.Next() {
		m := message{Reactions: []reaction{}}
		var fid, fmime, fname, pAuthor, pBody, pollRaw, gameRaw sql.NullString
		var fsize, pid sql.NullInt64
		if err := rows.Scan(&m.ID, &m.Channel, &m.Author, &m.AuthorID, &m.Body, &m.CreatedAt, &m.EditedAt,
			&fid, &fmime, &fname, &fsize, &pid, &pAuthor, &pBody, &pollRaw, &gameRaw, &m.PinnedAt); err != nil {
			return nil, err
		}
		if fid.Valid {
			m.File = &attachment{fid.String, fmime.String, fname.String, fsize.Int64}
		}
		if pid.Valid {
			m.ReplyTo = &reply{pid.Int64, pAuthor.String, excerpt(pBody.String)}
		}
		var stored storedPoll
		if pollRaw.Valid && json.Unmarshal([]byte(pollRaw.String), &stored) == nil {
			m.Poll = stored.withoutVotes()
		}
		var g game
		if gameRaw.Valid && json.Unmarshal([]byte(gameRaw.String), &g) == nil {
			m.Game = g.public()
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

func (s *server) listMessages(w http.ResponseWriter, r *http.Request, u user) {
	c, owner, err := s.channelAccess(u, r.PathValue("id"))
	if !gate(w, err, owner, false) {
		return
	}
	before := int64(math.MaxInt64)
	if v := r.URL.Query().Get("before"); v != "" {
		if before, err = strconv.ParseInt(v, 10, 64); err != nil {
			http.Error(w, "before inválido", http.StatusBadRequest)
			return
		}
	}
	msgs, err := s.queryMessages(`WHERE m.channel_id = ? AND m.id < ? ORDER BY m.id DESC LIMIT 50`, c.ID, before)
	if err != nil {
		fail(w, err)
		return
	}
	slices.Reverse(msgs)
	if err := s.loadVotes(msgs); err != nil {
		fail(w, err)
		return
	}
	if err := s.loadReactions(c.ID, msgs); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, msgs)
}

func (s *server) loadReactions(channelID int64, msgs []message) error {
	if len(msgs) == 0 {
		return nil
	}
	rows, err := s.db.Query(`
		SELECT r.message_id, r.emoji, u.name FROM reactions r
		JOIN messages m ON m.id = r.message_id JOIN users u ON u.id = r.user_id
		WHERE m.channel_id = ? AND m.id BETWEEN ? AND ? ORDER BY r.rowid`, channelID, msgs[0].ID, msgs[len(msgs)-1].ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	index := map[int64]int{}
	for i, m := range msgs {
		index[m.ID] = i
	}
	for rows.Next() {
		var id int64
		var emoji, name string
		if err := rows.Scan(&id, &emoji, &name); err != nil {
			return err
		}
		m := &msgs[index[id]]
		if k := slices.IndexFunc(m.Reactions, func(r reaction) bool { return r.Emoji == emoji }); k >= 0 {
			m.Reactions[k].Users = append(m.Reactions[k].Users, name)
		} else {
			m.Reactions = append(m.Reactions, reaction{emoji, []string{name}})
		}
	}
	return rows.Err()
}

func (s *server) postMessage(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		Body    string `json:"body"`
		File    string `json:"file"`
		ReplyTo int64  `json:"replyTo"`
	}
	if !decode(w, r, &in) {
		return
	}
	m := message{Author: u.Name, AuthorID: u.ID, Body: strings.TrimSpace(in.Body), Reactions: []reaction{}}
	if n := utf8.RuneCountInString(m.Body); (n < 1 && in.File == "") || n > 4000 {
		http.Error(w, "mensagem precisa ter de 1 a 4000 caracteres", http.StatusBadRequest)
		return
	}
	var fileID sql.NullString
	if in.File != "" {
		// Só dá para anexar arquivo que a própria pessoa subiu.
		a := attachment{ID: in.File}
		err := s.db.QueryRow(`SELECT mime, name, size FROM files WHERE id = ? AND user_id = ?`, in.File, u.ID).Scan(&a.Mime, &a.Name, &a.Size)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "anexo não encontrado", http.StatusBadRequest)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		m.File, fileID = &a, sql.NullString{String: a.ID, Valid: true}
	}
	c, owner, err := s.channelAccess(u, r.PathValue("id"))
	if err == nil && c.Kind != "text" {
		err = sql.ErrNoRows
	}
	if !gate(w, err, owner, false) {
		return
	}
	var replyTo sql.NullInt64
	if in.ReplyTo != 0 {
		p := reply{ID: in.ReplyTo}
		err := s.db.QueryRow(`SELECT u.name, m.body FROM messages m JOIN users u ON u.id = m.user_id WHERE m.id = ? AND m.channel_id = ?`, in.ReplyTo, c.ID).
			Scan(&p.Author, &p.Body)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "a mensagem respondida não existe mais", http.StatusBadRequest)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		p.Body = excerpt(p.Body)
		m.ReplyTo, replyTo = &p, sql.NullInt64{Int64: p.ID, Valid: true}
	}
	m.Channel = c.ID
	err = s.db.QueryRow(`INSERT INTO messages (channel_id, user_id, body, file_id, reply_to) VALUES (?, ?, ?, ?, ?) RETURNING id, created_at`,
		c.ID, u.ID, m.Body, fileID, replyTo).Scan(&m.ID, &m.CreatedAt)
	if err != nil {
		fail(w, err)
		return
	}
	s.toChannel(c, map[string]any{"type": "message", "message": m})
	writeJSON(w, m)
}

// ownMessage acha a mensagem e confirma que u ainda enxerga o canal dela.
func (s *server) ownMessage(w http.ResponseWriter, r *http.Request, u user) (id, author int64, c channel, owner, ok bool) {
	id = pathID(r)
	var channelID int64
	err := s.db.QueryRow(`SELECT channel_id, user_id FROM messages WHERE id = ?`, id).Scan(&channelID, &author)
	if err == nil {
		c, owner, err = s.channelAccess(u, strconv.FormatInt(channelID, 10))
	}
	return id, author, c, owner, gate(w, err, owner, false)
}

func (s *server) editMessage(w http.ResponseWriter, r *http.Request, u user) {
	id, author, c, _, ok := s.ownMessage(w, r, u)
	if !ok {
		return
	}
	if author != u.ID {
		http.Error(w, "só dá para editar a própria mensagem", http.StatusForbidden)
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if !decode(w, r, &in) {
		return
	}
	body := strings.TrimSpace(in.Body)
	if n := utf8.RuneCountInString(body); n < 1 || n > 4000 {
		http.Error(w, "mensagem precisa ter de 1 a 4000 caracteres", http.StatusBadRequest)
		return
	}
	var editedAt int64
	if err := s.db.QueryRow(`UPDATE messages SET body = ?, edited_at = unixepoch() WHERE id = ? RETURNING edited_at`, body, id).Scan(&editedAt); err != nil {
		fail(w, err)
		return
	}
	s.toChannel(c, map[string]any{"type": "message-edit", "id": id, "channel": c.ID, "body": body, "editedAt": editedAt})
	w.WriteHeader(http.StatusNoContent)
}

// Apaga quem escreveu ou o dono do grupo.
func (s *server) deleteMessage(w http.ResponseWriter, r *http.Request, u user) {
	id, author, c, owner, ok := s.ownMessage(w, r, u)
	if !ok {
		return
	}
	if author != u.ID && !owner {
		http.Error(w, "só quem escreveu ou o dono do grupo apaga", http.StatusForbidden)
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	_, err = tx.Exec(`DELETE FROM reactions WHERE message_id = ?`, id)
	if err == nil {
		_, err = tx.Exec(`DELETE FROM poll_votes WHERE message_id = ?`, id)
	}
	if err == nil {
		_, err = tx.Exec(`DELETE FROM messages WHERE id = ?`, id)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	s.toChannel(c, map[string]any{"type": "message-delete", "id": id, "channel": c.ID})
	w.WriteHeader(http.StatusNoContent)
}

// react liga e desliga a reação de u com esse emoji.
func (s *server) react(w http.ResponseWriter, r *http.Request, u user) {
	id, _, c, _, ok := s.ownMessage(w, r, u)
	if !ok {
		return
	}
	var in struct {
		Emoji string `json:"emoji"`
	}
	if !decode(w, r, &in) {
		return
	}
	// 34 cabe o :nome: de um emoji do grupo.
	if in.Emoji == "" || len(in.Emoji) > 34 || strings.ContainsAny(in.Emoji, " \t\n") {
		http.Error(w, "emoji inválido", http.StatusBadRequest)
		return
	}
	res, err := s.db.Exec(`DELETE FROM reactions WHERE message_id = ? AND user_id = ? AND emoji = ?`, id, u.ID, in.Emoji)
	if err != nil {
		fail(w, err)
		return
	}
	removed, _ := res.RowsAffected()
	if removed == 0 {
		if _, err := s.db.Exec(`INSERT INTO reactions (message_id, user_id, emoji) VALUES (?, ?, ?)`, id, u.ID, in.Emoji); err != nil {
			fail(w, err)
			return
		}
	}
	s.toChannel(c, map[string]any{"type": "reaction", "message": id, "channel": c.ID, "emoji": in.Emoji, "user": u.Name, "on": removed == 0})
	w.WriteHeader(http.StatusNoContent)
}

// typing repassa o "está digitando" para quem vê o canal, menos quem digita.
func (s *server) typing(u user, channelID int64) {
	c, _, err := s.channelAccess(u, strconv.FormatInt(channelID, 10))
	if err != nil {
		return
	}
	ids, err := s.audience(c)
	if err != nil {
		return
	}
	ids = slices.DeleteFunc(ids, func(id int64) bool { return id == u.ID })
	s.hub.sendTo(ids, map[string]any{"type": "typing", "channel": c.ID, "server": c.Server, "user": u.Name})
}
