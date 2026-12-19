// Package classics reads a poetry library from a SQLite database and caches
// AI-generated reading aids back into the same poems table. The database is
// expected to have at least the columns title, dynasty, author, genre and
// content; the pinyin, notes, translation and appreciation columns are added
// when missing so generated material survives between launches.
package classics

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

// The two tag columns of the poems table.
const (
	KindDynasty = "dynasty"
	KindGenre   = "genre"
)

// Tag is one distinct value of the dynasty or genre column with its poem count.
type Tag struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Work is one poem with its reading aids. Empty Pinyin, Notes, Translation or
// Appreciation means the database has not cached that piece of material yet.
type Work struct {
	ID           int64    `json:"id"`
	Title        string   `json:"title"`
	Dynasty      string   `json:"dynasty"`
	Author       string   `json:"author"`
	Genre        string   `json:"genre"`
	Content      []string `json:"content"`
	Pinyin       []string `json:"pinyin"`
	Notes        []string `json:"notes"`
	Translation  []string `json:"translation"`
	Appreciation string   `json:"appreciation"`
}

// NeedsAids reports whether some reading aid is still missing.
func (w Work) NeedsAids() bool {
	return len(w.Pinyin) != len(w.Content) ||
		len(w.Notes) == 0 ||
		len(w.Translation) == 0 ||
		strings.TrimSpace(w.Appreciation) == ""
}

// Hit is a search result: enough to pick a work without loading its aids.
type Hit struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Dynasty string `json:"dynasty"`
	Author  string `json:"author"`
	Genre   string `json:"genre"`
	Excerpt string `json:"excerpt"`
}

// SearchResult is one page of search hits and whether more rows remain after
// it, so the page can offer to load the next page from the database.
type SearchResult struct {
	Hits    []Hit `json:"hits"`
	HasMore bool  `json:"has_more"`
}

// SearchLimit is the default number of hits returned per page.
const SearchLimit = 50

// Aids is the material generated for one work.
type Aids struct {
	Pinyin       []string `json:"pinyin"`
	Notes        []string `json:"notes"`
	Translation  []string `json:"translation"`
	Appreciation string   `json:"appreciation"`
}

// Draft is the editable content of a work, used when creating or updating a
// row. Content, Pinyin, Notes and Translation hold one entry per line; Pinyin
// and Translation may be empty, but when present their line count must match
// the content.
type Draft struct {
	Title        string   `json:"title"`
	Dynasty      string   `json:"dynasty"`
	Author       string   `json:"author"`
	Genre        string   `json:"genre"`
	Content      []string `json:"content"`
	Pinyin       []string `json:"pinyin"`
	Notes        []string `json:"notes"`
	Translation  []string `json:"translation"`
	Appreciation string   `json:"appreciation"`
}

// Library is an open poetry database.
type Library struct {
	db       *sql.DB
	readOnly bool
	mu       sync.Mutex
}

const workColumns = "id, title, dynasty, author, genre, content, pinyin, notes, translation, appreciation"

// Open validates the database at path, adds the aid columns when allowed and
// keeps it ready for reads.
func Open(path string) (*Library, error) {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("未找到古诗词数据库 poetry.db：%s", path)
		}
		return nil, fmt.Errorf("读取古诗词数据库失败: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("打开古诗词数据库失败: %w", err)
	}
	// A single connection keeps the busy timeout in effect and serializes the
	// occasional cache write against reads.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化古诗词数据库失败: %w", err)
	}
	lib := &Library{db: db}
	if err := lib.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return lib, nil
}

// Close closes the database.
func (l *Library) Close() error {
	return l.db.Close()
}

// migrate checks the mandatory columns and adds the aid columns. A read-only
// database still serves poems; caching is simply reported as unavailable.
func (l *Library) migrate() error {
	cols, err := l.columns()
	if err != nil {
		return err
	}
	if _, ok := cols["poems"]; !ok {
		return errors.New("poetry.db 缺少 poems 数据表")
	}
	for _, name := range []string{"title", "dynasty", "author", "genre", "content"} {
		if !cols[name] {
			return fmt.Errorf("poems 数据表缺少 %s 列", name)
		}
	}
	for _, name := range []string{"pinyin", "notes", "translation", "appreciation"} {
		if cols[name] {
			continue
		}
		if _, err := l.db.Exec("ALTER TABLE poems ADD COLUMN " + name + " TEXT"); err != nil {
			l.readOnly = true
			continue
		}
	}
	// Filtering by genre is a common path; the index is a best-effort speedup.
	_, _ = l.db.Exec("CREATE INDEX IF NOT EXISTS idx_poems_genre ON poems(genre)")
	return nil
}

