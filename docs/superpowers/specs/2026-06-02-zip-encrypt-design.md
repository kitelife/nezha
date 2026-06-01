# NEP-6: 压缩加密 — Design Spec

## Summary

Add a new feature page that lets users compress and optionally encrypt a folder. Detects whether 7z is installed on the system at runtime; uses 7z if available, falls back to ZIP (Rust `zip` crate) otherwise.

## UI

```
┌─────────────────────────────────────────────────┐
│  [Drop zone: 拖拽文件夹到此处 / 点击选择文件夹]    │
│  已选择: /path/to/MyFolder                       │
├─────────────────────────────────────────────────┤
│  压缩包名称: [MyFolder              ] .7z/.zip   │
│  存放位置:   [/same/dir             ] [选择...]  │
│  □ 加密压缩 (需要密码)                           │
│  密码:       [········               ]           │
├─────────────────────────────────────────────────┤
│              [ 开始压缩 ]                        │
│  进度: ████████████░░░░░░ 60%                    │
└─────────────────────────────────────────────────┘
```

- **Drop zone**: HTML5 drag-and-drop + click to open native folder dialog
- **Archive name**: Editable text input, prefilled with the selected folder name
- **Output directory**: Text input + button opening native folder dialog (defaults to source folder's parent directory)
- **Encryption toggle**: Checkbox that reveals a password input when checked
- **Compress button + progress bar**: Feedback during compression

## Menu

New menu item with key `'8'`, icon `FileZipOutlined`, label `'压缩加密'`. Placed first in `menuItems`.

## Component

`src/ZipEncrypt.tsx` — single-file functional component, following existing patterns.

## Rust Backend

Two new `#[tauri::command]` functions in `src-tauri/src/lib.rs`:

### `detect_7z() -> bool`
Runs `which 7z` (Unix) or `where 7z` (Windows) to detect if 7z is installed on PATH.

### `compress_folder(source: String, output: String, password: String, use_7z: bool) -> Result<String, String>`
- **7z path** (`use_7z == true`): Shell out to `7z a -p<password> -mhe=on <output> <source>` via `std::process::Command` — same pattern as existing `fix_video`.
- **ZIP path** (`use_7z == false`): Use the Rust `zip` crate with optional AES encryption. Walk the source directory recursively, add each entry to the ZIP archive.
- Returns `"success"` or error message.

## Data Flow

1. `App.tsx` renders `<ZipEncrypt/>` when `currentMenu === '8'`
2. `ZipEncrypt` calls `detect_7z()` on mount to determine extension (`.7z` vs `.zip`)
3. User drops or selects a folder → folder path extracted, archive name prefilled
4. User configures output dir, encryption, password; clicks "开始压缩"
5. Frontend calls `compress_folder({ source, output, password, use_7z })`
6. Result shown via Ant Design `message.useMessage()`

## Dependencies

- **Cargo**: `zip` crate with `aes` feature (for ZIP fallback with encryption)
- **npm**: No new dependencies (uses existing `@ant-design/icons` for `FileZipOutlined`)

## Capabilities

Add drag-drop event listener permission to `src-tauri/capabilities/default.json`.

## Edge Cases

- **Empty folder**: Warn user, skip compression
- **7z not installed + large folder**: ZIP still works; user gets `.zip` instead of `.7z`
- **File permission errors**: Caught in Rust, returned as error string to frontend
- **Invalid output path**: Checked before compression begins
