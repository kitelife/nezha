import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Button, Glass, Input, SegmentedControl, Spinner } from "glisse";
import { Channel } from "mygo-runtime";

import { Classics as ClassicsApi, Settings as SettingsApi } from "../mygo";
import type { Draft, Hit, Tag, Work } from "../mygo";
import { errorMessage } from "../lib/errors";
import { renderMarkdown } from "../lib/markdown";
import { useToast } from "../components/Toast";
import { GlassTextarea, ToolHeader } from "../components/ui";
import { BookIcon, CloseIcon, EditIcon, InfoIcon, PlusIcon, RefreshIcon, SparkIcon } from "../components/icons";

interface ChatMessage {
  role: "user" | "assistant";
  content: string;
}

interface TagFilter {
  dynasty: string;
  genre: string;
}

const EMPTY_FILTER: TagFilter = { dynasty: "", genre: "" };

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

const TAG_GROUPS = [
  { kind: "dynasty", label: "朝代" },
  { kind: "genre", label: "体裁" },
] as const;

function suggestedQuestions(work: Work): string[] {
  const first = work.content[0]?.replace(/[，。！？；：]$/, "") ?? "";
  return [
    `《${work.title}》的创作背景是什么？`,
    first ? `“${first}”一句该如何理解？` : "这首作品的主旨是什么？",
    "作品中运用了哪些意象，有什么作用？",
    "请比较它与同题材作品的异同。",
  ];
}