func (l *Library) columns() (map[string]bool, error) {
	rows, err := l.db.Query("PRAGMA table_info(poems)")
	if err != nil {
		return nil, fmt.Errorf("读取 poems 表结构失败: %w", err)
	}
	defer rows.Close()
	cols := map[string]bool{"poems": true}
	for rows.Next() {
		var (
			cid       int
			name      string
			typ       string
			notNull   int
			dfltValue any
			pk        int
		)
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dfltValue, &pk); err != nil {
			return nil, fmt.Errorf("读取 poems 表结构失败: %w", err)
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

// Tags returns the dynasty and genre values, most common first.
func (l *Library) Tags() ([]Tag, error) {
	tags := []Tag{}
	for _, col := range []string{KindDynasty, KindGenre} {
		query := "SELECT " + col + ", COUNT(*) FROM poems WHERE " +
			col + " IS NOT NULL AND TRIM(" + col + ") <> '' GROUP BY " + col +
			" ORDER BY COUNT(*) DESC, " + col
		rows, err := l.db.Query(query)
		if err != nil {
			return nil, fmt.Errorf("读取分类失败: %w", err)
		}
		for rows.Next() {
			var tag Tag
			tag.Kind = col
			if err := rows.Scan(&tag.Value, &tag.Count); err != nil {
				rows.Close()
				return nil, fmt.Errorf("读取分类失败: %w", err)
			}
			tags = append(tags, tag)
		}
		if err := rows.Close(); err != nil {
			return nil, fmt.Errorf("读取分类失败: %w", err)
		}
	}
	return tags, nil
}

// Get returns one work by id.
func (l *Library) Get(id int64) (Work, error) {
	row := l.db.QueryRow("SELECT "+workColumns+" FROM poems WHERE id = ?", id)
	w, err := scanWork(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Work{}, fmt.Errorf("未找到该篇作品")
	}
	if err != nil {
		return Work{}, fmt.Errorf("读取作品失败: %w", err)
	}
	return w, nil
}

// Random picks a work matching the dynasty and genre tags, avoiding excludeID
// when the filtered set holds another work, so "换一篇" always changes the
// piece. An empty tag does not filter that column.
func (l *Library) Random(dynasty, genre string, excludeID int64) (Work, error) {
	where, args := tagFilter(dynasty, genre)
	var total int
	if err := l.db.QueryRow("SELECT COUNT(*) FROM poems"+where, args...).Scan(&total); err != nil {
		return Work{}, fmt.Errorf("统计作品失败: %w", err)
	}
	if total == 0 {
		return Work{}, errors.New("该分类下暂无作品")
	}
	query := "SELECT " + workColumns + " FROM poems" + where + " LIMIT 1 OFFSET ?"
	for attempt := 0; attempt < 4; attempt++ {
		offset := rand.IntN(total)
		rowArgs := append(append([]any{}, args...), offset)
		w, err := scanWork(l.db.QueryRow(query, rowArgs...))
		if err != nil {
			return Work{}, fmt.Errorf("读取作品失败: %w", err)
		}
		if total == 1 || w.ID != excludeID {
			return w, nil
		}
	}
	// The excluded work kept coming up; settle for any other one.
	q := "SELECT " + workColumns + " FROM poems" + where
	rowArgs := append([]any{}, args...)
	if excludeID != 0 {
		if where == "" {
			q += " WHERE id <> ?"
		} else {
			q += " AND id <> ?"
		}
		rowArgs = append(rowArgs, excludeID)
	}
	q += " LIMIT 1"
	w, err := scanWork(l.db.QueryRow(q, rowArgs...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Work{}, errors.New("该分类下暂无作品")
		}
		return Work{}, fmt.Errorf("读取作品失败: %w", err)
	}
	return w, nil
}

// Search matches the title, author and content terms against the corresponding
// columns, requiring every given term to match the same work. Title and author
// are substring matches; content ignores whitespace and punctuation, so a
// remembered line finds the work even when typed without punctuation. Exact
// matches and shorter titles come first; when a content term is given, hits
// where it appears earlier rank first. When limit is 0 (or out of range)
// SearchLimit hits are returned; offset skips earlier hits so the page can
// load more.
func (l *Library) Search(title, author, content string, offset, limit int) (SearchResult, error) {
	title = strings.TrimSpace(title)
	author = strings.TrimSpace(author)
	normContent := normalizeForSearch(content)
	if title == "" && author == "" && normContent == "" {
		return SearchResult{Hits: []Hit{}}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = SearchLimit
	}
	if offset < 0 {
		offset = 0
	}
	if normContent != "" {
		return l.searchContent(title, author, []rune(normContent), offset, limit)
	}

	var (
		where     []string
		whereArgs []any
		order     []string
		orderArgs []any
	)
	if title != "" {
		where = append(where, `title LIKE ? ESCAPE '\'`)
		whereArgs = append(whereArgs, "%"+escapeLike(title)+"%")
		order = append(order, "CASE WHEN title = ? THEN 0 ELSE 1 END")
		orderArgs = append(orderArgs, title)
	}
	if author != "" {
		where = append(where, `author LIKE ? ESCAPE '\'`)
		whereArgs = append(whereArgs, "%"+escapeLike(author)+"%")
		order = append(order, "CASE WHEN author = ? THEN 0 ELSE 1 END")
		orderArgs = append(orderArgs, author)
	}
	order = append(order, "LENGTH(title)", "id")

	query := `SELECT id, title, dynasty, author, genre, content FROM poems
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY ` + strings.Join(order, ", ") + `
		LIMIT ? OFFSET ?`
	args := append(append(whereArgs, orderArgs...), limit+1, offset)
	rows, err := l.db.Query(query, args...)
	if err != nil {
		return SearchResult{}, fmt.Errorf("搜索作品失败: %w", err)
	}
	defer rows.Close()

	hits := []Hit{}
	for rows.Next() {
		var (
			hit     Hit
			dynasty sql.NullString
			author  sql.NullString
			genre   sql.NullString
			content string
		)
		if err := rows.Scan(&hit.ID, &hit.Title, &dynasty, &author, &genre, &content); err != nil {
			return SearchResult{}, fmt.Errorf("读取搜索结果失败: %w", err)
		}
		hit.Dynasty = dynasty.String
		hit.Author = author.String
		hit.Genre = genre.String
		hit.Excerpt = excerpt(content)
		hits = append(hits, hit)
	}
	if err := rows.Err(); err != nil {
		return SearchResult{}, fmt.Errorf("读取搜索结果失败: %w", err)
	}
	hasMore := len(hits) > limit
	if hasMore {
		hits = hits[:limit]
	}
	return SearchResult{Hits: hits, HasMore: hasMore}, nil
}

// contentCandidate is one row that matched every given search term, with the
// match position in its normalized content and the exact-match flags used for
// ordering before paging.
type contentCandidate struct {
	hit         Hit
	titleExact  bool
	authorExact bool
	pos         int
}

// searchContent matches the content term in Go: normalized substring matching
// cannot be expressed as a cheap SQL condition, so the title and author filters
// run in the database and content matching, ordering and paging happen here.
// The ordering mirrors the SQL path and then prefers hits where the term
// appears earlier.
func (l *Library) searchContent(title, author string, term []rune, offset, limit int) (SearchResult, error) {
	var (
		where     []string
		whereArgs []any
	)
	if title != "" {
		where = append(where, `title LIKE ? ESCAPE '\'`)
		whereArgs = append(whereArgs, "%"+escapeLike(title)+"%")
	}
	if author != "" {
		where = append(where, `author LIKE ? ESCAPE '\'`)
		whereArgs = append(whereArgs, "%"+escapeLike(author)+"%")
	}
	query := `SELECT id, title, dynasty, author, genre, content FROM poems`
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, " AND ")
	}
	rows, err := l.db.Query(query, whereArgs...)
	if err != nil {
		return SearchResult{}, fmt.Errorf("搜索作品失败: %w", err)
	}
	defer rows.Close()

	candidates := []contentCandidate{}
	for rows.Next() {
		var (
			hit       Hit
			dynasty   sql.NullString
			authorCol sql.NullString
			genre     sql.NullString
			content   sql.NullString
		)
		if err := rows.Scan(&hit.ID, &hit.Title, &dynasty, &authorCol, &genre, &content); err != nil {
			return SearchResult{}, fmt.Errorf("读取搜索结果失败: %w", err)
		}
		pos, snippet, ok := contentSnippet(content.String, term)
		if !ok {
			continue
		}
		hit.Dynasty = dynasty.String
		hit.Author = authorCol.String
		hit.Genre = genre.String
		hit.Excerpt = snippet
		candidates = append(candidates, contentCandidate{
			hit:         hit,
			titleExact:  title != "" && hit.Title == title,
			authorExact: author != "" && hit.Author == author,
			pos:         pos,
		})
	}
	if err := rows.Err(); err != nil {
		return SearchResult{}, fmt.Errorf("读取搜索结果失败: %w", err)
	}

	// Keep this order in step with the SQL path and content position.
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.titleExact != b.titleExact {
			return a.titleExact
		}
		if a.authorExact != b.authorExact {
			return a.authorExact
		}
		if a.pos != b.pos {
			return a.pos < b.pos
		}
		if la, lb := utf8.RuneCountInString(a.hit.Title), utf8.RuneCountInString(b.hit.Title); la != lb {
			return la < lb
		}
		return a.hit.ID < b.hit.ID
	})

	if offset >= len(candidates) {
		return SearchResult{Hits: []Hit{}}, nil
	}
	end := offset + limit
	hasMore := len(candidates) > end
	if end > len(candidates) {
		end = len(candidates)
	}
	hits := make([]Hit, 0, end-offset)
	for _, candidate := range candidates[offset:end] {
		hits = append(hits, candidate.hit)
	}
	return SearchResult{Hits: hits, HasMore: hasMore}, nil
}

