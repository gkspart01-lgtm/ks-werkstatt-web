package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tarball(t *testing.T, files map[string]string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return &buf
}

func TestExtractSubdir(t *testing.T) {
	dest := t.TempDir()
	buf := tarball(t, map[string]string{
		"o-r-abc/site/index.html":     "hi",
		"o-r-abc/site/assets/a.css":   "css",
		"o-r-abc/server/main.go":      "nope",
		"o-r-abc/README.md":           "nope",
		"o-r-abc/siteother/index.htm": "nope",
	})
	n, err := extract(buf, dest, "site")
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("want 2 files, got %d", n)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "assets/a.css")); string(b) != "css" {
		t.Fatal("assets/a.css missing")
	}
	if _, err := os.Stat(filepath.Join(dest, "main.go")); err == nil {
		t.Fatal("server file leaked")
	}
}

func TestExtractRejectsTraversal(t *testing.T) {
	buf := tarball(t, map[string]string{"o-r-abc/site/../../evil": "x"})
	if _, err := extract(buf, t.TempDir(), "site"); err == nil {
		t.Fatal("expected error")
	}
}

func TestSiteServing(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("home"), 0o644)
	os.WriteFile(filepath.Join(dir, "impressum.html"), []byte("imp"), 0o644)
	os.WriteFile(filepath.Join(dir, "404.html"), []byte("weg"), 0o644)
	s := newSite(dir)

	for path, want := range map[string]struct {
		code int
		body string
	}{
		"/":               {200, "home"},
		"/impressum":      {200, "imp"},
		"/impressum.html": {200, "imp"},
		"/gibtsnicht":     {404, "weg"},
		"/../etc/passwd":  {404, "weg"},
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want.code || rec.Body.String() != want.body {
			t.Errorf("%s: got %d %q", path, rec.Code, rec.Body.String())
		}
	}
}

func form(v url.Values) *http.Request {
	r := httptest.NewRequest("POST", "/api/kontakt", strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "application/json")
	r.RemoteAddr = "192.0.2.1:1234"
	return r
}

func TestContact(t *testing.T) {
	c := newContact(config{ContactLimit: 3, ContactWindow: time.Hour})
	good := url.Values{"name": {"Max"}, "email": {"max@example.org"}, "nachricht": {"Hallo"}, "datenschutz": {"ja"}, "bereich": {"Klemmbausteine"}}

	rec := httptest.NewRecorder()
	c.handle(rec, form(good))
	if rec.Code != 200 {
		t.Fatalf("good: %d %s", rec.Code, rec.Body)
	}

	bad := url.Values{"name": {"Max"}, "email": {"kaputt"}, "nachricht": {"x"}, "datenschutz": {"ja"}}
	rec = httptest.NewRecorder()
	c.handle(rec, form(bad))
	if rec.Code != 400 {
		t.Fatalf("bad email: %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	c.handle(rec, form(good))
	if rec.Code != 200 {
		t.Fatalf("third: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	c.handle(rec, form(good))
	if rec.Code != 429 {
		t.Fatalf("rate limit: %d", rec.Code)
	}
}

func TestHeaderInjection(t *testing.T) {
	c := newContact(config{MailFrom: "web@ks-werkstatt.de", MailTo: "info@ks-werkstatt.de"})
	msg := string(c.buildMessage(inquiry{Name: oneLine("Evil\r\nBcc: x@y.z"), Email: "a@b.c", Topic: "Sonstiges", Message: "m"}))
	head := msg[:strings.Index(msg, "\r\n\r\n")]
	if strings.Contains(head, "\r\nBcc:") {
		t.Fatal("header injection possible")
	}
}

func TestWebhookSignature(t *testing.T) {
	s := newSyncer(config{Repo: "o/r", HookSecret: "geheim"}, newSite(t.TempDir()))
	body := []byte(`{"ref":"refs/heads/main"}`)
	mac := hmac.New(sha256.New, []byte("geheim"))
	mac.Write(body)

	r := httptest.NewRequest("POST", "/_hook/github", bytes.NewReader(body))
	r.Header.Set("X-GitHub-Event", "push")
	r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	rec := httptest.NewRecorder()
	s.handleWebhook(rec, r)
	if rec.Code != 202 || len(s.trigger) != 1 {
		t.Fatalf("valid: %d", rec.Code)
	}

	r = httptest.NewRequest("POST", "/_hook/github", bytes.NewReader(body))
	r.Header.Set("X-Hub-Signature-256", "sha256=00")
	rec = httptest.NewRecorder()
	s.handleWebhook(rec, r)
	if rec.Code != 401 {
		t.Fatalf("invalid: %d", rec.Code)
	}
}

func TestCopyMessage(t *testing.T) {
	c := newContact(config{MailFrom: "web@ks-werkstatt.de", MailTo: "info@ks-werkstatt.de"})
	in := inquiry{Name: "Max", Email: "max@example.org", Topic: "Sonstiges", Message: "Hallo", Copy: true}
	msg := string(c.buildCopy(in))
	head := msg[:strings.Index(msg, "\r\n\r\n")]
	for _, want := range []string{"To: \"Max\" <max@example.org>", "Reply-To: info@ks-werkstatt.de", "Auto-Submitted: auto-generated"} {
		if !strings.Contains(head, want) {
			t.Fatalf("missing %q in\n%s", want, head)
		}
	}
	if !strings.Contains(string(c.buildMessage(in)), "Kopie angefordert") {
		t.Fatal("hint for owner missing")
	}
}
