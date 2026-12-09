import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Channel } from "mygo-runtime";
import { BookOpen, Info, Pencil, Plus, RefreshCw, Search, Sparkles, X } from "lucide-react";

import { Classics as ClassicsApi, Settings as SettingsApi } from "../mygo";
import type { Draft, Hit, Tag, Work } from "../mygo";
import { errorMessage } from "../lib/errors";
import { renderMarkdown } from "../lib/markdown";
import { useToast } from "../components/Toast";
import { PageHeader, Spinner } from "../components/ui";
import { Button } from "../components/arc/button/button";
import { Input } from "../components/arc/input/input";
import { Textarea } from "../components/arc/textarea/textarea";
import SegmentedControl from "../components/arc/segmented-control/segmented-control";
import { Select } from "../components/arc/select/select";
import { SearchField } from "../components/arc/search-field/search-field";
import { Dialog, DialogContent } from "../components/arc/dialog/dialog";
import { EmptyState } from "../components/arc/empty-state/empty-state";

interface ChatMessage {
  role: "user" | "assistant";
  content: string;
}

interface TagFilter {
  dynasty: string;
  genre: string;
}

const EMPTY_FILTER: TagFilter = { dynasty: "", genre: "" };
const ALL = "__all";
const SEARCH_PAGE_SIZE = 50;

interface EditorDraft {
  title: string;
  dynasty: string;
  author: string;
  genre: string;
  content: string;
  pinyin: string;
  notes: string;
  translation: string;
  appreciation: string;
}

interface EditorState {
  mode: "create" | "edit";
  id: number | null;
  draft: EditorDraft;
}

const EMPTY_DRAFT: EditorDraft = {
  title: "",
  dynasty: "",
  author: "",
  genre: "",
  content: "",
  pinyin: "",
  notes: "",
  translation: "",
  appreciation: "",
};

function draftFromWork(work: Work): EditorDraft {
  return {
    title: work.title,
    dynasty: work.dynasty,
    author: work.author,
    genre: work.genre,
    content: work.content.join("\n"),
    pinyin: work.pinyin.join("\n"),
    notes: work.notes.join("\n"),
    translation: work.translation.join("\n"),
    appreciation: work.appreciation,
  };
}

// linesFromText splits a textarea into the per-line arrays the backend stores.
// Trailing blank lines are ignored so a stray newline does not shift the aids.
function linesFromText(text: string, dropEmpty = false): string[] {
  const lines = text
    .replace(/\r\n/g, "\n")
    .split("\n")
    .map((line) => line.replace(/\s+$/, ""));
  while (lines.length > 0 && lines[lines.length - 1].trim() === "") lines.pop();
  return dropEmpty ? lines.filter((line) => line.trim() !== "") : lines;
}

const HAN_CHARACTER = /\p{Script=Han}/u;
const PUNCTUATION = /\p{P}+/gu;

function isHanCharacter(char: string): boolean {
  return HAN_CHARACTER.test(char);
}

// pinyinSyllables splits a stored pinyin line into syllables. The model writes
// them space-separated without punctuation, but manual entries may keep the
// poem's punctuation, so punctuation is treated as a separator too.
function pinyinSyllables(line: string): string[] {
  return line
    .replace(PUNCTUATION, " ")
    .trim()
    .split(/\s+/)
    .filter(Boolean);
}

