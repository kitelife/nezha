# 本地 Whisper 模型选择（古文赏析 · 语音搜索）

- 日期：2026-12-19
- 适用：古文赏析语音搜索的本地 whisper 兜底（`internal/asr`），或 OpenAI `whisper` CLI

本地 whisper 只作兜底，本需求每次识别最长 15 秒。核心原则：**选多语言（multilingual）模型，不要选带 `.en` 的英文专用模型**，`.en` 模型对中文识别效果极差。

## 推荐（macOS / Apple Silicon）

| 模型文件 | 大小 | 适用场景 | 15 秒音频耗时（M 系列约） |
|---|---|---|---|
| `ggml-large-v3-turbo-q5_0.bin` | ≈ 574 MB | **首选**：中文准确率最好、量化后体积小、速度快 | 约 1–2 秒 |
| `ggml-large-v3-turbo-q8_0.bin` | ≈ 874 MB | 对准确率更敏感时可选用 | 约 2–3 秒 |
| `ggml-small-q5_0.bin` | ≈ 182 MB | **平衡之选**：体积小、速度快，古诗短句够用 | 约 0.5–1 秒 |
| `ggml-small.bin` | ≈ 466 MB | 同上，未量化，速度略慢 | 约 1 秒 |
| `ggml-base.bin` | ≈ 142 MB | 低配或 Intel 机型 | 约 0.3–0.5 秒，中文生僻字与作品名易错，不推荐 |

`large-v3-turbo` 是 Whisper 的多语言 turbo 版本（非英文专用），中文识别明显好于 `medium`，且比 `large-v3` 快很多，优先考虑。

## 下载（whisper.cpp，ggml 文件）

```bash
brew install whisper-cpp          # 提供 whisper-cli 命令
mkdir -p ~/.x-nezha/models
curl -L -o ~/.x-nezha/models/ggml-large-v3-turbo-q5_0.bin \
  https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin
# 国内网络可换镜像 https://hf-mirror.com/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin
```

## 在设置页填写（设置 → 语音搜索识别）

- **本地 Whisper 命令**：留空自动查找 `whisper-cli`；也可填 `/opt/homebrew/bin/whisper-cli` 等绝对路径，或设置环境变量 `NEZHA_WHISPER`。
- **本地 Whisper 模型**：填 `ggml-large-v3-turbo-q5_0.bin` 即可，程序自动在 `~/.x-nezha/models/` 下查找并拼出绝对路径；也可填完整路径（支持 `~` 开头），如 `/Users/<你>/.x-nezha/models/ggml-large-v3-turbo-q5_0.bin`。
  使用 `whisper-cli` 时必填：程序以 `-m <模型文件> -f speech.wav -l zh -nt -otxt` 调用。

## 使用 OpenAI `whisper` 命令行时

不填文件路径，改填模型名：`base`（默认）、`small`、`medium`、`large-v3-turbo`，首次运行由 CLI 自行下载。在「本地 Whisper 模型」中填 `small` 或 `large-v3-turbo` 即可。

## 其他说明

- 可替换为社区中文微调版（如 Belle 系列的 ggml 文件）：只要是与 Whisper 架构兼容的 ggml 模型文件，程序按同一方式调用，直接在设置里换文件名或路径即可。
- 程序固定向 whisper 传 `-l zh`（中文），无需额外设置语言。
- 若已配置支持 `/v1/audio/transcriptions` 的 openai 风格云端模型、DeepSeek（走 `/v1/tools/asr`，自动识别语种）或 Xiaomi MiMo 服务（默认模型 `mimo-v2.5-asr`，走 chat 接口的 input_audio 格式），本地模型只在云端失败时才被调用，不必追求最大模型。
