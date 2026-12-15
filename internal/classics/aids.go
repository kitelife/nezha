package classics

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// AidsSystemPrompt defines the role and the JSON contract. The model only sees
// this prompt plus one user message, so the required fields and their shapes
// are spelled out here instead of being implied.
const AidsSystemPrompt = `你是一位精通中国古代文学、训诂与汉语音韵的学者，正在为古诗文生成学习资料。
请只返回一个 JSON 对象，不要输出思考过程、Markdown 代码块或 JSON 以外的任何文字。对象包含且仅包含以下字段：
- "pinyin"：字符串数组，长度必须与用户给出的原文行数完全一致，逐行给出带声调的汉语拼音，音节之间用空格分隔，不加标点。
- "notes"：字符串数组，解释生僻字词、典故、地名与人名，每条写成“词语：解释”，只保留确有必要的条目。
- "translation"：字符串数组，长度必须与用户给出的原文行数完全一致，逐行给出通顺的现代汉语翻译。
- "appreciation"：字符串，完整的赏析，分 2 到 4 段，段落之间用两个换行分隔，结合章法、意象、情感与文学史地位，避免空泛套话。
不要添加上述四个字段以外的字段，也不要遗漏其中任何一个。`

// AidsPrompt supplies the work and its line-by-line original text; the output
// schema lives in AidsSystemPrompt.
func AidsPrompt(w Work) string {
	var b strings.Builder
	b.WriteString("请为下面这篇作品生成学习资料。\n\n")
	b.WriteString("题目：")
	b.WriteString(w.Title)
	b.WriteString("\n朝代：")
	b.WriteString(w.Dynasty)
	b.WriteString("\n作者：")
	b.WriteString(w.Author)
	b.WriteString("\n体裁：")
	b.WriteString(w.Genre)
	b.WriteString("\n\n原文（共 ")
	fmt.Fprintf(&b, "%d", len(w.Content))
	b.WriteString(" 行，请保持行序与行数）：\n")
	for i, line := range w.Content {
		fmt.Fprintf(&b, "%d. %s\n", i+1, line)
	}
	b.WriteString("\n请按系统要求返回包含四个字段的 JSON。")
	return b.String()
}

// ParseAids extracts the JSON object from a model reply, tolerating a
// surrounding code fence or stray prose.
func ParseAids(raw string) (Aids, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return Aids{}, errors.New("模型没有返回内容")
	}
	if strings.HasPrefix(text, "```") {
		if idx := strings.Index(text, "\n"); idx >= 0 {
			text = text[idx+1:]
		}
		if idx := strings.LastIndex(text, "```"); idx >= 0 {
			text = text[:idx]
		}
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return Aids{}, errors.New("模型返回的内容不是 JSON")
	}
	var aids Aids
	if err := json.Unmarshal([]byte(escapeRawControls(text[start:end+1])), &aids); err != nil {
		return Aids{}, fmt.Errorf("解析模型返回的 JSON 失败: %w", err)
	}
	return aids.normalize(), nil
}

// escapeRawControls rewrites raw control characters (newline, carriage
// return, tab) that appear inside JSON string literals into their escaped
// forms. Some models emit multi-line strings without escaping them, which
// encoding/json rejects; control characters between tokens are already valid
// JSON and are left untouched.
func escapeRawControls(s string) string {
	var b strings.Builder
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !inString {
			if c == '"' {
				inString = true
			}
			b.WriteByte(c)
			continue
		}
		switch c {
		case '\\':
			b.WriteByte(c)
			if i+1 < len(s) {
				i++
				b.WriteByte(s[i])
			}
		case '"':
			inString = false
			b.WriteByte(c)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// normalize trims every string and drops blank entries.
func (a Aids) normalize() Aids {
	out := Aids{
		Pinyin:       cleanList(a.Pinyin),
		Notes:        cleanList(a.Notes),
		Translation:  cleanList(a.Translation),
		Appreciation: strings.TrimSpace(a.Appreciation),
	}
	return out
}

func cleanList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, strings.TrimSpace(value))
	}
	return out
}
