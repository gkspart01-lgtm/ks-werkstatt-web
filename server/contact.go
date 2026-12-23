package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var topics = map[string]bool{
	"Klemmbausteine":          true,
	"3D-Druck nach Maß":       true,
	"Hausmodell / Aufsteller": true,
	"Shop-Artikel":            true,
	"Sonstiges":               true,
}

type contact struct {
	cfg     config
	limiter *limiter
	// copies begrenzt die Kopien an Absender insgesamt, damit das Formular
	// nicht als Spam-Schleuder an fremde Adressen taugt.
	copies *limiter
}

func newContact(cfg config) *contact {
	return &contact{
		cfg:     cfg,
		limiter: newLimiter(cfg.ContactLimit, cfg.ContactWindow),
		copies:  newLimiter(30, 24*time.Hour),
	}
}

type inquiry struct {
	Name, Email, Phone, Topic, Message, IP string
	Copy                                   bool
}

func (c *contact) handle(w http.ResponseWriter, r *http.Request) {
	wantsJSON := strings.Contains(r.Header.Get("Accept"), "application/json")
	reply := func(status int, msg string) {
		if wantsJSON {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(status)
			if status < 300 {
				json.NewEncoder(w).Encode(map[string]any{"ok": true})
			} else {
				json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": msg})
			}
			return
		}
		if status < 300 {
			http.Redirect(w, r, "/danke.html", http.StatusSeeOther)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		fmt.Fprintf(w, `<!DOCTYPE html><meta charset="utf-8"><title>Fehler</title><body style="font-family:sans-serif;background:#1C242C;color:#EDE6DC;padding:2rem"><p>%s</p><p><a style="color:#F59E0B" href="/kontakt">Zurück</a></p>`, htmlEscape(msg))
	}

	ip := clientIP(r, c.cfg.TrustProxy)
	if !c.limiter.allow(ip) {
		slog.Warn("kontakt: rate limit", "ip", ip)
		reply(http.StatusTooManyRequests, "Zu viele Anfragen. Versuch es bitte später nochmal.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		reply(http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}

	// Honeypot: echte Besucher sehen das Feld nicht.
	if r.PostFormValue("website") != "" {
		slog.Info("kontakt: honeypot ausgelöst", "ip", ip)
		reply(http.StatusOK, "")
		return
	}

	in := inquiry{
		Name:    oneLine(r.PostFormValue("name")),
		Email:   oneLine(r.PostFormValue("email")),
		Phone:   oneLine(r.PostFormValue("telefon")),
		Topic:   oneLine(r.PostFormValue("bereich")),
		Message: strings.TrimSpace(strings.ReplaceAll(r.PostFormValue("nachricht"), "\r\n", "\n")),
		IP:      ip,
		Copy:    r.PostFormValue("kopie") == "ja",
	}
	if !topics[in.Topic] {
		in.Topic = "Sonstiges"
	}
	addr, err := mail.ParseAddress(in.Email)
	switch {
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 100:
		reply(http.StatusBadRequest, "Bitte gib deinen Namen an.")
		return
	case err != nil || addr.Address != in.Email || len(in.Email) > 200:
		reply(http.StatusBadRequest, "Bitte gib eine gültige E-Mail-Adresse an.")
		return
	case utf8.RuneCountInString(in.Phone) > 50:
		reply(http.StatusBadRequest, "Die Telefonnummer ist zu lang.")
		return
	case in.Message == "" || utf8.RuneCountInString(in.Message) > 5000:
		reply(http.StatusBadRequest, "Bitte schreib eine Nachricht (max. 5000 Zeichen).")
		return
	case r.PostFormValue("datenschutz") != "ja":
		reply(http.StatusBadRequest, "Bitte stimm der Verarbeitung deiner Daten zu.")
		return
	}

	if err := c.send(r.Context(), in); err != nil {
		slog.Error("kontakt: versand fehlgeschlagen", "err", err)
		reply(http.StatusBadGateway, "Die Nachricht konnte gerade nicht versendet werden. Versuch es bitte später nochmal oder schreib mir direkt eine E-Mail.")
		return
	}
	slog.Info("kontakt: anfrage versendet", "thema", in.Topic)

	// Kopie an den Absender: nur auf Wunsch, global begrenzt. Scheitert sie,
	// gilt die Anfrage trotzdem als gesendet.
	if in.Copy {
		if !c.copies.allow("all") {
			slog.Warn("kontakt: tageslimit für kopien erreicht")
		} else if err := c.sendCopy(r.Context(), in); err != nil {
			slog.Error("kontakt: kopie fehlgeschlagen", "err", err)
		}
	}
	reply(http.StatusOK, "")
}

func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == 0 {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func (c *contact) details(in inquiry) string {
	return fmt.Sprintf("Name:    %s\nE-Mail:  %s\nTelefon: %s\nThema:   %s\n\nNachricht:\n%s\n", in.Name, in.Email, in.Phone, in.Topic, in.Message)
}

func (c *contact) buildMessage(in inquiry) []byte {
	body := "Neue Anfrage über KS-Werkstatt.de\n\n" + c.details(in) +
		"\n--\nGesendet am " + time.Now().Format("02.01.2006 15:04") + "\n"
	if in.Copy {
		body += "Der Absender hat eine Kopie angefordert.\n"
	}
	return c.compose(c.cfg.MailTo, (&mail.Address{Name: in.Name, Address: in.Email}).String(),
		"[Anfrage] "+in.Topic+" – "+in.Name, body)
}

func (c *contact) buildCopy(in inquiry) []byte {
	body := "Hallo " + in.Name + ",\n\ndanke für deine Anfrage bei KS-Werkstatt.de. Hier ist deine Kopie. " +
		"Ich melde mich meist innerhalb von zwei Werktagen.\n\n" + c.details(in) +
		"\n--\nKS-Werkstatt.de, Falko Thomale, Striegistal\n" +
		"Du hast diese Mail bekommen, weil im Kontaktformular auf ks-werkstatt.de eine Kopie an diese Adresse angefordert wurde. " +
		"Warst du das nicht, kannst du sie einfach ignorieren.\n"
	return c.compose((&mail.Address{Name: in.Name, Address: in.Email}).String(), c.cfg.MailTo,
		"Deine Anfrage bei KS-Werkstatt.de: "+in.Topic, body)
}

func (c *contact) compose(to, replyTo, subject, body string) []byte {
	var qp bytes.Buffer
	enc := quotedprintable.NewWriter(&qp)
	enc.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	enc.Close()

	idb := make([]byte, 12)
	rand.Read(idb)
	domain := "ks-werkstatt.de"
	if a, err := mail.ParseAddress(c.cfg.MailFrom); err == nil {
		if i := strings.LastIndexByte(a.Address, '@'); i >= 0 {
			domain = a.Address[i+1:]
		}
	}

	from := c.cfg.MailFrom
	if a, err := mail.ParseAddress(from); err == nil {
		from = (&mail.Address{Name: "KS-Werkstatt.de", Address: a.Address}).String()
	}

	var m bytes.Buffer
	h := func(k, v string) { fmt.Fprintf(&m, "%s: %s\r\n", k, v) }
	h("From", from)
	h("To", to)
	if replyTo != "" {
		h("Reply-To", replyTo)
	}
	h("Subject", mime.QEncoding.Encode("utf-8", subject))
	h("Date", time.Now().Format(time.RFC1123Z))
	h("Message-ID", "<"+hex.EncodeToString(idb)+"@"+domain+">")
	h("MIME-Version", "1.0")
	h("Content-Type", "text/plain; charset=utf-8")
	h("Content-Transfer-Encoding", "quoted-printable")
	h("Auto-Submitted", "auto-generated")
	m.WriteString("\r\n")
	m.Write(qp.Bytes())
	return m.Bytes()
}

func (c *contact) send(ctx context.Context, in inquiry) error {
	if c.cfg.SMTPHost == "" {
		slog.Info("kontakt: TESTMODUS, keine Mail versendet",
			"name", in.Name, "email", in.Email, "telefon", in.Phone, "thema", in.Topic, "nachricht", in.Message, "kopie", in.Copy)
		return nil
	}
	if c.cfg.MailFrom == "" || c.cfg.MailTo == "" {
		return errors.New("MAIL_FROM oder MAIL_TO nicht gesetzt")
	}
	toList, err := mail.ParseAddressList(c.cfg.MailTo)
	if err != nil {
		return fmt.Errorf("MAIL_TO: %w", err)
	}
	rcpts := make([]string, len(toList))
	for i, t := range toList {
		rcpts[i] = t.Address
	}
	return c.deliver(ctx, rcpts, c.buildMessage(in))
}

func (c *contact) sendCopy(ctx context.Context, in inquiry) error {
	if c.cfg.SMTPHost == "" {
		slog.Info("kontakt: TESTMODUS, keine Kopie versendet", "an", in.Email)
		return nil
	}
	return c.deliver(ctx, []string{in.Email}, c.buildCopy(in))
}

func (c *contact) deliver(ctx context.Context, rcpts []string, msg []byte) error {
	fromAddr, err := mail.ParseAddress(c.cfg.MailFrom)
	if err != nil {
		return fmt.Errorf("MAIL_FROM: %w", err)
	}

	hostPort := net.JoinHostPort(c.cfg.SMTPHost, strconv.Itoa(c.cfg.SMTPPort))
	tlsCfg := &tls.Config{ServerName: c.cfg.SMTPHost, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: 15 * time.Second}

	var conn net.Conn
	if c.cfg.SMTPPort == 465 {
		conn, err = tls.DialWithDialer(dialer, "tcp", hostPort, tlsCfg)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", hostPort)
	}
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(45 * time.Second))

	cl, err := smtp.NewClient(conn, c.cfg.SMTPHost)
	if err != nil {
		conn.Close()
		return err
	}
	defer cl.Close()

	if c.cfg.SMTPPort != 465 {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return errors.New("SMTP-Server bietet kein STARTTLS an")
		}
		if err := cl.StartTLS(tlsCfg); err != nil {
			return err
		}
	}
	if c.cfg.SMTPUser != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.cfg.SMTPUser, c.cfg.SMTPPass, c.cfg.SMTPHost)); err != nil {
			return err
		}
	}
	if err := cl.Mail(fromAddr.Address); err != nil {
		return err
	}
	for _, t := range rcpts {
		if err := cl.Rcpt(t); err != nil {
			return err
		}
	}
	wc, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := wc.Write(msg); err != nil {
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

// clientIP: Hinter Traefik ist der letzte Eintrag in X-Forwarded-For die
// Adresse, die Traefik selbst gesehen hat.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// limiter erlaubt pro IP höchstens n Anfragen pro Zeitfenster.
type limiter struct {
	mu     sync.Mutex
	n      int
	window time.Duration
	hits   map[string][]time.Time
}

func newLimiter(n int, window time.Duration) *limiter {
	return &limiter{n: n, window: window, hits: map[string][]time.Time{}}
}

func (l *limiter) allow(ip string) bool {
	if l.n <= 0 {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.hits[ip]
	keep := h[:0]
	for _, t := range h {
		if now.Sub(t) < l.window {
			keep = append(keep, t)
		}
	}
	if len(keep) >= l.n {
		l.hits[ip] = keep
		return false
	}
	l.hits[ip] = append(keep, now)
	return true
}

func (l *limiter) cleanup(ctx context.Context) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now()
		l.mu.Lock()
		for ip, h := range l.hits {
			if len(h) == 0 || now.Sub(h[len(h)-1]) >= l.window {
				delete(l.hits, ip)
			}
		}
		l.mu.Unlock()
	}
}
