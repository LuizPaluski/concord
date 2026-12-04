package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type harness struct {
	t  *testing.T
	s  *server
	ts *httptest.Server
}

func newHarness(t *testing.T) *harness {
	db, err := openDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := &server{db: db, hub: newHub(), lk: livekit{URL: "ws://lk", Key: "k", Secret: "s"}, files: t.TempDir()}
	ts := httptest.NewServer(s.routes())
	t.Cleanup(ts.Close)
	return &harness{t, s, ts}
}

func (h *harness) raw(method, path, token string, body []byte, want int) []byte {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.ts.URL+path, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	var out bytes.Buffer
	out.ReadFrom(res.Body)
	if res.StatusCode != want {
		h.t.Fatalf("%s %s: status %d, esperado %d: %s", method, path, res.StatusCode, want, out.String())
	}
	return out.Bytes()
}

func (h *harness) call(method, path, token string, body any, want int, out any) {
	h.t.Helper()
	b, _ := json.Marshal(body)
	res := h.raw(method, path, token, b, want)
	if out != nil {
		json.Unmarshal(res, out)
	}
}

func TestGrupos(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana, beto session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)

	var guilds []guild
	h.call("GET", "/api/servers", ana.Token, nil, 200, &guilds)
	if len(guilds) != 1 || guilds[0].Owner != ana.User.ID {
		t.Fatalf("primeiro cadastro deveria ser dono do grupo inicial: %+v", guilds)
	}
	concord := itoa(guilds[0].ID)

	var g guild
	h.call("POST", "/api/servers", ana.Token, guild{Name: "Jogos"}, 200, &g)
	jogos := itoa(g.ID)
	var inv struct{ Code string }
	h.call("POST", "/api/servers/"+concord+"/invites", ana.Token, nil, 200, &inv)
	h.call("POST", "/api/register", "", credentials{inv.Code, "beto", "senha-forte"}, 200, &beto)

	// beto está só no Concord: o grupo Jogos e seus canais não existem para ele.
	h.call("GET", "/api/servers", beto.Token, nil, 200, &guilds)
	if len(guilds) != 1 {
		t.Fatalf("beto deveria ver um grupo: %+v", guilds)
	}
	var chans []channel
	h.call("GET", "/api/servers/"+jogos+"/channels", ana.Token, nil, 200, &chans)
	geralJogos := itoa(chans[0].ID)
	h.call("GET", "/api/servers/"+jogos+"/channels", beto.Token, nil, 404, nil)
	h.call("GET", "/api/channels/"+geralJogos+"/messages", beto.Token, nil, 404, nil)
	h.call("POST", "/api/channels/"+geralJogos+"/messages", beto.Token, map[string]string{"body": "oi"}, 404, nil)
	h.call("GET", "/api/channels/"+itoa(chans[1].ID)+"/voice", beto.Token, nil, 404, nil)

	// Só o dono mexe nos canais.
	h.call("GET", "/api/servers/"+concord+"/channels", beto.Token, nil, 200, &chans)
	geral := itoa(chans[0].ID)
	h.call("POST", "/api/servers/"+concord+"/channels", beto.Token, channel{Name: "memes", Kind: "text"}, 403, nil)
	h.call("DELETE", "/api/channels/"+geral, beto.Token, nil, 403, nil)
	h.call("POST", "/api/channels/"+geral, beto.Token, channel{Name: "x"}, 403, nil)
	h.call("DELETE", "/api/servers/"+concord, beto.Token, nil, 403, nil)

	var memes channel
	h.call("POST", "/api/servers/"+concord+"/channels", ana.Token, channel{Name: "memes", Kind: "text"}, 200, &memes)
	h.call("POST", "/api/servers/"+jogos+"/channels", ana.Token, channel{Name: "memes", Kind: "text"}, 200, nil)
	h.call("POST", "/api/channels/"+itoa(memes.ID), ana.Token, channel{Name: "geral"}, 409, nil)
	h.call("POST", "/api/channels/"+itoa(memes.ID), ana.Token, channel{Name: "memes-2"}, 204, nil)
	h.call("POST", "/api/channels/"+itoa(memes.ID)+"/messages", beto.Token, map[string]string{"body": "kkk"}, 200, nil)
	h.call("DELETE", "/api/channels/"+itoa(memes.ID), ana.Token, nil, 204, nil)
	h.call("GET", "/api/channels/"+itoa(memes.ID)+"/messages", ana.Token, nil, 404, nil)

	// Convite de grupo para quem já tem conta; repetir não gasta outro convite.
	h.call("POST", "/api/servers/"+jogos+"/invites", ana.Token, nil, 200, &inv)
	h.call("POST", "/api/join", beto.Token, credentials{Invite: inv.Code}, 200, nil)
	h.call("POST", "/api/servers/"+jogos+"/invites", ana.Token, nil, 200, &inv)
	h.call("POST", "/api/join", beto.Token, credentials{Invite: inv.Code}, 409, nil)
	var members []int64
	h.call("GET", "/api/servers/"+jogos+"/members", beto.Token, nil, 200, &members)
	if len(members) != 2 {
		t.Fatalf("Jogos deveria ter 2 membros: %v", members)
	}
	h.call("POST", "/api/servers/"+jogos+"/leave", ana.Token, nil, 400, nil)
	h.call("POST", "/api/servers/"+jogos+"/leave", beto.Token, nil, 204, nil)
	h.call("GET", "/api/servers/"+jogos+"/members", beto.Token, nil, 404, nil)

	h.call("DELETE", "/api/servers/"+jogos, ana.Token, nil, 204, nil)
	h.call("GET", "/api/servers", ana.Token, nil, 200, &guilds)
	if len(guilds) != 1 {
		t.Fatalf("Jogos deveria ter sumido: %+v", guilds)
	}
}

