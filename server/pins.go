package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
)

const maxPins = 50

// pin fixa ou desafixa. Pode quem escreveu e o dono do grupo; em conversa direta, qualquer um dos dois.
func (s *server) pin(w http.ResponseWriter, r *http.Request, u user) {
	id, author, c, owner, ok := s.ownMessage(w, r, u)
	if !ok {
		return
	}
	if author != u.ID && !owner && c.Server != dmServer {
		http.Error(w, "só quem escreveu ou o dono do grupo fixa", http.StatusForbidden)
		return
	}
	var in struct {
		Pinned bool `json:"pinned"`
	}
	if !decode(w, r, &in) {
		return
	}
	var pinnedAt int64
	if in.Pinned {
		// A contagem vai no mesmo UPDATE para dois pedidos juntos não passarem do limite.
		err := s.db.QueryRow(`
			UPDATE messages SET pinned_at = coalesce(pinned_at, unixepoch())
			WHERE id = ? AND (pinned_at IS NOT NULL
				OR (SELECT count(*) FROM messages WHERE channel_id = ? AND pinned_at IS NOT NULL) < ?)
			RETURNING pinned_at`, id, c.ID, maxPins).Scan(&pinnedAt)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, fmt.Sprintf("o canal já tem %d mensagens fixadas", maxPins), http.StatusConflict)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
	} else if _, err := s.db.Exec(`UPDATE messages SET pinned_at = NULL WHERE id = ?`, id); err != nil {
		fail(w, err)
		return
	}
	s.toChannel(c, map[string]any{"type": "message-pin", "id": id, "channel": c.ID, "pinnedAt": pinnedAt})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listPins(w http.ResponseWriter, r *http.Request, u user) {
	c, owner, err := s.channelAccess(u, r.PathValue("id"))
	if !gate(w, err, owner, false) {
		return
	}
	msgs, err := s.queryMessages(`WHERE m.channel_id = ? AND m.pinned_at IS NOT NULL ORDER BY m.pinned_at DESC, m.id DESC`, c.ID)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, msgs)
}
