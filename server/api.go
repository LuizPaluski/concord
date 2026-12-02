package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"golang.org/x/crypto/bcrypt"
)

type server struct {
	db      *sql.DB
	hub     *hub
	lk      livekit
	files   string // pasta dos anexos
	spotify string // Client ID do app do Spotify de quem hospeda; vazio esconde o recurso
	// minClient barra apps mais velhos que essa versão; vazio libera todos.
	minClient string
	yt        func(id string) (video, error) // título do vídeo; trocado nos testes
	pix       *pix
	// Até aqui o alerta é de graça para todo mundo do grupo.
	freeAlerts time.Time
}

type user struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type channel struct {
	ID     int64  `json:"id"`
	Server int64  `json:"server"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/config", s.config)
	mux.HandleFunc("POST /api/register", s.register)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("GET /api/users", s.auth(s.listUsers))
	mux.HandleFunc("POST /api/profile", s.auth(s.updateProfile))
	mux.HandleFunc("POST /api/media", s.auth(s.uploadMedia))
	mux.HandleFunc("GET /media/{id}", s.media)
	mux.HandleFunc("POST /api/files", s.auth(s.uploadFile))
	mux.HandleFunc("GET /files/{id}", s.file)
	mux.HandleFunc("GET /api/servers", s.auth(s.listServers))
	mux.HandleFunc("POST /api/servers", s.auth(s.createServer))
	mux.HandleFunc("POST /api/servers/{id}", s.auth(s.updateServer))
	mux.HandleFunc("DELETE /api/servers/{id}", s.auth(s.deleteServer))
	mux.HandleFunc("POST /api/servers/{id}/leave", s.auth(s.leaveServer))
	mux.HandleFunc("GET /api/servers/{id}/members", s.auth(s.listMembers))
	mux.HandleFunc("GET /api/servers/{id}/channels", s.auth(s.serverChannels))
	mux.HandleFunc("POST /api/servers/{id}/channels", s.auth(s.createChannel))
	mux.HandleFunc("POST /api/servers/{id}/invites", s.auth(s.createInvite))
	mux.HandleFunc("POST /api/join", s.auth(s.joinServer))
	mux.HandleFunc("POST /api/channels/{id}", s.auth(s.renameChannel))
	mux.HandleFunc("DELETE /api/channels/{id}", s.auth(s.deleteChannel))
	mux.HandleFunc("GET /api/channels/{id}/messages", s.auth(s.listMessages))
	mux.HandleFunc("POST /api/channels/{id}/messages", s.auth(s.postMessage))
	mux.HandleFunc("GET /api/channels/{id}/voice", s.auth(s.voiceToken))
	mux.HandleFunc("POST /api/messages/{id}", s.auth(s.editMessage))
	mux.HandleFunc("DELETE /api/messages/{id}", s.auth(s.deleteMessage))
	mux.HandleFunc("POST /api/messages/{id}/reactions", s.auth(s.react))
	mux.HandleFunc("POST /api/messages/{id}/vote", s.auth(s.vote))
	mux.HandleFunc("POST /api/channels/{id}/polls", s.auth(s.createPoll))
	mux.HandleFunc("POST /api/channels/{id}/games", s.auth(s.createGame))
	mux.HandleFunc("POST /api/messages/{id}/play", s.auth(s.play))
	mux.HandleFunc("POST /api/alerts", s.auth(s.createAlert))
	mux.HandleFunc("GET /api/alerts/{id}", s.auth(s.checkAlert))
	mux.HandleFunc("GET /api/alerts/free", s.auth(s.freeAlertsOf))
	mux.HandleFunc("POST /api/alerts/gift", s.auth(s.giftAlerts))
	mux.HandleFunc("POST /pix/webhook", s.pixWebhook)
	mux.HandleFunc("GET /api/dms", s.auth(s.listDMs))
	mux.HandleFunc("POST /api/dms", s.auth(s.openDM))
	mux.HandleFunc("POST /api/password", s.auth(s.changePassword))
	mux.HandleFunc("GET /api/servers/{id}/sounds", s.auth(s.listSounds))
	mux.HandleFunc("POST /api/servers/{id}/sounds", s.auth(s.addSound))
	mux.HandleFunc("DELETE /api/sounds/{id}", s.auth(s.deleteSound))
	// Rotas da 0.5.0, até todo mundo atualizar.
	mux.HandleFunc("GET /api/channels", s.auth(s.legacyChannels))
	mux.HandleFunc("POST /api/invites", s.auth(s.legacyInvite))
	mux.HandleFunc("GET /ws", s.ws)
	return cors(s.versionGate(mux))
}

// versionGate recusa app desatualizado na API e no WebSocket. Mídia e anexos
// ficam de fora porque <img> e <audio> não mandam header. O app antigo não
// manda versão nenhuma, então cai aqui também.
func (s *server) versionGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gated := r.URL.Path == "/ws" || strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/config"
		v := r.Header.Get("X-Concord-Version")
		if v == "" {
			v = r.URL.Query().Get("v")
		}
		if s.minClient != "" && gated && older(v, s.minClient) {
			http.Error(w, "Essa versão do Concord é antiga demais. Atualize o app para continuar.", http.StatusUpgradeRequired)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// older compara versões x.y.z; versão ausente ou malformada conta como antiga.
func older(v, min string) bool {
	a, b := strings.Split(v, "."), strings.Split(min, ".")
	if len(a) != 3 {
		return true
	}
	for i := range 3 {
		x, err := strconv.Atoi(a[i])
		if err != nil {
			return true
		}
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x < y
		}
	}
	return false
}

// O cliente desktop roda em outra origem (wails://). A autenticação é por
// bearer token, sem cookie, então liberar qualquer origem não abre CSRF.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Concord-Version")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE")
		if r.Method == http.MethodOptions {
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) auth(next func(http.ResponseWriter, *http.Request, user)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.userByToken(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if err != nil {
			http.Error(w, "não autenticado", http.StatusUnauthorized)
			return
		}
		next(w, r, u)
	}
}

func (s *server) userByToken(token string) (user, error) {
	var u user
	err := s.db.QueryRow(`SELECT u.id, u.name FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token = ?`, token).
		Scan(&u.ID, &u.Name)
	return u, err
}

// bootstrapInvite garante um convite enquanto não houver ninguém cadastrado,
// senão o primeiro usuário não teria como entrar.
func (s *server) bootstrapInvite() (string, error) {
	var users int
	if err := s.db.QueryRow(`SELECT count(*) FROM users`).Scan(&users); err != nil || users > 0 {
		return "", err
	}
	var code string
	err := s.db.QueryRow(`SELECT code FROM invites WHERE used_by IS NULL LIMIT 1`).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		code = rand.Text()
		_, err = s.db.Exec(`INSERT INTO invites (code) VALUES (?)`, code)
	}
	return code, err
}

type credentials struct {
	Invite   string `json:"invite"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

type session struct {
	Token string `json:"token"`
	User  user   `json:"user"`
}

func (s *server) register(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	c.Name = strings.TrimSpace(c.Name)
	if n := utf8.RuneCountInString(c.Name); n < 2 || n > 32 || len(c.Password) < 8 || len(c.Password) > 72 {
		http.Error(w, "nome precisa ter de 2 a 32 caracteres e senha de 8 a 72", http.StatusBadRequest)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, err)
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()

	var exists bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM users WHERE name = ?)`, c.Name).Scan(&exists); err != nil {
		fail(w, err)
		return
	}
	if exists {
		http.Error(w, "esse nome já está em uso", http.StatusConflict)
		return
	}
	u := user{Name: c.Name}
	if err := tx.QueryRow(`INSERT INTO users (name, pass) VALUES (?, ?) RETURNING id`, c.Name, hash).Scan(&u.ID); err != nil {
		fail(w, err)
		return
	}
	var serverID int64
	err = tx.QueryRow(`UPDATE invites SET used_by = ? WHERE code = ? AND used_by IS NULL RETURNING server_id`, u.ID, c.Invite).Scan(&serverID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "convite inválido ou já usado", http.StatusForbidden)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	// O primeiro cadastro num banco novo vira dono do grupo inicial.
	_, err = tx.Exec(`INSERT INTO members (server_id, user_id) VALUES (?, ?)`, serverID, u.ID)
	if err == nil {
		_, err = tx.Exec(`UPDATE servers SET owner_id = ? WHERE id = ? AND owner_id IS NULL`, u.ID, serverID)
	}
	if err != nil {
		fail(w, err)
		return
	}
	sess, err := newSession(tx, u)
	if err != nil {
		fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	s.notifyServer(serverID)
	writeJSON(w, sess)
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	var u user
	var hash []byte
	err := s.db.QueryRow(`SELECT id, name, pass FROM users WHERE name = ?`, strings.TrimSpace(c.Name)).Scan(&u.ID, &u.Name, &hash)
	if err == nil {
		err = bcrypt.CompareHashAndPassword(hash, []byte(c.Password))
	}
	if err != nil {
		http.Error(w, "nome ou senha incorretos", http.StatusUnauthorized)
		return
	}
	sess, err := newSession(s.db, u)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, sess)
}

// q é o *sql.DB ou a *sql.Tx do cadastro.
func newSession(q interface {
	Exec(string, ...any) (sql.Result, error)
}, u user) (session, error) {
	sess := session{Token: rand.Text(), User: u}
	_, err := q.Exec(`INSERT INTO sessions (token, user_id) VALUES (?, ?)`, sess.Token, u.ID)
	return sess, err
}

func (s *server) legacyChannels(w http.ResponseWriter, r *http.Request, u user) {
	s.writeChannels(w, `SELECT c.id, c.server_id, c.name, c.kind FROM channels c JOIN members m ON m.server_id = c.server_id WHERE m.user_id = ? ORDER BY c.id`, u.ID)
}

func (s *server) legacyInvite(w http.ResponseWriter, r *http.Request, u user) {
	code := rand.Text()
	res, err := s.db.Exec(`INSERT INTO invites (code, server_id) SELECT ?, min(server_id) FROM members WHERE user_id = ? HAVING count(*) > 0`, code, u.ID)
	if err != nil {
		fail(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, "você não está em nenhum grupo", http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]string{"code": code})
}

func (s *server) voiceToken(w http.ResponseWriter, r *http.Request, u user) {
	c, owner, err := s.channelAccess(u, r.PathValue("id"))
	if err == nil && c.Kind != "voice" {
		err = sql.ErrNoRows
	}
	if !gate(w, err, owner, false) {
		return
	}
	writeJSON(w, map[string]string{
		"url":   s.lk.URL,
		"token": s.lk.token(u.Name, "channel-"+strconv.FormatInt(c.ID, 10)),
	})
}

func (s *server) ws(w http.ResponseWriter, r *http.Request) {
	// Navegador não manda header em WebSocket, então o token vem na query.
	u, err := s.userByToken(r.URL.Query().Get("token"))
	if err != nil {
		http.Error(w, "não autenticado", http.StatusUnauthorized)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	c := &client{user: u, send: make(chan []byte, 64)}
	s.hub.add(c)
	defer s.hub.remove(c)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		defer conn.CloseNow()
		ping := time.NewTicker(30 * time.Second)
		defer ping.Stop()
		for {
			select {
			case b, ok := <-c.send:
				if !ok {
					return
				}
				wctx, done := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Write(wctx, websocket.MessageText, b)
				done()
				if err != nil {
					return
				}
			case <-ping.C:
				if err := conn.Ping(ctx); err != nil {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	for {
		var ev struct {
			Type   string          `json:"type"`
			State  json.RawMessage `json:"state"`
			Sound  int64           `json:"sound"`
			Status status          `json:"presence"`
			To     string          `json:"to"`
			voiceState
			watchAction
		}
		if err := wsjson.Read(ctx, conn, &ev); err != nil {
			return
		}
		switch ev.Type {
		case "voice":
			s.hub.setVoice(c, ev.voiceState)
		case "shot":
			s.shot(c)
		case "spotify":
			s.hub.shareJam(c, ev.State)
		case "watch":
			s.watchAction(c, ev.watchAction)
		case "typing":
			s.typing(c.user, ev.Channel)
		case "sound":
			s.playSound(c, ev.Sound)
		case "soundstop":
			s.stopSounds(c)
		case "alert":
			s.alert(c, ev.To)
		case "status":
			if st, ok := validStatus(ev.Status); ok {
				s.hub.setStatus(c, st)
			}
		}
	}
}

// shot toca o tiro para a call inteira. Brincadeira do dono do grupo, só dele.
func (s *server) shot(c *client) {
	channel := s.hub.voiceOf(c)
	if channel == 0 {
		return
	}
	ch, owner, err := s.channelAccess(c.user, strconv.FormatInt(channel, 10))
	if err != nil || !owner || ch.Kind != "voice" {
		return
	}
	s.hub.sendVoice(channel, map[string]any{"type": "shot", "from": c.user.Name})
}

// stopSounds corta o soundboard de todo mundo na call. Só o dono do grupo.
func (s *server) stopSounds(c *client) {
	channel := s.hub.voiceOf(c)
	if channel == 0 {
		return
	}
	_, owner, err := s.channelAccess(c.user, strconv.FormatInt(channel, 10))
	if err != nil || !owner {
		return
	}
	s.hub.sendVoice(channel, map[string]any{"type": "soundstop", "from": c.user.Name})
}

// alert toca um alarme para uma pessoa, na call ou fora dela. Só o dono de um grupo
// em que a pessoa está pode mandar, para não virar brinquedo entre amigos. Enquanto
// durar a promoção, ou se ganhou um mês de presente, qualquer membro alerta quem
// divide um grupo com ele.
func (s *server) alert(c *client, to string) {
	var id int64
	err := s.db.QueryRow(`SELECT u.id FROM users u
		JOIN members m ON m.user_id = u.id
		JOIN servers g ON g.id = m.server_id
		JOIN members eu ON eu.server_id = g.id AND eu.user_id = ?
		WHERE u.name = ? AND u.id != ? AND (g.owner_id = ? OR ? OR (SELECT alerts_until FROM users WHERE id = ?) > unixepoch()) LIMIT 1`,
		c.user.ID, to, c.user.ID, c.user.ID, time.Now().Before(s.freeAlerts), c.user.ID).Scan(&id)
	if err != nil {
		return
	}
	s.hub.sendTo([]int64{id}, map[string]any{"type": "alert", "from": c.user.Name})
}

func validStatus(st status) (status, bool) {
	st.Text, st.Game, st.Music = strings.TrimSpace(st.Text), strings.TrimSpace(st.Game), strings.TrimSpace(st.Music)
	ok := slices.Contains([]string{"online", "idle", "dnd", "invisible"}, st.State) &&
		utf8.RuneCountInString(st.Text) <= 64 && utf8.RuneCountInString(st.Game) <= 64 && utf8.RuneCountInString(st.Music) <= 128 && coverArt(st.Art)
	return st, ok
}

// Capa de álbum só do servidor de imagens da Apple: link qualquer no status serviria
// para rastrear quem abre o perfil.
func coverArt(link string) bool {
	if link == "" {
		return true
	}
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && strings.HasSuffix(u.Hostname(), ".mzstatic.com") && len(link) <= 300
}

// config diz ao app o que este servidor oferece. Público: não tem segredo nenhum.
func (s *server) config(w http.ResponseWriter, r *http.Request) {
	cfg := map[string]any{"spotifyClientId": s.spotify, "pix": s.pix.token != ""}
	if time.Now().Before(s.freeAlerts) {
		cfg["freeAlertsUntil"] = s.freeAlerts
	}
	writeJSON(w, cfg)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v); err != nil {
		http.Error(w, "json inválido", http.StatusBadRequest)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "erro interno", http.StatusInternalServerError)
}