// PoemLine aligns each pinyin syllable above its Chinese character when the
// syllable count matches. Otherwise it falls back to the pinyin line centered
// above the text, which still reads correctly when the counts differ.
function PoemLine({ text, pinyin, showPinyin }: { text: string; pinyin: string; showPinyin: boolean }) {
  const chars = Array.from(text);
  const syllables = pinyinSyllables(pinyin);
  const hanCount = chars.filter(isHanCharacter).length;
  const aligned = showPinyin && syllables.length > 0 && syllables.length === hanCount;

  if (!aligned) {
    return (
      <div className="classics-line">
        {showPinyin && pinyin ? (
          <span className="classics-pinyin" aria-hidden="true">
            {pinyin}
          </span>
        ) : null}
        <span className="classics-text">{text}</span>
      </div>
    );
  }

  let next = 0;
  return (
    <div className="classics-line is-aligned">
      <span className="classics-ruby" aria-hidden="true">
        {chars.map((char, index) => {
          const han = isHanCharacter(char);
          const syllable = han ? (syllables[next++] ?? "") : "";
          return (
            <span className="classics-char" data-punctuation={han ? undefined : ""} key={index}>
              <span className="classics-pinyin">{syllable}</span>
              <span className="classics-text">{char}</span>
            </span>
          );
        })}
      </span>
      <span className="sr-only">{text}</span>
    </div>
  );
}

function suggestedQuestions(work: Work): string[] {
  const first = work.content[0]?.replace(/[，。！？；：]$/, "") ?? "";
  return [
    `《${work.title}》的创作背景是什么？`,
    first ? `“${first}”一句该如何理解？` : "这首作品的主旨是什么？",
    "作品中运用了哪些意象，有什么作用？",
    "请比较它与同题材作品的异同。",
  ];
}

function aiReady(
  ai: { engine?: string; providers: { base_url: string; model: string }[]; active_index: number } | undefined,
): boolean {
  if (!ai) return false;
  if (ai.engine === "logoscode") return true;
  if (ai.providers.length === 0) return false;
  const provider = ai.providers[ai.active_index];
  return Boolean(provider && provider.base_url.trim() && provider.model.trim());
}

function needsAids(work: Work): boolean {
  return (
    work.pinyin.length !== work.content.length ||
    work.notes.length === 0 ||
    work.translation.length === 0 ||
    !work.appreciation.trim()
  );
}

