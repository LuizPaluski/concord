package main

import (
	"database/sql"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// game é um minijogo do chat. O sorteio acontece aqui no servidor, para ninguém
// escolher o resultado. No jokenpô, Picks fica escondido até os dois jogarem.
type game struct {
	Kind    string            `json:"kind"` // dado, moeda, sorteio ou jokenpo
	Sides   int               `json:"sides,omitempty"`
	Pool    []string          `json:"pool,omitempty"`
	Players []string          `json:"players,omitempty"`
	Result  string            `json:"result,omitempty"`
	Picks   map[string]string `json:"picks,omitempty"`
	Played  []string          `json:"played,omitempty"`
}

var jokenpoBeats = map[string]string{"pedra": "tesoura", "tesoura": "papel", "papel": "pedra"}

// public é o que vai para os apps: no jokenpô em andamento só aparece quem já jogou.
func (g game) public() *game {
	if g.Kind == "jokenpo" && len(g.Picks) < 2 {
		g.Played = []string{}
		for _, p := range g.Players {
			if g.Picks[p] != "" {
				g.Played = append(g.Played, p)
			}
		}
		g.Picks = nil
	}
	return &g
}

func (s *server) createGame(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		Kind     string   `json:"kind"`
		Sides    int      `json:"sides"`
		Pool     []string `json:"pool"`
		Opponent string   `json:"opponent"`
	}
	if !decode(w, r, &in) {
		return
	}
	c, owner, err := s.channelAccess(u, r.PathValue("id"))
	if err == nil && c.Kind != "text" {
		err = sql.ErrNoRows
	}
	if !gate(w, err, owner, false) {
		return
	}
	g := game{Kind: in.Kind}
	switch in.Kind {
	case "dado":
		if in.Sides < 2 || in.Sides > 1000 {
			http.Error(w, "o dado precisa ter de 2 a 1000 lados", http.StatusBadRequest)
			return
		}
		g.Sides = in.Sides
		g.Result = strconv.Itoa(rand.IntN(in.Sides) + 1)
	case "moeda":
		g.Result = []string{"cara", "coroa"}[rand.IntN(2)]
	case "sorteio":
		for _, name := range in.Pool {
			if name = strings.TrimSpace(name); name != "" && utf8.RuneCountInString(name) <= 32 && !slices.Contains(g.Pool, name) {
				g.Pool = append(g.Pool, name)
			}
		}
		if len(g.Pool) < 2 || len(g.Pool) > 25 {
			http.Error(w, "o sorteio precisa de 2 a 25 nomes", http.StatusBadRequest)
			return
		}
		g.Result = g.Pool[rand.IntN(len(g.Pool))]
	case "jokenpo":
		var rival user
		err := s.db.QueryRow(`SELECT id, name FROM users WHERE name = ?`, in.Opponent).Scan(&rival.ID, &rival.Name)
		if err == nil {
			_, _, err = s.channelAccess(rival, strconv.FormatInt(c.ID, 10))
		}
		if err != nil || rival.ID == u.ID {
			http.Error(w, "escolha alguém deste canal para desafiar", http.StatusBadRequest)
			return
		}
		g.Players = []string{u.Name, rival.Name}
		g.Picks = map[string]string{}
	default:
		http.Error(w, "jogo desconhecido", http.StatusBadRequest)
		return
	}
	raw, _ := json.Marshal(g)
	m := message{Channel: c.ID, Author: u.Name, AuthorID: u.ID, Reactions: []reaction{}, Game: g.public()}
	if err := s.db.QueryRow(`INSERT INTO messages (channel_id, user_id, body, game) VALUES (?, ?, '', ?) RETURNING id, created_at`, c.ID, u.ID, string(raw)).
		Scan(&m.ID, &m.CreatedAt); err != nil {
		fail(w, err)
		return
	}
	s.toChannel(c, map[string]any{"type": "message", "message": m})
	writeJSON(w, m)
}

// play registra a jogada de u no jokenpô. A transação segura a única conexão do
// banco, então duas jogadas ao mesmo tempo não se atropelam.
func (s *server) play(w http.ResponseWriter, r *http.Request, u user) {
	id, _, c, _, ok := s.ownMessage(w, r, u)
	if !ok {
		return
	}
	var in struct {
		Choice string `json:"choice"`
	}
	if !decode(w, r, &in) {
		return
	}
	if _, valid := jokenpoBeats[in.Choice]; !valid {
		http.Error(w, "jogada inválida", http.StatusBadRequest)
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	var raw sql.NullString
	if err := tx.QueryRow(`SELECT game FROM messages WHERE id = ?`, id).Scan(&raw); err != nil {
		fail(w, err)
		return
	}
	var g game
	if !raw.Valid || json.Unmarshal([]byte(raw.String), &g) != nil || g.Kind != "jokenpo" {
		http.Error(w, "não é um jokenpô", http.StatusBadRequest)
		return
	}
	if g.Picks == nil {
		g.Picks = map[string]string{}
	}
	switch {
	case !slices.Contains(g.Players, u.Name):
		http.Error(w, "só quem foi desafiado joga", http.StatusForbidden)
		return
	case g.Picks[u.Name] != "":
		http.Error(w, "você já jogou", http.StatusConflict)
		return
	}
	g.Picks[u.Name] = in.Choice
	if len(g.Picks) == 2 {
		a, b := g.Players[0], g.Players[1]
		switch {
		case g.Picks[a] == g.Picks[b]:
			g.Result = "empate"
		case jokenpoBeats[g.Picks[a]] == g.Picks[b]:
			g.Result = a
		default:
			g.Result = b
		}
	}
	updated, _ := json.Marshal(g)
	if _, err := tx.Exec(`UPDATE messages SET game = ? WHERE id = ?`, string(updated), id); err != nil {
		fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	s.toChannel(c, map[string]any{"type": "game", "message": id, "channel": c.ID, "game": g.public()})
	w.WriteHeader(http.StatusNoContent)
}
