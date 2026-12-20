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
