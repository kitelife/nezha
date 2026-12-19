# NEP-10: 古文赏析 · 语音搜索 — Design Spec

## Summary

为「古文赏析」的搜索弹窗新增语音输入：点击「语音」按钮开始录音，再点停止（最长 15 秒自动停止），录音识别成文字后自动按 正文 → 题目 → 作者 的顺序搜索，命中即把文字填入对应字段并展示结果。识别引擎云端为主（OpenAI 兼容 `/v1/audio/transcriptions`，复用设置里的 AI 服务，默认模型 `whisper-1`），云端不可用或失败时回退到本地 whisper 命令行。

## 方案选型

| 选项 | 结论 |
|---|---|
| Web Speech API | 弃用：WKWebView 下不可用 |
| 页面 `MediaRecorder` 录 `audio/mp4` | 不采用：本地 whisper 需要 wav，还得依赖 ffmpeg 转码 |
| Go 侧 ffmpeg avfoundation 录音 | 不采用：强依赖 ffmpeg，且麦克风权限会归到 ffmpeg 而不是应用 |
| 页面 Web Audio 采集 + 自编码 16 kHz 单声道 PCM16 WAV | **采用**：零新依赖，云端接口与 whisper-cli 都直接接受；附带电平条所需的分块数据 |
| 云端 `whisper-1` / MiMo `mimo-v2.5-asr` / DeepSeek `tools/asr` 为主 + 本地 `whisper-cli` / `whisper` 兜底 | **采用**：复用已有 AI 配置（DeepSeek 服务走 `/v1/tools/asr`，MiMo 自动用 `mimo-v2.5-asr`，其余走 `/v1/audio/transcriptions`），离线/无转写能力的服务仍可用 |

## 架构

```
搜索弹窗「语音」按钮
   │ startRecording()（Web Audio → 16 kHz PCM16 WAV，最长 15s）
   ▼
Speech.recognize(base64(wav), "zh")                       service_speech.go
   │                                                          │
   │  云端优先：ai.Client.Transcribe ── POST {base}/v1/audio/transcriptions
   │  失败回退：internal/asr 本地 whisper CLI（临时 speech.wav）
   ▼
{ text, engine } ──▶ 依次用 正文 / 题目 / 作者 调 Classics.Search
                     第一个有命中的字段胜出，填入并展示结果
```

## 后端结构

```
internal/ai/
  ai.go           新增 Client.Transcribe(ctx, cfg, audio, filename, model, language)
                  与 transcribeURL；复用 do/StatusError，并遵循 AI 代理设置
internal/asr/
  asr.go          Recognize：云端优先、本地兜底；Result{Text, Engine}
                  whisper-cli（whisper.cpp）与 whisper（OpenAI CLI）两种参数约定
service_speech.go SpeechTranscript{Text, Engine}、Speech.Recognize
service_settings.go SpeechSettings 增 recognize_model / whisper_command / whisper_model
```

### 识别细节

- 云端：`ai.Client.Transcribe` 按服务能力分三种协议：
  - **DeepSeek ASR**（provider base URL 含 `deepseek`）：`POST {base}/v1/tools/asr`，`multipart/form-data` 的 `file` 字段传 16 位 PCM WAV（或 Ogg Opus）；无模型与语种参数（语种由服务端自动识别），文件上限 8 MiB、时长上限 120 秒；响应取 `text`（`{request_id, text, duration_ms}`）。
  - **OpenAI 标准转写**：`POST {base}/v1/audio/transcriptions`，`multipart/form-data` 字段 `file`（`speech.wav`）、`model`（默认 `whisper-1`）、`language`（默认 `zh`）、`response_format=json`；响应取 `text`。
  - **MiMo Chat ASR**（`mimo-v2.5-asr`）：`POST {base}/v1/chat/completions`，`messages` 为单条 user 消息、`content` 为 `{"type":"input_audio","input_audio":{"data":"data:audio/wav;base64,..."}}`，`asr_options.language` 传 `zh`（支持 `auto` / `zh` / `en`）；响应取 `choices[0].message.content`。仅支持 wav / mp3，Base64 后上限 10 MB。
  - 路由规则：provider base URL 含 `deepseek` → DeepSeek tools/asr；含 `xiaomimimo`，或模型名以 `mimo` 开头且含 `asr` → MiMo Chat ASR；模型留空时 MiMo 服务默认 `mimo-v2.5-asr`，其他服务默认 `whisper-1`。其他服务若 `/v1/audio/transcriptions` 返回 404，自动回退到 Chat ASR 并记住该 provider+model 组合（与云端 TTS 的 404 回退一致）。
  - 仅支持 `openai` 风格 provider；`AI.Engine == logoscode` 时直接走本地。