func TestPerfil(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)

	h.raw("POST", "/api/media", ana.Token, []byte("<html><script>alert(1)</script>"), 400)
	gif := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	var up struct{ ID string }
	json.Unmarshal(h.raw("POST", "/api/media", ana.Token, gif, 200), &up)
	if got := h.raw("GET", "/media/"+up.ID, "", nil, 200); !bytes.Equal(got, gif) {
		t.Fatal("imagem voltou diferente")
	}

	h.call("POST", "/api/profile", ana.Token, profile{Avatar: "https://evil.example/x.png"}, 400, nil)
	h.call("POST", "/api/profile", ana.Token, profile{Effect: "explodir"}, 400, nil)
	h.call("POST", "/api/profile", ana.Token, profile{Color: "red"}, 400, nil)
	want := profile{Avatar: up.ID, Color: "#ff00aa", Color2: "#00ffcc", Effect: "gradient", Bio: "oi"}
	h.call("POST", "/api/profile", ana.Token, want, 200, nil)
	var users []profile
	h.call("GET", "/api/users", ana.Token, nil, 200, &users)
	want.ID, want.Name = ana.User.ID, "ana"
	if len(users) != 1 || users[0] != want {
		t.Fatalf("perfil salvo errado: %+v", users)
	}
}

// O banco de produção nasceu na versão 0; a migração precisa levar tudo para o grupo 1.
func TestMigraBancoAntigo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec(migrations[0] + `
		INSERT INTO users (name, pass) VALUES ('luiz', x''), ('kramer', x'');
		INSERT INTO messages (channel_id, user_id, body) VALUES (1, 2, 'salve');
		INSERT INTO invites (code) VALUES ('ABERTO');`)
	old.Close()
	if err != nil {
		t.Fatal(err)
	}

	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var owner, members, inServer1, invite1 int
	var body string
	db.QueryRow(`SELECT owner_id FROM servers WHERE id = 1`).Scan(&owner)
	db.QueryRow(`SELECT count(*) FROM members WHERE server_id = 1`).Scan(&members)
	db.QueryRow(`SELECT count(*) FROM channels WHERE server_id = 1`).Scan(&inServer1)
	db.QueryRow(`SELECT server_id FROM invites WHERE code = 'ABERTO'`).Scan(&invite1)
	db.QueryRow(`SELECT body FROM messages WHERE channel_id = 1`).Scan(&body)
	if owner != 1 || members != 2 || inServer1 != 2 || invite1 != 1 || body != "salve" {
		t.Fatalf("migração errada: dono %d, membros %d, canais %d, convite %d, msg %q", owner, members, inServer1, invite1, body)
	}
	var fk int
	db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
	if fk != 1 {
		t.Fatal("chaves estrangeiras ficaram desligadas depois da migração")
	}
}

func TestAnexos(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana, beto session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	var inv struct{ Code string }
	h.call("POST", "/api/servers/1/invites", ana.Token, nil, 200, &inv)
	h.call("POST", "/api/register", "", credentials{inv.Code, "beto", "senha-forte"}, 200, &beto)
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)
	msgs := "/api/channels/" + itoa(chans[0].ID) + "/messages"

	h.raw("POST", "/api/files?name=x.html", ana.Token, []byte("<html><script>alert(1)</script>"), 400)
	mp4 := append([]byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), bytes.Repeat([]byte{7}, 2000)...)
	var a attachment
	json.Unmarshal(h.raw("POST", "/api/files?name=../../clipe.mp4", ana.Token, mp4, 200), &a)
	if a.Mime != "video/mp4" || a.Name != "clipe.mp4" || a.Size != int64(len(mp4)) {
		t.Fatalf("anexo errado: %+v", a)
	}

	h.call("POST", msgs, beto.Token, map[string]string{"file": a.ID}, 400, nil)
	h.call("POST", msgs, ana.Token, map[string]string{"file": a.ID}, 200, nil)
	var got []message
	h.call("GET", msgs, beto.Token, nil, 200, &got)
	if len(got) != 1 || got[0].File == nil || *got[0].File != a {
		t.Fatalf("mensagem sem o anexo: %+v", got)
	}

	req, _ := http.NewRequest("GET", h.ts.URL+"/files/"+a.ID, nil)
	req.Header.Set("Range", "bytes=0-9")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusPartialContent || res.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("vídeo precisa aceitar Range: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
}

func TestTiroSoDoDono(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana, beto session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	var inv struct{ Code string }
	h.call("POST", "/api/servers/1/invites", ana.Token, nil, 200, &inv)
	h.call("POST", "/api/register", "", credentials{inv.Code, "beto", "senha-forte"}, 200, &beto)
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dial := func(token string) *websocket.Conn {
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(h.ts.URL, "http")+"/ws?token="+token, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		wsjson.Write(ctx, conn, map[string]any{"type": "voice", "channel": chans[1].ID})
		return conn
	}
	a, b := dial(ana.Token), dial(beto.Token)
	for inCall := 0; inCall < 2; {
		var ev struct{ Users []presence }
		if err := wsjson.Read(ctx, b, &ev); err != nil {
			t.Fatal(err)
		}
		inCall = 0
		for _, u := range ev.Users {
			if u.Voice == chans[1].ID {
				inCall++
			}
		}
	}

	// O tiro e o "parar sons" do beto são ignorados; o primeiro que o beto
	// recebe tem que ser o da ana.
	for _, kind := range []string{"shot", "soundstop"} {
		wsjson.Write(ctx, b, map[string]string{"type": kind})
		wsjson.Write(ctx, a, map[string]string{"type": kind})
		for {
			var ev map[string]any
			if err := wsjson.Read(ctx, b, &ev); err != nil {
				t.Fatal(err)
			}
			if ev["type"] == kind {
				if ev["from"] != "ana" {
					t.Fatalf("%s de quem não é dono passou: %v", kind, ev)
				}
				break
			}
		}
	}
}

