# Repository Guidelines

## Project Structure & Module Organization

NeZha (哪吒 / 小能手) is a MyGo desktop app: a Go backend (module `github.com/xiayf/nezha`, built on `github.com/egoist/mygo`) with a React + TypeScript + Vite frontend built from vendored [Arc (uiarc)](https://uiarc.dev) components. MyGo binds Go services to the page and generates the typed client.

```
main.go               # App lifecycle, windows, tray, menu, service registration
service_*.go          # Bound services: Video, Files, QrCode, Desktop, Share, Archive, Settings, Classics, MR
internal/
  archive/            # 7z and AES-256 ZIP compression
  cos/                # Tencent Cloud COS signing, upload, delete
  execpath/           # Executable lookup with PATH fallbacks
  ffmpeg/             # Repaired-file naming (修复后_<name>)
  agentcli/           # generic agent CLI runner shared by classics Q&A and MR review
  mr/                 # MR analysis: git worktree, diff, review prompt, task store
  store/              # SQLite upload history (~/.x-nezha/db/fileshare.db)
src/                  # Frontend (React + Vite)
  main.tsx            # React entry
  App.tsx             # Main shell and tool routing
  mygo.ts             # Generated binding client; do not edit by hand
  pages/              # One component per tool, plus Settings
  components/         # Shared UI: ui.tsx, Toast.tsx
  components/arc/     # Vendored Arc components + foundation.css design tokens
  lib/                # errors.ts, theme.ts, markdown.ts, motion-tokens.ts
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

- **TypeScript/React:** 2-space indentation, functional components with hooks, single-file pages in `src/pages/`. Vendored Arc components live in `src/components/arc/<id>/` and are ours to edit.
- **Go:** `gofmt` formatting; snake_case for unexported identifiers. Bound service methods are exported and become lowerCamelCase in the generated client (`Fix` → `fix`).
- **Imports:** Group by external → internal. Import Arc components from `src/components/arc/<id>/<id>`; `@/*` maps to `src/*` in `tsconfig.json` and `vite.config.ts`.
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

- The shell in `src/App.tsx` uses a floating bottom dock: five items (`classics`, `mr`, `share`, `qr`, `more`), with `more` opening a secondary tray (`video`, `zip`, `key`, `json`). Pages stay mounted and are toggled with `hidden`. Settings opens from the title-bar gear.
- Arc components read semantic tokens from `src/components/arc/foundation.css`. Root `data-theme` (light/dark) and `data-accent` drive the palette; `useTheme` in `src/lib/theme.ts` resolves the system preference.
- Frontend calls Go through the generated client in `src/mygo.ts` (e.g. `Video.fix(inputs, progress)`); errors reject and can be formatted with `errorMessage` from `src/lib/errors.ts`.
- Long-running work streams progress through `mygo.Channel[T]`; pages construct one with `new Channel<T>(...)` from `mygo-runtime`.
- `MR` runs a background review: it resolves the repo remote, verifies the target branch, fetches both branches, creates a detached worktree under `~/.x-nezha/mr/tasks/task-<id>/worktree`, writes `review.diff`, copies it to `nezha-review.diff` in the worktree, then runs the configured Agent CLI (`Settings · AI 模型`) in that directory (`internal/mr`). Agent CLI args support `{prompt}`/`{model}` placeholders (prompt appended when `{prompt}` is absent, `--model` added when `{model}` is absent); output may be plain text, simple JSONL deltas or Claude `stream-json`. Tasks queue FIFO and run one at a time; a new task can be submitted while another is running. Progress is broadcast with `mygo.NewEvent[mr.Task]("mr:progress")`, and tasks/reports live in `~/.x-nezha/db/mr.db`; tasks interrupted by an app exit are marked failed on startup.
- File drops arrive via `onFileDrop` from `mygo-runtime`, which supplies absolute paths DOM events lack.
- `Video.Fix` shells out to `ffmpeg -y -i <input> -c copy <output>` and writes `修复后_<name>` next to the input (`internal/ffmpeg`).
- `Share` stores history in the existing SQLite database at `~/.x-nezha/db/fileshare.db` and reads COS settings from `~/.x-nezha/fileshare-cos.json`.
- `Classics` reads `poetry.db` (located via `NEZHA_POETRY_DB`, `~/.x-nezha/`, app resources, the executable directory or the working directory). Dynasty and genre values are the browse tags; missing `pinyin` / `notes` / `translation` / `appreciation` are generated by the configured AI model and written back to the `poems` table (`internal/classics`). Works can be added and edited in-app through `Classics.Create` / `Classics.Update`; `Draft` content is stored line by line, and pinyin/translation must be empty or match the content line count. Search matches title/author as substrings and content ignoring whitespace and punctuation. Voice search records in the page (`src/lib/voice-recorder.ts`, Web Audio to 16 kHz WAV), transcribes through `Speech.Recognize` (`internal/asr`: cloud first — DeepSeek `/v1/tools/asr`, MiMo Chat ASR for `mimo-v2.5-asr`, OpenAI `/v1/audio/transcriptions` otherwise — with local `whisper-cli`/`whisper` fallback; the local ggml model may be given as a bare file name, resolved under `~/.x-nezha/models/`) and fills whichever of 正文/题目/作者 finds results; `mygo.config.ts` `macos.infoPlist.NSMicrophoneUsageDescription` is required for the macOS prompt. Cloud read-aloud uses DeepSeek `/v1/tools/tts` (voices `stella`/`tide`) for DeepSeek providers, OpenAI `/v1/audio/speech` otherwise, with MiMo chat TTS as the 404 fallback.
- `execpath` searches `PATH` first, then common install locations, and honors `NEZHA_FFMPEG` / `NEZHA_7Z` overrides.
- The Vite dev server is pinned to `127.0.0.1:1420` (`strictPort`); `mygo.config.ts` `devUrl` must match.
