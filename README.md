<div align="center">

<img src="resources/icon.png" width="112" height="112" alt="哪吒" />

<h1>哪吒 · 小能手</h1>

<p><strong>把开发者每天要重复的小事，收进一个桌面应用。</strong></p>

<p>古文赏析 · MR 分析 · 视频修复 · 文件分享 · 压缩加密 · 二维码 · 应用密钥 · JSON 格式化</p>

<p>
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" />
  <img alt="React" src="https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black" />
  <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-5.8-3178C6?logo=typescript&logoColor=white" />
  <img alt="MyGo" src="https://img.shields.io/badge/MyGo-1.0-6C5CE7" />
  <img alt="Bun" src="https://img.shields.io/badge/Bun-1.x-f9f1e1?logo=bun&logoColor=black" />
  <img alt="Platform" src="https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux-111827" />
</p>

</div>

---

## 为什么是「小能手」

日常开发里总有一些零散却绕不开的小任务：损坏的视频想抢救一下、文件想快速发给同事、临时资料想加个密码、一段 JSON 想看清结构……它们不值得为每个问题装一个 App，却足够打断思路。

**哪吒（小能手）** 是一个基于 **Go + React** 的本地桌面工具箱。所有能力都运行在本机，界面统一、开箱即用，常驻菜单栏 / 系统托盘，随手唤起，用完即走。

> 名字取自「哪吒」——三头六臂，什么小麻烦都能顺手解决。

## 能力矩阵

| 模块 | 它能做什么 | 依赖 |
| :--- | :--- | :--- |
| **古文赏析** | 以 `poetry.db` 古诗词库为数据源，可同时按朝代与体裁标签组合筛选后随机取篇，或按题目、作者、正文搜索（正文匹配忽略空白与标点），搜索弹窗内支持语音输入（说一句原文、题目或作者，识别后自动回落到能命中的字段）；支持新增与编辑作品；原文、拼音、注释、译文与赏析缺失时，用已配置的 AI 模型生成并缓存回数据库；可将作品导出为排版精美的图片或 PDF，自由选择附带拼音、注释、译文与赏析 | `poetry.db`；AI 需配置 |
| **MR 分析** | 选择本地仓库、目标分支与比对分支（默认 `master`），后台确认远程分支、建立独立 git worktree，并调用设置中配置的 Agent CLI（如 `claude`、`codex`、`gemini` 或 `logoscode`）对三点 diff 做资深工程师视角的代码评审；实时显示进度与流式报告，任务与报告持久化保存 | Agent CLI；`git` |
| **视频修复** | 用 `ffmpeg` 无损重封装（remux）损坏或无法播放的视频，结果输出为同目录下的 `修复后_<文件名>`，支持批量与实时进度 | `ffmpeg` |
| **文件分享** | 拖拽上传文件到腾讯云 COS，自动生成分享链接与二维码，内置本地上传历史，可一键删除云端文件 | 腾讯云 COS |
| **压缩加密** | 把文件或文件夹打包为 ZIP；检测到 `7z` 时优先使用 7z，支持 AES-256 加密（7z 模式下同时加密文件名） | `7z`（可选） |
| **二维码生成** | 任意文本 / 链接生成二维码，支持复制图片到剪贴板、保存为 PNG | — |
| **应用密钥** | 将输入的 app key 与随机 UUID 拼接后做 SHA-256，生成可复制的密钥摘要 | — |
| **JSON 格式化** | 校验并美化 JSON，带语法高亮，一键复制结果 | — |
| **设置中心** | 主题（跟随系统 / 浅色 / 深色）、自定义 `ffmpeg` 与 `7z` 路径、配置 COS 与 AI 模型（OpenAI 兼容 / Anthropic / Agent CLI）及 AI 代理，无需手改配置文件 | — |