func TestVersaoMinima(t *testing.T) {
	h := newHarness(t)
	h.s.minClient = "0.19.0"
	get := func(path, version string) int {
		req, _ := http.NewRequest("GET", h.ts.URL+path, nil)
		if version != "" {
			req.Header.Set("X-Concord-Version", version)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	cases := []struct {
		path, version string
		want          int
	}{
		{"/api/servers", "", http.StatusUpgradeRequired},
		{"/api/servers", "0.18.3", http.StatusUpgradeRequired},
		{"/api/servers", "0.19.0", http.StatusUnauthorized},
		{"/api/servers", "0.20.1", http.StatusUnauthorized},
		{"/api/servers", "1.0.0", http.StatusUnauthorized},
		{"/ws", "", http.StatusUpgradeRequired},
		{"/ws?v=0.19.0", "", http.StatusUnauthorized},
		{"/api/config", "", http.StatusOK},
		{"/media/x", "", http.StatusNotFound},
	}
	for _, c := range cases {
		if got := get(c.path, c.version); got != c.want {
			t.Errorf("%s com versão %q: %d, esperado %d", c.path, c.version, got, c.want)
		}
	}
}

func TestSpotifyJunto(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana, beto session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	var inv struct{ Code string }
	h.call("POST", "/api/servers/1/invites", ana.Token, nil, 200, &inv)
	h.call("POST", "/api/register", "", credentials{inv.Code, "beto", "senha-forte"}, 200, &beto)
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)
	sala := chans[1].ID

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dial := func(token string) *websocket.Conn {
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(h.ts.URL, "http")+"/ws?token="+token, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		return conn
	}
	// Lê até o próximo evento do Spotify, pulando presença.
	nextJam := func(conn *websocket.Conn) map[string]any {
		for {
			var ev map[string]any
			if err := wsjson.Read(ctx, conn, &ev); err != nil {
				t.Fatal(err)
			}
			if ev["type"] == "spotify" {
				j, _ := ev["jam"].(map[string]any)
				return j
			}
		}
	}

	a := dial(ana.Token)
	wsjson.Write(ctx, a, map[string]any{"type": "voice", "channel": sala})
	wsjson.Write(ctx, a, map[string]any{"type": "spotify", "state": map[string]any{"uri": "spotify:track:1"}})
	if j := nextJam(a); j["host"] != "ana" {
		t.Fatalf("anfitriã deveria receber o próprio jam: %v", j)
	}

	// Quem entra depois recebe a música que já está tocando.
	b := dial(beto.Token)
	wsjson.Write(ctx, b, map[string]any{"type": "voice", "channel": sala})
	if j := nextJam(b); j["host"] != "ana" || j["state"].(map[string]any)["uri"] != "spotify:track:1" {
		t.Fatalf("beto deveria pegar a música da ana: %v", j)
	}

	// beto não toma o lugar da ana; quando ela sai da call, o jam acaba.
	wsjson.Write(ctx, b, map[string]any{"type": "spotify", "state": map[string]any{"uri": "spotify:track:2"}})
	wsjson.Write(ctx, a, map[string]any{"type": "voice", "channel": 0})
	if j := nextJam(b); j != nil {
		t.Fatalf("jam deveria acabar quando a anfitriã sai: %v", j)
	}
}

func TestMensagensEConversaDireta(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana, beto, carla session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	for _, who := range []*session{&beto, &carla} {
		var inv struct{ Code string }
		h.call("POST", "/api/servers/1/invites", ana.Token, nil, 200, &inv)
		name := map[*session]string{&beto: "beto", &carla: "carla"}[who]
		h.call("POST", "/api/register", "", credentials{inv.Code, name, "senha-forte"}, 200, who)
	}
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)
	geral := "/api/channels/" + itoa(chans[0].ID) + "/messages"

	var first, answer message
	h.call("POST", geral, beto.Token, map[string]any{"body": "quem joga hoje?"}, 200, &first)
	h.call("POST", geral, carla.Token, map[string]any{"body": "eu", "replyTo": first.ID}, 200, &answer)
	if answer.ReplyTo == nil || answer.ReplyTo.Author != "beto" {
		t.Fatalf("resposta sem a mensagem original: %+v", answer.ReplyTo)
	}

	// Editar só o autor; apagar o autor ou a dona do grupo.
	h.call("POST", "/api/messages/"+itoa(first.ID), carla.Token, map[string]string{"body": "x"}, 403, nil)
	h.call("POST", "/api/messages/"+itoa(first.ID), beto.Token, map[string]string{"body": "quem joga hoje à noite?"}, 204, nil)
	h.call("DELETE", "/api/messages/"+itoa(first.ID), carla.Token, nil, 403, nil)

	h.call("POST", "/api/messages/"+itoa(answer.ID)+"/reactions", ana.Token, map[string]string{"emoji": "🔥"}, 204, nil)
	h.call("POST", "/api/messages/"+itoa(answer.ID)+"/reactions", beto.Token, map[string]string{"emoji": "🔥"}, 204, nil)
	h.call("POST", "/api/messages/"+itoa(answer.ID)+"/reactions", beto.Token, map[string]string{"emoji": "🔥"}, 204, nil)
	var msgs []message
	h.call("GET", geral, ana.Token, nil, 200, &msgs)
	if msgs[0].Body != "quem joga hoje à noite?" || msgs[0].EditedAt == 0 {
		t.Fatalf("edição não salvou: %+v", msgs[0])
	}
	if r := msgs[1].Reactions; len(r) != 1 || len(r[0].Users) != 1 || r[0].Users[0] != "ana" {
		t.Fatalf("reação devia ser só da ana: %+v", r)
	}

	h.call("DELETE", "/api/messages/"+itoa(first.ID), ana.Token, nil, 204, nil)
	h.call("GET", geral, ana.Token, nil, 200, &msgs)
	if len(msgs) != 1 || msgs[0].ReplyTo != nil {
		t.Fatalf("mensagem apagada continua aparecendo: %+v", msgs)
	}

	// Conversa direta: só as duas pessoas enxergam, e abrir de novo devolve a mesma.
	var d1, d2 dm
	h.call("POST", "/api/dms", ana.Token, map[string]string{"user": "beto"}, 200, &d1)
	h.call("POST", "/api/dms", beto.Token, map[string]string{"user": "ana"}, 200, &d2)
	if d1.Channel != d2.Channel {
		t.Fatalf("conversa direta duplicada: %d %d", d1.Channel, d2.Channel)
	}
	dmMsgs := "/api/channels/" + itoa(d1.Channel) + "/messages"
	h.call("POST", dmMsgs, beto.Token, map[string]any{"body": "segredo"}, 200, nil)
	h.call("GET", dmMsgs, carla.Token, nil, 404, nil)
	h.call("POST", dmMsgs, carla.Token, map[string]any{"body": "oi"}, 404, nil)
	h.call("POST", "/api/dms", ana.Token, map[string]string{"user": "ninguem"}, 404, nil)
	var list []dm
	h.call("GET", "/api/dms", ana.Token, nil, 200, &list)
	if len(list) != 1 || list[0].User != "beto" || list[0].Last == 0 {
		t.Fatalf("lista de conversas errada: %+v", list)
	}
	var guilds []guild
	h.call("GET", "/api/servers", ana.Token, nil, 200, &guilds)
	if len(guilds) != 1 {
		t.Fatalf("o grupo oculto das conversas não pode aparecer: %+v", guilds)
	}

	// Trocar a senha derruba as outras sessões.
	var outra session
	h.call("POST", "/api/login", "", credentials{Name: "ana", Password: "senha-forte"}, 200, &outra)
	h.call("POST", "/api/password", ana.Token, map[string]string{"old": "errada", "new": "nova-senha"}, 403, nil)
	h.call("POST", "/api/password", ana.Token, map[string]string{"old": "senha-forte", "new": "nova-senha"}, 204, nil)
	h.call("GET", "/api/servers", outra.Token, nil, 401, nil)
	h.call("GET", "/api/servers", ana.Token, nil, 200, nil)
	h.call("POST", "/api/login", "", credentials{Name: "ana", Password: "nova-senha"}, 200, nil)
}

