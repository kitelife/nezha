import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Channel } from "mygo-runtime";
import { BookOpen, Download, Info, Mic, Pause, Pencil, Play, Plus, RefreshCw, Search, Sparkles, Square, Volume2, X } from "lucide-react";

import { Classics as ClassicsApi, Settings as SettingsApi, Speech as SpeechApi } from "../mygo";
import type { Draft, Hit, SearchResult, SpeechLine, SpeechProgress, Tag, Work } from "../mygo";
import { errorMessage } from "../lib/errors";
import { renderMarkdown } from "../lib/markdown";
import { startRecording, wavToBase64, type RecorderHandle } from "../lib/voice-recorder";
import {
  canvasToPdfDataUrl,
  classicsExportAvailability,
  renderClassicsArtwork,
  type ClassicsExportFormat,
  type ClassicsExportOptions,
} from "../lib/classics-export";
import { useToast } from "../components/Toast";
import { PageHeader, Spinner } from "../components/ui";
import { Button } from "../components/arc/button/button";
import { Input } from "../components/arc/input/input";
import { Textarea } from "../components/arc/textarea/textarea";
import SegmentedControl from "../components/arc/segmented-control/segmented-control";
import { Select } from "../components/arc/select/select";
import { SearchField } from "../components/arc/search-field/search-field";
import { Switch } from "../components/arc/switch/switch";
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
const VOICE_MAX_MS = 15000;

type VoiceState = "idle" | "starting" | "recording" | "recognizing";
type SearchFieldKey = "title" | "author" | "content";