> 古文赏析读取 `poetry.db`（`poems` 表至少包含 `title` / `dynasty` / `author` / `genre` / `content`）。应用依次在 `~/.x-nezha/`、应用资源目录、可执行文件目录与当前工作目录查找该文件，也可用 `NEZHA_POETRY_DB` 指定路径。首次选中某篇时，若 `pinyin`、`notes`、`translation`、`appreciation` 缺失且已配置 AI 模型，会生成并写回 `poems` 表，之后直接复用缓存。页面上也可新增或编辑作品，保存后写回 `poems` 表；拼音与译文需与原文逐行对应，留空则可稍后由 AI 生成。AI 请求默认走系统代理或 `HTTPS_PROXY`，也可在「设置 · AI 模型」中填写独立代理地址（如 `http://127.0.0.1:7897`）。

<details>
<summary><strong>界面与交互细节</strong></summary>

- 无边框沉浸式标题栏，毛玻璃面板与渐变背景，支持系统级明暗主题。
- 关闭主窗口不退出，应用驻留菜单栏 / 托盘，点击图标即可唤回。
- 内置「使用指南」窗口，帮助菜单与托盘均可打开。
- 拖拽即用：文件分享与压缩加密支持系统原生拖放，自动解析真实绝对路径。
- 所有长任务通过 `mygo.Channel` 流式回传进度，界面不假死。

</details>

## 技术架构

```mermaid
flowchart LR
  subgraph Renderer["前端 · React 19 + TypeScript + Glisse"]
    UI["页面与组件<br/>src/pages · src/components"]
    CLIENT["类型化绑定客户端<br/>src/mygo.ts"]
    UI --> CLIENT
  end

  subgraph Desktop["桌面层 · MyGo"]
    WIN["窗口 / 菜单 / 托盘 / 原生对话框"]
    BRIDGE["Go ⇄ TypeScript 绑定与 Channel"]
    WIN <--> BRIDGE
  end

  subgraph Core["后端 · Go 服务"]
    VIDEO["Video"]
    FILES["Files"]
    SHARE["Share"]
    ARCHIVE["Archive"]
    QR["QrCode"]
    DESKTOP["Desktop"]
    SETTINGS["Settings"]
  end

  CLIENT <--> BRIDGE
  BRIDGE <--> Core

  VIDEO --> FFMPEG["internal/ffmpeg<br/>+ execpath"]
  SHARE --> COS["internal/cos"]
  SHARE --> STORE["internal/store<br/>SQLite"]
  ARCHIVE --> ARC["internal/archive<br/>7z / AES-256 ZIP"]
```

**分层设计**

- **渲染层**：React + Glisse 组件库，页面按工具拆分；`src/mygo.ts` 由 `mygo generate` 自动生成，禁止手改。
- **桌面层**：MyGo 负责窗口、菜单、托盘、剪贴板、文件对话框等原生能力。
- **服务层**：每个工具对应一个 Go 服务（`service_*.go`），通过 MyGo 暴露为前端可直接调用的方法。
- **内核层**：`internal/*` 只放可独立测试的纯逻辑与外部集成，不依赖 UI。

## 项目结构

```text
nezha/
├── main.go                  # 应用生命周期、窗口、菜单、托盘与服务注册
├── service_*.go             # 绑定给前端的服务：Video / Files / QrCode / ...
├── internal/
│   ├── archive/             # 7z 与 AES-256 ZIP 压缩加密
│   ├── cos/                 # 腾讯云 COS 签名、上传、删除
│   ├── execpath/            # 可执行文件查找（PATH + 常见安装目录 + 环境变量）
│   ├── agentcli/            # 通用 Agent CLI 事件流封装（AI 问答与 MR 共用）
│   ├── mr/                  # MR 分析：git worktree、diff、评审 prompt 与任务存储
│   ├── ffmpeg/              # 修复后文件命名
│   └── store/               # 基于 SQLite 的上传历史
├── src/
│   ├── App.tsx              # 应用外壳与工具路由
│   ├── mygo.ts              # 自动生成的类型化客户端
│   ├── pages/               # 每个工具一个页面
│   ├── components/          # 共享 UI、Toast、图标
│   └── lib/                 # 与框架无关的工具函数
├── public/                  # 使用指南与静态资源
├── resources/               # 应用图标、托盘图标
├── docs/                    # 设计文档（NEP）
└── mygo.config.ts           # MyGo 应用配置
```