func TestSoundboard(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)

	wav := append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), bytes.Repeat([]byte{0}, 64)...)
	var a attachment
	json.Unmarshal(h.raw("POST", "/api/files?name=buzina.wav", ana.Token, wav, 200), &a)
	var x sound
	h.call("POST", "/api/servers/1/sounds", ana.Token, sound{Name: "buzina", File: a.ID}, 200, &x)
	var list []sound
	h.call("GET", "/api/servers/1/sounds", ana.Token, nil, 200, &list)
	if len(list) != 1 || list[0].Name != "buzina" || list[0].Owner != "ana" {
		t.Fatalf("lista de sons errada: %+v", list)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(h.ts.URL, "http")+"/ws?token="+ana.Token, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	wsjson.Write(ctx, conn, map[string]any{"type": "voice", "channel": chans[1].ID})
	wsjson.Write(ctx, conn, map[string]any{"type": "sound", "sound": x.ID})
	for {
		var ev map[string]any
		if err := wsjson.Read(ctx, conn, &ev); err != nil {
			t.Fatal(err)
		}
		if ev["type"] == "sound" {
			if ev["file"] != a.ID {
				t.Fatalf("som errado: %v", ev)
			}
			break
		}
	}
	h.call("DELETE", "/api/sounds/"+itoa(x.ID), ana.Token, nil, 204, nil)
}

func TestEnqueteEStatus(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana, beto session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	var inv struct{ Code string }
	h.call("POST", "/api/servers/1/invites", ana.Token, nil, 200, &inv)
	h.call("POST", "/api/register", "", credentials{inv.Code, "beto", "senha-forte"}, 200, &beto)
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)
	polls := "/api/channels/" + itoa(chans[0].ID) + "/polls"

	h.call("POST", polls, ana.Token, storedPoll{"só uma?", []string{"a"}}, 400, nil)
	var m message
	h.call("POST", polls, ana.Token, storedPoll{"Jogo de hoje?", []string{"Valorant", " ", "CS2", "LoL"}}, 200, &m)
	if len(m.Poll.Options) != 3 {
		t.Fatalf("opção vazia devia sumir: %+v", m.Poll)
	}
	vote := "/api/messages/" + itoa(m.ID) + "/vote"
	h.call("POST", vote, ana.Token, map[string]int{"option": 0}, 204, nil)
	h.call("POST", vote, beto.Token, map[string]int{"option": 0}, 204, nil)
	h.call("POST", vote, beto.Token, map[string]int{"option": 1}, 204, nil)
	h.call("POST", vote, ana.Token, map[string]int{"option": 0}, 204, nil)
	h.call("POST", vote, ana.Token, map[string]int{"option": 9}, 400, nil)
	var msgs []message
	h.call("GET", "/api/channels/"+itoa(chans[0].ID)+"/messages", ana.Token, nil, 200, &msgs)
	o := msgs[0].Poll.Options
	if len(o[0].Votes) != 0 || len(o[1].Votes) != 1 || o[1].Votes[0] != "beto" {
		t.Fatalf("votos errados: %+v", o)
	}

	// Status: invisível some da lista fora da call; frase e jogo aparecem.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dial := func(token string) *websocket.Conn {
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(h.ts.URL, "http")+"/ws?token="+token, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		return conn
	}
	a, b := dial(ana.Token), dial(beto.Token)
	presenceOf := func(want func([]presence) bool) {
		for {
			var ev struct {
				Type  string
				Users []presence
			}
			if err := wsjson.Read(ctx, a, &ev); err != nil {
				t.Fatal(err)
			}
			if ev.Type == "presence" && want(ev.Users) {
				return
			}
		}
	}
	wsjson.Write(ctx, b, map[string]any{"type": "status", "presence": map[string]string{"status": "dnd", "text": "focado", "game": "Valorant", "music": "Skank - Ainda Gosto Dela", "art": "https://is1-ssl.mzstatic.com/capa.jpg"}})
	presenceOf(func(us []presence) bool {
		return slices.ContainsFunc(us, func(p presence) bool {
			return p.Name == "beto" && p.State == "dnd" && p.Game == "Valorant" && p.Text == "focado" && p.Music == "Skank - Ainda Gosto Dela" && p.Art == "https://is1-ssl.mzstatic.com/capa.jpg"
		})
	})
	wsjson.Write(ctx, b, map[string]any{"type": "status", "presence": map[string]string{"status": "invisible"}})
	presenceOf(func(us []presence) bool {
		return !slices.ContainsFunc(us, func(p presence) bool { return p.Name == "beto" })
	})
}

