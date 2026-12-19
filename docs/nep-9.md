# NEP-9: 古文赏析 · 语音朗读 — Design Spec

## Summary

为「古文赏析」新增语音朗读：可选朗读原文（含标题、作者、朝代）、译文与赏析，每部分整体一次请求合成，朗读区块高亮，播放可控（播放/暂停/停止/语速）。TTS 提供双引擎：系统离线引擎（macOS `say`）与云端引擎（OpenAI 兼容 `/v1/audio/speech`，复用设置中已有的 AI provider 配置）。合成结果按内容哈希缓存到本地，二次朗读秒级响应。

## 方案选型

| 选项 | 结论 |
|---|---|
| 前端 Web Speech API | 弃用：WKWebView 下 `speechSynthesis` 不可靠、无法精确控制与区块高亮 |
| Go 后端合成 + mygo `audio` 包播放 | **采用**：零新依赖（mygo v1.0.0-beta.6 自带 `audio`，purego 实现，兼容 `CGO_ENABLED=0`），Player 提供 Play/Pause/Stop/Seek/SetSpeed/SetVolume/OnEnd，支持 wav/mp3/flac 解码 |
| 仅云端 TTS | 不采用：离线场景不可用，作为可选引擎并存 |

## 架构

```
前端 Classics.tsx ──Speech.speak(lines, opts, channel)──▶ Speech 服务 (service_speech.go)
   ▲ 区块高亮 / 播放控制                                        │ 逐段: internal/tts 合成 (wav)
   └── mygo.Channel[SpeechProgress] ◀── mygo/audio 播放 ◀──────┘ 系统 say / 云端 /v1/audio/speech
                                        缓存 ~/.x-nezha/tts/<sha256>.wav
```

朗读段由前端按所选范围拼装：原文段（标题、作者朝代 + `work.content` 整体）、译文段（`work.translation` 整体）、赏析段（`work.appreciation` 整体），每段携带来源（`content`/`translation`/`appreciation`），用于把 progress 映射回对应区块做高亮。

## 后端结构

```
internal/tts/
  tts.go       Manager：合成入口 + 磁盘缓存（sha256(engine|voice|rate|text) → wav）
  system.go    系统引擎：macOS say / Windows 占位 / Linux 占位；SystemVoices 解析 say -v '?'
  cloud.go     云端引擎：ai.Client.Speech，POST /v1/audio/speech
internal/ai/
  ai.go        新增 Client.Speech(ctx, p, input, model, voice)（复用 do/代理逻辑）
service_speech.go   Speech 绑定服务 + 单例播放器
```

### internal/tts

- `Options{Engine: "system"|"cloud", Voice, Rate, Model}`。
- 缓存目录 `~/.x-nezha/tts/`，key 为 `sha256(engine|voice|rate|text)`；写临时文件后原子重命名；条目超过上限（默认 200）时按 mtime 淘汰最旧的。
- 系统引擎：
  - macOS：`say -v <voice> -r <rate> --data-format=LEI16@22050 -o <tmp.wav>`，经 `execpath.Look("say")` 查找，天然支持 `NEZHA_SAY` 覆盖；`SystemVoices()` 解析 `say -v '?'` 输出中的 `zh_` 行。
  - Windows / Linux：占位实现，返回明确的「暂不支持」错误，不阻塞其他平台。
- 云端引擎：
  - 复用 `internal/ai` 配置，仅 `style=openai` 的 provider 可用；
  - `internal/ai` 新增 `Client.Speech(ctx, p Provider, input, model, voice string) ([]byte, error)`：先 POST `<base>/v1/audio/speech`（`{model, input, voice, response_format: "wav"}`）；返回 404 时自动回退到 chat-completions 音频格式（MiMo TTS 方式：文本放 `role: assistant` 消息、`audio: {format, voice}` 字段，从 `choices[0].message.audio.data` 解码 base64），并按 provider+model 缓存回退决策，后续调用直连 chat 路径；复用现有代理与错误处理（`do` 返回带状态码的 `StatusError`）。

### MiMo TTS 兼容（service_speech.go）

