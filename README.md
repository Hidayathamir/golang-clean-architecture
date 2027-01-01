# Golang Clean Architecture Template

<!-- BOOTSTRAP:START -->
## New project from this template

AI agents: clone, then read [AGENTS.md](AGENTS.md) and follow it.

```bash
git clone https://github.com/Hidayathamir/golang-clean-architecture foo
cd foo && rm -rf .git && git init
make init-project NAME=foo MODULE=github.com/<you>/foo
```

Stop after the rename — delete the demo domain and propose the user's own domain
before writing implementation code.
<!-- BOOTSTRAP:END -->

Architecture, conventions, and how to run the project: [AGENTS.md](AGENTS.md).

## Run

Needs Docker only. One host port:

```bash
APP_ENV=development make run-all   # local development
# open http://localhost:23001 (APP_PORT to change)
```

Compose defaults to production. Supply a random `AUTH_JWT_SECRET` of at least 32 bytes, shared by API replicas. Set `AUTH_ENFORCE_EMAIL_VERIFICATION=true` to require verification; production then also needs a real mail server (`EMAIL_SMTP_HOST`, `EMAIL_SMTP_PORT`, `EMAIL_SMTP_USERNAME`, `EMAIL_SMTP_PASSWORD`, `EMAIL_FROM`). Only explicit development mode enables the local signing fallback in Compose.

### Account names and uploads

Registration accepts Unicode letters, digits, underscores, combining marks after the first character, and internal periods. Names are case-insensitive for login and mentions. The migration stops if two active accounts have the same lowercase name. Resolve these conflicts before upgrading.

New upload keys use `users/<account ID>/`. Existing stored URLs keep their original keys. Request a fresh upload URL for any unconfirmed upload that still uses a username prefix.

To request a verification link, send `POST /api/users/_resend_verification` with `{"email":"user@example.org"}`. A valid request returns `202` for unknown, verified and unverified addresses. Unverified accounts can receive one email per minute. A resend preserves a valid link and its expiry. Expired links are replaced with a link valid for 24 hours. Keep the producer and email consumer running.

Use `APP_ENV=development DEV_INFRA=1 make run-all` to publish development services on loopback. Use the same flag with `make stop-all`. Live tests require `E2E_DISPOSABLE=1 make e2e-full` and use separate stores. Add `E2E_RUN=<pattern>` to run only the matching tests. Add `BUILD_CPUS=2` to any command that builds the images when the computer gets too hot; the default uses all cores.

## Frontend / CORS

- API allows any origin by default: `web.cors.allowed_origins: "*"` in `settings/config.json`, forwarded in Docker as `WEB_CORS_ALLOWED_ORIGINS` (default `*`).
- Restrict it before production, e.g. `WEB_CORS_ALLOWED_ORIGINS=https://app.example.com`.
- Behind a reverse proxy, set `WEB_TRUSTED_PROXIES` to the address or range of the proxy, as the API sees it. The proxy must set `X-Real-IP` to the address of the client. Without this all users share one request limit.
- Auth is a Bearer token (`Authorization` header), not cookies — no credentials mode needed.
- The same allow-list guards the presigned image proxy (`/image/...`) and the notifications websocket (`/api/ws/notifications?token=<jwt>` — browsers cannot set `Authorization` on a websocket, so the token travels in the query).
- Host-run note: without the image proxy, presigned uploads go straight to MinIO, whose bucket must allow the same origin/methods (`PUT`, `GET`) or the browser blocks them.
- A browser frontend on another port (e.g. Vite on `:5173`) can call `http://localhost:23001/api/...` directly. No proxy needed.
