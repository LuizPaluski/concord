package main

import (
	"encoding/json"
	"slices"
	"sort"
	"sync"
	"time"
)

type client struct {
	user      user
	voice     voiceState
	status    status
	send      chan []byte
	lastSound time.Time
}

// status é o que a pessoa mostra para os outros: disponibilidade, frase e jogo aberto.
type status struct {
	State string `json:"status"` // online, idle, dnd ou invisible
	Text  string `json:"text"`
	Game  string `json:"game"`
}

// voiceState é o que o cliente conta de si na call; Channel 0 é fora de call.
type voiceState struct {
	Channel  int64 `json:"channel"`
	Muted    bool  `json:"muted"`
	Deafened bool  `json:"deafened"`
	Sharing  bool  `json:"sharing"`
}

type hub struct {
	mu      sync.Mutex
	clients map[*client]struct{}
	jams    map[int64]jam // música do Spotify compartilhada em cada canal de voz
	watches map[int64]jam // vídeo do YouTube assistido junto em cada canal de voz
}

// jam é o que o anfitrião está tocando; o estado vai e volta como o cliente mandou.
type jam struct {
	Host  string          `json:"host"`
	State json.RawMessage `json:"state"`
}

type presence struct {
	Name     string `json:"name"`
	Voice    int64  `json:"voice"`
	Muted    bool   `json:"muted"`
	Deafened bool   `json:"deafened"`
	Sharing  bool   `json:"sharing"`
	status
}

func newHub() *hub {
	return &hub{clients: map[*client]struct{}{}, jams: map[int64]jam{}, watches: map[int64]jam{}}
}

func (h *hub) add(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = struct{}{}
	h.broadcastPresenceLocked()
}

func (h *hub) remove(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.endJamLocked(c, c.voice.Channel)
	channel := c.voice.Channel
	if h.dropLocked(c) {
		h.endWatchIfEmptyLocked(channel)
		h.broadcastPresenceLocked()
	}
}

func (h *hub) setVoice(c *client, state voiceState) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; !ok {
		return
	}
	if state.Channel == 0 {
		state = voiceState{}
	}
	old := c.voice.Channel
	c.voice = state
	if old != state.Channel {
		h.endJamLocked(c, old)
		h.endWatchIfEmptyLocked(old)
		if j, ok := h.jams[state.Channel]; ok {
			h.sendLocked([]int64{c.user.ID}, map[string]any{"type": "spotify", "jam": j})
		}
		if wt, ok := h.watches[state.Channel]; ok {
			h.sendLocked([]int64{c.user.ID}, map[string]any{"type": "watch", "watch": wt})
		}
	}
	h.broadcastPresenceLocked()
}

func (h *hub) setStatus(c *client, st status) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; !ok {
		return
	}
	c.status = st
	h.broadcastPresenceLocked()
}

// shareJam guarda e repassa a música de quem está compartilhando; estado vazio encerra.
func (h *hub) shareJam(c *client, state json.RawMessage) {
	h.mu.Lock()
	defer h.mu.Unlock()
	channel := c.voice.Channel
	if channel == 0 {
		return
	}
	if len(state) == 0 || string(state) == "null" {
		h.endJamLocked(c, channel)
		return
	}
	// Uma música por call: quem chegou primeiro segue como anfitrião.
	if j, ok := h.jams[channel]; ok && j.Host != c.user.Name {
		return
	}
	j := jam{c.user.Name, state}
	h.jams[channel] = j
	h.sendVoiceLocked(channel, map[string]any{"type": "spotify", "jam": j})
}

// shareWatch troca o vídeo assistido junto. Qualquer um da call controla; vazio encerra.
func (h *hub) shareWatch(c *client, state json.RawMessage) {
	h.mu.Lock()
	defer h.mu.Unlock()
	channel := c.voice.Channel
	if channel == 0 {
		return
	}
	if len(state) == 0 || string(state) == "null" {
		delete(h.watches, channel)
		h.sendVoiceLocked(channel, map[string]any{"type": "watch", "watch": nil})
		return
	}
	wt := jam{c.user.Name, state}
	h.watches[channel] = wt
	h.sendVoiceLocked(channel, map[string]any{"type": "watch", "watch": wt})
}

func (h *hub) endWatchIfEmptyLocked(channel int64) {
	if _, ok := h.watches[channel]; !ok {
		return
	}
	for c := range h.clients {
		if c.voice.Channel == channel {
			return
		}
	}
	delete(h.watches, channel)
}

func (h *hub) endJamLocked(c *client, channel int64) {
	if j, ok := h.jams[channel]; ok && j.Host == c.user.Name {
		delete(h.jams, channel)
		h.sendVoiceLocked(channel, map[string]any{"type": "spotify", "jam": nil})
	}
}

// soundAllowed segura o soundboard em um som por intervalo por pessoa.
func (h *hub) soundAllowed(c *client, every time.Duration) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if time.Since(c.lastSound) < every {
		return false
	}
	c.lastSound = time.Now()
	return true
}

func (h *hub) voiceOf(c *client) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return c.voice.Channel
}

// sendVoice entrega para quem está no canal de voz.
func (h *hub) sendVoice(channel int64, event any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sendVoiceLocked(channel, event)
}

func (h *hub) sendVoiceLocked(channel int64, event any) {
	var users []int64
	for c := range h.clients {
		if c.voice.Channel == channel {
			users = append(users, c.user.ID)
		}
	}
	if users != nil {
		h.sendLocked(users, event)
	}
}

func (h *hub) broadcast(event any) {
	h.sendTo(nil, event)
}

// sendTo entrega só para os usuários listados; nil entrega para todos.
func (h *hub) sendTo(users []int64, event any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sendLocked(users, event)
}

func (h *hub) broadcastLocked(event any) {
	h.sendLocked(nil, event)
}

func (h *hub) sendLocked(users []int64, event any) {
	b, _ := json.Marshal(event)
	dropped := false
	for c := range h.clients {
		if users != nil && !slices.Contains(users, c.user.ID) {
			continue
		}
		select {
		case c.send <- b:
		default:
			// Cliente que não esvazia o buffer é derrubado; ele reconecta e recarrega.
			dropped = h.dropLocked(c) || dropped
		}
	}
	if dropped {
		h.broadcastPresenceLocked()
	}
}

func (h *hub) dropLocked(c *client) bool {
	if _, ok := h.clients[c]; !ok {
		return false
	}
	delete(h.clients, c)
	close(c.send)
	return true
}

func (h *hub) broadcastPresenceLocked() {
	// Com o app aberto em dois lugares, vale a conexão que está em call.
	byName := map[string]*client{}
	for c := range h.clients {
		if prev := byName[c.user.Name]; prev == nil || (c.voice.Channel != 0 && prev.voice.Channel == 0) {
			byName[c.user.Name] = c
		}
	}
	users := make([]presence, 0, len(byName))
	for name, c := range byName {
		st := c.status
		if st.State == "invisible" {
			// Invisível some da lista, a não ser dentro de uma call, onde todo mundo já a ouve.
			if c.voice.Channel == 0 {
				continue
			}
			st = status{State: "online"}
		}
		if st.State == "" {
			st.State = "online"
		}
		v := c.voice
		users = append(users, presence{name, v.Channel, v.Muted, v.Deafened, v.Sharing, st})
	}
	sort.Slice(users, func(i, j int) bool { return users[i].Name < users[j].Name })
	h.broadcastLocked(map[string]any{"type": "presence", "users": users})
}
