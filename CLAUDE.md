# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

NeZha (哪吒) is a MyGo desktop utility app. Window title: "小能手". App identifier: `com.xiayf.nezha`. The backend is Go (github.com/egoist/mygo); the frontend is React 19 + TypeScript + Vite 7 + Ant Design 5.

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
Frontend (React + TypeScript + Vite + Ant Design)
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

**IPC pattern:** Services in `service_*.go` are registered with `mygo.Bind(...)` in `main.go`. Exported methods become lowerCamelCase functions in `src/mygo.ts` (`Fix` → `Video.fix`). Go errors reject the page promise with `CallError`; format them with `errorMessage` from `src/errors.ts`.

**Streaming:** long-running methods take `*mygo.Channel[T]`; the page constructs `new Channel<T>((value) => ...)` from `mygo-runtime`. Closing the channel cancels the method context.

**Drag and drop:** use `onFileDrop` from `mygo-runtime`; DOM drop events do not carry absolute paths.

**Menu routing:** `App.tsx` uses a `currentMenu` state string (`'1'`, `'2'`, `'5'`, ...) to conditionally render feature components — no router library. The native menu opens the guide window from Go (`openGuideWindow` in `main.go`).

**Do not edit `src/mygo.ts`:** change the Go service, then run `bun run generate`.

**Vite dev server** is pinned to `127.0.0.1:1420` with `strictPort`; `mygo.config.ts` `devUrl` must match.

## Current Features

| Menu key | Component | Go service methods |
|----------|-----------|--------------------|
| `1` — 视频修复 | `FixVideoForm` (in `App.tsx`) | `Video.fix` — `ffmpeg -y -i <in> -c copy <out>`, streams `FixProgress` |
| `2` — 二维码生成 | `QrCodeGenerator.tsx` | `QrCode.save` (dialog + PNG write), `Desktop.copyImage` |
| `5` — 文件分享 | `FileShare.tsx` | `Share.upload/list/delete`, `Files.pickFile` |
| `4` — JSON 格式化 | `JsonFormatter.tsx` | `Desktop.copyText` |
| `8` — 压缩加密 | `ZipEncrypt.tsx` | `Archive.detect7z/compress`, `Files.pickFile/pickFolder`, `Desktop.openFolder` |
| `9` — 应用密钥 | `SecretHash.tsx` | `Desktop.copyText` |

## Conventions

- UI text is in Chinese; error/warning messages shown via `message.useMessage()` from Ant Design.
- Frontend components: single-file in `src/`, 2-space indent, functional components with hooks.
- Go: `gofmt`; bound services live in `service_*.go` under `package main`; logic that can be tested alone goes in `internal/`.
- Tests: `<name>_test.go` in the same package, using `t.TempDir()`/`t.Setenv()`.
- Commit messages: brief, Chinese or English.