- MiMo（`api.xiaomimimo.com`）未实现 `/v1/audio/speech`，其 TTS 模型（`mimo-v2.5-tts` 系列）走 `/v1/chat/completions`，预置音色与 OpenAI 不同（冰糖/茉莉/苏打/白桦/Mia/Chloe/Milo/Dean/mimo_default）。
- `isMiMoTTS(model, baseURL)`：模型名以 `mimo` 开头或 base URL 含 `xiaomimimo` 即视为 MiMo。
- `Voices(cloudModel)` 接收设置页当前编辑的语音模型，实时返回对应音色列表（MiMo 预置音色 / OpenAI 音色）。
- `Speak` 云端引擎下若为 MiMo 且保存的音色不在其预置列表（如 OpenAI 的 `alloy`），回退为 `mimo_default`。

### Speech 服务（service_speech.go）

- `Speak(ctx, lines []SpeechLine, opts, progress *mygo.Channel[SpeechProgress])`：
  - 引擎、语音与语音模型从「设置 · 语音朗读」（`settings.json` 的 `speech` 节）读取；`SpeechOptions` 仅保留 `speed`；
  - 全局单例播放器 + 互斥；新请求先 Stop 旧的；
  - 逐段朗读：`SpeechLine` 即朗读段，一个区块（标题/作者/朝代+原文整体、译文整体、赏析整体）一段，每段一次模型请求，`OnEnd` 链到下一段，段间 ~300ms 停顿；高亮为区块级（`speakingSource` 匹配 `classics-poem` / `classics-prose` 加 `is-speaking`）。
  - 合成预取：合成与播放流水线化 —— 生产者 goroutine 按序合成（带缓冲 channel 交付），播放当前段时下一段已在合成，前一段播完即播下一段，用户无空等；段音频未就绪时才推送 `synthesizing`，就绪则直接 `playing`。停止（`stopNow`：`sync.Once` 关闭 stop + 取消合成 ctx）同时中断在途的模型请求与全部等待方；`Speak` 的任何退出路径（完成/失败/停止）均 `defer session.stopNow()`，保证生产者与 watcher goroutine 释放、在途 HTTP 请求取消（客户端即时断连，服务商侧在其写响应时察觉，停止计费）。取消的合成不写入缓存。
  - 多音字校正（同音字替换）：原文段携带 `pinyin_guide`（逐行 `原文行：pīn yīn` 对），云端引擎在合成前按拼音把多音字替换为**同音字**（`internal/tts/polyphone.go` 的 `polyphones` 表，覆盖每个字的所有列名读音——含日常读音，如 朝zhāo→昭/cháo→潮、发fà→法、乐lè→勒/yuè→悦——因为 TTS 对日常读音同样可能读错）；行汉字数与音节数不齐或行不匹配则跳过该行。**作品无拼音数据时**（如导入的《将进酒》），先经当前 AI 模型识别多音字读音（`speechPinyinSystem`，输出 `字 拼音` 行，结果按文本缓存 `speechPinyinCache`），`parsePolyphoneReadings` 只保留多音字表内且读音有映射的条目（模型幻觉无法注入替换），再经 `tts.CorrectChars` 按字替换。
  - 朗读风格标签：云端引擎的原文段在合成前先经当前 AI 模型（`ai.Client.Complete`）做一次风格分析（`speechStyleSystem` 提示词，输出 2-3 个风格标签词），结果按文本 sha256 内存缓存（`speechStyleCache`）；`normalizeStyleTags` 只保留 ≤4 字的中文词（最多 3 个），以 MiMo 音频标签语法 `(风格1 风格2)` 置于合成文本开头——文档明确标签本身不被朗读，避免长指令被 TTS 读出（实测 user 消息长指令会被部分读出）。分析失败仅记录日志并回退无风格朗读；分析请求挂在与合成相同的取消上下文（pctx）下，停止时一并取消。chat TTS 请求只含单条 assistant 消息，不再携带 user 指令消息。
  - progress 推送 `{state, line_index, line_count, position_ms, duration_ms}`，state ∈ `synthesizing | playing | paused | done | stopped | failed`；
  - 合成在后台 goroutine 串行执行，播放端按序消费；遵循现有中文 `log.Printf` 日志风格。