export default function Classics({ active = true }: { active?: boolean }) {
  const toast = useToast();
  const [tags, setTags] = useState<Tag[]>([]);
  const [filter, setFilter] = useState<TagFilter>(EMPTY_FILTER);
  const [work, setWork] = useState<Work | null>(null);
  const [showPinyin, setShowPinyin] = useState(true);
  const [qaOpen, setQaOpen] = useState(false);
  const [loading, setLoading] = useState(true);
  const [loadingText, setLoadingText] = useState("正在取出名篇…");
  const [generating, setGenerating] = useState(false);
  const [error, setError] = useState("");

  const [titleQuery, setTitleQuery] = useState("");
  const [authorQuery, setAuthorQuery] = useState("");
  const [searchTerms, setSearchTerms] = useState({ title: "", author: "" });
  const [hits, setHits] = useState<Hit[] | null>(null);
  const [hasMore, setHasMore] = useState(false);
  const [searching, setSearching] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);

  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [question, setQuestion] = useState("");
  const [asking, setAsking] = useState(false);
  const [aiConfigured, setAiConfigured] = useState<boolean | null>(null);
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [saving, setSaving] = useState(false);
  const abortRef = useRef<AbortController | null>(null);
  const loadingTimerRef = useRef<number | null>(null);
  const requestRef = useRef(0);

  const checkAI = useCallback(async () => {
    try {
      const data = await SettingsApi.load();
      setAiConfigured(aiReady(data.ai));
    } catch {
      setAiConfigured(false);
    }
  }, []);

  const beginLoading = (text: string, later?: string) => {
    setLoading(true);
    setLoadingText(text);
    if (loadingTimerRef.current !== null) window.clearTimeout(loadingTimerRef.current);
    if (later) {
      loadingTimerRef.current = window.setTimeout(() => setLoadingText(later), 1600);
    }
  };

  const endLoading = () => {
    if (loadingTimerRef.current !== null) {
      window.clearTimeout(loadingTimerRef.current);
      loadingTimerRef.current = null;
    }
    setLoading(false);
  };

  const applyWork = (next: Work) => {
    setWork(next);
    setMessages([]);
    setShowPinyin(next.pinyin.length === next.content.length && next.pinyin.length > 0);
  };

  // generateAids fills pinyin, notes, translation and appreciation with the AI
  // model after the original text is already on screen. The result is applied
  // only when the same work is still selected.
  const generateAids = async (target: Work) => {
    if (!needsAids(target)) return;
    const token = requestRef.current;
    setGenerating(true);
    try {
      const updated = await ClassicsApi.generateAids(target.id);
      if (token !== requestRef.current) return;
      setWork((prev) => (prev && prev.id === updated.id ? updated : prev));
      if (updated.pinyin.length === updated.content.length && updated.pinyin.length > 0) {
        setShowPinyin(true);
      }
    } catch (e) {
      if (token !== requestRef.current) return;
      toast.show("error", `AI 生成失败：${errorMessage(e)}`);
    } finally {
      if (token === requestRef.current) setGenerating(false);
    }
  };

  const refreshTags = async () => {
    try {
      setTags(await ClassicsApi.tags());
    } catch (e) {
      toast.show("error", `读取分类失败：${errorMessage(e)}`);
    }
  };

  const updateDraft = (patch: Partial<EditorDraft>) => {
    setEditor((prev) => (prev ? { ...prev, draft: { ...prev.draft, ...patch } } : prev));
  };

  const openCreate = () => {
    stopAsking();
    setSearchOpen(false);
    setHits(null);
    setEditor({ mode: "create", id: null, draft: { ...EMPTY_DRAFT } });
  };

  const openEdit = () => {
    if (!work) return;
    stopAsking();
    setSearchOpen(false);
    setHits(null);
    setEditor({ mode: "edit", id: work.id, draft: draftFromWork(work) });
  };

  const saveEditor = async () => {
    if (!editor || saving) return;
    const content = linesFromText(editor.draft.content, true);
    if (!editor.draft.title.trim()) {
      toast.show("warning", "请填写题目");
      return;
    }
    if (content.length === 0) {
      toast.show("warning", "请填写原文");
      return;
    }
    const pinyin = linesFromText(editor.draft.pinyin);
    if (pinyin.length > 0 && pinyin.length !== content.length) {
      toast.show("warning", "拼音需与原文行数一致，或留空");
      return;
    }
    const translation = linesFromText(editor.draft.translation);
    if (translation.length > 0 && translation.length !== content.length) {
      toast.show("warning", "译文需与原文行数一致，或留空");
      return;
    }
    const draft: Draft = {
      title: editor.draft.title.trim(),
      dynasty: editor.draft.dynasty.trim(),
      author: editor.draft.author.trim(),
      genre: editor.draft.genre.trim(),
      content,
      pinyin,
      notes: linesFromText(editor.draft.notes, true),
      translation,
      appreciation: editor.draft.appreciation.trim(),
    };
    setSaving(true);
    try {
      const saved =
        editor.mode === "create"
          ? await ClassicsApi.create(draft)
          : await ClassicsApi.update(editor.id ?? 0, draft);
      applyWork(saved);
      setEditor(null);
      setTitleQuery("");
      setAuthorQuery("");
      setHits(null);
      toast.show("success", editor.mode === "create" ? "已新增作品" : "已保存修改");
      void refreshTags();
    } catch (e) {
      toast.show("error", `保存失败：${errorMessage(e)}`);
    } finally {
      setSaving(false);
    }
  };

  const draw = useCallback(
    async (next: TagFilter, exclude: number) => {
      const token = ++requestRef.current;
      setFilter(next);
      setGenerating(false);
      beginLoading("正在取出名篇…");
      setError("");
      try {
        const picked = await ClassicsApi.random(next.dynasty, next.genre, exclude);
        if (token !== requestRef.current) return;
        applyWork(picked);
        void generateAids(picked);
      } catch (e) {
        if (token !== requestRef.current) return;
        const message = errorMessage(e);
        setError(message);
        toast.show("error", `加载古文失败：${message}`);
      } finally {
        if (token === requestRef.current) endLoading();
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [toast],
  );

  const open = useCallback(
    async (id: number) => {
      const token = ++requestRef.current;
      setGenerating(false);
      beginLoading("正在加载作品…");
      setError("");
      try {
        const picked = await ClassicsApi.get(id);
        if (token !== requestRef.current) return;
        applyWork(picked);
        void generateAids(picked);
      } catch (e) {
        if (token !== requestRef.current) return;
        const message = errorMessage(e);
        setError(message);
        toast.show("error", `加载古文失败：${message}`);
      } finally {
        if (token === requestRef.current) endLoading();
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [toast],
  );

  useEffect(() => {
    let cancelled = false;
    ClassicsApi.tags()
      .then((list) => {
        if (cancelled) return;
        setTags(list);
        void draw(EMPTY_FILTER, 0);
      })
      .catch((e) => {
        if (cancelled) return;
        const message = errorMessage(e);
        setError(message);
        endLoading();
        toast.show("error", `读取分类失败：${message}`);
      });
    void checkAI();
    return () => {
      cancelled = true;
      abortRef.current?.abort();
      if (loadingTimerRef.current !== null) window.clearTimeout(loadingTimerRef.current);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Settings can change while this tool stays mounted; re-check when shown.
  useEffect(() => {
    if (active) void checkAI();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active]);

  const stopAsking = () => {
    abortRef.current?.abort();
    abortRef.current = null;
    setAsking(false);
    setMessages((prev) => {
      const last = prev[prev.length - 1];
      return prev.length > 0 && last.role === "assistant" && last.content === "" ? prev.slice(0, -1) : prev;
    });
  };

  const applyFilter = (kind: "dynasty" | "genre", value: string) => {
    const next = value === ALL ? "" : value;
    setFilter((prev) => (prev[kind] === next ? prev : { ...prev, [kind]: next }));
  };

  const nextWork = () => {
    stopAsking();
    void draw(filter, work?.id ?? 0);
  };

  const searchLabel = [
    searchTerms.title ? `题目「${searchTerms.title}」` : "",
    searchTerms.author ? `作者「${searchTerms.author}」` : "",
  ]
    .filter(Boolean)
    .join("、");

  const runSearch = async (event?: FormEvent) => {
    event?.preventDefault();
    const terms = { title: titleQuery.trim(), author: authorQuery.trim() };
    if ((!terms.title && !terms.author) || searching) return;
    setSearching(true);
    try {
      const result = await ClassicsApi.search(terms.title, terms.author, 0, SEARCH_PAGE_SIZE);
      setHits(result.hits);
      setHasMore(result.has_more);
      setSearchTerms(terms);
    } catch (e) {
      toast.show("error", `搜索失败：${errorMessage(e)}`);
    } finally {
      setSearching(false);
    }
  };

  const loadMore = async () => {
    if (!hits || !hasMore || loadingMore) return;
    setLoadingMore(true);
    try {
      const result = await ClassicsApi.search(searchTerms.title, searchTerms.author, hits.length, SEARCH_PAGE_SIZE);
      setHits([...hits, ...result.hits]);
      setHasMore(result.has_more);
    } catch (e) {
      toast.show("error", `加载更多失败：${errorMessage(e)}`);
    } finally {
      setLoadingMore(false);
    }
  };

  const openHit = (hit: Hit) => {
    stopAsking();
    setSearchOpen(false);
    setHits(null);
    setHasMore(false);
    setTitleQuery("");
    setAuthorQuery("");
    void open(hit.id);
  };

  const ask = async (raw?: string) => {
    const text = (raw ?? question).trim();
    if (!text || !work || asking) return;
    if (aiConfigured === false) {
      toast.show("warning", "请先在设置中配置 AI 模型");
      return;
    }

    const history: ChatMessage[] = [...messages, { role: "user", content: text }];
    setMessages([...history, { role: "assistant", content: "" }]);
    setQuestion("");
    setAsking(true);

    const controller = new AbortController();
    abortRef.current = controller;
    const channel = new Channel<string>((delta) => {
      setMessages((prev) => {
        if (prev.length === 0) return prev;
        const copy = [...prev];
        const last = copy[copy.length - 1];
        copy[copy.length - 1] = { ...last, content: last.content + delta };
        return copy;
      });
    });

    try {
      await ClassicsApi.ask.with({ signal: controller.signal })(work.id, history, channel);
    } catch (e) {
      if (controller.signal.aborted) return;
      const message = errorMessage(e);
      setMessages((prev) => {
        if (prev.length === 0) return prev;
        const copy = [...prev];
        const last = copy[copy.length - 1];
        if (last.role === "assistant" && last.content === "") {
          copy[copy.length - 1] = { ...last, content: `（回答失败：${message}）` };
        }
        return copy;
      });
      toast.show("error", `提问失败：${message}`);
    } finally {
      if (abortRef.current === controller) abortRef.current = null;
      setAsking(false);
      if (!controller.signal.aborted) {
        setMessages((prev) => {
          const last = prev[prev.length - 1];
          if (prev.length > 0 && last.role === "assistant" && last.content === "") {
            return [...prev.slice(0, -1), { ...last, content: "（模型没有返回内容）" }];
          }
          return prev;
        });
      }
    }
  };

  const aidsMissing = work ? needsAids(work) : false;
  const hasPinyin = Boolean(work && work.pinyin.length === work.content.length && work.pinyin.length > 0);

  const dynastyOptions = [
    { value: ALL, label: "全部" },
    ...tags
      .filter((tag) => tag.kind === "dynasty")
      .map((tag) => ({ value: tag.value, label: `${tag.value} · ${tag.count}` })),
  ];
  const genreOptions = [
    { value: ALL, label: "全部" },
    ...tags
      .filter((tag) => tag.kind === "genre")
      .map((tag) => ({ value: tag.value, label: `${tag.value} · ${tag.count}` })),
  ];

  return (
    <div className="page">
      <PageHeader title="古文赏析">
        {editor ? null : (
          <>
            <Button variant="secondary" onClick={openCreate} disabled={loading || saving}>
              <Plus size={16} />
              新增
            </Button>
            <Button variant="secondary" onClick={() => setSearchOpen(true)}>
              <Search size={16} />
              搜索
            </Button>
          </>
        )}
      </PageHeader>

      {editor ? (
        <section className="card classics-editor">
          <div className="card-head">
            <h3>{editor.mode === "create" ? "新增作品" : "编辑作品"}</h3>
            <span className="muted">
              {editor.mode === "edit" && editor.id ? `#${editor.id}` : "保存后写入 poetry.db"}
            </span>
          </div>
          <div className="grid grid-2">
            <div className="span-2">
              <Input
                label="题目"
                value={editor.draft.title}
                onChange={(event) => updateDraft({ title: event.currentTarget.value })}
                placeholder="例如 静夜思"
              />
            </div>
            <Input
              label="朝代"
              value={editor.draft.dynasty}
              onChange={(event) => updateDraft({ dynasty: event.currentTarget.value })}
              placeholder="例如 唐"
            />
            <Input
              label="作者"
              value={editor.draft.author}
              onChange={(event) => updateDraft({ author: event.currentTarget.value })}
              placeholder="例如 李白"
            />
            <Input
              label="体裁"
              value={editor.draft.genre}
              onChange={(event) => updateDraft({ genre: event.currentTarget.value })}
              placeholder="例如 五言绝句"
            />
            <div className="span-2">
              <Textarea
                label="原文（每行一句）"
                value={editor.draft.content}
                onChange={(event) => updateDraft({ content: event.currentTarget.value })}
                placeholder={"床前明月光，疑是地上霜。\n举头望明月，低头思故乡。"}
                rows={8}
              />
            </div>
            <Textarea
              label="拼音（可选，需与原文逐行对应）"
              value={editor.draft.pinyin}
              onChange={(event) => updateDraft({ pinyin: event.currentTarget.value })}
              placeholder="chuáng qián míng yuè guāng"
              rows={5}
            />
            <Textarea
              label="译文（可选，需与原文逐行对应）"
              value={editor.draft.translation}
              onChange={(event) => updateDraft({ translation: event.currentTarget.value })}
              placeholder="明亮的月光洒在床前。"
              rows={5}
            />
            <div className="span-2">
              <Textarea
                label="注释（每行一条，可选）"
                value={editor.draft.notes}
                onChange={(event) => updateDraft({ notes: event.currentTarget.value })}
                placeholder="疑：好像。"
                rows={4}
              />
            </div>
            <div className="span-2">
              <Textarea
                label="赏析（可选）"
                value={editor.draft.appreciation}
                onChange={(event) => updateDraft({ appreciation: event.currentTarget.value })}
                placeholder="语言明白如话，写尽羁旅思乡之情。"
                rows={6}
              />
            </div>
          </div>
          <p className="section-note">
            标题与原文必填；拼音、译文要么留空，要么与原文行数一致。留空的内容可在保存后通过「重试生成」交给 AI 补全。
          </p>
          <div className="row">
            <Button onClick={() => void saveEditor()} loading={saving}>
              {editor.mode === "create" ? "新增" : "保存"}
            </Button>
            <Button variant="secondary" onClick={() => setEditor(null)} disabled={saving}>
              取消
            </Button>
          </div>
        </section>
      ) : null}

      {editor ? null : (
        <>
          <div className="classics-filters" role="group" aria-label="分类筛选">
            <Select
              label="朝代"
              options={dynastyOptions}
              value={filter.dynasty || ALL}
              onValueChange={(value) => applyFilter("dynasty", value)}
            />
            <Select
              label="体裁"
              options={genreOptions}
              value={filter.genre || ALL}
              onValueChange={(value) => applyFilter("genre", value)}
            />
            <Button onClick={nextWork} loading={loading}>
              <RefreshCw size={16} />
              换一篇
            </Button>
          </div>

          {!work ? (
            loading ? (
              <EmptyState icon={<Spinner />} title={loadingText} description="正在整理原文与资料，请稍候。" />
            ) : (
              <EmptyState
                icon={<BookOpen size={24} strokeWidth={1.5} />}
                title="暂时没有可展示的篇目"
                description={error || "换一个朝代或体裁筛选条件试试。"}
                action={
                  <Button variant="secondary" onClick={() => void draw(filter, 0)}>
                    重试
                  </Button>
                }
              />
            )
          ) : (
            <div className={`classics-layout${qaOpen ? " with-qa" : ""}`}>
              <div className="classics-main">
                <section className="card classics-reading">
                  <div className="classics-reading-head">
                    <div className="classics-title">
                      <span className="classics-meta">
                        {[work.dynasty, work.author, work.genre].filter(Boolean).join(" · ")}
                      </span>
                      <h2>{work.title}</h2>
                    </div>
                    <div className="classics-hero-actions">
                      {hasPinyin ? (
                        <SegmentedControl
                          options={[
                            { value: "with", label: "含拼音" },
                            { value: "plain", label: "仅原文" },
                          ]}
                          value={showPinyin ? "with" : "plain"}
                          onValueChange={(value) => setShowPinyin(value === "with")}
                        />
                      ) : null}
                      <Button variant="secondary" size="sm" onClick={openEdit}>
                        <Pencil size={15} />
                        编辑
                      </Button>
                      <Button
                        variant={qaOpen ? "primary" : "secondary"}
                        size="sm"
                        onClick={() => setQaOpen((open) => !open)}
                        aria-pressed={qaOpen}
                      >
                        <Sparkles size={15} />
                        {qaOpen ? "收起 AI" : "AI 提问"}
                      </Button>
                    </div>
                  </div>

                  <div className="classics-reading-body">
                    {loading ? (
                      <div className="classics-hint" data-tone="info">
                        <Spinner label="加载中" />
                        <span>{loadingText}</span>
                      </div>
                    ) : null}

                    {aidsMissing && !loading ? (
                      <div className="classics-hint">
                        {generating ? <Spinner label="AI 生成中" /> : <Info size={16} />}
                        <span>
                          {generating
                            ? "原文已先呈现；AI 正在后台补充拼音、注释、译文与赏析，完成后会自动更新。"
                            : aiConfigured === false
                              ? "poems 表中还没有这篇的注释、拼音、译文与赏析；在「设置 · AI 模型」中配置模型后会自动生成并缓存。"
                              : aiConfigured === true
                                ? "这篇的注释、拼音、译文与赏析尚未生成完整，AI 调用可能失败了，可重试。"
                                : "正在检查 AI 模型配置…"}
                        </span>
                        {!generating && aiConfigured === true ? (
                          <Button variant="secondary" size="sm" onClick={() => void generateAids(work)}>
                            重试生成
                          </Button>
                        ) : null}
                      </div>
                    ) : null}

                    <span className="classics-reading-label">原文 · {work.content.length} 行</span>
                    <div className={`classics-poem${showPinyin && hasPinyin ? " with-pinyin" : ""}`}>
                      {work.content.map((line, index) => (
                        <PoemLine
                          key={index}
                          text={line}
                          pinyin={work.pinyin[index] ?? ""}
                          showPinyin={showPinyin && hasPinyin}
                        />
                      ))}
                    </div>
                  </div>
                </section>

                {work.notes.length > 0 ? (
                  <section className="card classics-detail">
                    <div className="card-head">
                      <h3>注释</h3>
                    </div>
                    <ul className="classics-notes">
                      {work.notes.map((note, index) => (
                        <li key={index}>{note}</li>
                      ))}
                    </ul>
                  </section>
                ) : null}

                {work.translation.length > 0 ? (
                  <section className="card classics-detail">
                    <div className="card-head">
                      <h3>译文</h3>
                    </div>
                    <div className="classics-prose">
                      {work.translation.map((line, index) => (
                        <p key={index}>{line}</p>
                      ))}
                    </div>
                  </section>
                ) : null}

                {work.appreciation.trim() ? (
                  <section className="card classics-detail">
                    <div className="card-head">
                      <h3>赏析</h3>
                    </div>
                    <div className="classics-prose">
                      {work.appreciation.split(/\n{2,}/).map((para, index) => (
                        <p key={index}>{para}</p>
                      ))}
                    </div>
                  </section>
                ) : null}
              </div>

              {qaOpen ? (
                <aside className="classics-aside" aria-label="AI 问答">
                  <section className="card classics-qa">
                    <div className="card-head">
                      <h3>向 AI 提问</h3>
                      <div className="classics-qa-tools">
                        <span>已结合本篇原文与资料</span>
                        <Button
                          variant="secondary"
                          size="sm"
                          aria-label="收起 AI 问答"
                          onClick={() => setQaOpen(false)}
                        >
                          <X size={15} />
                        </Button>
                      </div>
                    </div>

                    {aiConfigured === false ? (
                      <div className="classics-hint">
                        <Info size={16} />
                        <span>尚未配置可用的 AI 模型，请到「设置 · AI 模型」中填写接口地址、模型名与密钥。</span>
                      </div>
                    ) : null}

                    {messages.length > 0 ? (
                      <div className="classics-chat">
                        {messages.map((item, index) => (
                          <div className={`classics-bubble is-${item.role}`} key={index}>
                            <span className="classics-role">{item.role === "user" ? "你" : "AI"}</span>
                            <div className="classics-bubble-body">
                              {item.role === "assistant" && item.content ? (
                                <div
                                  className="classics-markdown"
                                  dangerouslySetInnerHTML={{ __html: renderMarkdown(item.content) }}
                                />
                              ) : (
                                item.content || (asking && index === messages.length - 1 ? "正在思考…" : "")
                              )}
                            </div>
                          </div>
                        ))}
                      </div>
                    ) : (
                      <div className="classics-suggestions">
                        {suggestedQuestions(work).map((item) => (
                          <button
                            key={item}
                            type="button"
                            className="classics-suggestion"
                            onClick={() => void ask(item)}
                            disabled={asking || aiConfigured === false}
                          >
                            {item}
                          </button>
                        ))}
                      </div>
                    )}

                    <div className="classics-ask-row">
                      <div className="classics-ask-field">
                        <Textarea
                          label="输入问题"
                          value={question}
                          onChange={(event) => setQuestion(event.currentTarget.value)}
                          placeholder="就这篇作品提问，例如：这首诗好在哪里？"
                          rows={3}
                          disabled={aiConfigured === false}
                        />
                        {asking ? (
                          <Button variant="secondary" size="sm" className="classics-ask-submit" onClick={stopAsking}>
                            停止
                          </Button>
                        ) : (
                          <Button
                            size="sm"
                            className="classics-ask-submit"
                            onClick={() => void ask()}
                            disabled={!question.trim() || aiConfigured === false}
                          >
                            提问
                          </Button>
                        )}
                      </div>
                    </div>
                    <p className="section-note">
                      原文来自 poetry.db；注释、拼音、译文与赏析由 AI 生成后写回数据库，仅供学习参考。
                    </p>
                  </section>
                </aside>
              ) : null}
            </div>
          )}
        </>
      )}

      <Dialog open={searchOpen} onOpenChange={setSearchOpen}>
        <DialogContent
          className="classics-search-dialog"
          title="搜索作品"
          description="可按题目、作者或两者一起筛选，点击结果直接打开该篇。"
        >
          <div className="classics-search-modal">
            <form className="classics-search" onSubmit={runSearch}>
              <div className="classics-search-fields">
                <SearchField
                  label="题目"
                  value={titleQuery}
                  onValueChange={setTitleQuery}
                  placeholder="例如：静夜思"
                  autoFocus
                />
                <SearchField
                  label="作者"
                  value={authorQuery}
                  onValueChange={setAuthorQuery}
                  placeholder="例如：李白"
                />
              </div>
              <Button
                variant="secondary"
                type="submit"
                loading={searching}
                disabled={!titleQuery.trim() && !authorQuery.trim()}
              >
                搜索
              </Button>
            </form>

            {hits ? (
              hits.length === 0 ? (
                <p className="classics-result-empty">没有找到与{searchLabel}匹配的作品</p>
              ) : (
                <div className="classics-results" role="list" aria-label="搜索结果">
                  {hits.map((hit) => (
                    <button
                      key={hit.id}
                      type="button"
                      role="listitem"
                      className="classics-result"
                      onClick={() => openHit(hit)}
                    >
                      <span className="classics-result-main">
                        <strong>{hit.title}</strong>
                        <span className="classics-result-meta">
                          {[hit.dynasty, hit.author, hit.genre].filter(Boolean).join(" · ")}
                        </span>
                      </span>
                      <span className="classics-result-excerpt">{hit.excerpt}</span>
                    </button>
                  ))}
                  {hasMore ? (
                    <button
                      type="button"
                      className="classics-result-more"
                      onClick={() => void loadMore()}
                      disabled={loadingMore}
                    >
                      {loadingMore ? "加载中…" : "更多…"}
                    </button>
                  ) : null}
                </div>
              )
            ) : (
              <p className="classics-result-empty">填写题目或作者后点击搜索，或按回车。</p>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