## 快速开始

### 环境要求

| 依赖 | 版本 / 说明 |
| :--- | :--- |
| [Bun](https://bun.sh/) | 1.x |
| [Go](https://go.dev/) | 1.27+ |
| `ffmpeg` | 需要位于 `PATH` 中；仅视频修复依赖 |
| `7z` | 可选；安装后压缩优先使用 7z |

> MyGo 需要 `CGO_ENABLED=0`。

### 本地开发

```bash
bun install
bun run dev
```

`bun run dev` 会先由 `mygo dev` 生成前端绑定 `src/mygo.ts`，随后启动 Vite（`http://127.0.0.1:1420`）与桌面窗口。

### 构建与发布

```bash
bun run build
```

产物输出到 `build/`。

macOS 上使用 `osascript` 将产物安装到 `/Applications` 的方式见 [docs/macos-install.md](docs/macos-install.md)。

### 常用命令

| 命令 | 说明 |
| :--- | :--- |
| `bun run dev` | 开发模式：生成绑定 + Vite + 桌面窗口 |
| `bun run build` | 构建生产可执行文件 |
| `bun run generate` | 仅重新生成 `src/mygo.ts` |
| `bun run dev:web` | 仅启动前端 Vite |
| `bun run build:web` | 前端类型检查 + 打包 |
| `bun run typecheck` | 前端类型检查 |
| `go test ./...` | 运行 Go 测试 |

## 数据与配置

应用数据统一保存在 `~/.x-nezha/`，与历史版本兼容：

```text
~/.x-nezha/
├── db/fileshare.db          # 文件分享上传历史（SQLite）
├── db/mr.db                 # MR 分析任务与报告（SQLite）
├── mr/tasks/task-<id>/      # 每次分析的 worktree、review.diff 与 report.md
├── fileshare-cos.json       # 腾讯云 COS 配置（含密钥，权限 0600）
└── settings.json            # ffmpeg / 7z 自定义路径
```

**可执行文件查找顺序**

1. 应用设置中配置的路径（最高优先级）。
2. 环境变量 `NEZHA_FFMPEG` / `NEZHA_7Z`。
3. 系统 `PATH`。
4. 常见安装目录（如 macOS 的 Homebrew、Windows 的 7-Zip / ffmpeg 安装目录等）。

> 密钥与配置文件只保存在本机，不会上传到除你配置的 COS 之外的任何地方。

## 测试

```bash
go test ./...
bun run typecheck
```

Go 测试集中在纯逻辑与外部集成包（`internal/ffmpeg`、`internal/execpath`、`internal/cos` 等），测试使用 `t.TempDir()` 与 `t.Setenv()`，不会触碰真实的 `~/.x-nezha` 数据。

## 设计文档

| 文档 | 主题 |
| :--- | :--- |
| [NEP-2](docs/nep-2.md) | JSON 字符串格式化 |
| [NEP-3](docs/nep-3.md) | 文件分享（腾讯云 COS） |
| [NEP-6](docs/nep-6.md) | 压缩加密 |
| [NEP-7](docs/nep-7.md) | 应用 secret 哈希 |
| [NEP-8](docs/nep-8.md) | MR 分析（后台代码评审） |
| [NEP-10](docs/nep-10.md) | 古文赏析 · 语音搜索 |

## 贡献

1. 修改 Go 服务后，务必执行 `bun run generate` 更新 `src/mygo.ts`，不要手改生成文件。
2. 提交前至少跑通 `go test ./...` 与 `bun run typecheck`。
3. 提交信息保持简洁，中文或英文均可。

---

<div align="center">

<img src="resources/icon.png" width="40" height="40" alt="哪吒 · 小能手" />

<sub><strong>哪吒 · 小能手</strong> — 少装一个 App，多留一点专注。</sub>

</div>
