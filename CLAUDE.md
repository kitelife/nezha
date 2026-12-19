# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

NeZha (哪吒) is a MyGo desktop utility app. Window title: "小能手". App identifier: `com.xiayf.nezha`. The backend is Go (github.com/egoist/mygo); the frontend is React 19 + TypeScript + Vite 7 using the [Arc (uiarc)](https://uiarc.dev) component library, vendored under `src/components/arc` and themed by `foundation.css`.

## Commands

- `bun run dev` — `mygo dev`: regenerate `src/mygo.ts`, start Vite on `127.0.0.1:1420`, open the window.
- `bun run build` — `mygo build`: production executable.
- `bun run generate` — Regenerate the typed client after changing bound services.
- `bun run dev:web` — Frontend-only Vite dev server.
- `bun run build:web` / `bun run typecheck` — Frontend type check + bundle (or check only).
- `go test ./...` — Go tests.

Prerequisites: Bun 1.x, Go 1.21+, `ffmpeg` on `PATH`; `7z` optional. MyGo builds with `CGO_ENABLED=0`.

## Architecture

```
Frontend (React + TypeScript + Vite + Arc/uiarc)
    │
    │  generated client in src/mygo.ts  ← mygo-runtime
    ▼
Backend (Go, package main)
    │
    ├── mygo.Bind services (service_*.go)
    ├── ffmpeg / 7z (shelled out via os/exec)
    └── ~/.x-nezha/   (legacy data directory, auto-created)
        ├── fileshare-cos.json
        └── db/fileshare.db
```

**UI kit:** Arc components are vendored source under `src/components/arc/<id>/` (Button, Input, Textarea, Select, Switch, Dialog, ToastStack, SegmentedControl, ChipGroup, EmptyState, Progress, PasswordField, SearchField, ...). They read semantic CSS variables from `src/components/arc/foundation.css`; `src/lib/motion-tokens.ts` holds the shared motion presets. Vendored files are ours to edit, but prefer changing tokens over hard-coded colors. The `@/*` alias maps to `src/*` in both `tsconfig.json` and `vite.config.ts`.

**IPC pattern:** Services in `service_*.go` are registered with `mygo.Bind(...)` in `main.go`. Exported methods become lowerCamelCase functions in `src/mygo.ts` (`Fix` → `Video.fix`). Go errors reject the page promise with `CallError`; format them with `errorMessage` from `src/errors.ts`.

**Streaming:** long-running methods take `*mygo.Channel[T]`; the page constructs `new Channel<T>((value) => ...)` from `mygo-runtime`. Closing the channel cancels the method context.

**Drag and drop:** use `onFileDrop` from `mygo-runtime`; DOM drop events do not carry absolute paths.

**Navigation:** `App.tsx` renders a floating bottom dock with four primary tabs (`classics`, `share`, `qr`, `more`) and a settings gear in the title bar. The `more` tab opens a secondary tray (`video`, `zip`, `key`, `json`); tab icons sit above their labels. Pages stay mounted and are hidden with the `hidden` attribute — no router library. The native menu opens the guide window from Go (`openGuideWindow` in `main.go`).

**Do not edit `src/mygo.ts`:** change the Go service, then run `bun run generate`.

**Vite dev server** is pinned to `127.0.0.1:1420` with `strictPort`; `mygo.config.ts` `devUrl` must match.

## Current Features

| Dock key | Component | Go service methods |
|----------|-----------|--------------------|
| `classics` — 古文赏析 | `Classics.tsx` | `Classics.tags/random/get/search/create/update/generateAids/ask/export`, `Speech.speak/pause/resume/stop/setSpeed/voices/recognize`, `Settings.load` |
| `share` — 文件分享 | `FileShare.tsx` | `Share.upload/list/delete`, `Files.pickFile` |
| `qr` — 二维码生成 | `QrCodeGenerator.tsx` | `QrCode.save` (dialog + PNG write), `Desktop.copyImage` |
| `video` (更多) — 视频修复 | `VideoFix.tsx` | `Video.fix` — `ffmpeg -y -i <in> -c copy <out>`, streams `FixProgress` |
| `zip` (更多) — 压缩加密 | `ZipEncrypt.tsx` | `Archive.detect7z/compress`, `Files.pickFile/pickFolder`, `Desktop.openFolder` |
| `key` (更多) — 应用密钥 | `SecretHash.tsx` | `Desktop.copyText` |
| `json` (更多) — JSON 格式化 | `JsonFormatter.tsx` | `Desktop.copyText` |
| `settings` — 设置 | `Settings.tsx` | `Settings.load/save`, `Files.pickFile` |

## Conventions

- UI text is in Chinese; report results and errors with `useToast().show(kind, text)` from `src/components/Toast.tsx` (backed by the Arc ToastStack).
- Frontend pages are single-file components in `src/pages/`; vendored Arc components live in `src/components/arc/`. 2-space indent, functional components with hooks.
- Go: `gofmt`; bound services live in `service_*.go` under `package main`; logic that can be tested alone goes in `internal/`.
- Tests: `<name>_test.go` in the same package, using `t.TempDir()`/`t.Setenv()`.
- Commit messages: brief, Chinese or English.
