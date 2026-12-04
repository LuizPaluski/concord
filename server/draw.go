package main

import (
	"errors"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	drawRound = 80 * time.Second
	drawIdle  = 2 * time.Minute
	drawLaps  = 3
	// Teto de pontos guardados por rodada, para quem abre o canal no meio ver o desenho.
	drawMaxPoints = 50000
)

var drawWords = []string{
	"abacaxi", "abelha", "aranha", "árvore", "avião", "baleia", "balão", "banana", "barco", "bicicleta",
	"boneco de neve", "bola", "borboleta", "cachorro", "cadeira", "café", "caracol", "carro", "casa", "castelo",
	"cavalo", "chapéu", "chave", "chuva", "cobra", "coelho", "coração", "copo", "coroa", "elefante",
	"escada", "espada", "estrela", "faca", "flor", "foguete", "fogueira", "garfo", "gato", "girafa",
	"guarda-chuva", "guitarra", "helicóptero", "igreja", "ilha", "jacaré", "janela", "lápis", "leão", "livro",
	"lua", "maçã", "martelo", "melancia", "mesa", "montanha", "nuvem", "óculos", "ovo", "palhaço",
	"pássaro", "peixe", "pizza", "polvo", "ponte", "porco", "praia", "relógio", "robô", "sapato",
	"sol", "sorvete", "tartaruga", "telefone", "tesoura", "tubarão", "uva", "vaca", "vela", "violão",
}

var drawColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// stroke é um pedaço de traço: cor, espessura e pontos x,y em sequência, tudo de 0 a 1
// para valer em qualquer tamanho de tela.
type stroke struct {
	C string    `json:"c"`
	W float64   `json:"w"`
	P []float64 `json:"p"`
}

type drawAction struct {
	Action  string   `json:"action"` // start, join, go, stroke, clear, guess ou sync
	Strokes []stroke `json:"strokes"`
	Text    string   `json:"text"`
}

// drawGame é o jogo de desenhar de um canal de texto, só na memória. Turn 0 é a espera
// por jogadores; depois cada um desenha uma vez por volta, na ordem em que entrou.
type drawGame struct {
	Channel int64          `json:"channel"`
	Players []string       `json:"players"`
	Scores  map[string]int `json:"scores"`
	Turn    int            `json:"turn"`
	Turns   int            `json:"turns"`
	Drawer  string         `json:"drawer"`
	Hint    string         `json:"hint"`
	Left    int            `json:"left"`
	Guessed []string       `json:"guessed"`
	Last    string         `json:"last"`
	Over    bool           `json:"over"`

	audience []int64
	ids      map[string]int64
	word     string
	ends     time.Time
	active   time.Time
	strokes  []stroke
	points   int
	used     map[string]bool
	round    *time.Timer
	idle     *time.Timer
}

var (
	errDrawRunning = errors.New("Já tem um jogo de desenho neste canal.")
	errDrawNone    = errors.New("Não tem jogo de desenho neste canal.")
	errDrawStarted = errors.New("O jogo já começou; espere o próximo.")
	errDrawFew     = errors.New("Precisa de pelo menos duas pessoas no jogo.")
	errDrawOutside = errors.New("Entre no jogo para chutar.")
	errDrawOwn     = errors.New("Quem desenha não chuta.")
	errDrawNear    = errors.New("Quase! Esse chute entrega a palavra.")
)

var unaccent = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i",
	"ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c",
)

// plain deixa o palpite comparável: sem acento, sem caixa e sem espaço sobrando.
func plain(s string) string {
	return unaccent.Replace(strings.Join(strings.Fields(strings.ToLower(s)), " "))
}

func hint(word string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return '_'
		}
		return r
	}, word)
}