function formatVoiceElapsed(ms: number): string {
  const seconds = Math.max(0, Math.floor(ms / 1000));
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

const EXPORT_AIDS = [
  { key: "pinyin", label: "拼音注音", hint: "逐字标注读音" },
  { key: "notes", label: "注释", hint: "疑难字词的解释" },
  { key: "translation", label: "译文", hint: "逐句白话翻译" },
  { key: "appreciation", label: "赏析", hint: "作品的艺术分析" },
] as const;

type SpeechScopeKey = "content" | "translation" | "appreciation";

const SPEECH_SCOPES: { key: SpeechScopeKey; label: string; hint: string }[] = [
  { key: "content", label: "原文", hint: "整体朗读标题、作者、朝代与原文" },
  { key: "translation", label: "译文", hint: "整体朗读白话译文" },
  { key: "appreciation", label: "赏析", hint: "整体朗读赏析" },
];

const SPEECH_SPEEDS = [
  { value: "0.75", label: "0.75x" },
  { value: "1", label: "1x" },
  { value: "1.25", label: "1.25x" },
];

const SPEECH_ACTIVE_STATES = new Set(["synthesizing", "playing", "paused"]);

const SPEECH_PREFS_KEY = "nezha:classics-speech";

interface SpeechPrefs {
  scope: Record<SpeechScopeKey, boolean>;
  speed: number;
}

const DEFAULT_SPEECH_PREFS: SpeechPrefs = {
  scope: { content: true, translation: false, appreciation: false },
  speed: 1,
};

function loadSpeechPrefs(): SpeechPrefs {
  try {
    const raw = window.localStorage.getItem(SPEECH_PREFS_KEY);
    if (!raw) return { ...DEFAULT_SPEECH_PREFS };
    const saved = JSON.parse(raw) as Partial<SpeechPrefs>;
    return {
      ...DEFAULT_SPEECH_PREFS,
      ...saved,
      scope: { ...DEFAULT_SPEECH_PREFS.scope, ...(saved.scope ?? {}) },
    };
  } catch {
    return { ...DEFAULT_SPEECH_PREFS };
  }
}

// speechSegmentsFor flattens the selected sections into the read-aloud list,
// one segment per section. The content segment leads with the title, author
// and dynasty so the reading opens with them; each segment is synthesized in
// a single request, which reads smoother than line-by-line requests. When the
// work carries per-line pinyin, the content segment pairs each line with it
// so cloud TTS reads polyphonic characters correctly.
function speechSegmentsFor(work: Work, scope: Record<SpeechScopeKey, boolean>): SpeechLine[] {
  const segments: SpeechLine[] = [];
  if (scope.content && work.content.length > 0) {
    const head = [work.title, [work.dynasty, work.author].filter(Boolean).join(" · ")]
      .filter(Boolean)
      .join("，");
    const hasPinyin =
      work.pinyin.length === work.content.length && work.pinyin.some((p) => p.trim() !== "");
    segments.push({
      text: (head ? head + "。\n" : "") + work.content.join("\n"),
      source: "content",
      index: 0,
      pinyin_guide: hasPinyin
        ? work.content.map((line, i) => `${line}：${work.pinyin[i]}`).join("\n")
        : "",
    });
  }
  if (scope.translation && work.translation.length > 0) {
    segments.push({ text: work.translation.join("\n"), source: "translation", index: 0 });
  }
  if (scope.appreciation && work.appreciation.trim()) {
    segments.push({ text: work.appreciation.trim(), source: "appreciation", index: 0 });
  }
  return segments;
}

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
  ai:
    | {
        engine?: string;
        agent_cli?: { command: string };
        providers: { base_url: string; model: string }[];
        active_index: number;
      }
    | undefined,
): boolean {
  if (!ai) return false;
  if (ai.engine === "agentcli") return Boolean(ai.agent_cli?.command.trim());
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
  const [contentQuery, setContentQuery] = useState("");
  const [searchTerms, setSearchTerms] = useState({ title: "", author: "", content: "" });
  const [hits, setHits] = useState<Hit[] | null>(null);
  const [hasMore, setHasMore] = useState(false);
  const [searching, setSearching] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const [voiceState, setVoiceState] = useState<VoiceState>("idle");
  const [voiceElapsedMs, setVoiceElapsedMs] = useState(0);
  const [voiceLevel, setVoiceLevel] = useState(0);

  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [question, setQuestion] = useState("");
  const [asking, setAsking] = useState(false);
  const [aiConfigured, setAiConfigured] = useState<boolean | null>(null);
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [saving, setSaving] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [exportFormat, setExportFormat] = useState<ClassicsExportFormat>("png");
  const [exportOptions, setExportOptions] = useState<ClassicsExportOptions>({
    pinyin: true,
    notes: true,
    translation: true,
    appreciation: true,
  });
  const [exportPreview, setExportPreview] = useState("");
  const [exporting, setExporting] = useState(false);
  const [speechOpen, setSpeechOpen] = useState(false);
  const [speechPrefs, setSpeechPrefs] = useState<SpeechPrefs>(loadSpeechPrefs);
  const [speechLines, setSpeechLines] = useState<SpeechLine[]>([]);
  const [speechProgress, setSpeechProgress] = useState<SpeechProgress | null>(null);
  const [speechError, setSpeechError] = useState("");
  const abortRef = useRef<AbortController | null>(null);
  const loadingTimerRef = useRef<number | null>(null);
  const requestRef = useRef(0);
  const voiceTimerRef = useRef<number | null>(null);
  const voiceRecorderRef = useRef<RecorderHandle | null>(null);
  const voiceTokenRef = useRef(0);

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

  // stopSpeech ends any running reading and clears its local state.
  const stopSpeech = useCallback(() => {
    setSpeechProgress(null);
    setSpeechLines([]);
    setSpeechError("");
    void SpeechApi.stop();
  }, []);

  const stopVoiceTimer = useCallback(() => {
    if (voiceTimerRef.current !== null) {
      window.clearInterval(voiceTimerRef.current);
      voiceTimerRef.current = null;
    }
  }, []);

  // cancelVoice drops any recording and resets the voice controls; a pending
  // permission prompt resolves into a cancelled recorder.
  const cancelVoice = useCallback(() => {
    voiceTokenRef.current += 1;
    stopVoiceTimer();
    voiceRecorderRef.current?.cancel();
    voiceRecorderRef.current = null;
    setVoiceState("idle");
    setVoiceElapsedMs(0);
    setVoiceLevel(0);
  }, [stopVoiceTimer]);

  const applyWork = (next: Work) => {
    stopSpeech();
    setWork(next);
    setMessages([]);
    setShowPinyin(next.pinyin.length === next.content.length && next.pinyin.length > 0);
  };

  // generateAids fills pinyin, notes, translation and appreciation with the AI
  // model after the original text is already on screen. Each finished part is
  // applied as it arrives through the progress channel; the final result is
  // applied only when the same work is still selected.
  const generateAids = async (target: Work) => {
    if (!needsAids(target)) return;
    const token = requestRef.current;
    setGenerating(true);
    const progress = new Channel<Work>((updated) => {
      if (token !== requestRef.current) return;
      setWork((prev) => (prev && prev.id === updated.id ? updated : prev));
      if (updated.pinyin.length === updated.content.length && updated.pinyin.length > 0) {
        setShowPinyin(true);
      }
    });
    try {
      const updated = await ClassicsApi.generateAids(target.id, progress);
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
    stopSpeech();
    setSearchOpen(false);
    setHits(null);
    setEditor({ mode: "create", id: null, draft: { ...EMPTY_DRAFT } });
  };

  const openEdit = () => {
    if (!work) return;
    stopAsking();
    stopSpeech();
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

  const openExport = () => {
    if (!work) return;
    setExportOptions(classicsExportAvailability(work));
    setExportFormat("png");
    setExportPreview("");
    setExportOpen(true);
  };

  const saveExport = async () => {
    if (!work || exporting) return;
    setExporting(true);
    try {
      const artwork = renderClassicsArtwork(work, exportOptions, 2);
      const data =
        exportFormat === "pdf"
          ? await canvasToPdfDataUrl(artwork, `《${work.title}》`)
          : artwork.canvas.toDataURL("image/png");
      const author = work.author.trim();
      const target = await ClassicsApi.export(
        exportFormat,
        `《${work.title}》${author ? ` ${author}` : ""}`,
        data,
      );
      if (target) {
        toast.show("success", `已导出到 ${target}`);
        setExportOpen(false);
      }
    } catch (e) {
      toast.show("error", `导出失败：${errorMessage(e)}`);
    } finally {
      setExporting(false);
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
      void SpeechApi.stop();
      if (loadingTimerRef.current !== null) window.clearTimeout(loadingTimerRef.current);
      voiceTokenRef.current += 1;
      if (voiceTimerRef.current !== null) window.clearInterval(voiceTimerRef.current);
      voiceRecorderRef.current?.cancel();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Settings can change while this tool stays mounted; re-check when shown.
  useEffect(() => {
    if (active) void checkAI();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active]);

  // Re-render the export artwork whenever the dialog or chosen aids change.
  useEffect(() => {
    if (!exportOpen || !work) return;
    let cancelled = false;
    const frame = window.requestAnimationFrame(() => {
      try {
        const artwork = renderClassicsArtwork(work, exportOptions, 1.25);
        if (!cancelled) setExportPreview(artwork.canvas.toDataURL("image/png"));
      } catch (e) {
        if (!cancelled) toast.show("error", `预览生成失败：${errorMessage(e)}`);
      }
    });
    return () => {
      cancelled = true;
      window.cancelAnimationFrame(frame);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [exportOpen, work, exportOptions]);

  // Persist the speech panel preferences across sessions.
  useEffect(() => {
    try {
      window.localStorage.setItem(SPEECH_PREFS_KEY, JSON.stringify(speechPrefs));
    } catch {
      // A full storage only costs the defaults next time.
    }
  }, [speechPrefs]);

  const speechBusy = speechProgress !== null && SPEECH_ACTIVE_STATES.has(speechProgress.state);
  // One segment covers a whole section, so highlighting is per source.
  const speakingSource =
    speechProgress && SPEECH_ACTIVE_STATES.has(speechProgress.state)
      ? speechLines[speechProgress.line_index]?.source
      : undefined;

  const startSpeech = async () => {
    if (!work || speechBusy) return;
    const segments = speechSegmentsFor(work, speechPrefs.scope);
    if (segments.length === 0) {
      toast.show("warning", "请至少选择一个可朗读的内容");
      return;
    }
    setSpeechError("");
    setSpeechLines(segments);
    setSpeechProgress({ state: "synthesizing", line_index: 0, line_count: segments.length, duration_ms: 0 });
    const channel = new Channel<SpeechProgress>((p) => {
      setSpeechProgress(p);
      if (p.state === "failed") setSpeechError(p.error ?? "朗读失败");
    });
    try {
      await SpeechApi.speak(segments, { speed: speechPrefs.speed }, channel);
    } catch (e) {
      const message = errorMessage(e);
      setSpeechError(message);
      setSpeechProgress(null);
      toast.show("error", `朗读失败：${message}`);
    }
  };

  const pauseOrResumeSpeech = () => {
    if (!speechProgress) return;
    if (speechProgress.state === "paused") {
      void SpeechApi.resume();
    } else {
      void SpeechApi.pause();
    }
  };

  const changeSpeechSpeed = (value: string) => {
    const speed = Number(value);
    setSpeechPrefs((prev) => ({ ...prev, speed }));
    if (speechBusy) void SpeechApi.setSpeed(speed);
  };

  const closeSpeech = () => {
    stopSpeech();
    setSpeechOpen(false);
  };

  const speechStatusText = speechProgress
    ? `${speechProgress.state === "paused" ? "已暂停" : "正在朗读"} · 第 ${Math.min(speechProgress.line_index + 1, speechProgress.line_count)} / ${speechProgress.line_count} 段`
    : "";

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
    searchTerms.content ? `正文「${searchTerms.content}」` : "",
  ]
    .filter(Boolean)
    .join("、");

  const applyVoiceTerms = (field: SearchFieldKey, text: string, result: SearchResult) => {
    setTitleQuery(field === "title" ? text : "");
    setAuthorQuery(field === "author" ? text : "");
    setContentQuery(field === "content" ? text : "");
    setSearchTerms({
      title: field === "title" ? text : "",
      author: field === "author" ? text : "",
      content: field === "content" ? text : "",
    });
    setHits(result.hits);
    setHasMore(result.has_more);
  };

  // voiceSearch fills the spoken text into the first of 正文 / 题目 / 作者 that
  // finds results, so one sentence can name a line, a work or an author.
  const voiceSearch = async (text: string) => {
    setSearching(true);
    try {
      let firstResult: SearchResult | null = null;
      for (const field of ["content", "title", "author"] as const) {
        const terms = { title: "", author: "", content: "" };
        terms[field] = text;
        const result = await ClassicsApi.search(terms.title, terms.author, terms.content, 0, SEARCH_PAGE_SIZE);
        if (result.hits.length > 0) {
          applyVoiceTerms(field, text, result);
          return;
        }
        if (firstResult === null) firstResult = result;
      }
      applyVoiceTerms("content", text, firstResult ?? { hits: [], has_more: false });
    } catch (e) {
      toast.show("error", `搜索失败：${errorMessage(e)}`);
    } finally {
      setSearching(false);
    }
  };

  const finishVoice = async () => {
    const recorder = voiceRecorderRef.current;
    if (!recorder) return;
    voiceRecorderRef.current = null;
    stopVoiceTimer();
    setVoiceState("recognizing");
    setVoiceElapsedMs(0);
    setVoiceLevel(0);
    let wav: Uint8Array;
    try {
      const recording = await recorder.stop();
      wav = recording.wav;
    } catch (e) {
      setVoiceState("idle");
      toast.show("error", errorMessage(e));
      return;
    }
    if (wav.length === 0) {
      setVoiceState("idle");
      return;
    }
    try {
      const transcript = await SpeechApi.recognize(wavToBase64(wav), "zh");
      setVoiceState("idle");
      const text = transcript.text.trim();
      if (!text) {
        toast.show("warning", "没有识别到内容，请再说一次");
        return;
      }
      await voiceSearch(text);
    } catch (e) {
      setVoiceState("idle");
      toast.show("error", `语音识别失败：${errorMessage(e)}`);
    }
  };

  const startVoice = async () => {
    if (voiceState !== "idle" || searching) return;
    const token = ++voiceTokenRef.current;
    setVoiceState("starting");
    setVoiceElapsedMs(0);
    setVoiceLevel(0);
    let recorder: RecorderHandle;
    try {
      recorder = await startRecording({
        maxDurationMs: VOICE_MAX_MS,
        onLevel: setVoiceLevel,
        onAutoStop: () => void finishVoice(),
      });
    } catch (e) {
      if (token !== voiceTokenRef.current) return;
      setVoiceState("idle");
      toast.show("error", errorMessage(e));
      return;
    }
    if (token !== voiceTokenRef.current) {
      recorder.cancel();
      return;
    }
    voiceRecorderRef.current = recorder;
    setVoiceState("recording");
    const startedAt = performance.now();
    stopVoiceTimer();
    voiceTimerRef.current = window.setInterval(() => {
      setVoiceElapsedMs(performance.now() - startedAt);
    }, 200);
  };

  const toggleVoice = () => {
    if (voiceState === "recording") void finishVoice();
    else if (voiceState === "idle") void startVoice();
  };

  const runSearch = async (event?: FormEvent) => {
    event?.preventDefault();
    const terms = {
      title: titleQuery.trim(),
      author: authorQuery.trim(),
      content: contentQuery.trim(),
    };
    if ((!terms.title && !terms.author && !terms.content) || searching) return;
    setSearching(true);
    try {
      const result = await ClassicsApi.search(terms.title, terms.author, terms.content, 0, SEARCH_PAGE_SIZE);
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
      const result = await ClassicsApi.search(
        searchTerms.title,
        searchTerms.author,
        searchTerms.content,
        hits.length,
        SEARCH_PAGE_SIZE,
      );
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
    cancelVoice();
    setSearchOpen(false);
    setHits(null);
    setHasMore(false);
    setTitleQuery("");
    setAuthorQuery("");
    setContentQuery("");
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
  const exportAvailability = work ? classicsExportAvailability(work) : null;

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
                      <Button variant="secondary" size="sm" onClick={openExport} disabled={loading}>
                        <Download size={15} />
                        导出
                      </Button>
                      <Button
                        variant={speechOpen ? "primary" : "secondary"}
                        size="sm"
                        onClick={() => (speechOpen ? closeSpeech() : setSpeechOpen(true))}
                        aria-pressed={speechOpen}
                      >
                        <Volume2 size={15} />
                        朗读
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
                    <div
                      className={`classics-poem${showPinyin && hasPinyin ? " with-pinyin" : ""}${
                        speakingSource === "content" ? " is-speaking" : ""
                      }`}
                    >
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

                {speechOpen ? (
                  <section className="card classics-speech" aria-label="朗读">
                    <div className="card-head">
                      <h3>朗读</h3>
                      <div className="classics-qa-tools">
                        {speechBusy ? (
                          <span className="classics-speech-status">{speechStatusText}</span>
                        ) : null}
                        <Button variant="secondary" size="sm" aria-label="收起朗读" onClick={closeSpeech}>
                          <X size={15} />
                        </Button>
                      </div>
                    </div>

                    <div className="classics-speech-controls">
                      <div className="classics-speech-field">
                        <span className="classics-export-label">朗读内容</span>
                        <div className="classics-speech-scopes">
                          {SPEECH_SCOPES.map(({ key, label, hint }) => {
                            const available =
                              (key === "content" && work.content.length > 0) ||
                              (key === "translation" && work.translation.length > 0) ||
                              (key === "appreciation" && work.appreciation.trim() !== "");
                            return (
                              <span
                                className={`classics-speech-scope${available ? "" : " is-disabled"}`}
                                key={key}
                                title={available ? hint : "本篇暂无可朗读内容"}
                              >
                                <Switch
                                  checked={available && speechPrefs.scope[key]}
                                  disabled={!available || speechBusy}
                                  onCheckedChange={(checked) =>
                                    setSpeechPrefs((prev) => ({
                                      ...prev,
                                      scope: { ...prev.scope, [key]: checked },
                                    }))
                                  }
                                  aria-label={`朗读${label}`}
                                />
                                <span>{label}</span>
                              </span>
                            );
                          })}
                        </div>
                      </div>

                      <div className="classics-speech-field">
                        <span className="classics-export-label">语速</span>
                        <SegmentedControl
                          label="语速"
                          options={SPEECH_SPEEDS}
                          value={String(speechPrefs.speed)}
                          onValueChange={changeSpeechSpeed}
                        />
                      </div>
                    </div>

                    {speechError ? (
                      <div className="classics-hint">
                        <Info size={16} />
                        <span>{speechError}</span>
                      </div>
                    ) : null}

                    <div className="row classics-speech-actions">
                      {speechBusy ? (
                        <>
                          <Button size="sm" onClick={pauseOrResumeSpeech}>
                            {speechProgress?.state === "paused" ? <Play size={15} /> : <Pause size={15} />}
                            {speechProgress?.state === "paused" ? "继续" : "暂停"}
                          </Button>
                          <Button variant="secondary" size="sm" onClick={stopSpeech}>
                            <Square size={15} />
                            停止
                          </Button>
                        </>
                      ) : (
                        <Button
                          size="sm"
                          onClick={() => void startSpeech()}
                          disabled={speechSegmentsFor(work, speechPrefs.scope).length === 0}
                        >
                          <Volume2 size={15} />
                          开始朗读
                        </Button>
                      )}
                    </div>
                    <p className="section-note">
                      朗读的引擎、语音与语音模型在「设置 · 语音朗读」中配置；合成结果会缓存到本地，重复朗读即时开始。
                    </p>
                  </section>
                ) : null}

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
                    <div className={`classics-prose${speakingSource === "translation" ? " is-speaking" : ""}`}>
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
                    <div className={`classics-prose${speakingSource === "appreciation" ? " is-speaking" : ""}`}>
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

      <Dialog open={exportOpen} onOpenChange={setExportOpen}>
        <DialogContent
          className="classics-export-dialog"
          title="导出作品"
          description="原文始终包含；可选附上拼音、注释、译文与赏析，排版成一张适合收藏或分享的作品。"
        >
          {work ? (
            <div className="classics-export">
              <div className="classics-export-preview">
                <div className="classics-export-preview-head">
                  <span>版面预览</span>
                  <span className="muted">可上下滚动</span>
                </div>
                <div className="classics-export-preview-scroll">
                  {exportPreview ? (
                    <img alt="导出预览" src={exportPreview} />
                  ) : (
                    <div className="classics-export-loading">
                      <Spinner label="正在排版" />
                    </div>
                  )}
                </div>
              </div>

              <div className="classics-export-controls">
                <div className="classics-export-field">
                  <span className="classics-export-label">导出格式</span>
                  <SegmentedControl
                    label="导出格式"
                    options={[
                      { value: "png", label: "图片" },
                      { value: "pdf", label: "PDF" },
                    ]}
                    value={exportFormat}
                    onValueChange={(value) => setExportFormat(value as ClassicsExportFormat)}
                  />
                </div>

                <div className="classics-export-field">
                  <span className="classics-export-label">附加内容</span>
                  <p className="classics-export-note">原文始终包含，以下内容可自行取舍。</p>
                  <div className="classics-export-options">
                    {EXPORT_AIDS.map(({ key, label, hint }) => {
                      const available = exportAvailability?.[key] ?? false;
                      return (
                        <div
                          className={`classics-export-option${available ? "" : " is-disabled"}`}
                          key={key}
                        >
                          <span className="classics-export-option-text">
                            <span className="classics-export-option-name">{label}</span>
                            <span className="classics-export-option-hint">
                              {available ? hint : "本篇暂无可导出内容"}
                            </span>
                          </span>
                          <Switch
                            checked={available && exportOptions[key]}
                            disabled={!available}
                            onCheckedChange={(checked) =>
                              setExportOptions((prev) => ({ ...prev, [key]: checked }))
                            }
                            aria-label={`导出${label}`}
                          />
                        </div>
                      );
                    })}
                  </div>
                </div>

                <div className="row classics-export-actions">
                  <Button onClick={() => void saveExport()} loading={exporting} disabled={!exportPreview}>
                    <Download size={16} />
                    {exportFormat === "pdf" ? "导出 PDF" : "导出图片"}
                  </Button>
                  <Button variant="secondary" onClick={() => setExportOpen(false)} disabled={exporting}>
                    取消
                  </Button>
                </div>
              </div>
            </div>
          ) : null}
        </DialogContent>
      </Dialog>

      <Dialog
        open={searchOpen}
        onOpenChange={(open) => {
          setSearchOpen(open);
          if (!open) cancelVoice();
        }}
      >
        <DialogContent
          className="classics-search-dialog"
          title="搜索作品"
          description="可按题目、作者或正文一起筛选，点击结果直接打开该篇；也可以点「语音」说出原文、题目或作者。"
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
                <div className="classics-search-content">
                  <SearchField
                    label="正文"
                    value={contentQuery}
                    onValueChange={setContentQuery}
                    placeholder="例如：大江东去浪淘尽（可省略标点）"
                  />
                </div>
              </div>
              <div className="classics-search-actions">
                {voiceState === "recording" ? (
                  <span className="classics-voice-status" aria-live="polite">
                    <span className="classics-voice-meter" aria-hidden="true">
                      <i style={{ transform: `scaleY(${0.25 + voiceLevel * 0.75})` }} />
                    </span>
                    {formatVoiceElapsed(voiceElapsedMs)}
                  </span>
                ) : null}
                <Button
                  variant={voiceState === "recording" ? "primary" : "secondary"}
                  type="button"
                  aria-label={voiceState === "recording" ? "停止录音" : "语音搜索"}
                  title="语音搜索：说一句原文、题目或作者"
                  loading={voiceState === "starting" || voiceState === "recognizing"}
                  disabled={searching}
                  onClick={toggleVoice}
                >
                  {voiceState === "recording" ? <Square size={15} /> : <Mic size={16} />}
                  {voiceState === "recording"
                    ? "停止"
                    : voiceState === "recognizing"
                      ? "识别中…"
                      : voiceState === "starting"
                        ? "等待授权…"
                        : "语音"}
                </Button>
                <Button
                  variant="secondary"
                  type="submit"
                  loading={searching}
                  disabled={(!titleQuery.trim() && !authorQuery.trim() && !contentQuery.trim()) || voiceState === "recognizing"}
                >
                  搜索
                </Button>
              </div>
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
              <p className="classics-result-empty">填写题目、作者或正文后点击搜索，或按回车；也可以点「语音」说一句原文或作品名。</p>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
