package main

import (
	"context"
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
// returns the stored row. Called by the page after it has shown the original
// text, so the aids appear once generation finishes.
func (Classics) GenerateAids(id int64) (classics.Work, error) {
	lib, err := classicsLib()
	if err != nil {
		return classics.Work{}, err
	}
	w, err := lib.Get(id)
	if err != nil {
		return classics.Work{}, err
	}
	return ensureAids(lib, w), nil
}

// Search matches the keyword against author and title.
func (Classics) Search(keyword string) ([]classics.Hit, error) {
	lib, err := classicsLib()
	if err != nil {
		return nil, err
	}
	return lib.Search(keyword, 30)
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
		return err
	}
	return classicsChatClient().Ask(ctx, cfg, classicsSystemPrompt(work), history, out.Send)
}

// ensureAids fills the missing reading aids for a selected work. A failure is
// logged and the work is returned without them; the page still shows the
// original text and can retry.
func ensureAids(lib *classics.Library, w classics.Work) classics.Work {
	if !w.NeedsAids() {
		return w
	}
	cfg, err := loadClassicsAIConfig()
	if err != nil {
		return w
	}
	if _, err := ai.Normalize(cfg).Active(); err != nil {
		return w
	}

	unlock := lockClassicsAids(w.ID)
	defer unlock()

	// Another selection may have filled the row while we waited for the lock.
	current, err := lib.Get(w.ID)
	if err != nil {
		return w
	}
	if !current.NeedsAids() {
		return current
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	raw, err := classicsChatClient().Complete(ctx, cfg, classics.AidsSystemPrompt, classics.AidsPrompt(current))
	if err != nil {
		log.Printf("classics: 生成《%s》注释失败: %v", current.Title, err)
		return current
	}
	aids, err := classics.ParseAids(raw)
	if err != nil {
		log.Printf("classics: 解析《%s》AI 返回失败: %v", current.Title, err)
		return current
	}
	if len(aids.Pinyin) != len(current.Content) {
		aids.Pinyin = nil
	}
	if len(aids.Translation) != len(current.Content) {
		aids.Translation = nil
	}
	if len(aids.Pinyin) == 0 && len(aids.Notes) == 0 && len(aids.Translation) == 0 && aids.Appreciation == "" {
		return current
	}
	saved, err := lib.SaveAids(current.ID, aids)
	if err != nil {
		log.Printf("classics: 缓存《%s》注释失败: %v", current.Title, err)
		return current
	}
	return saved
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
	cfg := ai.Config{ActiveIndex: tools.AI.ActiveIndex, Proxy: tools.AI.Proxy}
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