function aiReady(ai: { providers: { base_url: string; model: string }[]; active_index: number } | undefined): boolean {
  if (!ai || ai.providers.length === 0) return false;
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

  const [query, setQuery] = useState("");
  const [searchLabel, setSearchLabel] = useState("");
  const [hits, setHits] = useState<Hit[] | null>(null);
  const [searching, setSearching] = useState(false);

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
    setHits(null);
    setEditor({ mode: "create", id: null, draft: { ...EMPTY_DRAFT } });
  };

  const openEdit = () => {
    if (!work) return;
    stopAsking();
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
      setQuery("");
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

  const selectTag = (tag: Tag) => {
    const next = tag.kind === "genre" ? { ...filter, genre: tag.value } : { ...filter, dynasty: tag.value };
    if (next.dynasty === filter.dynasty && next.genre === filter.genre) return;
    setFilter(next);
  };

  const clearFilter = (kind: string) => {
    const next = kind === "genre" ? { ...filter, genre: "" } : { ...filter, dynasty: "" };
    if (next.dynasty === filter.dynasty && next.genre === filter.genre) return;
    setFilter(next);
  };

  const nextWork = () => {
    stopAsking();
    void draw(filter, work?.id ?? 0);
  };

  const runSearch = async (event?: FormEvent) => {
    event?.preventDefault();
    const keyword = query.trim();
    if (!keyword || searching) return;
    setSearching(true);
    try {
      const list = await ClassicsApi.search(keyword);
      setHits(list);
      setSearchLabel(keyword);
    } catch (e) {
      toast.show("error", `搜索失败：${errorMessage(e)}`);
    } finally {
      setSearching(false);
    }
  };

  const openHit = (hit: Hit) => {
    stopAsking();
    setHits(null);
    setQuery("");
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

  return (
    <div className="tool classics">
      <ToolHeader
        title="古文赏析"
        hint={
          editor
            ? "填写或修改作品信息，保存后写回 poetry.db；拼音与译文可留空，稍后交给 AI 补全。"
            : "可按朝代与体裁组合筛选并随机取一篇，或搜索作者与题目；缺少的注释、拼音、译文与赏析会由 AI 生成并缓存。"
        }
      >
        {editor ? null : (
          <>
            <Button variant="glass" onClick={openCreate} icon={<PlusIcon />} disabled={loading || saving}>
              新增
            </Button>
            <Button
              variant="glass"
              onClick={() => setQaOpen((open) => !open)}
              icon={<SparkIcon />}
              aria-pressed={qaOpen}
            >
              {qaOpen ? "收起 AI" : "AI 提问"}
            </Button>
            <Button variant="filled" onClick={nextWork} loading={loading} icon={<RefreshIcon />}>
              换一篇
            </Button>
          </>
        )}
      </ToolHeader>

      {editor ? (
        <section className="classics-card classics-editor">
          <div className="classics-card-head">
            <h3>{editor.mode === "create" ? "新增作品" : "编辑作品"}</h3>
            <span>{editor.mode === "edit" && editor.id ? `#${editor.id}` : "保存后写入 poetry.db"}</span>
          </div>
          <div className="form-grid">
            <div className="field field-wide">
              <span className="field-label">题目</span>
              <Input
                value={editor.draft.title}
                onValueChange={(value) => updateDraft({ title: value })}
                placeholder="例如 静夜思"
                aria-label="题目"
              />
            </div>
            <div className="field">
              <span className="field-label">朝代</span>
              <Input
                value={editor.draft.dynasty}
                onValueChange={(value) => updateDraft({ dynasty: value })}
                placeholder="例如 唐"
                aria-label="朝代"
              />
            </div>
            <div className="field">
              <span className="field-label">作者</span>
              <Input
                value={editor.draft.author}
                onValueChange={(value) => updateDraft({ author: value })}
                placeholder="例如 李白"
                aria-label="作者"
              />
            </div>
            <div className="field">
              <span className="field-label">体裁</span>
              <Input
                value={editor.draft.genre}
                onValueChange={(value) => updateDraft({ genre: value })}
                placeholder="例如 五言绝句"
                aria-label="体裁"
              />
            </div>
            <div className="field field-wide">
              <span className="field-label">原文（每行一句）</span>
              <GlassTextarea
                value={editor.draft.content}
                onValueChange={(value) => updateDraft({ content: value })}
                placeholder={"床前明月光，疑是地上霜。\n举头望明月，低头思故乡。"}
                aria-label="原文"
                rows={8}
              />
            </div>
            <div className="field">
              <span className="field-label">拼音（可选，需与原文逐行对应）</span>
              <GlassTextarea
                value={editor.draft.pinyin}
                onValueChange={(value) => updateDraft({ pinyin: value })}
                placeholder="chuáng qián míng yuè guāng"
                aria-label="拼音"
                rows={5}
              />
            </div>
            <div className="field">
              <span className="field-label">译文（可选，需与原文逐行对应）</span>
              <GlassTextarea
                value={editor.draft.translation}
                onValueChange={(value) => updateDraft({ translation: value })}
                placeholder="明亮的月光洒在床前。"
                aria-label="译文"
                rows={5}
              />
            </div>
            <div className="field field-wide">
              <span className="field-label">注释（每行一条，可选）</span>
              <GlassTextarea
                value={editor.draft.notes}
                onValueChange={(value) => updateDraft({ notes: value })}
                placeholder="疑：好像。"
                aria-label="注释"
                rows={4}
              />
            </div>
            <div className="field field-wide">
              <span className="field-label">赏析（可选）</span>
              <GlassTextarea
                value={editor.draft.appreciation}
                onValueChange={(value) => updateDraft({ appreciation: value })}
                placeholder="语言明白如话，写尽羁旅思乡之情。"
                aria-label="赏析"
                rows={6}
              />
            </div>
          </div>
          <p className="settings-note">标题与原文必填；拼音、译文要么留空，要么与原文行数一致。留空的内容可在保存后通过「重试生成」交给 AI 补全。</p>
          <div className="row">
            <Button variant="filled" onClick={() => void saveEditor()} loading={saving}>
              {editor.mode === "create" ? "新增" : "保存"}
            </Button>
            <Button variant="glass" onClick={() => setEditor(null)} disabled={saving}>
              取消
            </Button>
          </div>
        </section>
      ) : null}

      {editor ? null : (
        <>
      <form className="classics-search" onSubmit={runSearch}>
        <input
          className="classics-search-input"
          value={query}
          onChange={(event) => setQuery(event.currentTarget.value)}
          placeholder="按作者或题目搜索，例如：李白、静夜思"
          aria-label="搜索作者或题目"
        />
        <Button variant="glass" type="submit" loading={searching} disabled={!query.trim()}>
          搜索
        </Button>
        {hits ? (
          <Button variant="glass" onClick={() => setHits(null)}>
            取消
          </Button>
        ) : null}
      </form>

      {hits ? (
        <div className="classics-results" role="list" aria-label="搜索结果">
          {hits.length === 0 ? (
            <p className="classics-result-empty">没有找到与「{searchLabel}」匹配的作品</p>
          ) : (
            hits.map((hit) => (
              <button key={hit.id} type="button" role="listitem" className="classics-result" onClick={() => openHit(hit)}>
                <span className="classics-result-main">
                  <strong>{hit.title}</strong>
                  <span className="classics-result-meta">
                    {[hit.dynasty, hit.author, hit.genre].filter(Boolean).join(" · ")}
                  </span>
                </span>
                <span className="classics-result-excerpt">{hit.excerpt}</span>
              </button>
            ))
          )}
        </div>
      ) : null}

      <div className="classics-tag-groups" aria-label="分类标签">
        {TAG_GROUPS.map((group) => {
          const groupTags = tags.filter((tag) => tag.kind === group.kind);
          const activeValue = group.kind === "genre" ? filter.genre : filter.dynasty;
          return (
            <div className="classics-tag-row" key={group.kind}>
              <span className="classics-tag-label">{group.label}</span>
              <div className="classics-tags" role="tablist" aria-label={`${group.label}分类`}>
                <button
                  type="button"
                  role="tab"
                  aria-selected={!activeValue}
                  className={`classics-chip${!activeValue ? " is-active" : ""}`}
                  onClick={() => clearFilter(group.kind)}
                >
                  全部
                </button>
                {groupTags.map((tag) => {
                  const active = activeValue === tag.value;
                  return (
                    <button
                      key={tag.value}
                      type="button"
                      role="tab"
                      aria-selected={active}
                      className={`classics-chip${active ? " is-active" : ""}`}
                      onClick={() => selectTag(tag)}
                    >
                      <span>{tag.value}</span>
                      <small>{tag.count} 篇</small>
                    </button>
                  );
                })}
              </div>
            </div>
          );
        })}
      </div>

      {loading && !work ? (
        <div className="empty-state">
          <Spinner aria-label="加载中" />
          <span>{loadingText}</span>
        </div>
      ) : null}

      {!loading && !work ? (
        <div className="empty-state">
          <BookIcon />
          <span>{error || "暂时没有可展示的篇目"}</span>
          <Button variant="glass" onClick={() => void draw(filter, 0)}>
            重试
          </Button>
        </div>
      ) : null}

      {work ? (
        <div className={`classics-layout${qaOpen ? " with-qa" : ""}`}>
          <div className="classics-main">
            <Glass className="classics-hero">
              <div className="classics-title">
                <span className="classics-meta">
                  {[work.dynasty, work.author, work.genre].filter(Boolean).join(" · ")}
                </span>
                <h2>{work.title}</h2>
              </div>
              <div className="classics-hero-actions">
                {hasPinyin ? (
                  <SegmentedControl
                    size="sm"
                    items={[
                      { value: "with", label: "含拼音" },
                      { value: "plain", label: "仅原文" },
                    ]}
                    value={showPinyin ? "with" : "plain"}
                    onValueChange={(value) => setShowPinyin(value === "with")}
                  />
                ) : null}
                <Button variant="glass" size="sm" icon={<EditIcon />} onClick={openEdit}>
                  编辑
                </Button>
              </div>
            </Glass>

            {loading ? (
              <div className="classics-hint">
                <Spinner aria-label="加载中" />
                <span>{loadingText}</span>
              </div>
            ) : null}

            {aidsMissing && !loading ? (
              <div className="classics-hint">
                {generating ? <Spinner aria-label="AI 生成中" /> : <InfoIcon />}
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
                  <Button variant="glass" size="sm" onClick={() => void generateAids(work)}>
                    重试生成
                  </Button>
                ) : null}
              </div>
            ) : null}

            <section className="classics-card">
              <div className="classics-card-head">
                <h3>原文</h3>
                <span>{work.content.length} 行</span>
              </div>
              <div className={`classics-poem${showPinyin && hasPinyin ? " with-pinyin" : ""}`}>
                {work.content.map((line, index) => (
                  <div className="classics-line" key={index}>
                    {showPinyin && hasPinyin ? <span className="classics-pinyin">{work.pinyin[index]}</span> : null}
                    <span className="classics-text">{line}</span>
                  </div>
                ))}
              </div>
            </section>

            {work.notes.length > 0 ? (
              <section className="classics-card">
                <div className="classics-card-head">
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
              <section className="classics-card">
                <div className="classics-card-head">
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
              <section className="classics-card">
                <div className="classics-card-head">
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
              <section className="classics-card classics-qa">
                <div className="classics-card-head">
                  <h3>向 AI 提问</h3>
                  <div className="classics-qa-tools">
                    <span>已结合本篇原文与现有资料</span>
                    <Button
                      variant="glass"
                      size="sm"
                      icon={<CloseIcon />}
                      onClick={() => setQaOpen(false)}
                      aria-label="收起 AI 问答"
                    />
                  </div>
                </div>

                {aiConfigured === false ? (
                  <div className="classics-hint">
                    <InfoIcon />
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
                  <GlassTextarea
                    value={question}
                    onValueChange={setQuestion}
                    placeholder="就这篇作品提问，例如：这首诗好在哪里？"
                    aria-label="向 AI 提问"
                    rows={3}
                    disabled={aiConfigured === false}
                  />
                  {asking ? (
                    <Button variant="glass" onClick={stopAsking}>
                      停止
                    </Button>
                  ) : (
                    <Button variant="filled" onClick={() => void ask()} disabled={!question.trim() || aiConfigured === false}>
                      提问
                    </Button>
                  )}
                </div>
                <p className="settings-note">原文来自 poetry.db；注释、拼音、译文与赏析由 AI 生成后写回数据库，仅供学习参考。</p>
              </section>
            </aside>
          ) : null}
        </div>
      ) : null}
        </>
      )}
    </div>
  );
}
