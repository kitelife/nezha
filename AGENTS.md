# Repository Guidelines

## Project Structure & Module Organization

NeZha (哪吒 / 小能手) is a Tauri v2 desktop app for video repair via `ffmpeg`. The frontend is React + TypeScript + Ant Design; the backend is Rust.

```
src/                  # Frontend (React + Vite)
  App.tsx             # Main UI component
  App.css             # Styles
  main.tsx            # Entry point
  assets/             # Static assets
src-tauri/            # Backend (Rust / Tauri)
  src/lib.rs          # Tauri commands (e.g. fix_video)
  src/main.rs         # App entry point
  capabilities/       # Tauri permission configs
  icons/              # App icons
  tauri.conf.json     # Tauri app configuration
public/               # Vite public assets
```

## Build, Test, and Development Commands

- `pnpm tauri dev` — Start the live dev environment (Vite dev server + Tauri window with hot reload).
- `pnpm tauri build` — Build a production executable (runs `tsc && vite build` then compiles Rust).
- `pnpm dev` — Run the Vite frontend only (no Tauri shell).
- `pnpm build` — Type-check and bundle the frontend only (`tsc && vite build`).

**Prerequisites:** Node.js, pnpm, Rust toolchain, and `ffmpeg` installed on `PATH`.

## Coding Style & Naming Conventions

- **TypeScript/React:** 2-space indentation, functional components with hooks, single-file components in `src/`.
- **Rust:** Standard `rustfmt` formatting, Tauri commands annotated with `#[tauri::command]`, snake_case for functions and variables.
- **Imports:** Group by external → internal; use named imports from Ant Design.
- No linter is currently configured; follow existing patterns in the codebase.

## Testing Guidelines

No test framework is set up yet. When adding tests:

- Frontend: prefer Vitest (already compatible with Vite).
- Rust: use `cargo test` in `src-tauri/`.
- Place Rust tests in the same file under `#[cfg(test)] mod tests`.

## Commit & Pull Request Guidelines

- Commit messages are brief and in Chinese or English (e.g. `fix`, `update`, `初步完成`).
- Keep messages concise and descriptive of the change.
- PRs should include a short description of what changed and why.

## Architecture Notes

- The app exposes Rust functions to the frontend via Tauri's `invoke` IPC (e.g. `invoke("fix_video", {input, output})`).
- The `fix_video` command shells out to `ffmpeg -y -i <input> -c copy <output>`; ensure `ffmpeg` is available at runtime.
- Tauri plugins used: `dialog` (file picker), `os` (platform detection), `opener` (open URLs/files).
- The Vite dev server runs on port `1420` (strict) as required by Tauri.
