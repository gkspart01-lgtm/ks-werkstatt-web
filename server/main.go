// ks-werkstatt server: liefert die statische Website aus, nimmt das
// Kontaktformular entgegen (Versand per SMTP) und holt den Seiteninhalt
// periodisch bzw. per GitHub-Webhook aus einem GitHub-Repository.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type config struct {
	Listen       string
	DefaultSite  string
	DataDir      string
	API          string
	Repo         string
	Ref          string
	Token        string
	Subdir       string
	SyncInterval time.Duration
	HookSecret   string

	SMTPHost string
	SMTPPort int
	SMTPUser string
	SMTPPass string
	MailFrom string
	MailTo   string

	BrevoAPI      string
	BrevoKey      string
	BrevoList     int
	BrevoTemplate int

	ContactLimit  int
	ContactWindow time.Duration
	TrustProxy    bool
}

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v, err := strconv.Atoi(env(k, "")); err == nil {
		return v
	}
	return def
}

func envDur(k string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(env(k, "")); err == nil {
		return v
	}
	return def
}

func loadConfig() config {
	return config{
		Listen:       env("LISTEN", ":8080"),
		DefaultSite:  env("DEFAULT_SITE_DIR", "/srv/site"),
		DataDir:      env("DATA_DIR", "/tmp/ks-site"),
		API:          strings.TrimRight(env("GITHUB_API", "https://api.github.com"), "/"),
		Repo:         env("GITHUB_REPO", ""),
		Ref:          env("GITHUB_REF", "main"),
		Token:        env("GITHUB_TOKEN", ""),
		Subdir:       strings.Trim(env("CONTENT_SUBDIR", "site"), "/"),
		SyncInterval: envDur("SYNC_INTERVAL", 15*time.Minute),
		HookSecret:   env("WEBHOOK_SECRET", ""),

		SMTPHost: env("SMTP_HOST", ""),
		SMTPPort: envInt("SMTP_PORT", 465),
		SMTPUser: env("SMTP_USER", ""),
		SMTPPass: env("SMTP_PASS", ""),
		MailFrom: env("MAIL_FROM", ""),
		MailTo:   env("MAIL_TO", ""),

		BrevoAPI:      strings.TrimRight(env("BREVO_API", "https://api.brevo.com/v3"), "/"),
		BrevoKey:      env("BREVO_API_KEY", ""),
		BrevoList:     envInt("BREVO_LIST_ID", 0),
		BrevoTemplate: envInt("BREVO_TEMPLATE_ID", 0),

		ContactLimit:  envInt("CONTACT_LIMIT", 5),
		ContactWindow: envDur("CONTACT_WINDOW", time.Hour),
		TrustProxy:    env("TRUST_PROXY", "true") == "true",
	}
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	cfg := loadConfig()

	// "server healthcheck" für den Docker-HEALTHCHECK (das Image hat kein curl).
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		port := cfg.Listen[strings.LastIndexByte(cfg.Listen, ':')+1:]
		c := &http.Client{Timeout: 3 * time.Second}
		resp, err := c.Get("http://127.0.0.1:" + port + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st := newSite(cfg.DefaultSite)
	syn := newSyncer(cfg, st)
	go syn.run(ctx)

	ct := newContact(cfg)
	go ct.limiter.cleanup(ctx)
	nl := newNewsletter(cfg)
	go nl.limiter.cleanup(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("ok " + st.version() + "\n"))
	})
	mux.HandleFunc("POST /api/kontakt", ct.handle)
	mux.HandleFunc("GET /api/newsletter", nl.status)
	mux.HandleFunc("POST /api/newsletter", nl.handle)
	mux.HandleFunc("POST /_hook/github", syn.handleWebhook)
	mux.Handle("/", st)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}

	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()

	mode := "SMTP"
	if cfg.SMTPHost == "" {
		mode = "TESTMODUS (keine Mails, nur Log)"
	}
	slog.Info("start", "listen", cfg.Listen, "repo", cfg.Repo, "ref", cfg.Ref, "kontakt", mode, "newsletter", nl.enabled())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'self'")
		next.ServeHTTP(w, r)
	})
}
