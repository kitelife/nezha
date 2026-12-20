package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"github.com/xiayf/nezha/internal/ai"
	"github.com/xiayf/nezha/internal/asr"
	"github.com/xiayf/nezha/internal/tts"
)

// Speech synthesizes and plays spoken audio. The classics page uses it to
// read works aloud; lines are synthesized one by one so the current line can
// be highlighted while it plays. It also recognizes recorded speech for the
// classics voice search.
type Speech struct{}

// SpeechLine is one read-aloud segment — a whole section (content, translation
// or appreciation) sent to the engine in a single request — tagged with the
// section it came from so the page can highlight the matching block.
type SpeechLine struct {
	Text   string `json:"text"`
	Source string `json:"source"` // content | translation | appreciation
	Index  int    `json:"index"`
	// PinyinGuide pairs each content line with its pinyin ("原文行：pīn yīn"),
	// so cloud TTS reads polyphonic characters correctly.
	PinyinGuide string `json:"pinyin_guide,omitempty"`
}

// SpeechOptions tune one reading. The engine, voice and model come from the
// settings page instead.
type SpeechOptions struct {
	Speed float64 `json:"speed"` // playback rate; 1 = normal
}

// SpeechProgress reports what the player is doing. LineIndex and LineCount
// count read-aloud segments, one per selected section.
type SpeechProgress struct {
	State      string `json:"state"` // synthesizing | playing | paused | done | stopped | failed
	LineIndex  int    `json:"line_index"`
	LineCount  int    `json:"line_count"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

// SpeechVoice is one selectable voice.
type SpeechVoice struct {
	Name   string `json:"name"`
	Locale string `json:"locale"`
	Label  string `json:"label"`
}

// SpeechVoices describes the available engines and voices.
type SpeechVoices struct {
	System         []SpeechVoice `json:"system"`
	Cloud          []SpeechVoice `json:"cloud"`
	CloudAvailable bool          `json:"cloud_available"`
}

// The states a session reports.
const (
	speechSynthesizing = "synthesizing"
	speechPlaying      = "playing"
	speechPaused       = "paused"
	speechDone         = "done"
	speechStopped      = "stopped"
	speechFailed       = "failed"
)

// speechLineGap is the pause between two segments, long enough to hear the
// section break.
const speechLineGap = 300 * time.Millisecond

// The voices an OpenAI-compatible speech endpoint usually offers.
var cloudSpeechVoices = []SpeechVoice{
	{Name: "alloy", Label: "Alloy"},
	{Name: "echo", Label: "Echo"},
	{Name: "fable", Label: "Fable"},
	{Name: "onyx", Label: "Onyx"},
	{Name: "nova", Label: "Nova"},
	{Name: "shimmer", Label: "Shimmer"},
}

// The preset voices of the MiMo TTS models, which synthesize through the
// chat-completions endpoint.
var mimoSpeechVoices = []SpeechVoice{
	{Name: "mimo_default", Label: "MiMo 默认（中文集群为冰糖）"},
	{Name: "冰糖", Label: "冰糖 · 中文 · 女"},
	{Name: "茉莉", Label: "茉莉 · 中文 · 女"},
	{Name: "苏打", Label: "苏打 · 中文 · 男"},
	{Name: "白桦", Label: "白桦 · 中文 · 男"},
	{Name: "Mia", Label: "Mia · 英文 · 女"},
	{Name: "Chloe", Label: "Chloe · 英文 · 女"},
	{Name: "Milo", Label: "Milo · 英文 · 男"},
	{Name: "Dean", Label: "Dean · 英文 · 男"},
}

// isMiMoTTS reports whether the model or the provider's base URL points at
// the MiMo TTS models, whose preset voices differ from the OpenAI ones.
func isMiMoTTS(model, baseURL string) bool {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "mimo") {
		return true
	}
	return strings.Contains(strings.ToLower(baseURL), "xiaomimimo")
}

// The preset voices of DeepSeek's tools TTS endpoint.
var deepSeekSpeechVoices = []SpeechVoice{
	{Name: "stella", Label: "Stella 海星 · 女声（默认）"},
	{Name: "tide", Label: "Tide 暗潮 · 男声"},
}

// deepSeekVoiceSet is the preset DeepSeek voice names.
var deepSeekVoiceSet = func() map[string]bool {
	set := make(map[string]bool, len(deepSeekSpeechVoices))
	for _, voice := range deepSeekSpeechVoices {
		set[voice.Name] = true
	}
	return set
}()

// isDeepSeekProvider reports whether the provider's base URL points at
// DeepSeek's API, whose speech tools take voice_id stella or tide.
func isDeepSeekProvider(baseURL string) bool {
	return strings.Contains(strings.ToLower(baseURL), "deepseek")
}

// supportsStyleTags reports whether the cloud engine understands the "(风格)"
// prefix that carries reading-style labels. Only MiMo's TTS models do; other
// engines (such as DeepSeek) would speak the labels aloud.
func supportsStyleTags(model, baseURL string) bool {
	if isDeepSeekProvider(baseURL) {
		return false
	}
	return isMiMoTTS(model, baseURL)
}

// mimoVoiceSet is the preset MiMo voice names.
var mimoVoiceSet = func() map[string]bool {
	set := make(map[string]bool, len(mimoSpeechVoices))
	for _, voice := range mimoSpeechVoices {
		set[voice.Name] = true
	}
	return set
}()

var (
	speechManagerOnce sync.Once
	speechManager     *tts.Manager

	speechMu     sync.Mutex
	speechActive *speechSession
)

// speechTTS lazily builds the synthesis manager, caching clips under the
// user data directory.
func speechTTS() *tts.Manager {
	speechManagerOnce.Do(func() {
		dir := ""
		if base, err := mygo.App.Path(mygo.PathUserData); err == nil {
			dir = filepath.Join(base, "tts")
		}
		speechManager = tts.New(dir)
	})
	return speechManager
}

// whisperModelDirs is where a bare whisper model file name is searched: the
// models directory under the user data directory.
func whisperModelDirs() []string {
	base, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return nil
	}
	return []string{filepath.Join(base, "models")}
}

// speechSession is one Speak call driving the global player.
type speechSession struct {
	stop     chan struct{}
	stopOnce sync.Once
	cancel   context.CancelFunc
	out      *mygo.Channel[SpeechProgress]
	speed    float64
	lines    int
	line     int

	// player is guarded by speechMu.
	player *audio.Player
}

func (s *speechSession) send(state string) {
	_ = s.out.Send(SpeechProgress{State: state, LineIndex: s.line, LineCount: s.lines})
}

func (s *speechSession) fail(err error) {
	log.Printf("speech: 朗读失败 段=%d/%d: %v", s.line+1, s.lines, err)
	_ = s.out.Send(SpeechProgress{
		State:     speechFailed,
		LineIndex: s.line,
		LineCount: s.lines,
		Error:     err.Error(),
	})
}

// stopNow wakes every waiter in the session and cancels its synthesis
// context. Safe from any goroutine and idempotent.
func (s *speechSession) stopNow() {
	s.stopOnce.Do(func() {
		close(s.stop)
		if s.cancel != nil {
			s.cancel()
		}
	})
}

// abort stops the session: the loop's waiters see the closed stop channel and
// the current player stops at once. The caller holds speechMu.
func (s *speechSession) abort() {
	s.stopNow()
	if s.player != nil {
		s.player.Stop()
	}
}

func (s *speechSession) stopped() bool {
	select {
	case <-s.stop:
		return true
	default:
		return false
	}
}

// speechResult is one synthesized segment handed from the producer to the
// player loop.
type speechResult struct {
	data []byte
	err  error
}

// Speak reads lines aloud, reporting progress through out. It blocks until
// the reading finishes, is stopped or fails, the way Ask streams until the
// answer ends.
func (Speech) Speak(ctx context.Context, lines []SpeechLine, opts SpeechOptions, progress *mygo.Channel[SpeechProgress]) error {
	segments := make([]SpeechLine, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line.Text) != "" {
			segments = append(segments, line)
		}
	}
	if len(segments) == 0 {
		return fmt.Errorf("没有可朗读的内容")
	}
	if opts.Speed <= 0 {
		opts.Speed = 1
	}

	// The engine, voice and model are configured on the settings page.
	tools, err := loadToolSettings()
	if err != nil {
		return err
	}
	speech := normalizeSpeechSettings(tools.Speech)
	engine := speech.Engine
	voice := speech.SystemVoice
	if engine == tts.EngineCloud {
		voice = speech.CloudVoice
	}

	var (
		cloud     *ai.Config
		styleTags bool
	)
	if engine == tts.EngineCloud {
		cfg, err := loadClassicsAIConfig()
		if err != nil {
			return err
		}
		cloud = &cfg
		// DeepSeek and the MiMo TTS models only accept their own preset voices;
		// a voice saved from another provider falls back to the default.
		if provider, err := cloud.Active(); err == nil {
			styleTags = supportsStyleTags(speech.Model, provider.BaseURL)
			switch {
			case isDeepSeekProvider(provider.BaseURL):
				if !deepSeekVoiceSet[speech.CloudVoice] {
					voice = "stella"
				}
			case isMiMoTTS(speech.Model, provider.BaseURL):
				if !mimoVoiceSet[speech.CloudVoice] {
					voice = "mimo_default"
				}
			}
		}
	}

	// Synthesis runs ahead of playback (pctx): while one segment plays, the
	// next is already synthesizing, so listeners hear no gap when a section
	// ends.
	pctx, cancelSynth := context.WithCancel(ctx)
	defer cancelSynth()

	session := &speechSession{
		stop:   make(chan struct{}),
		cancel: cancelSynth,
		out:    progress,
		speed:  opts.Speed,
		lines:  len(segments),
	}

	// Every exit — done, failed or stopped — releases the watcher and the
	// producer goroutines and cancels any in-flight synthesis, so a stopped
	// reading never keeps paying for model requests. stopNow is idempotent,
	// which leaves the stopped paths unaffected.
	defer session.stopNow()

	speechMu.Lock()
	if speechActive != nil {
		speechActive.abort()
	}
	speechActive = session
	speechMu.Unlock()

	defer func() {
		speechMu.Lock()
		if speechActive == session {
			speechActive = nil
		}
		speechMu.Unlock()
	}()

	// A canceled request (the call or the app quitting) must wake every
	// waiter in the session, the way Stop does.
	go func() {
		select {
		case <-ctx.Done():
			session.stopNow()
		case <-session.stop:
		}
	}()

	// The producer synthesizes the segments in order, one ahead of playback.
	// The content segment gets its polyphonic characters rewritten to
	// homophones of the readings the stored pinyin gives, so the pronunciation
	// does not depend on instruction-following the TTS models handle poorly.
	// Engines that understand style labels (MiMo TTS) additionally get them as
	// a leading "(风格)" prefix, which the model skips instead of speaking.
	results := make(chan speechResult, 1)
	go func() {
		for _, segment := range segments {
			if session.stopped() {
				return
			}
			text := segment.Text
			if engine == tts.EngineCloud {
				corrected, changed := correctPronunciation(text, segment.PinyinGuide)
				if !changed && segment.PinyinGuide == "" && cloud != nil && segment.Source == "content" {
					// No stored pinyin: ask the chat model for the polyphonic
					// readings instead, then correct the same way.
					if readings, err := speechPolyphoneReadings(pctx, classicsChatClient(), *cloud, segment.Text); err != nil {
						if pctx.Err() == nil {
							log.Printf("speech: 多音字识别失败: %v", err)
						}
					} else {
						corrected, changed = tts.CorrectChars(text, readings)
					}
				}
				if changed {
					log.Printf("speech: 多音字校正: %q", corrected)
					text = corrected
				}
				if styleTags && segment.Source == "content" {
					if tags, err := speechStyleTags(pctx, classicsChatClient(), *cloud, segment.Text); err != nil {
						if pctx.Err() == nil {
							// A failed analysis costs nuance, not the reading.
							log.Printf("speech: 朗读风格分析失败: %v", err)
						}
					} else if tags != "" {
						log.Printf("speech: 朗读风格标签: %s", tags)
						text = "(" + tags + ")" + text
					}
				}
			}
			data, err := speechTTS().Synthesize(pctx, text, tts.Options{
				Engine: engine,
				Voice:  voice,
				Model:  speech.Model,
			}, cloud)
			if err != nil && pctx.Err() != nil {
				// The session was stopped mid-request; the consumer is
				// already unwinding.
				return
			}
			select {
			case results <- speechResult{data: data, err: err}:
			case <-session.stop:
				return
			}
			if err != nil {
				return
			}
		}
	}()

	log.Printf("speech: 朗读开始 引擎=%s 语音=%s 段数=%d", engine, voice, len(segments))
	started := time.Now()
	for i := range segments {
		session.line = i
		if session.stopped() {
			session.send(speechStopped)
			return nil
		}

		// A prefetched segment plays at once; one still synthesizing is
		// reported before the loop waits for it.
		var res speechResult
		select {
		case res = <-results:
		default:
			session.send(speechSynthesizing)
			select {
			case res = <-results:
			case <-session.stop:
				session.send(speechStopped)
				return nil
			}
		}
		if res.err != nil {
			session.fail(res.err)
			return nil
		}
		sound, err := audio.DecodeSound(res.data)
		if err != nil {
			session.fail(fmt.Errorf("语音解码失败: %w", err))
			return nil
		}

		player := sound.NewPlayer()
		player.SetSpeed(session.speed).SetPreservesPitch(true)
		ended := make(chan struct{})
		player.OnEnd(func() { close(ended) })

		speechMu.Lock()
		if session.stopped() {
			speechMu.Unlock()
			player.Stop()
			session.send(speechStopped)
			return nil
		}
		session.player = player
		speechMu.Unlock()

		player.Play()
		_ = session.out.Send(SpeechProgress{
			State:      speechPlaying,
			LineIndex:  i,
			LineCount:  len(segments),
			DurationMS: player.Duration().Milliseconds(),
		})

		select {
		case <-ended:
		case <-session.stop:
		}
		// Stop may race the natural end of the line; check again so a stopped
		// session never reads on.
		if session.stopped() {
			player.Stop()
			session.send(speechStopped)
			return nil
		}

		select {
		case <-time.After(speechLineGap):
		case <-session.stop:
			session.send(speechStopped)
			return nil
		}
	}
	session.send(speechDone)
	log.Printf("speech: 朗读完成 段数=%d 耗时=%s", len(segments), time.Since(started).Round(time.Millisecond))
	return nil
}

// speechStyleSystem prompts the chat model to pick reading-style tags for a
// classical work. The tags ride at the head of the TTS text as "(风格)"
// labels, which the MiMo TTS models honor without reading aloud — a safer
// channel than the user message, whose long instructions the models follow
// poorly and sometimes speak.
const speechStyleSystem = "你是一位古诗文朗诵指导。根据作品的体裁、题材与情感基调，选出最适合朗读的 2-3 个风格标签词。只能从这些类型中选：情绪（如 惆怅 欣慰 平静 激昂 悲凉 温柔 深沉）、语调（如 舒缓 高亢 悠远 沉稳 轻快）、音色（如 磁性 清亮 醇厚）。只输出标签词，用空格分隔，不要解释、不要标点、不要换行。"

// speechStyleCache remembers the style tags per text, so re-reading a work
// (or a cache miss on its audio) costs no extra model calls.
var speechStyleCache sync.Map

// speechStyleTags asks the chat model how the text reads best and returns
// its style tags. The result is cached by text.
func speechStyleTags(ctx context.Context, client *ai.Client, cfg ai.Config, text string) (string, error) {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	if cached, ok := speechStyleCache.Load(key); ok {
		return cached.(string), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tags, err := client.Complete(ctx, cfg, speechStyleSystem, "作品文本：\n"+text)
	if err != nil {
		return "", err
	}
	tags = normalizeStyleTags(tags)
	if tags == "" {
		return "", nil
	}
	speechStyleCache.Store(key, tags)
	return tags, nil
}

// normalizeStyleTags keeps Chinese style words of at most four characters,
// up to three of them, so a chatty model reply cannot slip prose into the
// TTS text. Anything that is not a Chinese character splits words.
func normalizeStyleTags(reply string) string {
	words := strings.FieldsFunc(reply, func(r rune) bool {
		return r < 0x4e00 || r > 0x9fff
	})
	var kept []string
	for _, word := range words {
		if len([]rune(word)) > 4 {
			continue
		}
		kept = append(kept, word)
		if len(kept) == 3 {
			break
		}
	}
	return strings.Join(kept, " ")
}

// speechPinyinSystem prompts the chat model to spell out the polyphonic
// characters of a classical text, for works whose stored pinyin is missing.
const speechPinyinSystem = "找出下面古诗文文本中的多音字（在文中的读音与其常见读音不同、或语音合成容易读错的字），并标注每字在文中的实际读音。每行一个，格式为：字 拼音（带声调）。只输出多音字及其读音，没有多音字就输出：无。不要解释。"

// speechPinyinCache remembers the identified readings per text, so
// re-reading a work costs no extra model calls.
var speechPinyinCache sync.Map

// speechPolyphoneReadings asks the chat model how the polyphonic characters
// of text read, returning a character→syllable map. Only characters the
// polyphone table knows, with readings it maps, survive, so a hallucinated
// reply cannot rewrite unrelated text.
func speechPolyphoneReadings(ctx context.Context, client *ai.Client, cfg ai.Config, text string) (map[string]string, error) {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	if cached, ok := speechPinyinCache.Load(key); ok {
		return cached.(map[string]string), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	reply, err := client.Complete(ctx, cfg, speechPinyinSystem, "作品文本：\n"+text)
	if err != nil {
		return nil, err
	}
	readings := parsePolyphoneReadings(reply)
	speechPinyinCache.Store(key, readings)
	return readings, nil
}

// parsePolyphoneReadings turns a "字 拼音" per-line reply into a
// character→syllable map, keeping only entries the polyphone table knows
// (the same validation Homophone applies at correction time).
func parsePolyphoneReadings(reply string) map[string]string {
	readings := map[string]string{}
	for _, line := range strings.Split(reply, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) != 2 {
			continue
		}
		char, syllable := fields[0], fields[1]
		runes := []rune(char)
		if len(runes) != 1 || !tts.IsPolyphone(runes[0]) {
			continue
		}
		if _, ok := tts.Homophone(runes[0], syllable); ok {
			readings[char] = syllable
		}
	}
	return readings
}

// correctPronunciation rewrites the polyphonic characters of the segment's
// content lines into common homophones of the readings the stored pinyin
// gives, so the speech engines cannot misread them. Guide lines pair as
// "原文行：拼音行"; lines without a matching pair are left as they are.
func correctPronunciation(text, guide string) (string, bool) {
	if strings.TrimSpace(guide) == "" {
		return text, false
	}
	lines := strings.Split(text, "\n")
	pairs := strings.Split(strings.TrimSpace(guide), "\n")
	changed := false
	pi := 0
	for i, line := range lines {
		if pi >= len(pairs) {
			break
		}
		head, pinyin, ok := strings.Cut(pairs[pi], "：")
		if !ok || head != line {
			continue
		}
		pi++
		if corrected, did := tts.CorrectLine(line, pinyin); did {
			lines[i] = corrected
			changed = true
		}
	}
	if !changed {
		return text, false
	}
	return strings.Join(lines, "\n"), true
}

// Pause pauses the current reading where it is.
func (Speech) Pause() {
	speechMu.Lock()
	defer speechMu.Unlock()
	if s := speechActive; s != nil && s.player != nil {
		s.player.Pause()
		s.send(speechPaused)
	}
}

// Resume continues a paused reading.
func (Speech) Resume() {
	speechMu.Lock()
	defer speechMu.Unlock()
	if s := speechActive; s != nil && s.player != nil {
		s.player.Play()
		s.send(speechPlaying)
	}
}

// Stop ends the current reading.
func (Speech) Stop() {
	speechMu.Lock()
	defer speechMu.Unlock()
	if speechActive != nil {
		speechActive.abort()
	}
}

// SetSpeed changes the playback rate of the current reading, keeping the
// pitch.
func (Speech) SetSpeed(speed float64) {
	if speed < 0.5 {
		speed = 0.5
	}
	if speed > 4 {
		speed = 4
	}
	speechMu.Lock()
	defer speechMu.Unlock()
	if speechActive == nil {
		return
	}
	speechActive.speed = speed
	if speechActive.player != nil {
		speechActive.player.SetSpeed(speed).SetPreservesPitch(true)
	}
}

// Voices lists the system engine's Chinese voices and the cloud engine's
// voices — MiMo's preset list when the model or provider points at the MiMo
// TTS models, OpenAI's otherwise — plus whether the cloud engine is usable
// with the current AI settings. cloudModel is the speech model typed into
// the settings page, which may not be saved yet.
func (Speech) Voices(cloudModel string) (SpeechVoices, error) {
	result := SpeechVoices{Cloud: cloudSpeechVoices}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	system, err := tts.SystemVoices(ctx)
	if err != nil {
		log.Printf("speech: 读取系统语音失败: %v", err)
		system = nil
	}
	for _, voice := range system {
		result.System = append(result.System, SpeechVoice{
			Name:   voice.Name,
			Locale: voice.Locale,
			Label:  fmt.Sprintf("%s（%s）", voice.Name, voice.Locale),
		})
	}

	if cfg, err := loadClassicsAIConfig(); err == nil {
		if provider, err := cfg.Active(); err == nil && provider.Style == ai.StyleOpenAI {
			result.CloudAvailable = true
			switch {
			case isDeepSeekProvider(provider.BaseURL):
				result.Cloud = deepSeekSpeechVoices
			case isMiMoTTS(cloudModel, provider.BaseURL):
				result.Cloud = mimoSpeechVoices
			}
		}
	}
	return result, nil
}

// SpeechTranscript is the text recognized from recorded speech and the engine
// that produced it.
type SpeechTranscript struct {
	Text   string `json:"text"`
	Engine string `json:"engine"` // cloud | local
}

// recognizeAudioLimit caps one decoded recording at 7 MiB: a 15 second 16 kHz
// mono WAV is about 0.5 MB, and MiMo's base64 audio input stops at 10 MB.
const recognizeAudioLimit = 7 << 20

// Recognize turns recorded speech into text for the classics voice search.
// The cloud engine uses the configured AI provider's OpenAI-compatible
// transcription endpoint; the local whisper CLI stands in when the cloud is
// unavailable or fails. audio is base64 encoded (a data: URL prefix is
// allowed) and language is an optional hint, "zh" when empty.
func (Speech) Recognize(ctx context.Context, audio string, language string) (SpeechTranscript, error) {
	if head, encoded, ok := strings.Cut(audio, ","); ok && strings.HasPrefix(strings.TrimSpace(head), "data:") {
		audio = encoded
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(audio))
	if err != nil {
		return SpeechTranscript{}, fmt.Errorf("录音解码失败: %w", err)
	}
	if len(data) == 0 {
		return SpeechTranscript{}, fmt.Errorf("录音内容为空")
	}
	if len(data) > recognizeAudioLimit {
		return SpeechTranscript{}, fmt.Errorf("录音过大（%d 字节），请控制在 15 秒以内", len(data))
	}

	tools, err := loadToolSettings()
	if err != nil {
		return SpeechTranscript{}, err
	}
	speech := normalizeSpeechSettings(tools.Speech)

	// The logoscode engine has no transcription endpoint; leave cfg nil so
	// the recognizer goes straight to the local whisper CLI.
	var cloud *ai.Config
	if cfg, err := loadClassicsAIConfig(); err == nil && cfg.Engine != ai.EngineLogoscode {
		cloud = &cfg
	}

	started := time.Now()
	result, err := asr.Recognize(ctx, classicsChatClient(), cloud, data, asr.Options{
		Model:        speech.RecognizeModel,
		Whisper:      speech.WhisperCommand,
		WhisperModel: speech.WhisperModel,
		ModelDirs:    whisperModelDirs(),
		Language:     language,
	})
	if err != nil {
		log.Printf("speech: 语音识别失败 字节=%d: %v", len(data), err)
		return SpeechTranscript{}, err
	}
	log.Printf("speech: 语音识别完成 引擎=%s 字节=%d 字数=%d 耗时=%s",
		result.Engine, len(data), len([]rune(result.Text)), time.Since(started).Round(time.Millisecond))
	return SpeechTranscript{Text: result.Text, Engine: result.Engine}, nil
}
