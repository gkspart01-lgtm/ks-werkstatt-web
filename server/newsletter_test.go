package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNewsletter(t *testing.T) {
	var got map[string]any
	calls, status, reply := 0, http.StatusCreated, `{}`
	brevo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/contacts/doubleOptinConfirmation" || r.Header.Get("api-key") != "geheim" {
			t.Errorf("falscher Aufruf: %s", r.URL.Path)
		}
		got = nil
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		w.Write([]byte(reply))
	}))
	defer brevo.Close()

	cfg := config{BrevoAPI: brevo.URL, BrevoKey: "geheim", BrevoList: 3, BrevoTemplate: 7, ContactLimit: 0, ContactWindow: time.Hour}
	n := newNewsletter(cfg)
	post := func(n *newsletter, v url.Values) int {
		r := httptest.NewRequest("POST", "/api/newsletter", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Host = "boese.example"
		w := httptest.NewRecorder()
		n.handle(w, r)
		return w.Code
	}
	ok := url.Values{"email": {"a@example.org"}, "einwilligung": {"ja"}}

	if c := post(n, ok); c != 200 || calls != 1 {
		t.Fatalf("anmeldung: code %d, aufrufe %d", c, calls)
	}
	if got["email"] != "a@example.org" || got["templateId"] != 7.0 || got["includeListIds"].([]any)[0] != 3.0 ||
		got["redirectionUrl"] != "https://ks-werkstatt.de/newsletter-bestaetigt.html" {
		t.Errorf("falsche Daten an Brevo: %v", got)
	}

	// Nichts davon darf Brevo erreichen.
	for name, c := range map[string]struct {
		v    url.Values
		want int
	}{
		"ohne einwilligung": {url.Values{"email": {"a@example.org"}}, 400},
		"ungültige mail":    {url.Values{"email": {"quatsch"}, "einwilligung": {"ja"}}, 400},
		"honeypot":          {url.Values{"email": {"a@example.org"}, "einwilligung": {"ja"}, "website": {"x"}}, 200},
	} {
		if code := post(n, c.v); code != c.want || calls != 1 {
			t.Errorf("%s: code %d, aufrufe %d", name, code, calls)
		}
	}

	status, reply = 400, `{"code":"duplicate_parameter","message":"Contact already exists"}`
	if c := post(n, ok); c != 200 {
		t.Errorf("schon eingetragen: code %d", c)
	}
	status, reply = 401, `{"code":"unauthorized","message":"Key not found"}`
	if c := post(n, ok); c != 502 {
		t.Errorf("brevo-fehler: code %d", c)
	}

	calls = 0
	cfg.BrevoKey = ""
	if c := post(newNewsletter(cfg), ok); c != 503 || calls != 0 {
		t.Errorf("ohne schlüssel: code %d, aufrufe %d", c, calls)
	}
}