// SaveAids writes the generated material into the row, keeping any aid that
// is already stored.
func (l *Library) SaveAids(id int64, aids Aids) (Work, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	w, err := l.Get(id)
	if err != nil {
		return Work{}, err
	}
	if l.readOnly {
		return Work{}, errors.New("poetry.db 不可写，无法缓存 AI 生成的内容")
	}
	pinyin := w.Pinyin
	if len(aids.Pinyin) == len(w.Content) {
		pinyin = aids.Pinyin
	}
	notes := w.Notes
	if len(aids.Notes) > 0 {
		notes = aids.Notes
	}
	translation := w.Translation
	if len(aids.Translation) == len(w.Content) {
		translation = aids.Translation
	}
	appreciation := w.Appreciation
	if strings.TrimSpace(aids.Appreciation) != "" {
		appreciation = strings.TrimSpace(aids.Appreciation)
	}
	if _, err := l.db.Exec(
		"UPDATE poems SET pinyin = ?, notes = ?, translation = ?, appreciation = ? WHERE id = ?",
		encodeList(pinyin), encodeList(notes), encodeList(translation), encodeText(appreciation), id,
	); err != nil {
		return Work{}, fmt.Errorf("缓存 AI 生成内容失败: %w", err)
	}
	return l.Get(id)
}

