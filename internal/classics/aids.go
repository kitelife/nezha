package classics

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// The four reading aids. Each one is produced by its own pipeline step, so a
// malformed reply or a failure only affects that piece of material.
const (
	AidPinyin       = "pinyin"
	AidNotes        = "notes"
	AidTranslation  = "translation"
	AidAppreciation = "appreciation"
)

// AidStep is one stage of the generation pipeline: a single aid asked of the
// model in its own request.
type AidStep struct {
	// Field names the aid this step produces, e.g. AidPinyin.
	Field string
	// Label names the aid in log lines, e.g. "拼音".
	Label string
	// System and Prompt are the two messages sent to the model.
	System string
	Prompt string
	// Parse turns the model reply into an Aids holding just this field.
	Parse func(raw string) (Aids, error)
}

// AidsSteps returns the pipeline steps whose material is still missing from
// w, in generation order: pinyin, notes, translation, appreciation.
func AidsSteps(w Work) []AidStep {
	steps := []AidStep{}
	if len(w.Pinyin) != len(w.Content) {
		steps = append(steps, pinyinStep(w))
	}
	if len(w.Notes) == 0 {
		steps = append(steps, notesStep(w))
	}
	if len(w.Translation) == 0 {
		steps = append(steps, translationStep(w))
	}
	if strings.TrimSpace(w.Appreciation) == "" {
		steps = append(steps, appreciationStep(w))
	}
	return steps
}

const pinyinSystemPrompt = `你是一位精通汉语音韵的学者，正在为古诗文逐行标注拼音。
请只返回一个 JSON 对象，不要输出思考过程、Markdown 代码块或 JSON 以外的任何文字。对象包含且仅包含以下字段：
- "pinyin"：字符串数组，长度必须与用户给出的原文行数完全一致，逐行给出带声调的汉语拼音，音节之间用空格分隔，不加标点。`

const notesSystemPrompt = `你是一位精通中国古代文学与训诂的学者，正在为古诗文编写注释。
请只返回一个 JSON 对象，不要输出思考过程、Markdown 代码块或 JSON 以外的任何文字。对象包含且仅包含以下字段：
- "notes"：字符串数组，解释生僻字词、典故、地名与人名，每条写成“词语：解释”，只保留确有必要的条目。`

const translationSystemPrompt = `你是一位精通中国古代文学的学者，正在为古诗文逐行撰写现代汉语译文。
请只返回一个 JSON 对象，不要输出思考过程、Markdown 代码块或 JSON 以外的任何文字。对象包含且仅包含以下字段：
- "translation"：字符串数组，长度必须与用户给出的原文行数完全一致，逐行给出通顺的现代汉语翻译。`

const appreciationSystemPrompt = `你是一位精通中国古代文学与文学史的学者，正在为古诗文撰写赏析。
请只返回一个 JSON 对象，不要输出思考过程、Markdown 代码块或 JSON 以外的任何文字。对象包含且仅包含以下字段：
- "appreciation"：字符串，完整的赏析，分 2 到 4 段，段落之间用两个换行分隔，结合章法、意象、情感与文学史地位，避免空泛套话。`

func pinyinStep(w Work) AidStep {
	return AidStep{
		Field:  AidPinyin,
		Label:  "拼音",
		System: pinyinSystemPrompt,
		Prompt: aidPrompt(w, "逐行标注拼音"),
		Parse: func(raw string) (Aids, error) {
			var out struct {
				Pinyin []string `json:"pinyin"`
			}
			if err := parseAidsJSON(raw, &out); err != nil {
				return Aids{}, err
			}
			return Aids{Pinyin: cleanList(out.Pinyin)}, nil
		},
	}
}

func notesStep(w Work) AidStep {
	return AidStep{
		Field:  AidNotes,
		Label:  "注释",
		System: notesSystemPrompt,
		Prompt: aidPrompt(w, "编写注释"),
		Parse: func(raw string) (Aids, error) {
			var out struct {
				Notes []string `json:"notes"`
			}
			if err := parseAidsJSON(raw, &out); err != nil {
				return Aids{}, err
			}
			return Aids{Notes: cleanList(out.Notes)}, nil
		},
	}
}

func translationStep(w Work) AidStep {
	return AidStep{
		Field:  AidTranslation,
		Label:  "译文",
		System: translationSystemPrompt,
		Prompt: aidPrompt(w, "逐行翻译成现代汉语"),
		Parse: func(raw string) (Aids, error) {
			var out struct {
				Translation []string `json:"translation"`
			}
			if err := parseAidsJSON(raw, &out); err != nil {
				return Aids{}, err
			}
			return Aids{Translation: cleanList(out.Translation)}, nil
		},
	}
}

func appreciationStep(w Work) AidStep {
	return AidStep{
		Field:  AidAppreciation,
		Label:  "赏析",
		System: appreciationSystemPrompt,
		Prompt: aidPrompt(w, "撰写赏析"),
		Parse: func(raw string) (Aids, error) {
			var out struct {
				Appreciation string `json:"appreciation"`
			}
			if err := parseAidsJSON(raw, &out); err != nil {
				return Aids{}, err
			}
			return Aids{Appreciation: strings.TrimSpace(out.Appreciation)}, nil
		},
	}
}

// aidPrompt supplies the work and its line-by-line original text; the output
// schema lives in the step's system prompt.
func aidPrompt(w Work, task string) string {
	var b strings.Builder
	b.WriteString("请为下面这篇作品")
	b.WriteString(task)
	b.WriteString("。\n\n题目：")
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
	b.WriteString("\n请按系统要求返回只包含一个字段的 JSON。")
	return b.String()
}

// parseAidsJSON extracts the JSON object from a model reply and decodes it
// into target, tolerating a surrounding code fence, stray prose and raw
// control characters inside string literals.
func parseAidsJSON(raw string, target any) error {
	text := strings.TrimSpace(raw)
	if text == "" {
		return errors.New("模型没有返回内容")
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
		return errors.New("模型返回的内容不是 JSON")
	}
	if err := json.Unmarshal([]byte(escapeRawControls(text[start:end+1])), target); err != nil {
		return fmt.Errorf("解析模型返回的 JSON 失败: %w", err)
	}
	return nil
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

// cleanList trims every entry and drops blank ones.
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
