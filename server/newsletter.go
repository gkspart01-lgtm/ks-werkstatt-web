package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"time"
)

// newsletter nimmt Anmeldungen entgegen und gibt sie an Brevo weiter. Brevo
// verschickt die Bestätigungsmail (Double-Opt-in) und führt die Empfängerliste,
// hier wird nichts gespeichert. Ohne Zugangsdaten bleibt die Anmeldung aus.
type newsletter struct {
	cfg     config
	limiter *limiter
	// total schützt das Tageskontingent von Brevo (300 Mails im Gratis-Tarif).
	total  *limiter
	client *http.Client
}

func newNewsletter(cfg config) *newsletter {
	return &newsletter{
		cfg:     cfg,
		limiter: newLimiter(cfg.ContactLimit, cfg.ContactWindow),
		total:   newLimiter(100, 24*time.Hour),
		client:  &http.Client{Timeout: 15 * time.Second},
	}
}

func (n *newsletter) enabled() bool {
	return n.cfg.BrevoKey != "" && n.cfg.BrevoList > 0 && n.cfg.BrevoTemplate > 0
}

// status sagt der Website, ob sie das Anmeldefeld zeigen soll.
func (n *newsletter) status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"enabled": n.enabled()})
}

func (n *newsletter) handle(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, msg string) {
		writeJSON(w, status, map[string]any{"ok": false, "error": msg})
	}
	if !n.enabled() {
		fail(http.StatusServiceUnavailable, "Der Newsletter ist noch nicht verfügbar.")
		return
	}
	ip := clientIP(r, n.cfg.TrustProxy)
	if !n.limiter.allow(ip) {
		slog.Warn("newsletter: rate limit", "ip", ip)
		fail(http.StatusTooManyRequests, "Zu viele Versuche. Probier es bitte später nochmal.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		fail(http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if r.PostFormValue("website") != "" {
		slog.Info("newsletter: honeypot ausgelöst", "ip", ip)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	email := oneLine(r.PostFormValue("email"))
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > 200 {
		fail(http.StatusBadRequest, "Bitte gib eine gültige E-Mail-Adresse an.")
		return
	}
	if r.PostFormValue("einwilligung") != "ja" {
		fail(http.StatusBadRequest, "Bitte stimm dem Newsletter-Empfang zu.")
		return
	}
	if !n.total.allow("all") {
		slog.Warn("newsletter: tageslimit erreicht")
		fail(http.StatusTooManyRequests, "Heute gab es schon sehr viele Anmeldungen. Probier es bitte morgen nochmal.")
		return
	}
	if err := n.subscribe(r.Context(), email, redirectURL(r.Host)); err != nil {
		slog.Error("newsletter: anmeldung fehlgeschlagen", "err", err)
		fail(http.StatusBadGateway, "Das hat gerade nicht geklappt. Versuch es bitte später nochmal.")
		return
	}
	slog.Info("newsletter: bestätigungsmail angefordert")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// redirectURL: Zielseite nach dem Klick in der Bestätigungsmail. Nur eigene
// Domains, damit niemand über den Host-Header fremde Links in die Mail bringt.
func redirectURL(host string) string {
	if host != "ks.mehrwert.icu" {
		host = "ks-werkstatt.de"
	}
	return "https://" + host + "/newsletter-bestaetigt.html"
}

func (n *newsletter) subscribe(ctx context.Context, email, redirect string) error {
	body, err := json.Marshal(map[string]any{
		"email":          email,
		"includeListIds": []int{n.cfg.BrevoList},
		"templateId":     n.cfg.BrevoTemplate,
		"redirectionUrl": redirect,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.cfg.BrevoAPI+"/contacts/doubleOptinConfirmation", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("api-key", n.cfg.BrevoKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 2 {
		return nil
	}
	var e struct{ Code, Message string }
	json.NewDecoder(io.LimitReader(resp.Body, 4<<10)).Decode(&e)
	// Schon eingetragen: nach außen wie eine normale Anmeldung, damit niemand
	// abfragen kann, wer den Newsletter bekommt.
	if e.Code == "duplicate_parameter" {
		return nil
	}
	return fmt.Errorf("brevo: status %d, %s: %s", resp.StatusCode, e.Code, e.Message)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
