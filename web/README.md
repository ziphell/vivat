# vivat web dashboard

Vite + React + TypeScript sources for the dashboard embedded in `vivat serve`
(built into `../internal/webui/dist`, which is committed so `go build` and release
packaging need no node).

```bash
# one-time
npm ci

# dev loop: terminal 1 starts the daemon without auth on the loopback interface
(cd .. && go run ./cmd/vivat serve --no-auth --port 11435)
# terminal 2: Vite dev server on :5173 proxies /api to the daemon
npm run dev

# production build + typecheck -> ../internal/webui/dist
npm run build
```

`make web-build` / `make web-dev` from the repo root are the shortcuts.