// Create inserts a manually entered work and returns the stored row, including
// the id the database assigned.
func (l *Library) Create(draft Draft) (Work, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	fields, err := prepareDraft(draft)
	if err != nil {
		return Work{}, err
	}
	if l.readOnly {
		return Work{}, errors.New("poetry.db 不可写，无法新增作品")
	}
	res, err := l.db.Exec(
		`INSERT INTO poems (title, dynasty, author, genre, content, pinyin, notes, translation, appreciation)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		fields.title, fields.dynasty, fields.author, fields.genre, fields.content,
		fields.pinyin, fields.notes, fields.translation, fields.appreciation,
	)
	if err != nil {
		return Work{}, fmt.Errorf("新增作品失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Work{}, fmt.Errorf("新增作品失败: %w", err)
	}
	return l.Get(id)
}

// Update saves edits to an existing work and returns the stored row.
func (l *Library) Update(id int64, draft Draft) (Work, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	fields, err := prepareDraft(draft)
	if err != nil {
		return Work{}, err
	}
	if l.readOnly {
		return Work{}, errors.New("poetry.db 不可写，无法保存修改")
	}
	res, err := l.db.Exec(
		`UPDATE poems SET title = ?, dynasty = ?, author = ?, genre = ?, content = ?,
		        pinyin = ?, notes = ?, translation = ?, appreciation = ?
		 WHERE id = ?`,
		fields.title, fields.dynasty, fields.author, fields.genre, fields.content,
		fields.pinyin, fields.notes, fields.translation, fields.appreciation, id,
	)
	if err != nil {
		return Work{}, fmt.Errorf("保存修改失败: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return Work{}, fmt.Errorf("保存修改失败: %w", err)
	}
	if affected == 0 {
		return Work{}, errors.New("未找到该篇作品")
	}
	return l.Get(id)
}

// draftFields holds a Draft prepared for a write: values trimmed and encoded
// the way the columns expect them.
type draftFields struct {
	title, dynasty, author, genre string
	content                       string
	pinyin, notes, translation    any
	appreciation                  any
}

func prepareDraft(draft Draft) (draftFields, error) {
	title := strings.TrimSpace(draft.Title)
	if title == "" {
		return draftFields{}, errors.New("题目不能为空")
	}
	content := cleanLines(draft.Content)
	if len(content) == 0 {
		return draftFields{}, errors.New("原文不能为空")
	}
	pinyin, err := alignLines("拼音", draft.Pinyin, len(content))
	if err != nil {
		return draftFields{}, err
	}
	translation, err := alignLines("译文", draft.Translation, len(content))
	if err != nil {
		return draftFields{}, err
	}
	return draftFields{
		title:        title,
		dynasty:      strings.TrimSpace(draft.Dynasty),
		author:       strings.TrimSpace(draft.Author),
		genre:        strings.TrimSpace(draft.Genre),
		content:      strings.Join(content, "\n"),
		pinyin:       encodeList(pinyin),
		notes:        encodeList(cleanLines(draft.Notes)),
		translation:  encodeList(translation),
		appreciation: encodeText(strings.TrimSpace(draft.Appreciation)),
	}, nil
}

// cleanLines trims each line, drops blanks and removes trailing empty lines.
func cleanLines(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			out = append(out, value)
		}
	}
	return out
}

// alignLines validates that a per-line aid either stays empty or has exactly
// one entry for each content line.
func alignLines(label string, values []string, want int) ([]string, error) {
	lines := make([]string, 0, len(values))
	for _, value := range values {
		lines = append(lines, strings.TrimSpace(value))
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil, nil
	}
	if len(lines) != want {
		return nil, fmt.Errorf("%s行数需与原文一致（原文 %d 行，当前 %d 行）", label, want, len(lines))
	}
	return lines, nil
}

func tagFilter(dynasty, genre string) (string, []any) {
	conditions := []string{}
	args := []any{}
	if value := strings.TrimSpace(dynasty); value != "" {
		conditions = append(conditions, "dynasty = ?")
		args = append(args, value)
	}
	if value := strings.TrimSpace(genre); value != "" {
		conditions = append(conditions, "genre = ?")
		args = append(args, value)
	}
	if len(conditions) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func scanWork(row *sql.Row) (Work, error) {
	var (
		w            Work
		dynasty      sql.NullString
		author       sql.NullString
		genre        sql.NullString
		content      string
		pinyin       sql.NullString
		notes        sql.NullString
		translation  sql.NullString
		appreciation sql.NullString
	)
	if err := row.Scan(&w.ID, &w.Title, &dynasty, &author, &genre, &content,
		&pinyin, &notes, &translation, &appreciation); err != nil {
		return Work{}, err
	}
	w.Dynasty = dynasty.String
	w.Author = author.String
	w.Genre = genre.String
	w.Content = SplitContent(content)
	w.Pinyin = decodeList(pinyin.String)
	w.Notes = decodeList(notes.String)
	w.Translation = decodeList(translation.String)
	w.Appreciation = appreciation.String
	return w, nil
}

// SplitContent turns the stored content into display lines. Some rows keep
// line breaks; others pack the whole piece into one string, which is then
// split after the sentence punctuation so each line can carry its pinyin.
func SplitContent(raw string) []string {
	text := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if text == "" {
		return []string{}
	}
	lines := []string{}
	if strings.Contains(text, "\n") {
		for _, line := range strings.Split(text, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				lines = append(lines, line)
			}
		}
		return lines
	}
	var current strings.Builder
	flush := func() {
		if line := strings.TrimSpace(current.String()); line != "" {
			lines = append(lines, line)
		}
		current.Reset()
	}
	for _, r := range text {
		current.WriteRune(r)
		switch r {
		case '。', '！', '？', '；', '!', '?', ';':
			flush()
		}
	}
	flush()
	return lines
}

// excerpt returns the opening of the piece for a search result.
func excerpt(raw string) string {
	lines := SplitContent(raw)
	if len(lines) == 0 {
		return ""
	}
	return truncateRunes(lines[0], 44)
}

func truncateRunes(s string, limit int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

// searchStrip lists the characters ignored when matching a poem's text:
// whitespace and punctuation differ between stored copies and how a reader
// types a remembered line.
var searchStrip = []string{
	" ", "\t", "\n", "\r", "\u00a0", "　",
	"，", "。", "、", "；", "：", "？", "！", "…", "—", "·",
	"《", "》", "「", "」", "『", "』", "（", "）", "〈", "〉",
	"“", "”", "‘", "’", ",", ".", ";", ":", "?", "!", "\"", "'", "(", ")", "-",
}

var (
	searchStripSet = func() map[rune]bool {
		set := map[rune]bool{}
		for _, s := range searchStrip {
			for _, r := range s {
				set[r] = true
			}
		}
		return set
	}()

	searchStripper = func() *strings.Replacer {
		pairs := make([]string, 0, len(searchStrip)*2)
		for _, s := range searchStrip {
			pairs = append(pairs, s, "")
		}
		return strings.NewReplacer(pairs...)
	}()

	lineJoiner = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")
)

// normalizeForSearch drops the characters in searchStrip so matching is not
// sensitive to whitespace or punctuation.
func normalizeForSearch(s string) string {
	return searchStripper.Replace(s)
}

// Snippet window sizes in runes: the text shown around a content match, with
// the match placed a little past the start so its context reads naturally.
const (
	snippetRunes  = 44
	snippetBefore = 14
)

// contentSnippet locates term in raw, ignoring searchStrip characters, and
// returns its position in the normalized rune sequence plus a single-line
// display window around the match, marked with ellipses where it was cut.
func contentSnippet(raw string, term []rune) (int, string, bool) {
	if len(term) == 0 {
		return 0, "", false
	}
	display := []rune(strings.TrimSpace(lineJoiner.Replace(raw)))
	norm := make([]rune, 0, len(display))
	at := make([]int, 0, len(display))
	for i, r := range display {
		if searchStripSet[r] {
			continue
		}
		norm = append(norm, r)
		at = append(at, i)
	}
	first := -1
	for i := 0; i+len(term) <= len(norm); i++ {
		matched := true
		for j, r := range term {
			if norm[i+j] != r {
				matched = false
				break
			}
		}
		if matched {
			first = i
			break
		}
	}
	if first < 0 {
		return 0, "", false
	}
	matchStart, matchEnd := at[first], at[first+len(term)-1]+1
	start := matchStart - snippetBefore
	if start < 0 {
		start = 0
	}
	after := snippetRunes - (matchEnd - start)
	if after < 0 {
		after = 0
	}
	end := matchEnd + after
	if end > len(display) {
		end = len(display)
	}
	var b strings.Builder
	if start > 0 {
		b.WriteRune('…')
	}
	b.WriteString(string(display[start:end]))
	if end < len(display) {
		b.WriteRune('…')
	}
	return first, b.String(), true
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "%", `\%`)
	s = strings.ReplaceAll(s, "_", `\_`)
	return s
}

func encodeList(values []string) any {
	if len(values) == 0 {
		return nil
	}
	data, err := json.Marshal(values)
	if err != nil {
		return nil
	}
	return string(data)
}

func encodeText(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func decodeList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var values []string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return []string{}
	}
	for i := range values {
		values[i] = strings.TrimSpace(values[i])
	}
	return values
}
