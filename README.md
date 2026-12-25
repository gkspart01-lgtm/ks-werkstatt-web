# KS-Werkstatt.de – Website

Statische Website + Kontaktformular, ausgeliefert von einem kleinen Go-Server (~4 MB RAM, Image ~4 MB).

```
site/      Inhalt der Website (HTML, CSS, Bilder). Änderungen hier gehen ohne Neubau live.
server/    Go-Server: Auslieferung, Kontaktformular (SMTP), GitHub-Sync, Webhook
deploy/    docker-compose.yml (Traefik) + .env.example
Dockerfile Image für ghcr.io (wird per GitHub Actions gebaut)
```

## So funktioniert es

- Der Server holt den Ordner `site/` aus diesem Repo (Branch `main`) beim Start, alle 15 Minuten
  und sofort bei einem GitHub-Push (Webhook). Der neue Stand wird atomar aktiviert.
- Ohne GitHub-Konfiguration liefert er den `site/`-Stand aus, der im Image steckt.
- Kontaktformular: `POST /api/kontakt` → Mail per SMTP an `MAIL_TO`, Reply-To = Absender.
  Schutz: Honeypot-Feld, max. 5 Anfragen pro IP und Stunde, Längenprüfungen.
  Ohne `SMTP_HOST` läuft es im Testmodus (Anfrage steht nur im Container-Log).
- Newsletter: `POST /api/newsletter` → Brevo verschickt die Bestätigungsmail (Double-Opt-in) und führt
  die Liste. Ohne `BREVO_API_KEY`, `BREVO_LIST_ID` und `BREVO_TEMPLATE_ID` bleibt das Anmeldefeld ausgeblendet.
  Vorlage für die Bestätigungsmail: `deploy/newsletter-bestaetigung.html`.

## Einrichtung auf dem VPS

1. Repo-Paket sichtbar machen: Nach dem ersten Action-Lauf unter GitHub → Packages →
   `ks-werkstatt-web` entweder auf *public* stellen oder auf dem VPS `docker login ghcr.io`
   (Token mit `read:packages`).
2. Fine-grained Token anlegen: nur dieses Repo, *Contents: Read-only* → `GITHUB_TOKEN`.
3. `deploy/docker-compose.yml` auf den Server kopieren (eine `.env` ist optional).
4. `docker compose pull && docker compose up -d`
5. Webhook im Repo: Settings → Webhooks → `https://ks.mehrwert.icu/_hook/github`,
   Content type `application/json`, Secret = `WEBHOOK_SECRET`, Event „push“.

Updates des Servers: `docker compose pull && docker compose up -d`.

## Lokal testen

```
cd server && go test ./...
go run . # mit DEFAULT_SITE_DIR=../site LISTEN=:8080
```
