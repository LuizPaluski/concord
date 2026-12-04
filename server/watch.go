package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"time"
)

type video struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Author string `json:"author"`
	By     string `json:"by"`
}

// watch é o YouTube assistido junto numa call: o que toca agora e a fila.
// Host é quem mexeu por último; o app dele manda a posição de tempos em tempos.
// Audio vale a sessão inteira: quem abriu a fila como música decide para todos.
type watch struct {
	Current  video   `json:"current"`
	Queue    []video `json:"queue"`
	Playing  bool    `json:"playing"`
	Position float64 `json:"position"`
	Host     string  `json:"host"`
	Audio    bool    `json:"audio"`
	played   map[string]bool
}

type watchAction struct {
	Action   string  `json:"action"`
	Video    string  `json:"video"`
	Playing  bool    `json:"playing"`
	Position float64 `json:"position"`
	Audio    bool    `json:"audio"`
}

const maxQueue = 50

var (
	videoIDRe         = regexp.MustCompile(`^[\w-]{11}$`)
	errVideoBlocked   = errors.New("Esse vídeo não pode ser assistido aqui: é privado, foi removido ou o dono bloqueou a reprodução fora do YouTube.")
	errVideoTwice     = errors.New("Esse vídeo já tocou nessa sessão.")
	errVideoQueued    = errors.New("Esse vídeo já está na fila.")
	errVideoPlaying   = errors.New("Esse vídeo já está tocando.")
	errQueueFull      = errors.New("A fila está cheia.")
	errYouTubeOffline = errors.New("YouTube fora do ar")
)

// oembed busca título e canal no YouTube. O mesmo endpoint recusa vídeo privado,
// removido ou com incorporação bloqueada, que travaria o player de todo mundo.
func oembed(id string) (video, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	link := "https://www.youtube.com/oembed?format=json&url=" + url.QueryEscape("https://www.youtube.com/watch?v="+id)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return video{}, errYouTubeOffline
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return video{}, errVideoBlocked
	}
	var v struct {
		Title  string `json:"title"`
		Author string `json:"author_name"`
	}
	json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&v)
	return video{ID: id, Title: v.Title, Author: v.Author}, nil
}

func (s *server) watchAction(c *client, a watchAction) {
	if a.Action != "add" {
		s.hub.updateWatch(c, a)
		return
	}
	if !videoIDRe.MatchString(a.Video) {
		return
	}
	// Recusa repetido antes de ir ao YouTube; a checagem vale de novo na hora de pôr na fila.
	if err := s.hub.canQueue(c, a.Video); err != nil {
		s.hub.sendTo([]int64{c.user.ID}, map[string]any{"type": "watch.error", "error": err.Error()})
		return
	}
	v, err := s.yt(a.Video)
	if errors.Is(err, errYouTubeOffline) {
		// Sem título, mas toca: o player do próprio YouTube diz se o vídeo existe.
		v, err = video{ID: a.Video}, nil
	}
	if err == nil {
		v.By = c.user.Name
		err = s.hub.queueVideo(c, v, a.Audio)
	}
	if err != nil {
		s.hub.sendTo([]int64{c.user.ID}, map[string]any{"type": "watch.error", "error": err.Error()})
	}
}

func (h *hub) canQueue(c *client, id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.canQueueLocked(c.voice.Channel, id)
}

func (h *hub) canQueueLocked(channel int64, id string) error {
	w := h.watches[channel]
	switch {
	case channel == 0:
		return errors.New("Entre numa call para assistir junto.")
	case w == nil:
		return nil
	case w.Current.ID == id:
		return errVideoPlaying
	case slices.ContainsFunc(w.Queue, func(v video) bool { return v.ID == id }):
		return errVideoQueued
	case w.played[id]:
		return errVideoTwice
	case len(w.Queue) >= maxQueue:
		return errQueueFull
	}
	return nil
}

func (h *hub) queueVideo(c *client, v video, audio bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	channel := c.voice.Channel
	if err := h.canQueueLocked(channel, v.ID); err != nil {
		return err
	}
	w := h.watches[channel]
	if w == nil {
		h.watches[channel] = &watch{Current: v, Playing: true, Host: c.user.Name, Audio: audio, played: map[string]bool{v.ID: true}}
	} else {
		w.Queue = append(w.Queue, v)
	}
	h.sendWatchLocked(channel)
	return nil
}

// updateWatch trata tudo que não depende do YouTube. As ações citam o vídeo a que
// se referem, então dois apps avisando o fim do mesmo vídeo só pulam uma vez.
func (h *hub) updateWatch(c *client, a watchAction) {
	h.mu.Lock()
	defer h.mu.Unlock()
	channel := c.voice.Channel
	w := h.watches[channel]
	if w == nil {
		return
	}
	switch a.Action {
	case "state":
		if a.Video != w.Current.ID {
			return
		}
		w.Playing, w.Position, w.Host = a.Playing, a.Position, c.user.Name
	case "skip":
		if a.Video != w.Current.ID {
			return
		}
		if len(w.Queue) == 0 {
			delete(h.watches, channel)
			break
		}
		w.Current, w.Queue = w.Queue[0], w.Queue[1:]
		w.played[w.Current.ID] = true
		w.Playing, w.Position, w.Host = true, 0, c.user.Name
	case "remove":
		w.Queue = slices.DeleteFunc(w.Queue, func(v video) bool { return v.ID == a.Video })
	case "top":
		i := slices.IndexFunc(w.Queue, func(v video) bool { return v.ID == a.Video })
		if i <= 0 {
			return
		}
		v := w.Queue[i]
		w.Queue = slices.Insert(slices.Delete(w.Queue, i, i+1), 0, v)
	case "stop":
		delete(h.watches, channel)
	default:
		return
	}
	h.sendWatchLocked(channel)
}

func (h *hub) sendWatchLocked(channel int64) {
	var w any
	if wt, ok := h.watches[channel]; ok {
		w = wt
	}
	h.sendVoiceLocked(channel, map[string]any{"type": "watch", "watch": w})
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
