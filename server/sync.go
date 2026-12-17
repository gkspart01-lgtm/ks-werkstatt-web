package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxTotalBytes = 300 << 20 // entpackte Gesamtgröße
	maxFiles      = 20000
)

type syncer struct {
	cfg     config
	site    *site
	client  *http.Client
	trigger chan struct{}
	lastSHA string
}

func newSyncer(cfg config, s *site) *syncer {
	return &syncer{
		cfg:     cfg,
		site:    s,
		client:  &http.Client{Timeout: 2 * time.Minute},
		trigger: make(chan struct{}, 1),
	}
}

func (s *syncer) kick() {
	select {
	case s.trigger <- struct{}{}:
	default: // es steht schon ein Sync an
	}
}

func (s *syncer) run(ctx context.Context) {
	if s.cfg.Repo == "" {
		slog.Info("sync aus: GITHUB_REPO nicht gesetzt, liefere Inhalt aus dem Image aus")
		return
	}
	var tick <-chan time.Time
	if s.cfg.SyncInterval > 0 {
		t := time.NewTicker(s.cfg.SyncInterval)
		defer t.Stop()
		tick = t.C
	}
	s.kick() // direkt beim Start
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
		case <-s.trigger:
		}
		if err := s.syncOnce(ctx); err != nil {
			slog.Error("sync fehlgeschlagen", "err", err)
		}
	}
}

func (s *syncer) request(ctx context.Context, url, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "ks-werkstatt-server")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if s.cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+s.cfg.Token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		return nil, fmt.Errorf("%s: HTTP %d: %s", url, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return resp, nil
}

func (s *syncer) syncOnce(ctx context.Context) error {
	api := s.cfg.API + "/repos/" + s.cfg.Repo

	resp, err := s.request(ctx, api+"/commits/"+s.cfg.Ref, "application/vnd.github.sha")
	if err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 128))
	resp.Body.Close()
	if err != nil {
		return err
	}
	sha := strings.TrimSpace(string(b))
	if len(sha) < 7 {
		return fmt.Errorf("unerwartete Commit-ID %q", sha)
	}
	if sha == s.lastSHA {
		return nil
	}

	resp, err = s.request(ctx, api+"/tarball/"+sha, "application/vnd.github+json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	releases := filepath.Join(s.cfg.DataDir, "releases")
	if err := os.MkdirAll(releases, 0o755); err != nil {
		return err
	}
	dest, err := os.MkdirTemp(releases, sha[:12]+"-")
	if err != nil {
		return err
	}
	n, err := extract(resp.Body, dest, s.cfg.Subdir)
	if err == nil {
		if _, serr := os.Stat(filepath.Join(dest, "index.html")); serr != nil {
			err = fmt.Errorf("keine index.html in %q gefunden", s.cfg.Subdir)
		}
	}
	if err != nil {
		os.RemoveAll(dest)
		return err
	}

	old := s.site.swap(dest, sha[:12])
	s.lastSHA = sha
	slog.Info("neuer Inhalt aktiv", "commit", sha[:12], "dateien", n)

	// Alte Stände wegräumen. Laufende Requests halten ihre Datei offen,
	// unter Linux bleibt der Inhalt bis zum Schließen lesbar.
	if old != nil && strings.HasPrefix(old.dir, releases) {
		os.RemoveAll(old.dir)
	}
	return nil
}

// extract entpackt ein GitHub-Tarball (oberstes Verzeichnis "owner-repo-sha/")
// und übernimmt nur Einträge unterhalb von subdir.
func extract(r io.Reader, dest, subdir string) (int, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return 0, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)

	var total int64
	files := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return files, err
		}
		name := h.Name
		i := strings.IndexByte(name, '/')
		if i < 0 {
			continue // pax global header o. Ä.
		}
		rel := name[i+1:]
		if subdir != "" {
			if rel != subdir && !strings.HasPrefix(rel, subdir+"/") {
				continue
			}
			rel = strings.TrimPrefix(strings.TrimPrefix(rel, subdir), "/")
		}
		if rel == "" {
			continue
		}
		clean := path.Clean(rel)
		if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
			return files, fmt.Errorf("ungültiger Pfad %q", h.Name)
		}
		target := filepath.Join(dest, filepath.FromSlash(clean))

		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return files, err
			}
		case tar.TypeReg:
			files++
			total += h.Size
			if files > maxFiles || total > maxTotalBytes {
				return files, errors.New("Inhalt zu groß")
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return files, err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return files, err
			}
			_, err = io.Copy(f, io.LimitReader(tr, h.Size))
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return files, err
			}
			os.Chtimes(target, h.ModTime, h.ModTime)
		default:
			// Symlinks u. Ä. werden bewusst ignoriert.
		}
	}
	return files, nil
}

// handleWebhook nimmt GitHub-Push-Events entgegen (Content type: application/json,
// Secret = WEBHOOK_SECRET) und stößt einen Sync an.
func (s *syncer) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if s.cfg.HookSecret == "" || s.cfg.Repo == "" {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	sig := strings.TrimPrefix(r.Header.Get("X-Hub-Signature-256"), "sha256=")
	got, err := hex.DecodeString(sig)
	mac := hmac.New(sha256.New, []byte(s.cfg.HookSecret))
	mac.Write(body)
	if err != nil || !hmac.Equal(got, mac.Sum(nil)) {
		slog.Warn("webhook: ungültige Signatur", "ip", clientIP(r, s.cfg.TrustProxy))
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	switch r.Header.Get("X-GitHub-Event") {
	case "ping":
		w.Write([]byte("pong\n"))
		return
	case "push":
		s.kick()
		slog.Info("webhook: push empfangen, Sync angestoßen")
	}
	w.WriteHeader(http.StatusAccepted)
	w.Write([]byte("ok\n"))
}
