package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/xiayf/nezha/internal/ai"
	"github.com/xiayf/nezha/internal/classics"
)

// Classics serves the poetry library stored in poetry.db and answers questions
// about a work through the user's configured model service. Missing pinyin,
// notes, translations and appreciations are generated once and cached back
// into the database.
type Classics struct{}

var (
	classicsAIClientOnce sync.Once
	classicsAIClient     *ai.Client

	classicsLibMu  sync.Mutex
	classicsLibVal *classics.Library

	classicsGenLocks sync.Map // poem id -> *sync.Mutex
)

func classicsChatClient() *ai.Client {
	classicsAIClientOnce.Do(func() {
		classicsAIClient = ai.NewClient()
	})
	return classicsAIClient
}

// poetryDBPath finds the library database. An explicit environment variable
// wins; otherwise the user data directory, the app resources, the executable
// directory and the working directory are tried in that order.
func poetryDBPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv("NEZHA_POETRY_DB")); p != "" {
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return "", fmt.Errorf("NEZHA_POETRY_DB 指向的 poetry.db 不存在: %s", p)
		}
		return p, nil
	}
	candidates := []string{}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		candidates = append(candidates, filepath.Join(dir, "poetry.db"))
	}
	if dir, err := mygo.App.Path(mygo.PathResources); err == nil {
		candidates = append(candidates, filepath.Join(dir, "poetry.db"))
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "poetry.db"))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "poetry.db"))
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("未找到 poetry.db，请用 NEZHA_POETRY_DB 指定路径")
	}
	return "", fmt.Errorf("未找到 poetry.db，可将它放到 %s，或用 NEZHA_POETRY_DB 指定路径", candidates[0])
}

func classicsLib() (*classics.Library, error) {
	classicsLibMu.Lock()
	defer classicsLibMu.Unlock()
	if classicsLibVal != nil {
		return classicsLibVal, nil
	}
	path, err := poetryDBPath()
	if err != nil {
		return nil, err
	}
	lib, err := classics.Open(path)
	if err != nil {
		return nil, err
	}
	classicsLibVal = lib
	return lib, nil
}

// Tags lists the dynasty and genre values used as browsing labels.
func (Classics) Tags() ([]classics.Tag, error) {
	lib, err := classicsLib()
	if err != nil {
		return nil, err
	}
	return lib.Tags()
}

// Random returns a random work matching the dynasty and genre tags, avoiding
// excludeID when the set has another work. Either tag may be empty. The stored
// row is returned as-is; the page generates missing aids in the background.
func (Classics) Random(dynasty string, genre string, excludeID int64) (classics.Work, error) {
	lib, err := classicsLib()
	if err != nil {
		return classics.Work{}, err
	}
	return lib.Random(strings.TrimSpace(dynasty), strings.TrimSpace(genre), excludeID)
}

// Get returns one work by id as stored, leaving reading aids to GenerateAids
// so the page can show the original text first.
func (Classics) Get(id int64) (classics.Work, error) {
	lib, err := classicsLib()
	if err != nil {
		return classics.Work{}, err
	}
	return lib.Get(id)
}

// GenerateAids fills missing reading aids through the configured AI model and
// returns the stored row. Each finished pipeline step is sent through
// progress as soon as it is cached, so the page can show the parts without
// waiting for the whole pipeline; the return value carries the final state.
func (Classics) GenerateAids(id int64, progress *mygo.Channel[classics.Work]) (classics.Work, error) {
	lib, err := classicsLib()
	if err != nil {
		return classics.Work{}, err
	}
	w, err := lib.Get(id)
	if err != nil {
		return classics.Work{}, err
	}
	return ensureAids(lib, w, progress), nil
}

