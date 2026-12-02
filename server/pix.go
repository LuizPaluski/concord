package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Alerta pago: quem não é dono do grupo paga um Pix pelo Mercado Pago, e o alarme só
// sai quando o Mercado Pago diz que o pagamento caiu. O estado do pagamento mora lá;
// aqui só se lembra quais pagamentos já viraram alerta.
const alertPrice = 5.0

type pix struct {
	token string // Access Token do Mercado Pago de quem hospeda; vazio esconde o alerta pago
	api   string
	mu    sync.Mutex
	// ponytail: em memória; reiniciar o servidor deixa um pagamento antigo alertar mais uma vez.
	used map[int64]bool
}

type mpPayment struct {
	ID                 int64  `json:"id"`
	Status             string `json:"status"`
	ExternalReference  string `json:"external_reference"`
	PointOfInteraction struct {
		TransactionData struct {
			QRCode       string `json:"qr_code"`
			QRCodeBase64 string `json:"qr_code_base64"`
		} `json:"transaction_data"`
	} `json:"point_of_interaction"`
}

func (p *pix) call(method, path string, body any) (mpPayment, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequestWithContext(ctx, method, p.api+path, &buf)
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	if method == http.MethodPost {
		req.Header.Set("X-Idempotency-Key", rand.Text())
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return mpPayment{}, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return mpPayment{}, fmt.Errorf("mercado pago respondeu %d: %s", res.StatusCode, raw)
	}
	var pay mpPayment
	return pay, json.Unmarshal(raw, &pay)
}

// createAlert gera o Pix de um alerta para alguém que divide um grupo com quem paga.
func (s *server) createAlert(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		To string `json:"to"`
	}
	if !decode(w, r, &in) {
		return
	}
	if s.pix.token == "" {
		http.NotFound(w, r)
		return
	}
	var to int64
	err := s.db.QueryRow(`SELECT t.id FROM users t
		JOIN members mt ON mt.user_id = t.id
		JOIN members mu ON mu.server_id = mt.server_id AND mu.user_id = ?
		WHERE t.name = ? AND t.id != ? LIMIT 1`, u.ID, in.To, u.ID).Scan(&to)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	pay, err := s.pix.call(http.MethodPost, "/v1/payments", map[string]any{
		"transaction_amount": alertPrice,
		"description":        "Alerta no Concord para " + in.To,
		"payment_method_id":  "pix",
		// O Mercado Pago exige um e-mail de pagador; o Pix não usa ele para nada.
		"payer":              map[string]string{"email": "pagador@example.com"},
		"external_reference": fmt.Sprintf("alerta:%d:%d", u.ID, to),
		"notification_url":   "https://" + r.Host + "/pix/webhook",
		"date_of_expiration": time.Now().Add(30 * time.Minute).Format("2006-01-02T15:04:05.000-07:00"),
	})
	if err != nil {
		fail(w, err)
		return
	}
	data := pay.PointOfInteraction.TransactionData
	writeJSON(w, map[string]any{"id": pay.ID, "code": data.QRCode, "image": data.QRCodeBase64})
}

// settle pergunta ao Mercado Pago como está o Pix e, na primeira vez que ele aparece
// pago, toca o alarme. Serve tanto para o app perguntando quanto para o aviso do
// Mercado Pago, então quem pagou e fechou o app recebe o alerta do mesmo jeito.
func (s *server) settle(id int64) (status string, from int64, err error) {
	pay, err := s.pix.call(http.MethodGet, "/v1/payments/"+strconv.FormatInt(id, 10), nil)
	if err != nil {
		return "", 0, err
	}
	var to int64
	if _, err := fmt.Sscanf(pay.ExternalReference, "alerta:%d:%d", &from, &to); err != nil {
		return "", 0, errNotAlert
	}
	if pay.Status != "approved" {
		return pay.Status, from, nil
	}
	s.pix.mu.Lock()
	first := !s.pix.used[pay.ID]
	s.pix.used[pay.ID] = true
	s.pix.mu.Unlock()
	if first {
		var name string
		if err := s.db.QueryRow(`SELECT name FROM users WHERE id = ?`, from).Scan(&name); err != nil {
			return "", 0, err
		}
		s.hub.sendTo([]int64{to}, map[string]any{"type": "alert", "from": name})
	}
	return pay.Status, from, nil
}

var errNotAlert = errors.New("pagamento não é de alerta")

func (s *server) checkAlert(w http.ResponseWriter, r *http.Request, u user) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || s.pix.token == "" {
		http.NotFound(w, r)
		return
	}
	// Consultar antes de conferir o dono não dá alerta a ninguém que não pagou: o
	// alarme sai em nome de quem pagou, para quem ele escolheu.
	status, from, err := s.settle(id)
	if errors.Is(err, errNotAlert) || (err == nil && from != u.ID) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]string{"status": status})
}

// pixWebhook recebe o aviso do Mercado Pago. Fica fora de /api para não cair no
// bloqueio de versão, que o Mercado Pago não tem como atender. O corpo não é confiável: só o id é
// usado, e o estado de verdade vem de perguntar ao Mercado Pago com o token.
func (s *server) pixWebhook(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.URL.Query().Get("data.id"), 10, 64)
	if err == nil && s.pix.token != "" {
		if _, _, err := s.settle(id); err != nil && !errors.Is(err, errNotAlert) {
			log.Printf("aviso do pix %d: %v", id, err)
		}
	}
	w.WriteHeader(http.StatusOK)
}

// giftAlerts dá um mês de alerta grátis para alguém. Só o dono do grupo original
// pode, que é quem hospeda o Concord. Presente em cima de presente soma.
func (s *server) giftAlerts(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		To string `json:"to"`
	}
	if !decode(w, r, &in) {
		return
	}
	var host bool
	if err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM servers WHERE id = 1 AND owner_id = ?)`, u.ID).Scan(&host); err != nil {
		fail(w, err)
		return
	}
	if !host {
		http.Error(w, "só quem hospeda o Concord dá alerta de presente", http.StatusForbidden)
		return
	}
	var to, until int64
	err := s.db.QueryRow(`UPDATE users SET alerts_until = max(alerts_until, unixepoch()) + 30*86400
		WHERE name = ? AND id != ? RETURNING id, alerts_until`, in.To, u.ID).Scan(&to, &until)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	s.hub.sendTo([]int64{to}, map[string]any{"type": "alertgift", "from": u.Name, "until": until})
	writeJSON(w, map[string]int64{"until": until})
}

func (s *server) freeAlertsOf(w http.ResponseWriter, r *http.Request, u user) {
	var until int64
	if err := s.db.QueryRow(`SELECT alerts_until FROM users WHERE id = ?`, u.ID).Scan(&until); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]int64{"until": until})
}