- 本地：`Whisper` 配置为空时先找 `whisper-cli` 再找 `whisper`，也支持 `NEZHA_WHISPER` 覆盖（`execpath.LookOverride`）。文件名含 `whisper-cli` / `whisper-cpp` 按 whisper.cpp 调用：`-m <ggml 模型> -f speech.wav -l zh -nt -otxt`，读取 `speech.wav.txt`（兼容 `speech.txt`）；否则按 OpenAI `whisper` 调用：`speech.wav --model <base|模型名> --language zh --output_format txt --output_dir <tmp>`，读取 `speech.txt`。
- 两条路都失败时返回合并错误「语音识别失败：云端：…；本地：…」，方便判断该配 AI 还是该装 whisper。
- 输入上限 8 MiB（15 秒 16 kHz 单声道 PCM16 ≈ 480 KB），base64 允许 `data:` 前缀。
- 本地模型选型与下载见 [whisper-models.md](whisper-models.md)。

## 前端结构

```
src/lib/voice-recorder.ts   startRecording / wavToBase64
    采集：getUserMedia → AudioContext → ScriptProcessorNode(4096)
    电平：分块 RMS 归一化后回调 onLevel
    输出：合并 Float32 → 线性插值重采样到 16 kHz → PCM16 → 44 字节 WAV 头
src/pages/Classics.tsx      搜索弹窗新增「语音」按钮与状态机
    idle → starting（等待授权）→ recording（电平条 + 计时）→ recognizing（识别中）
    停止后：Speech.recognize → 空文本提示 → voiceSearch 回落搜索
```

- 字段回落：按 `正文 → 题目 → 作者` 依次调用 `Classics.Search`，第一个 `hits.length > 0` 的字段胜出；命中后把识别文本写入该输入框并清空另外两个（避免与手填条件混成 AND）。三者都无命中时按正文填入并展示空结果，方便用户修改后重试。
- 自动停止：`startRecording` 的 `maxDurationMs = 15000` 到时回调 `onAutoStop`，页面调用同一个 `finishVoice()` 路径。
- 取消：关闭弹窗、点击结果、组件卸载都会 `cancelVoice()`（令牌自增使未完成的 `getUserMedia` 授权回来后自动丢弃 recorder）。

## 权限与隐私

- mygo 的信任页面（应用自身页面）调用 `getUserMedia` 默认获准，无需 `SetPermissionHandler`。
- 必须在 `mygo.config.ts` 的 `macos.infoPlist` 写入 `NSMicrophoneUsageDescription`，否则 macOS 会在首次采集时结束应用进程；需要重新构建应用生效。
- 首次采集时 macOS 弹应用级授权框；拒绝后错误 toast 引导到「系统设置 → 隐私与安全性 → 麦克风」。
- 录音只在内存中编码为 WAV；云端路径把音频发送到用户配置的 AI 服务商，本地路径不出本机。日志只记引擎、字节数、字数与耗时，不记识别文本。

## 失败模式

| 场景 | 表现 |
|---|---|
| 未授权麦克风 | toast：麦克风权限被拒绝，提示去系统设置 |
| 无麦克风 / 被占用 | toast：未找到可用的麦克风 / 麦克风被其他程序占用 |
| 录音为空或过短 | 识别结果为空 → toast「没有识别到内容，请再说一次」 |
| 云端未配置或非 openai 风格 | 自动回退本地 whisper |
| 云端与本地都失败 | toast 合并错误（云端原因 + 本地原因） |
| 识别文本三个字段都搜不到 | 文本落入正文框，显示「没有找到与正文「…」匹配的作品」 |

## 测试

- `internal/ai/ai_test.go`：`Transcribe` 的 multipart 字段与默认值、URL 拼接、非 openai 风格拒绝、空音频、空文本、400 错误透传。
- `internal/asr/asr_test.go`：云端优先、云端失败回退 whisper-cli（校验参数）、OpenAI `whisper` 参数约定、两者都失败时的合并错误、空音频。
- `service_speech_test.go`：`Recognize` 的非法 base64、空音频、超限音频校验（不触网、不依赖 whisper）。
- 前端无测试框架；录音与交互需在 macOS 上手动验证首次授权、三种命中路径、空识别、拒绝权限、15 秒自动停止与关闭弹窗中断。