// Search matches the title, author and content terms, requiring every given
// term to match the same work. Title and author are substring matches; content
// ignores whitespace and punctuation, so a remembered line finds the work even
// when typed without punctuation. Empty terms are ignored. Results are paged:
// offset skips earlier hits and limit caps the page size, defaulting to
// classics.SearchLimit.
func (Classics) Search(title string, author string, content string, offset int, limit int) (classics.SearchResult, error) {
	lib, err := classicsLib()
	if err != nil {
		return classics.SearchResult{}, err
	}
	return lib.Search(title, author, content, offset, limit)
}

// Create adds a manually entered work to the library and returns the stored
// row. Reading aids are saved as entered and are not generated here.
func (Classics) Create(draft classics.Draft) (classics.Work, error) {
	lib, err := classicsLib()
	if err != nil {
		return classics.Work{}, err
	}
	return lib.Create(draft)
}

// Update saves edits to an existing work and returns the stored row.
func (Classics) Update(id int64, draft classics.Draft) (classics.Work, error) {
	lib, err := classicsLib()
	if err != nil {
		return classics.Work{}, err
	}
	return lib.Update(id, draft)
}

// Export writes an exported poem image or PDF to a user-chosen path. The page
// renders the artwork and sends it base64 encoded; format is "png" or "pdf"
// and decides the save dialog's filter and the file extension. It returns ""
// when the user cancels.
func (Classics) Export(ctx context.Context, format string, fileName string, data string) (string, error) {
	var (
		extension  string
		filterName string
	)
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "png":
		extension, filterName = "png", "PNG 图片"
	case "pdf":
		extension, filterName = "pdf", "PDF 文档"
	default:
		return "", fmt.Errorf("不支持的导出格式: %s", format)
	}

	if _, encoded, ok := strings.Cut(data, ","); ok {
		data = encoded
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", fmt.Errorf("Base64 解码失败: %w", err)
	}

	defaultPath := exportFileName(fileName) + "." + extension
	target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      mygo.CallerWindow(ctx),
		Title:       "导出古文赏析",
		DefaultPath: defaultPath,
		Filters: []mygo.FileFilter{
			{Name: filterName, Extensions: []string{extension}},
		},
	})
	if err != nil || target == "" {
		return "", err
	}
	if err := os.WriteFile(target, decoded, 0o644); err != nil {
		return "", fmt.Errorf("写入文件失败: %w", err)
	}
	return target, nil
}

// exportFileName turns a suggested name into a safe base name, dropping path
// separators and characters that are invalid on Windows.
func exportFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 0x20 {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(strings.TrimSpace(name), ".")
	if name == "" {
		return "古文赏析"
	}
	return name
}

// Ask answers a question about one work, streaming the answer through out.
// The work's available text, notes, translation and appreciation are put in
// the system prompt, and the model is asked not to invent beyond them.
func (Classics) Ask(ctx context.Context, workID int64, history []ai.Message, out *mygo.Channel[string]) error {
	lib, err := classicsLib()
	if err != nil {
		return err
	}
	work, err := lib.Get(workID)
	if err != nil {
		return err
	}
	cfg, err := loadClassicsAIConfig()
	if err != nil {
		log.Printf("classics: 提问读取 AI 配置失败 作品=%d《%s》: %v", workID, work.Title, err)
		return err
	}
	log.Printf("classics: 提问开始 作品=%d《%s》 配置=%s 消息数=%d", workID, work.Title, describeAIConfig(cfg), len(history))
	started := time.Now()
	err = classicsChatClient().Ask(ctx, cfg, classicsSystemPrompt(work), history, out.Send)
	if err != nil {
		log.Printf("classics: 提问失败 作品=%d《%s》 耗时=%s: %v", workID, work.Title, time.Since(started).Round(time.Millisecond), err)
		return err
	}
	log.Printf("classics: 提问完成 作品=%d《%s》 耗时=%s", workID, work.Title, time.Since(started).Round(time.Millisecond))
	return nil
}

