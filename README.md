# ![](resources/icon.png) NeZha（哪吒）

- 基于 [MyGo](https://github.com/egoist/mygo)（Go 桌面框架）+ React + TypeScript 实现。
- 包管理器使用 [Bun](https://bun.sh/)。
- 推荐开发环境：[VS Code](https://code.visualstudio.com/) + Go 插件 + [ESLint](https://marketplace.visualstudio.com/items?itemName=dbaeumer.vscode-eslint)

## 环境要求

- Bun 1.x
- Go 1.27+
- `ffmpeg` 在系统 PATH 中（视频修复依赖）
- `7z`（可选，安装后压缩加密优先使用 7z）

## 启动现场开发环境

```bash
bun install
bun run dev
```

`bun run dev` 会先由 `mygo dev` 生成前端绑定 `src/mygo.ts`，再启动 Vite（`http://127.0.0.1:1420`）与桌面窗口。

## 构建可执行文件

```bash
bun run build
```

## 常用脚本

| 命令 | 说明 |
|------|------|
| `bun run dev` | MyGo 开发模式（生成绑定 + Vite + 桌面窗口） |
| `bun run build` | 构建生产可执行文件 |
| `bun run generate` | 仅重新生成 `src/mygo.ts` |
| `bun run dev:web` | 仅启动前端 Vite |
| `bun run build:web` | 前端类型检查 + 打包 |
| `bun run typecheck` | 前端类型检查 |
| `go test ./...` | 运行 Go 测试 |