func TestCapaSoDaApple(t *testing.T) {
	for link, want := range map[string]bool{
		"": true,
		"https://is1-ssl.mzstatic.com/image/thumb/x/160x160bb.jpg": true,
		"http://is1-ssl.mzstatic.com/x.jpg":                        false,
		"https://rastreio.example/x.jpg":                           false,
		"https://mzstatic.com.example/x.jpg":                       false,
	} {
		if _, ok := validStatus(status{State: "online", Art: link}); ok != want {
			t.Errorf("%q: aceito=%v, queria %v", link, ok, want)
		}
	}
}

func TestSniffMP3SemID3(t *testing.T) {
	frame := append([]byte{0xFF, 0xFB, 0x90, 0x64}, make([]byte, 600)...)
	if got := sniff(frame); got != "audio/mpeg" {
		t.Fatalf("MP3 sem ID3 virou %s", got)
	}
	if got := sniff([]byte("<html>")); got == "audio/mpeg" {
		t.Fatal("HTML não pode passar como MP3")
	}
}

func TestFilaDoYouTube(t *testing.T) {
	h := newHarness(t)
	h.s.yt = func(id string) (video, error) {
		if id == "bloqueado00" {
			return video{}, errVideoBlocked
		}
		return video{ID: id, Title: "título " + id}, nil
	}
	invite, _ := h.s.bootstrapInvite()
	var ana, beto session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	var inv struct{ Code string }
	h.call("POST", "/api/servers/1/invites", ana.Token, nil, 200, &inv)
	h.call("POST", "/api/register", "", credentials{inv.Code, "beto", "senha-forte"}, 200, &beto)
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dial := func(token string) *websocket.Conn {
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(h.ts.URL, "http")+"/ws?token="+token, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		wsjson.Write(ctx, conn, map[string]any{"type": "voice", "channel": chans[1].ID})
		return conn
	}
	a, b := dial(ana.Token), dial(beto.Token)
	for inCall := 0; inCall < 2; {
		var ev struct{ Users []presence }
		if err := wsjson.Read(ctx, a, &ev); err != nil {
			t.Fatal(err)
		}
		inCall = 0
		for _, u := range ev.Users {
			if u.Voice == chans[1].ID {
				inCall++
			}
		}
	}

	send := func(conn *websocket.Conn, action, id string) {
		wsjson.Write(ctx, conn, map[string]any{"type": "watch", "action": action, "video": id})
	}
	// next devolve o próximo evento de YouTube que a ana recebe.
	next := func() (w *watch, errMsg string) {
		for {
			var ev struct {
				Type  string
				Watch *watch
				Error string
			}
			if err := wsjson.Read(ctx, a, &ev); err != nil {
				t.Fatal(err)
			}
			switch ev.Type {
			case "watch":
				return ev.Watch, ""
			case "watch.error":
				return nil, ev.Error
			}
		}
	}
	ids := func(vs []video) string {
		var out []string
		for _, v := range vs {
			out = append(out, v.ID)
		}
		return strings.Join(out, ",")
	}
	expect := func(current, queue string) {
		t.Helper()
		w, e := next()
		got := "nil"
		if w != nil {
			got = w.Current.ID + "|" + ids(w.Queue)
		}
		if want := current + "|" + queue; current == "" && w != nil || current != "" && got != want || e != "" {
			t.Fatalf("esperado %s|%s, veio %s (erro %q)", current, queue, got, e)
		}
	}
	expectErr := func(want error) {
		t.Helper()
		if _, e := next(); e != want.Error() {
			t.Fatalf("esperado erro %q, veio %q", want, e)
		}
	}

	send(a, "add", "aaaaaaaaaaa")
	expect("aaaaaaaaaaa", "")
	send(a, "add", "aaaaaaaaaaa")
	expectErr(errVideoPlaying)
	send(a, "add", "bbbbbbbbbbb")
	expect("aaaaaaaaaaa", "bbbbbbbbbbb")
	send(a, "add", "bbbbbbbbbbb")
	expectErr(errVideoQueued)
	send(a, "add", "bloqueado00")
	expectErr(errVideoBlocked)

	// Os dois apps avisam o fim do mesmo vídeo: só pode pular uma vez.
	send(b, "skip", "aaaaaaaaaaa")
	send(a, "skip", "aaaaaaaaaaa")
	expect("bbbbbbbbbbb", "")
	send(a, "add", "ccccccccccc")
	expect("bbbbbbbbbbb", "ccccccccccc")

	send(a, "skip", "bbbbbbbbbbb")
	expect("ccccccccccc", "")
	send(a, "add", "aaaaaaaaaaa")
	expectErr(errVideoTwice)

	send(a, "add", "ddddddddddd")
	expect("ccccccccccc", "ddddddddddd")
	send(a, "add", "eeeeeeeeeee")
	expect("ccccccccccc", "ddddddddddd,eeeeeeeeeee")
	send(a, "top", "eeeeeeeeeee")
	expect("ccccccccccc", "eeeeeeeeeee,ddddddddddd")
	send(a, "remove", "ddddddddddd")
	expect("ccccccccccc", "eeeeeeeeeee")
	send(a, "stop", "")
	expect("", "")

	// Música: o modo vem de quem abriu a fila e não muda com quem põe depois.
	wsjson.Write(ctx, b, map[string]any{"type": "watch", "action": "add", "video": "fffffffffff", "audio": true})
	if w, _ := next(); w == nil || !w.Audio {
		t.Fatalf("música abriu sem modo áudio: %+v", w)
	}
	send(a, "add", "ggggggggggg")
	if w, _ := next(); w == nil || !w.Audio || ids(w.Queue) != "ggggggggggg" {
		t.Fatalf("vídeo na fila tirou o modo áudio: %+v", w)
	}
	send(a, "stop", "")
	expect("", "")
	send(a, "add", "hhhhhhhhhhh")
	if w, _ := next(); w == nil || w.Audio {
		t.Fatalf("modo áudio sobrou depois de parar: %+v", w)
	}
}