// ensureAids fills the missing reading aids for a selected work through a
// pipeline of one model request per aid (pinyin, notes, translation,
// appreciation), issued one after another. Each finished step is cached
// immediately and sent through progress, so the caller can show the parts as
// they arrive; a failed step is logged and the pipeline moves on, so the work
// returned carries whatever the earlier steps produced and the page can
// retry the rest.
func ensureAids(lib *classics.Library, w classics.Work, progress *mygo.Channel[classics.Work]) classics.Work {
	if !w.NeedsAids() {
		return w
	}
	cfg, err := loadClassicsAIConfig()
	if err != nil {
		log.Printf("classics: 生成注释读取 AI 配置失败 作品=%d《%s》: %v", w.ID, w.Title, err)
		return w
	}
	if err := ai.Normalize(cfg).Validate(); err != nil {
		log.Printf("classics: AI 配置不可用，跳过生成注释 作品=%d《%s》 配置=%s: %v", w.ID, w.Title, describeAIConfig(cfg), err)
		return w
	}

	unlock := lockClassicsAids(w.ID)
	defer unlock()

	// Another selection may have filled the row while we waited for the lock.
	current, err := lib.Get(w.ID)
	if err != nil {
		log.Printf("classics: 生成注释读取作品失败 作品=%d: %v", w.ID, err)
		return w
	}
	if !current.NeedsAids() {
		return current
	}

	for _, step := range classics.AidsSteps(current) {
		next, ok := runAidStep(lib, cfg, current, step, progress)
		if !ok {
			// The caller went away; keep what is already cached.
			return current
		}
		current = next
	}
	return current
}

// runAidStep runs one stage of the aids pipeline: it asks the model for a
// single piece of material, caches it right away and sends the updated work
// through progress, so a failure in a later stage keeps what the earlier ones
// produced. The unchanged work is returned when the stage fails; the page can
// retry the missing pieces. ok is false once the caller closed the channel.
func runAidStep(lib *classics.Library, cfg ai.Config, w classics.Work, step classics.AidStep, progress *mygo.Channel[classics.Work]) (classics.Work, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	log.Printf("classics: 生成%s开始 作品=%d《%s》 配置=%s 行数=%d", step.Label, w.ID, w.Title, describeAIConfig(cfg), len(w.Content))
	started := time.Now()
	raw, err := classicsChatClient().Complete(ctx, cfg, step.System, step.Prompt)
	if err != nil {
		log.Printf("classics: 生成%s失败 作品=%d《%s》 耗时=%s: %v", step.Label, w.ID, w.Title, time.Since(started).Round(time.Millisecond), err)
		return w, true
	}
	log.Printf("classics: 生成%s收到回复 作品=%d《%s》 耗时=%s 字节=%d", step.Label, w.ID, w.Title, time.Since(started).Round(time.Millisecond), len(raw))
	aids, err := step.Parse(raw)
	if err != nil {
		log.Printf("classics: 解析%s失败 作品=%d《%s》 回复=%q: %v", step.Label, w.ID, w.Title, abbreviate(raw, 240), err)
		return w, true
	}
	if (step.Field == classics.AidPinyin && len(aids.Pinyin) != len(w.Content)) ||
		(step.Field == classics.AidTranslation && len(aids.Translation) != len(w.Content)) {
		log.Printf("classics: 丢弃%s 作品=%d《%s》 行数与原文 %d 行不一致", step.Label, w.ID, w.Title, len(w.Content))
		return w, true
	}
	if len(aids.Pinyin) == 0 && len(aids.Notes) == 0 && len(aids.Translation) == 0 && strings.TrimSpace(aids.Appreciation) == "" {
		log.Printf("classics: AI 返回的%s为空，未缓存 作品=%d《%s》", step.Label, w.ID, w.Title)
		return w, true
	}
	saved, err := lib.SaveAids(w.ID, aids)
	if err != nil {
		log.Printf("classics: 缓存%s失败 作品=%d《%s》: %v", step.Label, w.ID, w.Title, err)
		return w, true
	}
	log.Printf("classics: 生成%s完成 作品=%d《%s》 耗时=%s", step.Label, w.ID, w.Title, time.Since(started).Round(time.Millisecond))
	if progress != nil {
		if err := progress.Send(saved); err != nil {
			if errors.Is(err, mygo.ErrChannelClosed) {
				return saved, false
			}
			log.Printf("classics: 推送%s进度失败 作品=%d《%s》: %v", step.Label, w.ID, w.Title, err)
		}
	}
	return saved, true
}