func (s *server) drawAction(c *client, channelID int64, a drawAction) {
	h := s.hub
	var err error
	switch a.Action {
	case "start", "join", "sync":
		// Essas passam pelo banco: precisam saber se a pessoa vê o canal e quem recebe os eventos.
		ch, _, aerr := s.channelAccess(c.user, strconv.FormatInt(channelID, 10))
		if aerr != nil || ch.Kind != "text" {
			return
		}
		ids, aerr := s.audience(ch)
		if aerr != nil {
			return
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		switch a.Action {
		case "start":
			err = h.startDrawLocked(c, channelID, ids)
		case "join":
			err = h.joinDrawLocked(c, channelID, ids)
		case "sync":
			if g := h.draws[channelID]; g != nil {
				h.sendLocked([]int64{c.user.ID}, g.event(c.user.Name, true))
			}
		}
	default:
		h.mu.Lock()
		defer h.mu.Unlock()
		// Só quem entrou mexe: senão qualquer um seguraria vivo o jogo de outro canal.
		g := h.draws[channelID]
		if g == nil || !slices.Contains(g.Players, c.user.Name) {
			return
		}
		g.active = time.Now()
		switch a.Action {
		case "go":
			err = h.goDrawLocked(g, c.user.Name)
		case "stroke":
			h.strokeLocked(g, c.user.Name, a.Strokes)
		case "clear":
			if g.Turn > 0 && g.Drawer == c.user.Name {
				g.strokes, g.points = nil, 0
				h.sendLocked(g.others(), map[string]any{"type": "draw.clear", "channel": g.Channel})
			}
		case "guess":
			err = h.guessLocked(g, c.user.Name, a.Text)
		}
	}
	if err != nil {
		h.sendLocked([]int64{c.user.ID}, map[string]any{"type": "draw.error", "error": err.Error()})
	}
}

func (h *hub) startDrawLocked(c *client, channel int64, ids []int64) error {
	if h.draws[channel] != nil {
		return errDrawRunning
	}
	g := &drawGame{
		Channel: channel, Players: []string{c.user.Name}, Scores: map[string]int{c.user.Name: 0},
		audience: ids, ids: map[string]int64{c.user.Name: c.user.ID}, active: time.Now(), used: map[string]bool{},
	}
	h.draws[channel] = g
	g.idle = time.AfterFunc(drawIdle, func() { h.idleDraw(g) })
	h.sendDrawLocked(g)
	return nil
}

func (h *hub) joinDrawLocked(c *client, channel int64, ids []int64) error {
	g := h.draws[channel]
	switch {
	case g == nil:
		return errDrawNone
	case g.Turn > 0:
		return errDrawStarted
	case slices.Contains(g.Players, c.user.Name):
		return nil
	}
	g.Players = append(g.Players, c.user.Name)
	g.Scores[c.user.Name] = 0
	g.ids[c.user.Name] = c.user.ID
	g.audience, g.active = ids, time.Now()
	h.sendDrawLocked(g)
	return nil
}

func (h *hub) goDrawLocked(g *drawGame, name string) error {
	switch {
	case g.Turn > 0:
		return nil
	case !slices.Contains(g.Players, name):
		return errDrawOutside
	case len(g.Players) < 2:
		return errDrawFew
	}
	h.nextTurnLocked(g)
	return nil
}

func (h *hub) strokeLocked(g *drawGame, name string, strokes []stroke) {
	if g.Turn == 0 || g.Drawer != name {
		return
	}
	valid := strokes[:0]
	for _, st := range strokes {
		if !drawColor.MatchString(st.C) || st.W <= 0 || st.W > 0.1 || len(st.P) < 2 || len(st.P)%2 != 0 ||
			slices.ContainsFunc(st.P, func(v float64) bool { return !(v >= 0 && v <= 1) }) {
			continue
		}
		valid = append(valid, st)
	}
	n := 0
	for _, st := range valid {
		n += len(st.P) / 2
	}
	if len(valid) == 0 || g.points+n > drawMaxPoints {
		return
	}
	g.points += n
	g.strokes = append(g.strokes, valid...)
	h.sendLocked(g.others(), map[string]any{"type": "draw.stroke", "channel": g.Channel, "strokes": valid})
}

// guessLocked confere o palpite. O certo nunca é repassado: os outros só ficam
// sabendo que a pessoa acertou. Quem acerta antes ganha mais.
func (h *hub) guessLocked(g *drawGame, name, text string) error {
	text = strings.TrimSpace(text)
	switch {
	case g.Turn == 0 || text == "" || slices.Contains(g.Guessed, name):
		return nil
	case !slices.Contains(g.Players, name):
		return errDrawOutside
	case name == g.Drawer:
		return errDrawOwn
	}
	if guess, word := plain(text), plain(g.word); guess != word {
		// Um chute com a palavra dentro ("o gato") entregaria a resposta para todos.
		if strings.Contains(guess, word) {
			return errDrawNear
		}
		if r := []rune(text); len(r) > 60 {
			text = string(r[:60])
		}
		h.sendLocked(g.audience, map[string]any{"type": "draw.guess", "channel": g.Channel, "user": name, "text": text})
		return nil
	}
	g.Guessed = append(g.Guessed, name)
	g.Scores[name] += 20 + int(time.Until(g.ends).Seconds())
	g.Scores[g.Drawer] += 10
	h.sendLocked(g.audience, map[string]any{"type": "draw.guess", "channel": g.Channel, "user": name, "hit": true})
	if len(g.Guessed) == len(g.Players)-1 {
		h.nextTurnLocked(g)
		return nil
	}
	h.sendDrawLocked(g)
	return nil
}

func (h *hub) nextTurnLocked(g *drawGame) {
	if g.Turn > 0 {
		g.Last = g.word
	}
	g.Turn++
	if g.Turn > drawLaps*len(g.Players) {
		h.endDrawLocked(g)
		return
	}
	if len(g.used) == len(drawWords) {
		clear(g.used)
	}
	for g.word = drawWords[rand.IntN(len(drawWords))]; g.used[g.word]; g.word = drawWords[rand.IntN(len(drawWords))] {
	}
	g.used[g.word] = true
	g.Drawer = g.Players[(g.Turn-1)%len(g.Players)]
	g.Guessed, g.strokes, g.points = []string{}, nil, 0
	g.ends = time.Now().Add(drawRound)
	turn := g.Turn
	if g.round != nil {
		g.round.Stop()
	}
	g.round = time.AfterFunc(drawRound, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.draws[g.Channel] == g && g.Turn == turn {
			h.nextTurnLocked(g)
		}
	})
	h.sendDrawLocked(g)
}