func TestMinijogos(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana, beto, caio session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	for _, s := range []*session{&beto, &caio} {
		var inv struct{ Code string }
		h.call("POST", "/api/servers/1/invites", ana.Token, nil, 200, &inv)
		h.call("POST", "/api/register", "", credentials{inv.Code, map[*session]string{&beto: "beto", &caio: "caio"}[s], "senha-forte"}, 200, s)
	}
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)
	games := "/api/channels/" + itoa(chans[0].ID) + "/games"

	for range 50 {
		var m message
		h.call("POST", games, ana.Token, map[string]any{"kind": "dado", "sides": 20}, 200, &m)
		if n, _ := strconv.Atoi(m.Game.Result); n < 1 || n > 20 {
			t.Fatalf("dado de 20 deu %q", m.Game.Result)
		}
	}
	h.call("POST", games, ana.Token, map[string]any{"kind": "dado", "sides": 1}, 400, nil)

	var coin message
	h.call("POST", games, ana.Token, map[string]any{"kind": "moeda"}, 200, &coin)
	if coin.Game.Result != "cara" && coin.Game.Result != "coroa" {
		t.Fatalf("moeda deu %q", coin.Game.Result)
	}

	var draw message
	h.call("POST", games, ana.Token, map[string]any{"kind": "sorteio", "pool": []string{"ana", " beto ", "ana"}}, 200, &draw)
	if len(draw.Game.Pool) != 2 || !slices.Contains(draw.Game.Pool, draw.Game.Result) {
		t.Fatalf("sorteio errado: %+v", draw.Game)
	}
	h.call("POST", games, ana.Token, map[string]any{"kind": "sorteio", "pool": []string{"ana", "ana"}}, 400, nil)

	h.call("POST", games, ana.Token, map[string]any{"kind": "jokenpo", "opponent": "ana"}, 400, nil)
	var duel message
	h.call("POST", games, ana.Token, map[string]any{"kind": "jokenpo", "opponent": "beto"}, 200, &duel)
	play := "/api/messages/" + itoa(duel.ID) + "/play"
	seen := func() *game {
		var msgs []message
		h.call("GET", "/api/channels/"+itoa(chans[0].ID)+"/messages", caio.Token, nil, 200, &msgs)
		for _, m := range msgs {
			if m.ID == duel.ID {
				return m.Game
			}
		}
		t.Fatal("desafio sumiu")
		return nil
	}

	h.call("POST", play, ana.Token, map[string]string{"choice": "pedra"}, 204, nil)
	if g := seen(); g.Picks != nil || !slices.Equal(g.Played, []string{"ana"}) || g.Result != "" {
		t.Fatalf("jogada da ana vazou antes da hora: %+v", g)
	}
	h.call("POST", play, ana.Token, map[string]string{"choice": "papel"}, 409, nil)
	h.call("POST", play, caio.Token, map[string]string{"choice": "papel"}, 403, nil)
	h.call("POST", play, beto.Token, map[string]string{"choice": "lagarto"}, 400, nil)
	h.call("POST", play, beto.Token, map[string]string{"choice": "tesoura"}, 204, nil)
	if g := seen(); g.Picks["ana"] != "pedra" || g.Picks["beto"] != "tesoura" || g.Result != "ana" {
		t.Fatalf("resultado errado: %+v", g)
	}
}

func TestContagemDoFim(t *testing.T) {
	h := newHarness(t)
	var cfg map[string]any
	h.call("GET", "/api/config", "", nil, 200, &cfg)
	if _, ok := cfg["shutdownAt"]; ok {
		t.Fatalf("fim sem data apareceu: %v", cfg)
	}
	h.s.shutdownAt = time.Date(2026, 12, 5, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600))
	h.call("GET", "/api/config", "", nil, 200, &cfg)
	if cfg["shutdownAt"] != "2026-12-05T00:00:00-03:00" {
		t.Fatalf("fim errado: %v", cfg)
	}
}