// describeAIConfig summarizes the active AI route for logs without exposing
// tokens.
func describeAIConfig(cfg ai.Config) string {
	if cfg.Engine == ai.EngineLogoscode {
		command := cfg.Logoscode.Command
		if command == "" {
			command = "自动查找"
		}
		model := cfg.Logoscode.Model
		if model == "" {
			model = "默认"
		}
		return fmt.Sprintf("logoscode(command=%s, model=%s)", command, model)
	}
	p, err := cfg.Active()
	if err != nil {
		return fmt.Sprintf("provider(不可用: %v)", err)
	}
	return fmt.Sprintf("provider(name=%s, style=%s, base_url=%s, model=%s)", p.Name, p.Style, p.BaseURL, p.Model)
}

// abbreviate shortens a response for a log line.
func abbreviate(s string, limit int) string {
	s = strings.TrimSpace(s)
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}

func lockClassicsAids(id int64) func() {
	value, _ := classicsGenLocks.LoadOrStore(id, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func loadClassicsAIConfig() (ai.Config, error) {
	tools, err := loadToolSettings()
	if err != nil {
		return ai.Config{}, err
	}
	cfg := ai.Config{
		Engine:      tools.AI.Engine,
		ActiveIndex: tools.AI.ActiveIndex,
		Proxy:       tools.AI.Proxy,
		Logoscode: ai.LogoscodeConfig{
			Command:   tools.AI.Logoscode.Command,
			Model:     tools.AI.Logoscode.Model,
			ExtraArgs: tools.AI.Logoscode.ExtraArgs,
		},
	}
	for _, p := range tools.AI.Providers {
		cfg.Providers = append(cfg.Providers, ai.Provider{
			Name:    p.Name,
			BaseURL: p.BaseURL,
			Token:   p.Token,
			Model:   p.Model,
			Style:   p.Style,
		})
	}
	return ai.Normalize(cfg), nil
}

// classicsSystemPrompt gives the model the authoritative material it should
// ground the conversation in, skipping aids the database does not have yet.
func classicsSystemPrompt(work classics.Work) string {
	meta := make([]string, 0, 3)
	for _, part := range []string{work.Dynasty, work.Author, work.Genre} {
		if strings.TrimSpace(part) != "" {
			meta = append(meta, part)
		}
	}
	var b strings.Builder
	b.WriteString("你是一位精通中国古代文学与汉语音韵的学者，正在帮助用户赏析《")
	b.WriteString(work.Title)
	b.WriteString("》（")
	b.WriteString(strings.Join(meta, "·"))
	b.WriteString("）。以下是该篇作品的资料：\n\n【原文】\n")
	b.WriteString(strings.Join(work.Content, "\n"))
	if len(work.Notes) > 0 {
		b.WriteString("\n\n【注释】\n")
		b.WriteString(strings.Join(work.Notes, "\n"))
	}
	if len(work.Translation) > 0 {
		b.WriteString("\n\n【译文】\n")
		b.WriteString(strings.Join(work.Translation, "\n"))
	}
	if strings.TrimSpace(work.Appreciation) != "" {
		b.WriteString("\n\n【赏析】\n")
		b.WriteString(work.Appreciation)
	}
	b.WriteString("\n\n请结合以上资料和公认的文学史知识回答用户的问题。若资料不足以回答，请明确说明，不要臆造；涉及原文时先引用原句再作解释。回答使用简体中文，条理清晰、简洁准确，不要展示思考过程。")
	return b.String()
}
