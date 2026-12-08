# Repository Guidelines

## Project Structure & Module Organization

NeZha (哪吒 / 小能手) is a MyGo desktop app: a Go backend (module `github.com/xiayf/nezha`, built on `github.com/egoist/mygo`) with a React + TypeScript + Glisse frontend. MyGo binds Go services to the page and generates the typed client.

```
main.go               # App lifecycle, windows, tray, menu, service registration
service_*.go          # Bound services: Video, Files, QrCode, Desktop, Share, Archive, Settings
internal/
  archive/            # 7z and AES-256 ZIP compression
  cos/                # Tencent Cloud COS signing, upload, delete
  execpath/           # Executable lookup with PATH fallbacks
  ffmpeg/             # Repaired-file naming (修复后_<name>)
  store/              # SQLite upload history (~/.x-nezha/db/fileshare.db)
src/                  # Frontend (React + Vite)
  main.tsx            # React entry
  App.tsx             # Main shell and tool routing
  mygo.ts             # Generated binding client; do not edit by hand
  pages/              # One component per tool, plus Settings
  components/         # Shared UI: ui.tsx, Toast.tsx, icons.tsx
  lib/                # errors.ts and other framework-free helpers
public/               # guide.html, marked.min.js, assets, favicon
resources/            # Build/runtime resources: icon.png, tray.png
docs/                 # Design notes (NEPs)
mygo.config.ts        # MyGo app configuration
go.mod
```

## Build, Test, and Development Commands

- `bun run dev` — `mygo dev`: generate `src/mygo.ts`, start Vite on `127.0.0.1:1420`, open the window.
- `bun run build` — `mygo build`: build the production executable.
- `bun run generate` — Regenerate the typed frontend client after changing bound services.
- `bun run dev:web` — Vite frontend only.
- `bun run build:web` / `bun run typecheck` — Frontend type check plus bundle (or check only).
- `go test ./...` — Run Go tests.

**Prerequisites:** Bun 1.x, Go 1.27+, and `ffmpeg` on `PATH`. `7z` is optional. MyGo requires `CGO_ENABLED=0`.

## Coding Style & Naming Conventions

- **TypeScript/React:** 2-space indentation, functional components with hooks, single-file components in `src/pages/` or `src/components/`.
- **Go:** `gofmt` formatting; snake_case for unexported identifiers. Bound service methods are exported and become lowerCamelCase in the generated client (`Fix` → `fix`).
- **Imports:** Group by external → internal; use named imports from Glisse.
- Do not edit `src/mygo.ts`; change the Go service and run `bun run generate`.
- No frontend linter is configured; follow existing patterns.

## Testing Guidelines

- Go: place tests in the same package as `<name>_test.go`. Prefer stdlib-only packages (`internal/ffmpeg`, `internal/execpath`, `internal/cos`) for logic that can be tested without external tools.
- Use `t.TempDir()` and `t.Setenv()` for filesystem and PATH tests; never touch the user's `~/.x-nezha` during tests.
- Frontend: no test framework is set up yet; prefer Vitest if adding one.

## Commit & Pull Request Guidelines

- Commit messages are brief and in Chinese or English (e.g. `fix`, `update`, `初步完成`).
- Keep messages concise and descriptive of the change.
- PRs should include a short description of what changed and why.

## Architecture Notes

- Frontend calls Go through the generated client in `src/mygo.ts` (e.g. `Video.fix(inputs, progress)`); errors reject and can be formatted with `errorMessage` from `src/lib/errors.ts`.
- Long-running work streams progress through `mygo.Channel[T]`; pages construct one with `new Channel<T>(...)` from `mygo-runtime`.
- File drops arrive via `onFileDrop` from `mygo-runtime`, which supplies absolute paths DOM events lack.
- `Video.Fix` shells out to `ffmpeg -y -i <input> -c copy <output>` and writes `修复后_<name>` next to the input (`internal/ffmpeg`).
- `Share` stores history in the existing SQLite database at `~/.x-nezha/db/fileshare.db` and reads COS settings from `~/.x-nezha/fileshare-cos.json`.
- `execpath` searches `PATH` first, then common install locations, and honors `NEZHA_FFMPEG` / `NEZHA_7Z` overrides.
- The Vite dev server is pinned to `127.0.0.1:1420` (`strictPort`); `mygo.config.ts` `devUrl` must match.