func TestFixadas(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana, beto, carla session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	for name, who := range map[string]*session{"beto": &beto, "carla": &carla} {
		var inv struct{ Code string }
		h.call("POST", "/api/servers/1/invites", ana.Token, nil, 200, &inv)
		h.call("POST", "/api/register", "", credentials{inv.Code, name, "senha-forte"}, 200, who)
	}
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)
	geral := "/api/channels/" + itoa(chans[0].ID)
	var m message
	h.call("POST", geral+"/messages", beto.Token, map[string]any{"body": "regras do grupo"}, 200, &m)
	pin := "/api/messages/" + itoa(m.ID) + "/pin"

	// Nem outro membro nem quem está fora da conversa fixa.
	h.call("POST", pin, carla.Token, map[string]bool{"pinned": true}, 403, nil)
	var d dm
	h.call("POST", "/api/dms", ana.Token, map[string]string{"user": "beto"}, 200, &d)
	var segredo message
	h.call("POST", "/api/channels/"+itoa(d.Channel)+"/messages", ana.Token, map[string]any{"body": "segredo"}, 200, &segredo)
	h.call("POST", "/api/messages/"+itoa(segredo.ID)+"/pin", carla.Token, map[string]bool{"pinned": true}, 404, nil)
	h.call("GET", "/api/channels/"+itoa(d.Channel)+"/pins", carla.Token, nil, 404, nil)
	// Em conversa direta qualquer um dos dois fixa, mesmo a mensagem do outro.
	h.call("POST", "/api/messages/"+itoa(segredo.ID)+"/pin", beto.Token, map[string]bool{"pinned": true}, 204, nil)

	h.call("POST", pin, beto.Token, map[string]bool{"pinned": true}, 204, nil)
	var pins []message
	h.call("GET", geral+"/pins", carla.Token, nil, 200, &pins)
	if len(pins) != 1 || pins[0].Body != "regras do grupo" || pins[0].Author != "beto" || pins[0].PinnedAt == 0 {
		t.Fatalf("lista de fixadas errada: %+v", pins)
	}
	var msgs []message
	h.call("GET", geral+"/messages", carla.Token, nil, 200, &msgs)
	if msgs[0].PinnedAt == 0 {
		t.Fatalf("mensagem fixada sem pinnedAt: %+v", msgs[0])
	}

	// A dona do grupo desafixa mensagem dos outros.
	h.call("POST", pin, ana.Token, map[string]bool{"pinned": false}, 204, nil)
	h.call("GET", geral+"/pins", carla.Token, nil, 200, &pins)
	if len(pins) != 0 {
		t.Fatalf("desafixar não tirou da lista: %+v", pins)
	}

	for i := range maxPins {
		var n message
		h.call("POST", geral+"/messages", ana.Token, map[string]any{"body": "fixa " + itoa(int64(i))}, 200, &n)
		h.call("POST", "/api/messages/"+itoa(n.ID)+"/pin", ana.Token, map[string]bool{"pinned": true}, 204, nil)
	}
	h.call("POST", pin, beto.Token, map[string]bool{"pinned": true}, 409, nil)
	// Fixar de novo uma que já está fixada não conta como nova.
	h.call("GET", geral+"/pins", ana.Token, nil, 200, &pins)
	h.call("POST", "/api/messages/"+itoa(pins[0].ID)+"/pin", ana.Token, map[string]bool{"pinned": true}, 204, nil)
	h.call("GET", "/api/channels/"+itoa(d.Channel)+"/pins", ana.Token, nil, 200, &pins)
	if len(pins) != 1 {
		t.Fatalf("o limite é por canal: %+v", pins)
	}
}

func TestEmojis(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana, beto, caio session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	var inv struct{ Code string }
	h.call("POST", "/api/servers/1/invites", ana.Token, nil, 200, &inv)
	h.call("POST", "/api/register", "", credentials{inv.Code, "beto", "senha-forte"}, 200, &beto)
	var g guild
	h.call("POST", "/api/servers", ana.Token, guild{Name: "Jogos"}, 200, &g)
	h.call("POST", "/api/servers/"+itoa(g.ID)+"/invites", ana.Token, nil, 200, &inv)
	h.call("POST", "/api/register", "", credentials{inv.Code, "caio", "senha-forte"}, 200, &caio)

	var up struct{ ID string }
	json.Unmarshal(h.raw("POST", "/api/media", beto.Token, []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), 200), &up)
	for _, name := range []string{"a", "Kekw", "com espaço", "ç", strings.Repeat("x", 33)} {
		h.call("POST", "/api/servers/1/emojis", beto.Token, emoji{Name: name, Media: up.ID}, 400, nil)
	}
	h.call("POST", "/api/servers/1/emojis", beto.Token, emoji{Name: "kekw", Media: "NAOEXISTE"}, 400, nil)
	var kekw emoji
	h.call("POST", "/api/servers/1/emojis", beto.Token, emoji{Name: "kekw", Media: up.ID}, 200, &kekw)
	h.call("POST", "/api/servers/1/emojis", ana.Token, emoji{Name: "kekw", Media: up.ID}, 409, nil)
	// caio não está no grupo 1: não vê, não sobe, não apaga.
	h.call("GET", "/api/servers/1/emojis", caio.Token, nil, 404, nil)
	h.call("POST", "/api/servers/1/emojis", caio.Token, emoji{Name: "caio", Media: up.ID}, 404, nil)
	h.call("DELETE", "/api/emojis/"+itoa(kekw.ID), caio.Token, nil, 404, nil)

	var list []emoji
	h.call("GET", "/api/servers/1/emojis", ana.Token, nil, 200, &list)
	if len(list) != 1 || list[0].Name != "kekw" || list[0].Media != up.ID || list[0].Owner != "beto" {
		t.Fatalf("lista de emojis errada: %+v", list)
	}

	// O mesmo nome vale em outro grupo.
	h.call("POST", "/api/servers/"+itoa(g.ID)+"/emojis", caio.Token, emoji{Name: "kekw", Media: up.ID}, 200, nil)

	for i := len(list); i < maxEmojis; i++ {
		h.call("POST", "/api/servers/1/emojis", ana.Token, emoji{Name: "e" + strconv.Itoa(i), Media: up.ID}, 200, nil)
	}
	h.call("POST", "/api/servers/1/emojis", ana.Token, emoji{Name: "sobra", Media: up.ID}, 400, nil)

	// Reação com :nome: cabe no limite.
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)
	var m message
	h.call("POST", "/api/channels/"+itoa(chans[0].ID)+"/messages", ana.Token, map[string]string{"body": "oi"}, 200, &m)
	h.call("POST", "/api/messages/"+itoa(m.ID)+"/reactions", beto.Token, map[string]string{"emoji": ":" + strings.Repeat("x", 32) + ":"}, 204, nil)

	// beto apaga o que subiu; o emoji da ana só a dona do grupo apaga.
	h.call("GET", "/api/servers/1/emojis", ana.Token, nil, 200, &list)
	var deAna emoji
	for _, e := range list {
		if e.Owner == "ana" {
			deAna = e
		}
	}
	h.call("DELETE", "/api/emojis/"+itoa(deAna.ID), beto.Token, nil, 403, nil)
	h.call("DELETE", "/api/emojis/"+itoa(kekw.ID), beto.Token, nil, 204, nil)

	// Apagar o grupo leva os emojis junto.
	h.call("DELETE", "/api/servers/"+itoa(g.ID), ana.Token, nil, 204, nil)
}