- `Pause() / Resume() / Stop()`：控制当前 Player。
- `SetSpeed(ratio float64)`：`SetPreservesPitch(true)` 变速不变调。
- `Voices()`：返回系统中文语音 + 云端引擎可用性（active provider 是否 openai 风格），供设置页选择语音。

### 语音朗读设置（service_settings.go）

`SpeechSettings{engine, system_voice, cloud_voice, model}` 存入 `settings.json` 的 `speech` 节，随设置页统一保存；`normalizeSpeechSettings` 归一化引擎取值。

## 前端（src/pages/Classics.tsx + Settings.tsx + 样式）

- 设置页新增「语音朗读」区：引擎 SegmentedControl（系统 / 云端）、语音 Select（系统语音来自 `Speech.Voices()` 的 `zh_` 列表，云端为固定音色列表；列表不可用时退化为手填 Input）、云端语音模型 Input（仅云端引擎显示）、云端不可用提示。
- 古文赏析 hero actions 增加「朗读」按钮（`Volume2` 图标），打开朗读面板：
  - 范围开关：原文 / 译文 / 赏析（复用导出面板的 Switch 结构，按 `work` 数据可用性禁用），拼装朗读段数组；
  - 语速 SegmentedControl（0.75x / 1x / 1.25x）；
  - 范围与语速偏好存 localStorage（`nezha:classics-speech`）。
- 播放控制条：播放/暂停、停止、`x / n 行` 进度。
- `Channel` 订阅 progress → 原文行加 `classics-line is-speaking` 高亮（accent 色）；译文/赏析来源的高亮对应段落。
- `applyWork` / `openEdit` / unmount 时调用 `speech.stop()`（与 `stopAsking` 同模式）。
- `bun run generate` 重新生成 `src/mygo.ts`。

## 已确认的决策

- 朗读范围：原文 / 译文 / 赏析可选组合。
- 区块高亮：需要，逐段合成播放并推送进度。
- 引擎：系统离线 + 云端 TTS 同时提供。

## 风险与边界

- 古文多音字（如「斜」）— 云端 chat TTS 已通过 `pinyin_guide` 注音指令校正；系统 TTS 与 `/v1/audio/speech` 端点无指令通道，仍读今音。
- 部分兼容 provider 不支持 `/v1/audio/speech` → 错误 toast 明确提示。
- Windows / Linux 系统引擎为占位，不阻塞（当前目标 macOS）。
- 缓存命中后二次播放应秒级响应。

## 测试

- `internal/tts`：缓存命中/淘汰、文本归一化、语音解析用 `t.TempDir()` + fake synthesizer 单测（不依赖真实 `say`）。
- `go test ./...` + `bun run typecheck`。
- 手工验收：换多篇作品朗读、暂停/恢复/停止、语速切换、缓存命中秒播、云端引擎报错提示、切页自动停止。

## 实施顺序

1. `internal/ai` 增加 `Client.Speech`
2. `internal/tts`（Manager、系统引擎、云端引擎、缓存）
3. `service_speech.go` + `main.go` 注册
4. 前端朗读面板 + 样式
5. `bun run generate` + 测试

## 后续适配：DeepSeek 语音合成

provider base URL 含 `deepseek` 时，`ai.Client.Speech` 不再请求 `/v1/audio/speech`，而是调用 DeepSeek 工具接口 `POST {base}/v1/tools/tts`：

- 请求 JSON：`{text, voice_id, format: "wav"}`；响应体直接是 `audio/wav` 音频流（文本上限 10,000 计费字符、请求体 64 KiB、不支持调节语速，语种随文本自动识别）。
- 音色列表切换为 `stella`（女声，默认）与 `tide`（男声）；`Speech.Voices` 按当前 provider 返回对应列表，朗读时若保存的音色不属于 DeepSeek 集合则回退 `stella`。
- `"(风格)"` 朗读风格标签前缀只对 MiMo TTS 模型发送（`supportsStyleTags`）；DeepSeek 等其余引擎不发送，否则会把标签当正文读出来。
- 设置页「语音模型」对 DeepSeek 无需填写。