func (h *hub) endDrawLocked(g *drawGame) {
	if g.word != "" {
		g.Last = g.word
	}
	g.Over, g.Drawer, g.word = true, "", ""
	if g.round != nil {
		g.round.Stop()
	}
	g.idle.Stop()
	delete(h.draws, g.Channel)
	h.sendDrawLocked(g)
}

// idleDraw encerra o jogo parado; se alguém mexeu nesse meio tempo, volta a esperar o que falta.
func (h *hub) idleDraw(g *drawGame) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.draws[g.Channel] != g {
		return
	}
	if left := drawIdle - time.Since(g.active); left > 0 {
		g.idle.Reset(left)
		return
	}
	h.endDrawLocked(g)
}

// sendDrawLocked manda o estado para o canal; a palavra vai só para quem desenha.
func (h *hub) sendDrawLocked(g *drawGame) {
	h.sendLocked(g.others(), g.event("", false))
	if g.Drawer != "" {
		h.sendLocked([]int64{g.ids[g.Drawer]}, g.event(g.Drawer, false))
	}
}

func (g *drawGame) event(name string, withStrokes bool) map[string]any {
	g.Turns = drawLaps * len(g.Players)
	g.Hint, g.Left = "", 0
	if g.Turn > 0 && !g.Over {
		g.Hint = hint(g.word)
		g.Left = max(0, int(time.Until(g.ends).Seconds()+0.5))
	}
	ev := map[string]any{"type": "draw", "channel": g.Channel, "game": *g}
	if name != "" && name == g.Drawer {
		ev["word"] = g.word
	}
	if withStrokes {
		ev["strokes"] = append([]stroke{}, g.strokes...)
	}
	return ev
}

// others é quem vê o canal, menos quem desenha (que já tem o próprio traço na tela).
func (g *drawGame) others() []int64 {
	return slices.DeleteFunc(slices.Clone(g.audience), func(id int64) bool { return g.Drawer != "" && id == g.ids[g.Drawer] })
}
