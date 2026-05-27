# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

NeZha (哪吒) is a Tauri v2 desktop utility app. Window title: "小能手". App identifier: `com.xiayf.nezha`.

## Commands

- `pnpm tauri dev` — Full dev environment (Vite on port 1420 + Tauri window, hot reload).
- `pnpm tauri build` — Production build (runs `tsc && vite build`, then compiles Rust).
- `pnpm dev` — Frontend-only Vite dev server (no Tauri shell).
- `cargo test` in `src-tauri/` — Run Rust unit tests. Tests live in `lib.rs` under `#[cfg(test)] mod tests`.

Prerequisites: Node.js, pnpm, Rust toolchain, `ffmpeg` on `PATH`.

## Architecture

```
Frontend (React 19 + TypeScript + Vite 7 + Ant Design 5)
    │
    │  invoke("command_name", { args })   ← @tauri-apps/api/core
    ▼
Backend (Rust, src-tauri/src/lib.rs)
    │
    ├── ffmpeg (shelled out via std::process::Command)
    └── ~/.x-nezha/   (app config directory, auto-created)
        └── cc_model_providers.json
```

**IPC pattern:** All frontend↔backend communication goes through Tauri's `invoke()`. Rust commands are annotated with `#[tauri::command]` and registered in the `generate_handler![]` macro in `lib.rs`. Command names in `invoke()` use `snake_case` matching the Rust function name exactly.

**Menu routing:** `App.tsx` uses a `currentMenu` state string (`'1'`, `'2'`, `'3'`) to conditionally render feature components — no router library. Each feature is a single-file component in `src/`.

**Tauri capabilities** are declared in `src-tauri/capabilities/default.json`. When adding a new Tauri plugin, add its permission there and register the plugin init in `lib.rs` `run()`.

**Vite dev server must run on port 1420** — `tauri.conf.json` sets `devUrl: "http://localhost:1420"` strictly.

## Current Features

| Menu key | Component | Rust commands used |
|----------|-----------|-------------------|
| `1` — 视频修复 | `FixVideoForm` (in `App.tsx`) | `fix_video` — shells out to `ffmpeg -y -i <in> -c copy <out>` |
| `2` — 二维码生成 | `QrCodeGenerator.tsx` | `save_image` — decodes base64 PNG and writes to disk |
| `3` — CC模型切换 | `CcModelSwitch.tsx` | `read_cc_model_providers`, `save_cc_model_providers`, `switch_cc_model_provider`, `get_current_cc_model_provider` |

**CC model switching** reads/writes `~/.claude/settings.json` directly — it replaces the `env.ANTHROPIC_*` keys with values from the selected provider. The current provider is detected by matching `ANTHROPIC_BASE_URL`.

## Conventions

- UI text is in Chinese; error/warning messages shown via `message.useMessage()` from Ant Design.
- Frontend components: single-file in `src/`, 2-space indent, functional components with hooks.
- Rust: `rustfmt` formatting, new commands go in `lib.rs` (single file), register in `generate_handler![]`.
- Commit messages: brief, Chinese or English.
