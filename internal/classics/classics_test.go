package classics

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

// fixture creates a small poetry database with the schema the real
// poetry.db uses, without the aid columns.
func fixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "poetry.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE poems (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		dynasty TEXT,
		author TEXT,
		genre TEXT,
		content TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	rows := []struct {
		title, dynasty, author, genre, content string
	}{
		{"静夜思", "唐", "李白", "五言绝句", "床前明月光，疑是地上霜。举头望明月，低头思故乡。"},
		{"春晓", "唐", "孟浩然", "五言绝句", "春眠不觉晓，处处闻啼鸟。夜来风雨声，花落知多少。"},
		{"念奴娇·赤壁怀古", "宋", "苏轼", "词", "大江东去，浪淘尽，千古风流人物。"},
		{"岳鄂王墓", "元", "赵孟頫", "七言律诗", "鄂王坟上草离离，秋日荒凉石兽危。"},
	}
	for _, r := range rows {
		if _, err := db.Exec(
			"INSERT INTO poems (title, dynasty, author, genre, content) VALUES (?, ?, ?, ?, ?)",
			r.title, r.dynasty, r.author, r.genre, r.content,
		); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	return path
}

func openFixture(t *testing.T) *Library {
	t.Helper()
	lib, err := Open(fixture(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { lib.Close() })
	return lib
}

func TestOpenAddsAidColumns(t *testing.T) {
	lib := openFixture(t)
	for _, col := range []string{"pinyin", "notes", "translation", "appreciation"} {
		var name string
		err := lib.db.QueryRow("SELECT name FROM pragma_table_info('poems') WHERE name = ?", col).Scan(&name)
		if err != nil {
			t.Errorf("missing column %s: %v", col, err)
		}
	}
}

func TestTags(t *testing.T) {
	lib := openFixture(t)
	tags, err := lib.Tags()
	if err != nil {
		t.Fatalf("Tags: %v", err)
	}
	got := map[string]int{}
	for _, tag := range tags {
		if tag.Count == 0 {
			t.Errorf("tag %s/%s has no works", tag.Kind, tag.Value)
		}
		got[tag.Kind+":"+tag.Value] = tag.Count
	}
	want := map[string]int{
		"dynasty:唐":  2,
		"dynasty:宋":  1,
		"dynasty:元":  1,
		"genre:五言绝句": 2,
		"genre:词":    1,
		"genre:七言律诗": 1,
	}
	for key, count := range want {
		if got[key] != count {
			t.Errorf("tag %s = %d, want %d", key, got[key], count)
		}
	}
}

func TestRandomStaysInTagAndChanges(t *testing.T) {
	lib := openFixture(t)
	first, err := lib.Random("唐", "", 0)
	if err != nil {
		t.Fatalf("Random: %v", err)
	}
	if first.Dynasty != "唐" {
		t.Errorf("got dynasty %q, want 唐", first.Dynasty)
	}
	for i := 0; i < 30; i++ {
		w, err := lib.Random("唐", "", first.ID)
		if err != nil {
			t.Fatalf("Random: %v", err)
		}
		if w.ID == first.ID {
			t.Fatalf("Random returned the excluded work %d", first.ID)
		}
		if w.Dynasty != "唐" {
			t.Errorf("got dynasty %q, want 唐", w.Dynasty)
		}
	}
	if _, err := lib.Random("", "不存在的体裁", 0); err == nil {
		t.Error("Random(unknown value) returned no error")
	}
}

func TestRandomCombinesDynastyAndGenre(t *testing.T) {
	lib := openFixture(t)
	for i := 0; i < 10; i++ {
		w, err := lib.Random("唐", "五言绝句", 0)
		if err != nil {
			t.Fatalf("Random(唐, 五言绝句): %v", err)
		}
		if w.Dynasty != "唐" || w.Genre != "五言绝句" {
			t.Errorf("got %s/%s, want 唐/五言绝句", w.Dynasty, w.Genre)
		}
	}
	if _, err := lib.Random("唐", "词", 0); err == nil {
		t.Error("Random(empty combination) returned no error")
	}
}

func TestGetSplitsContent(t *testing.T) {
	lib := openFixture(t)
	works, err := lib.Search("静夜思", "", "", 0, 10)
	if err != nil || len(works.Hits) != 1 {
		t.Fatalf("Search: %v, %d hits", err, len(works.Hits))
	}
	w, err := lib.Get(works.Hits[0].ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(w.Content) != 2 {
		t.Errorf("content lines = %d, want 2: %#v", len(w.Content), w.Content)
	}
	if !w.NeedsAids() {
		t.Error("a fresh work should need aids")
	}
	if _, err := lib.Get(9999); err == nil {
		t.Error("Get(unknown) returned no error")
	}
}

func TestSearchMatchesAuthorAndTitle(t *testing.T) {
	lib := openFixture(t)
	byAuthor, err := lib.Search("", "李白", "", 0, 10)
	if err != nil || len(byAuthor.Hits) != 1 || byAuthor.Hits[0].Title != "静夜思" {
		t.Fatalf("search by author: %v %#v", err, byAuthor)
	}
	byTitle, err := lib.Search("春晓", "", "", 0, 10)
	if err != nil || len(byTitle.Hits) != 1 || byTitle.Hits[0].Author != "孟浩然" {
		t.Fatalf("search by title: %v %#v", err, byTitle)
	}
	if byTitle.Hits[0].Excerpt == "" {
		t.Error("search hit has no excerpt")
	}
	none, err := lib.Search("不存在的关键词", "", "", 0, 10)
	if err != nil || len(none.Hits) != 0 {
		t.Fatalf("search miss: %v %#v", err, none)
	}
}

func TestSearchCombinesTitleAndAuthor(t *testing.T) {
	lib := openFixture(t)
	both, err := lib.Search("静夜", "李白", "", 0, 10)
	if err != nil || len(both.Hits) != 1 || both.Hits[0].Title != "静夜思" {
		t.Fatalf("search title+author: %v %#v", err, both)
	}
	// Both terms must match the same work.
	conflict, err := lib.Search("静夜思", "孟浩然", "", 0, 10)
	if err != nil || len(conflict.Hits) != 0 {
		t.Fatalf("search conflicting title+author: %v %#v", err, conflict)
	}
	empty, err := lib.Search("", "", "", 0, 10)
	if err != nil || len(empty.Hits) != 0 {
		t.Fatalf("search with no terms: %v %#v", err, empty)
	}
}

func TestSearchPagesThroughResults(t *testing.T) {
	lib := openFixture(t)
	empty, err := lib.Search("", "", "", 0, 10)
	if err != nil || len(empty.Hits) != 0 || empty.HasMore {
		t.Fatalf("empty search should not return rows: %v %#v", err, empty)
	}
	// Add three more 李白 works so the same author spans two pages.
	for _, title := range []string{"将进酒", "蜀道难", "早发白帝城"} {
		if _, err := lib.db.Exec(
			"INSERT INTO poems (title, dynasty, author, genre, content) VALUES (?, ?, ?, ?, ?)",
			title, "唐", "李白", "诗", "测试内容。",
		); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	page1, err := lib.Search("", "李白", "", 0, 2)
	if err != nil || len(page1.Hits) != 2 || !page1.HasMore {
		t.Fatalf("page1: %v %#v", err, page1)
	}
	page2, err := lib.Search("", "李白", "", 2, 2)
	if err != nil || len(page2.Hits) != 2 || page2.HasMore {
		t.Fatalf("page2: %v %#v", err, page2)
	}
	seen := map[int64]bool{}
	for _, hit := range append(page1.Hits, page2.Hits...) {
		if seen[hit.ID] {
			t.Errorf("hit %d repeated across pages", hit.ID)
		}
		seen[hit.ID] = true
	}
	if len(seen) != 4 {
		t.Errorf("got %d distinct hits, want 4", len(seen))
	}
}

func TestSearchMatchesContentIgnoringPunctuationAndLines(t *testing.T) {
	lib := openFixture(t)
	if _, err := lib.db.Exec(
		"INSERT INTO poems (title, dynasty, author, genre, content) VALUES (?, ?, ?, ?, ?)",
		"赤壁怀古节选", "宋", "苏轼", "词",
		"大江东去，浪淘尽，千古风流人物。\n故垒西边，人道是，三国周郎赤壁。",
	); err != nil {
		t.Fatalf("insert: %v", err)
	}
	// A remembered line typed without punctuation or line breaks still matches.
	byLine, err := lib.Search("", "", "浪淘尽千古", 0, 10)
	if err != nil || len(byLine.Hits) != 2 {
		t.Fatalf("search content without punctuation: %v %#v", err, byLine)
	}
	spanning, err := lib.Search("", "", "人物故垒", 0, 10)
	if err != nil || len(spanning.Hits) != 1 || spanning.Hits[0].Title != "赤壁怀古节选" {
		t.Fatalf("search content across line break: %v %#v", err, spanning)
	}
	if !strings.Contains(spanning.Hits[0].Excerpt, "人物。 故垒") {
		t.Errorf("content excerpt %q does not show the match", spanning.Hits[0].Excerpt)
	}
	miss, err := lib.Search("", "", "孤舟蓑笠翁", 0, 10)
	if err != nil || len(miss.Hits) != 0 {
		t.Fatalf("search content miss: %v %#v", err, miss)
	}
}

func TestSearchContentCombinesWithTitleAndAuthor(t *testing.T) {
	lib := openFixture(t)
	ok, err := lib.Search("静夜", "李白", "故乡", 0, 10)
	if err != nil || len(ok.Hits) != 1 || ok.Hits[0].Title != "静夜思" {
		t.Fatalf("search title+author+content: %v %#v", err, ok)
	}
	conflict, err := lib.Search("静夜思", "", "大江东去", 0, 10)
	if err != nil || len(conflict.Hits) != 0 {
		t.Fatalf("search conflicting title+content: %v %#v", err, conflict)
	}
	wrongAuthor, err := lib.Search("", "孟浩然", "故乡", 0, 10)
	if err != nil || len(wrongAuthor.Hits) != 0 {
		t.Fatalf("search conflicting author+content: %v %#v", err, wrongAuthor)
	}
}

func TestSearchContentTermNormalizesToEmpty(t *testing.T) {
	lib := openFixture(t)
	for _, term := range []string{"，。！", "  \n  "} {
		res, err := lib.Search("", "", term, 0, 10)
		if err != nil || len(res.Hits) != 0 || res.HasMore {
			t.Fatalf("search with blank content term %q: %v %#v", term, err, res)
		}
	}
}

func TestSearchContentSnippetWindow(t *testing.T) {
	lib := openFixture(t)
	long := strings.Repeat("春", 60) + "明月光" + strings.Repeat("秋", 60)
	if _, err := lib.db.Exec(
		"INSERT INTO poems (title, dynasty, author, genre, content) VALUES (?, ?, ?, ?, ?)",
		"长诗", "唐", "测试", "诗", long,
	); err != nil {
		t.Fatalf("insert: %v", err)
	}
	res, err := lib.Search("长诗", "", "明月光", 0, 10)
	if err != nil || len(res.Hits) != 1 {
		t.Fatalf("search long content: %v %#v", err, res)
	}
	got := res.Hits[0].Excerpt
	if !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") {
		t.Errorf("excerpt %q should mark both clipped ends", got)
	}
	if !strings.Contains(got, "明月光") {
		t.Errorf("excerpt %q does not contain the term", got)
	}
	if n := utf8.RuneCountInString(got); n > snippetRunes+2 {
		t.Errorf("excerpt %q has %d runes, want at most %d", got, n, snippetRunes+2)
	}
	// A match near the start keeps the beginning without a leading ellipsis.
	head, err := lib.Search("", "", "床前明月", 0, 10)
	if err != nil || len(head.Hits) != 1 {
		t.Fatalf("search content prefix: %v %#v", err, head)
	}
	if strings.HasPrefix(head.Hits[0].Excerpt, "…") || !strings.Contains(head.Hits[0].Excerpt, "床前明月") {
		t.Errorf("prefix match excerpt = %q", head.Hits[0].Excerpt)
	}
}

func TestSearchContentPagesThroughResults(t *testing.T) {
	lib := openFixture(t)
	for _, title := range []string{"甲", "乙", "丙", "丁"} {
		if _, err := lib.db.Exec(
			"INSERT INTO poems (title, dynasty, author, genre, content) VALUES (?, ?, ?, ?, ?)",
			title, "唐", "测试", "诗", "孤舟蓑笠翁，独钓寒江雪。",
		); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	page1, err := lib.Search("", "", "孤舟", 0, 2)
	if err != nil || len(page1.Hits) != 2 || !page1.HasMore {
		t.Fatalf("page1: %v %#v", err, page1)
	}
	page2, err := lib.Search("", "", "孤舟", 2, 2)
	if err != nil || len(page2.Hits) != 2 || page2.HasMore {
		t.Fatalf("page2: %v %#v", err, page2)
	}
	seen := map[int64]bool{}
	for _, hit := range append(page1.Hits, page2.Hits...) {
		if seen[hit.ID] {
			t.Errorf("hit %d repeated across pages", hit.ID)
		}
		seen[hit.ID] = true
	}
	if len(seen) != 4 {
		t.Errorf("got %d distinct hits, want 4", len(seen))
	}
}

func TestSearchContentOrdersByMatchPosition(t *testing.T) {
	lib := openFixture(t)
	row := func(title, content string) {
		if _, err := lib.db.Exec(
			"INSERT INTO poems (title, dynasty, author, genre, content) VALUES (?, ?, ?, ?, ?)",
			title, "唐", "测试", "诗", content,
		); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	row("后现", strings.Repeat("春", 20)+"孤舟")
	row("先现", "孤舟"+strings.Repeat("秋", 20))
	res, err := lib.Search("", "", "孤舟", 0, 10)
	if err != nil || len(res.Hits) != 2 {
		t.Fatalf("search content order: %v %#v", err, res)
	}
	if res.Hits[0].Title != "先现" {
		t.Errorf("search content order: got %q first, %q second", res.Hits[0].Title, res.Hits[1].Title)
	}
}

func TestSaveAidsCachesAndKeepsExisting(t *testing.T) {
	lib := openFixture(t)
	hits, err := lib.Search("静夜思", "", "", 0, 10)
	if err != nil || len(hits.Hits) != 1 {
		t.Fatalf("search: %v", err)
	}
	id := hits.Hits[0].ID
	saved, err := lib.SaveAids(id, Aids{
		Pinyin:       []string{"chuáng qián míng yuè guāng，yí shì dì shàng shuāng。", "jǔ tóu wàng míng yuè，dī tóu sī gù xiāng。"},
		Notes:        []string{"疑：好像。"},
		Translation:  []string{"明亮的月光洒在床前。", "我抬头望月，低头思乡。"},
		Appreciation: "语言明白如话。",
	})
	if err != nil {
		t.Fatalf("SaveAids: %v", err)
	}
	if saved.NeedsAids() {
		t.Fatalf("work still needs aids: %#v", saved)
	}
	// A second, partial update must not erase the existing material.
	again, err := lib.SaveAids(id, Aids{Notes: []string{"举头：抬头。"}})
	if err != nil {
		t.Fatalf("SaveAids second: %v", err)
	}
	if len(again.Notes) != 1 || again.Notes[0] != "举头：抬头。" {
		t.Errorf("notes = %#v", again.Notes)
	}
	if again.Appreciation != "语言明白如话。" || len(again.Pinyin) != 2 {
		t.Errorf("existing aids were dropped: %#v", again)
	}
}

func TestCreateAndUpdate(t *testing.T) {
	lib := openFixture(t)

	if _, err := lib.Create(Draft{Title: "", Content: []string{"x"}}); err == nil {
		t.Error("Create(empty title) returned no error")
	}
	if _, err := lib.Create(Draft{Title: "无正文", Content: []string{"  ", ""}}); err == nil {
		t.Error("Create(empty content) returned no error")
	}
	if _, err := lib.Create(Draft{
		Title:   "行数不齐",
		Content: []string{"一", "二"},
		Pinyin:  []string{"yi"},
	}); err == nil {
		t.Error("Create(misaligned pinyin) returned no error")
	}

	created, err := lib.Create(Draft{
		Title:        "  新篇  ",
		Dynasty:      "明",
		Author:       "张三",
		Genre:        "七言绝句",
		Content:      []string{" 第一句。", "", "第二句。 "},
		Pinyin:       []string{"dì yī jù。", "dì èr jù。"},
		Notes:        []string{" 第一句：示例。", ""},
		Translation:  []string{"第一句译文。", "第二句译文。"},
		Appreciation: " 结构工整。 ",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("Create returned no id")
	}
	if created.Title != "新篇" || len(created.Content) != 2 || created.Content[0] != "第一句。" {
		t.Errorf("unexpected created work: %#v", created)
	}
	if created.NeedsAids() {
		t.Errorf("created work should have complete aids: %#v", created)
	}
	if created.Appreciation != "结构工整。" {
		t.Errorf("appreciation = %q", created.Appreciation)
	}

	tags, err := lib.Tags()
	if err != nil {
		t.Fatalf("Tags: %v", err)
	}
	found := false
	for _, tag := range tags {
		if tag.Kind == KindDynasty && tag.Value == "明" && tag.Count == 1 {
			found = true
		}
	}
	if !found {
		t.Error("new dynasty tag was not counted")
	}

	updated, err := lib.Update(created.ID, Draft{
		Title:   "新篇（改）",
		Dynasty: "明",
		Author:  "张三",
		Genre:   "七言绝句",
		Content: []string{"改过的第一句。", "改过的第二句。"},
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Title != "新篇（改）" || len(updated.Content) != 2 || updated.Content[1] != "改过的第二句。" {
		t.Errorf("unexpected updated work: %#v", updated)
	}
	// Leaving the aids empty clears them, so the page can regenerate later.
	if !updated.NeedsAids() || len(updated.Pinyin) != 0 {
		t.Errorf("update should drop stale aids: %#v", updated)
	}

	if _, err := lib.Update(99999, Draft{Title: "缺失", Content: []string{"x"}}); err == nil {
		t.Error("Update(unknown id) returned no error")
	}
}

func TestSplitContent(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"blank", "  ", nil},
		{"lines", "第一行\r\n第二行\n\n第三行", []string{"第一行", "第二行", "第三行"}},
		{"sentences", "床前明月光，疑是地上霜。举头望明月，低头思故乡！", []string{"床前明月光，疑是地上霜。", "举头望明月，低头思故乡！"}},
	}
	for _, c := range cases {
		got := SplitContent(c.in)
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %#v, want %#v", c.name, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s[%d] = %q, want %q", c.name, i, got[i], c.want[i])
			}
		}
	}
}

func TestAidsSteps(t *testing.T) {
	w := Work{Title: "静夜思", Content: []string{"床前明月光，", "疑是地上霜。"}}
	steps := AidsSteps(w)
	if len(steps) != 4 {
		t.Fatalf("AidsSteps(missing all) = %d steps, want 4", len(steps))
	}
	wantFields := []string{AidPinyin, AidNotes, AidTranslation, AidAppreciation}
	for i, step := range steps {
		if step.Field != wantFields[i] || step.System == "" || step.Prompt == "" || step.Parse == nil {
			t.Errorf("step %d = %#v", i, step)
		}
	}
	if got := AidsSteps(Work{Content: w.Content, Pinyin: []string{"a", "b"}}); len(got) != 3 {
		t.Errorf("AidsSteps(pinyin filled) = %d steps, want 3", len(got))
	}
	filled := Work{
		Content:      w.Content,
		Pinyin:       []string{"a", "b"},
		Notes:        []string{"疑：好像。"},
		Translation:  []string{"x", "y"},
		Appreciation: "好诗。",
	}
	if got := AidsSteps(filled); len(got) != 0 {
		t.Errorf("AidsSteps(filled) = %d steps, want 0", len(got))
	}
}

func TestAidStepParse(t *testing.T) {
	w := Work{Title: "静夜思", Content: []string{"床前明月光，", "疑是地上霜。"}}
	steps := AidsSteps(w)

	// Code fences and stray prose around the JSON are tolerated.
	pinyin, err := steps[0].Parse("```json\n{\"pinyin\":[\" a \",\"b\"]}\n```")
	if err != nil {
		t.Fatalf("parse pinyin: %v", err)
	}
	if len(pinyin.Pinyin) != 2 || pinyin.Pinyin[0] != "a" || pinyin.Notes != nil || pinyin.Appreciation != "" {
		t.Errorf("unexpected pinyin aids: %#v", pinyin)
	}

	notes, err := steps[1].Parse("好的，这是注释：{\"notes\":[\" 疑：好像。 \"]}")
	if err != nil {
		t.Fatalf("parse notes: %v", err)
	}
	if len(notes.Notes) != 1 || notes.Notes[0] != "疑：好像。" {
		t.Errorf("unexpected notes aids: %#v", notes)
	}

	// Some models (e.g. mimo) emit multi-line strings with raw, unescaped
	// newlines inside JSON string literals; the parsers must tolerate them.
	appreciation, err := steps[3].Parse("{\n  \"appreciation\": \"第一段\n\n第二段\"\n}")
	if err != nil {
		t.Fatalf("parse appreciation (raw newlines): %v", err)
	}
	if appreciation.Appreciation != "第一段\n\n第二段" {
		t.Errorf("unexpected appreciation: %q", appreciation.Appreciation)
	}

	for _, step := range steps {
		if _, err := step.Parse("不是 JSON"); err == nil {
			t.Errorf("parse %s(garbage) returned no error", step.Field)
		}
	}
}
