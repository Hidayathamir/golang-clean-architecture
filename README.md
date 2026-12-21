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
make run-all   # build + start the full stack
# open http://localhost:23001 (APP_PORT to change)
```

## Frontend / CORS

- API allows any origin by default: `web.cors.allowed_origins: "*"` in `settings/config.json`, forwarded in Docker as `CORS_ALLOWED_ORIGINS` (default `*`).
- Restrict it before production, e.g. `CORS_ALLOWED_ORIGINS=http://localhost:5173 make run-all`. An explicitly empty value (`CORS_ALLOWED_ORIGINS=`) allows no origin (fail closed); unset defaults to `*`.
- Auth is a Bearer token (`Authorization` header), not cookies — no credentials mode needed.
- The same allow-list guards the presigned image proxy (`/image/...`) and the notifications websocket (`/api/ws/notifications?token=<jwt>` — browsers cannot set `Authorization` on a websocket, so the token travels in the query).
- Host-run note: without the image proxy, presigned uploads go straight to MinIO, whose bucket must allow the same origin/methods (`PUT`, `GET`) or the browser blocks them.
- A browser frontend on another port (e.g. Vite on `:5173`) can call `http://localhost:23001/api/...` directly. No proxy needed.