func TestJogoDeDesenhar(t *testing.T) {
	h := newHarness(t)
	invite, _ := h.s.bootstrapInvite()
	var ana, beto, caio session
	h.call("POST", "/api/register", "", credentials{invite, "ana", "senha-forte"}, 200, &ana)
	for _, s := range []*session{&beto, &caio} {
		var inv struct{ Code string }
		h.call("POST", "/api/servers/1/invites", ana.Token, nil, 200, &inv)
		h.call("POST", "/api/register", "", credentials{inv.Code, map[*session]string{&beto: "beto", &caio: "caio"}[s], "senha-forte"}, 200, s)
	}
	var chans []channel
	h.call("GET", "/api/servers/1/channels", ana.Token, nil, 200, &chans)
	geral := chans[0].ID

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dial := func(token string) *websocket.Conn {
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(h.ts.URL, "http")+"/ws?token="+token, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		return conn
	}
	a, b, c := dial(ana.Token), dial(beto.Token), dial(caio.Token)
	act := func(conn *websocket.Conn, d map[string]any) {
		wsjson.Write(ctx, conn, map[string]any{"type": "draw", "channel": geral, "draw": d})
	}
	type event struct {
		Type    string
		Game    drawGame
		Word    string
		User    string
		Text    string
		Hit     bool
		Strokes []stroke
		raw     string
	}
	// next lê até chegar um evento do tipo pedido e devolve também o que veio antes.
	next := func(conn *websocket.Conn, kind string, until func(event) bool) (event, []event) {
		var seen []event
		for {
			var raw json.RawMessage
			if err := wsjson.Read(ctx, conn, &raw); err != nil {
				t.Fatalf("esperando %s: %v", kind, err)
			}
			var ev event
			json.Unmarshal(raw, &ev)
			ev.raw = string(raw)
			seen = append(seen, ev)
			if ev.Type == kind && (until == nil || until(ev)) {
				return ev, seen
			}
		}
	}

	act(a, map[string]any{"action": "start"})
	next(b, "draw", nil)
	act(b, map[string]any{"action": "start"})
	if ev, _ := next(b, "draw.error", nil); ev.raw == "" {
		t.Fatal("segundo jogo no mesmo canal passou")
	}
	// Um de cada vez: a ordem de entrada é a ordem de quem desenha.
	act(b, map[string]any{"action": "join"})
	next(a, "draw", func(ev event) bool { return len(ev.Game.Players) == 2 })
	act(c, map[string]any{"action": "join"})
	next(a, "draw", func(ev event) bool { return len(ev.Game.Players) == 3 })
	act(a, map[string]any{"action": "go"})

	mine, _ := next(a, "draw", func(ev event) bool { return ev.Game.Turn == 1 })
	word := mine.Word
	if mine.Game.Drawer != "ana" || word == "" || mine.Game.Turns != 9 {
		t.Fatalf("rodada 1 errada: %+v", mine)
	}
	theirs, _ := next(b, "draw", func(ev event) bool { return ev.Game.Turn == 1 })
	if theirs.Word != "" || strings.Contains(theirs.raw, word) || utf8.RuneCountInString(theirs.Game.Hint) != utf8.RuneCountInString(word) {
		t.Fatalf("palavra vazou para quem chuta: %s", theirs.raw)
	}

	act(a, map[string]any{"action": "stroke", "strokes": []stroke{{C: "#ff0000", W: 0.01, P: []float64{0.1, 0.2, 0.3, 0.4}}, {C: "red", W: 0.01, P: []float64{0, 0}}}})
	if ev, _ := next(b, "draw.stroke", nil); len(ev.Strokes) != 1 || ev.Strokes[0].P[3] != 0.4 {
		t.Fatalf("traço errado: %s", ev.raw)
	}
	act(b, map[string]any{"action": "stroke", "strokes": []stroke{{C: "#000000", W: 0.01, P: []float64{0.5, 0.5}}}})

	// Chute errado aparece para todos; o certo, escrito de outro jeito, só vira "acertou".
	act(b, map[string]any{"action": "guess", "text": "xilofone"})
	// Chute com a palavra dentro não vai para ninguém; só quem chutou fica sabendo.
	act(b, map[string]any{"action": "guess", "text": "é o " + word + "!"})
	if ev, _ := next(b, "draw.error", nil); !strings.Contains(ev.raw, "Quase") {
		t.Fatalf("chute com a palavra dentro: %s", ev.raw)
	}
	act(b, map[string]any{"action": "guess", "text": "  " + strings.ToUpper(plain(word)) + " "})
	hit, before := next(c, "draw.guess", func(ev event) bool { return ev.Hit })
	if hit.User != "beto" {
		t.Fatalf("acerto errado: %s", hit.raw)
	}
	for _, ev := range before {
		if strings.Contains(ev.raw, word) || strings.Contains(ev.raw, plain(word)) {
			t.Fatalf("palavra vazou para o caio: %s", ev.raw)
		}
		if ev.Type == "draw.stroke" && ev.Strokes[0].P[0] == 0.5 {
			t.Fatalf("traço de quem não desenha passou: %s", ev.raw)
		}
	}
	if before[len(before)-2].Text != "xilofone" {
		t.Fatalf("chute errado sumiu: %+v", before)
	}
	score, _ := next(c, "draw", nil)
	if strings.Contains(score.raw, word) || score.Game.Scores["beto"] <= score.Game.Scores["ana"] || score.Game.Scores["ana"] != 10 {
		t.Fatalf("placar errado: %s", score.raw)
	}

	// Com todo mundo acertando a rodada acaba e o beto desenha.
	act(a, map[string]any{"action": "guess", "text": word})
	if ev, _ := next(a, "draw.error", nil); !strings.Contains(ev.raw, "desenha") {
		t.Fatalf("quem desenha chutou: %s", ev.raw)
	}
	act(c, map[string]any{"action": "guess", "text": word})
	round2, _ := next(c, "draw", func(ev event) bool { return ev.Game.Turn == 2 })
	if round2.Game.Drawer != "beto" || round2.Game.Last != word || len(round2.Game.Guessed) != 0 {
		t.Fatalf("rodada 2 errada: %s", round2.raw)
	}
}
