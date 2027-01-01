import { useEffect, useState, type ReactNode } from "react";
import {
  AlertTriangle,
  Archive,
  ArrowLeft,
  Cloud,
  Film,
  FolderOpen,
  Mic,
  Palette,
  Plus,
  Sparkles,
  Trash2,
  Volume2,
} from "lucide-react";

import { Files, Settings as SettingsApi, Speech as SpeechApi } from "../mygo";
import type { AIProviderSettings, COSSettings, SettingsData, SpeechVoices } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { PageHeader, Spinner } from "../components/ui";
import { EmptyState } from "../components/arc/empty-state/empty-state";
import { Button } from "../components/arc/button/button";
import { Input } from "../components/arc/input/input";
import { PasswordField } from "../components/arc/password-field/password-field";
import SegmentedControl from "../components/arc/segmented-control/segmented-control";
import { Select } from "../components/arc/select/select";
import type { ThemeMode } from "../lib/theme";

interface SettingsPageProps {
  active: boolean;
  themeMode: ThemeMode;
  onThemeModeChange: (mode: ThemeMode) => void;
  onClose: () => void;
}

const PASSWORD_MESSAGES = { showPassword: "显示", hidePassword: "隐藏" };

type SettingsTone = "orchid" | "sky" | "amber" | "teal" | "violet" | "rose" | "green";

const NAV_GROUPS = [
  {
    key: "general",
    label: "通用",
    hint: "应用外观",
    items: [{ id: "settings-appearance", label: "外观", tone: "orchid" as SettingsTone, icon: Palette }],
  },
  {
    key: "tools",
    label: "工具集成",
    hint: "本机命令行工具路径",
    items: [
      { id: "settings-video", label: "视频修复", tone: "sky" as SettingsTone, icon: Film },
      { id: "settings-archive", label: "压缩加密", tone: "amber" as SettingsTone, icon: Archive },
    ],
  },
  {
    key: "cloud",
    label: "云服务与模型",
    hint: "文件分享与 AI 能力",
    items: [
      { id: "settings-cos", label: "文件分享", tone: "teal" as SettingsTone, icon: Cloud },
      { id: "settings-ai", label: "AI 模型", tone: "violet" as SettingsTone, icon: Sparkles },
    ],
  },
  {
    key: "speech",
    label: "语音",
    hint: "朗读与语音输入",
    items: [
      { id: "settings-speech", label: "语音朗读", tone: "rose" as SettingsTone, icon: Volume2 },
      { id: "settings-recognize", label: "语音搜索识别", tone: "green" as SettingsTone, icon: Mic },
    ],
  },
];

function SettingsCard({
  id,
  tone,
  icon,
  eyebrow,
  title,
  description,
  meta,
  children,
}: {
  id: string;
  tone: SettingsTone;
  icon: ReactNode;
  eyebrow: string;
  title: string;
  description: ReactNode;
  meta?: string;
  children: ReactNode;
}) {
  return (
    <section id={id} className="settings-card" data-tone={tone}>
      <header className="settings-card-head">
        <span className="settings-card-icon" aria-hidden="true">
          {icon}
        </span>
        <div className="settings-card-heading">
          <span className="settings-eyebrow">{eyebrow}</span>
          <h3>{title}</h3>
          <p>{description}</p>
        </div>
        {meta ? <span className="settings-chip">{meta}</span> : null}
      </header>
      <div className="settings-card-body">{children}</div>
    </section>
  );
}

function SettingsGroup({
  id,
  title,
  hint,
  children,
}: {
  id: string;
  title: string;
  hint: string;
  children: ReactNode;
}) {
  return (
    <section className="settings-group" aria-labelledby={id}>
      <div className="settings-group-head">
        <h2 id={id}>{title}</h2>
        <span>{hint}</span>
      </div>
      <div className="settings-group-body">{children}</div>
    </section>
  );
}

export default function SettingsPage({ active, themeMode, onThemeModeChange, onClose }: SettingsPageProps) {
  const toast = useToast();
  const [data, setData] = useState<SettingsData | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [voices, setVoices] = useState<SpeechVoices | null>(null);
  const [activeSection, setActiveSection] = useState("settings-appearance");

  const load = () => {
    setLoading(true);
    setError("");
    SettingsApi.load()
      .then(setData)
      .catch((e) => {
        const message = errorMessage(e);
        setError(message);
        toast.show("error", `读取设置失败：${message}`);
      })
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // The cloud voice list depends on the speech model (MiMo TTS has its own
  // preset voices), so re-fetch when the model draft changes.
  const speechModel = data?.speech.model ?? "";
  useEffect(() => {
    let cancelled = false;
    SpeechApi.voices(speechModel)
      .then((list) => {
        if (!cancelled) setVoices(list);
      })
      .catch(() => {
        // The section falls back to plain inputs without the lists.
      });
    return () => {
      cancelled = true;
    };
  }, [speechModel]);

  // Escape is the keyboard counterpart of the back button, but only while the
  // page is in front (it stays mounted when another tool is shown).
  useEffect(() => {
    if (!active) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !saving) {
        event.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [active, onClose, saving]);

  const selectSection = (id: string) => {
    setActiveSection(id);
    const scroller = document.querySelector<HTMLElement>(".app-scroll");
    const content = document.getElementById("settings-content");
    if (!scroller || !content) return;
    const delta = content.getBoundingClientRect().top - scroller.getBoundingClientRect().top;
    if (delta >= 0) return;
    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    scroller.scrollTo({ top: scroller.scrollTop + delta - 16, behavior: reduced ? "auto" : "smooth" });
  };

  const update = (patch: Partial<SettingsData>) => {
    setData((prev) => (prev ? { ...prev, ...patch } : prev));
  };

  const updateCOS = (patch: Partial<COSSettings>) => {
    setData((prev) => (prev ? { ...prev, cos: { ...prev.cos, ...patch } } : prev));
  };

  const updateAI = (patch: Partial<SettingsData["ai"]>) => {
    setData((prev) => (prev ? { ...prev, ai: { ...prev.ai, ...patch } } : prev));
  };

  const updateAgentCLI = (patch: Partial<SettingsData["ai"]["agent_cli"]>) => {
    setData((prev) =>
      prev ? { ...prev, ai: { ...prev.ai, agent_cli: { ...prev.ai.agent_cli, ...patch } } } : prev,
    );
  };

  const updateProvider = (index: number, patch: Partial<AIProviderSettings>) => {
    setData((prev) => {
      if (!prev) return prev;
      return {
        ...prev,
        ai: { ...prev.ai, providers: prev.ai.providers.map((p, i) => (i === index ? { ...p, ...patch } : p)) },
      };
    });
  };

  const addProvider = () => {
    setData((prev) => {
      if (!prev) return prev;
      const providers = [
        ...prev.ai.providers,
        { name: "DeepSeek", base_url: "https://api.deepseek.com", token: "", model: "deepseek-chat", style: "openai" },
      ];
      return { ...prev, ai: { ...prev.ai, providers, active_index: providers.length - 1 } };
    });
  };

  const removeProvider = (index: number) => {
    setData((prev) => {
      if (!prev) return prev;
      const providers = prev.ai.providers.filter((_, i) => i !== index);
      let active = prev.ai.active_index;
      if (index === active) active = Math.max(0, index - 1);
      else if (index < active) active -= 1;
      if (active >= providers.length) active = Math.max(0, providers.length - 1);
      return { ...prev, ai: { ...prev.ai, providers, active_index: active } };
    });
  };

  const updateSpeech = (patch: Partial<SettingsData["speech"]>) => {
    setData((prev) => (prev ? { ...prev, speech: { ...prev.speech, ...patch } } : prev));
  };

  const chooseBinary = async (target: "ffmpeg_path" | "seven_zip_path") => {
    try {
      const selected = await Files.pickFile([]);
      if (selected) update({ [target]: selected });
    } catch (e) {
      toast.show("error", `选择文件失败：${errorMessage(e)}`);
    }
  };

  const save = async () => {
    if (!data) return;
    setSaving(true);
    try {
      await SettingsApi.save(data);
      toast.show("success", "设置已保存");
    } catch (e) {
      toast.show("error", `保存失败：${errorMessage(e)}`);
    } finally {
      setSaving(false);
    }
  };

  const backButton = (
    <Button variant="ghost" onClick={onClose}>
      <ArrowLeft size={16} />
      返回
    </Button>
  );

  if (loading) {
    return (
      <div className="page">
        <PageHeader title="设置" hint="配置应用与各工具的默认行为，无需手动编辑配置文件。">
          {backButton}
        </PageHeader>
        <EmptyState icon={<Spinner />} title="正在读取设置…" description="稍等片刻，马上就好。" />
      </div>
    );
  }

  if (!data) {
    return (
      <div className="page">
        <PageHeader title="设置" hint="配置应用与各工具的默认行为，无需手动编辑配置文件。">
          {backButton}
        </PageHeader>
        <EmptyState
          icon={<AlertTriangle size={24} strokeWidth={1.5} />}
          title="读取设置失败"
          description={error || "未知错误"}
          action={<Button onClick={load}>重试</Button>}
        />
      </div>
    );
  }

  const activeProvider = data.ai.providers[data.ai.active_index];
  const themeLabel = themeMode === "system" ? "跟随系统" : themeMode === "dark" ? "深色" : "浅色";
  const cosConfigured = Boolean(
    data.cos.secret_id.trim() && data.cos.secret_key.trim() && data.cos.bucket.trim() && data.cos.region.trim(),
  );
  const aiMeta =
    data.ai.engine === "agentcli" ? "Agent CLI" : activeProvider?.name?.trim() || "模型服务";
  const speechMeta = data.speech.engine === "cloud" ? "云端语音" : "系统语音";
  const cloudAIReady =
    data.ai.engine !== "agentcli" &&
    Boolean(activeProvider?.base_url.trim() && activeProvider?.model.trim());
  const recognizeMeta = cloudAIReady ? "云端优先" : "本地 Whisper";
  const activeGroup = NAV_GROUPS.find((group) => group.items.some((item) => item.id === activeSection)) ?? NAV_GROUPS[0];

  return (
    <div className="page">
      <PageHeader title="设置" hint="配置应用与各工具的默认行为，无需手动编辑配置文件。">
        {backButton}
        <Button loading={saving} onClick={save}>
          保存设置
        </Button>
      </PageHeader>

      <div className="settings-layout">
        <aside className="settings-sidebar">
          <nav className="settings-nav" aria-label="设置分类">
            {NAV_GROUPS.map((group) => (
              <div className="settings-nav-group" key={group.label}>
                <span className="settings-nav-label">{group.label}</span>
                {group.items.map((item) => {
                  const Icon = item.icon;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      className="settings-nav-item"
                      data-tone={item.tone}
                      data-active={activeSection === item.id ? "" : undefined}
                      aria-current={activeSection === item.id ? "true" : undefined}
                      onClick={() => selectSection(item.id)}
                    >
                      <Icon size={16} strokeWidth={1.75} aria-hidden="true" />
                      <span>{item.label}</span>
                    </button>
                  );
                })}
              </div>
            ))}
            <p className="settings-nav-note">主题更改立即生效；其余设置修改后点击右上角「保存设置」。</p>
          </nav>
        </aside>

        <div className="settings-content" id="settings-content">
          <SettingsGroup
            id={`settings-group-${activeGroup.key}`}
            title={activeGroup.label}
            hint={activeGroup.hint}
          >
            {activeSection === "settings-appearance" ? (
              <SettingsCard
                            id="settings-appearance"
                            tone="orchid"
                            icon={<Palette size={18} strokeWidth={1.75} />}
                            eyebrow="外观"
                            title="主题"
                            description="选择应用配色，更改立即生效。"
                            meta={themeLabel}
                          >
                            <SegmentedControl
                              label="主题"
                              options={[
                                { value: "system", label: "跟随系统" },
                                { value: "light", label: "浅色" },
                                { value: "dark", label: "深色" },
                              ]}
                              value={themeMode}
                              onValueChange={(value) => onThemeModeChange(value as ThemeMode)}
                            />
                          </SettingsCard>
            ) : null}
            {activeSection === "settings-video" ? (
              <SettingsCard
                            id="settings-video"
                            tone="sky"
                            icon={<Film size={18} strokeWidth={1.75} />}
                            eyebrow="视频修复"
                            title="ffmpeg"
                            description="指定 ffmpeg 可执行文件；留空时自动在 PATH 和常见安装目录中查找。"
                            meta={data.ffmpeg_path.trim() ? "自定义路径" : "自动查找"}
                          >
                            <div className="settings-row">
                              <Input
                                label="ffmpeg 路径"
                                value={data.ffmpeg_path}
                                onChange={(event) => update({ ffmpeg_path: event.currentTarget.value })}
                                placeholder="例如 /opt/homebrew/bin/ffmpeg"
                              />
                              <Button variant="secondary" aria-label="选择 ffmpeg" onClick={() => chooseBinary("ffmpeg_path")}>
                                <FolderOpen size={16} />
                              </Button>
                            </div>
                          </SettingsCard>
            ) : null}
            {activeSection === "settings-archive" ? (
              <SettingsCard
                            id="settings-archive"
                            tone="amber"
                            icon={<Archive size={18} strokeWidth={1.75} />}
                            eyebrow="压缩加密"
                            title="7z"
                            description="指定 7z 可执行文件；留空时自动查找，未找到则使用 ZIP。"
                            meta={data.seven_zip_path.trim() ? "自定义路径" : "自动查找"}
                          >
                            <div className="settings-row">
                              <Input
                                label="7z 路径"
                                value={data.seven_zip_path}
                                onChange={(event) => update({ seven_zip_path: event.currentTarget.value })}
                                placeholder="例如 /opt/homebrew/bin/7z"
                              />
                              <Button variant="secondary" aria-label="选择 7z" onClick={() => chooseBinary("seven_zip_path")}>
                                <FolderOpen size={16} />
                              </Button>
                            </div>
                          </SettingsCard>
            ) : null}
            {activeSection === "settings-cos" ? (
              <SettingsCard
                            id="settings-cos"
                            tone="teal"
                            icon={<Cloud size={18} strokeWidth={1.75} />}
                            eyebrow="文件分享"
                            title="腾讯云 COS"
                            description="上传文件时使用。密钥只保存在本机数据目录，不会发送到其他地方。"
                            meta={cosConfigured ? "已配置" : "未配置"}
                          >
                            <div className="grid grid-2">
                              <Input
                                label="SecretId"
                                value={data.cos.secret_id}
                                onChange={(event) => updateCOS({ secret_id: event.currentTarget.value })}
                                placeholder="AKID..."
                              />
                              <PasswordField
                                label="SecretKey"
                                messages={PASSWORD_MESSAGES}
                                value={data.cos.secret_key}
                                onChange={(event) => updateCOS({ secret_key: event.currentTarget.value })}
                                placeholder="SecretKey"
                              />
                              <Input
                                label="Bucket"
                                value={data.cos.bucket}
                                onChange={(event) => updateCOS({ bucket: event.currentTarget.value })}
                                placeholder="examplebucket-1250000000"
                              />
                              <Input
                                label="Region"
                                value={data.cos.region}
                                onChange={(event) => updateCOS({ region: event.currentTarget.value })}
                                placeholder="ap-guangzhou"
                              />
                              <div className="span-2">
                                <Input
                                  label="Prefix（可选）"
                                  value={data.cos.prefix}
                                  onChange={(event) => updateCOS({ prefix: event.currentTarget.value })}
                                  placeholder="share"
                                />
                              </div>
                            </div>
                            <p className="section-note">填写完整后保存即可上传文件；清空这些字段并保存会移除 COS 配置。</p>
                          </SettingsCard>
            ) : null}
            {activeSection === "settings-ai" ? (
              <SettingsCard
                            id="settings-ai"
                            tone="violet"
                            icon={<Sparkles size={18} strokeWidth={1.75} />}
                            eyebrow="AI 模型"
                            title="问答与 MR 评审"
                            description="古文赏析的 AI 问答与注释生成、MR 分析使用这里的模型。可调用模型服务（OpenAI 兼容或 Anthropic Messages 接口），也可使用本机的 Agent CLI（如 claude、codex、gemini）。"
                            meta={aiMeta}
                          >
                            <SegmentedControl
                              label="运行方式"
                              options={[
                                { value: "provider", label: "模型服务" },
                                { value: "agentcli", label: "Agent CLI" },
                              ]}
                              value={data.ai.engine === "agentcli" ? "agentcli" : "provider"}
                              onValueChange={(value) => updateAI({ engine: value })}
                            />

                            {data.ai.engine === "agentcli" ? (
                              <div className="grid grid-2">
                                <div className="span-2">
                                  <Input
                                    label="可执行文件路径"
                                    value={data.ai.agent_cli.command}
                                    onChange={(event) => updateAgentCLI({ command: event.currentTarget.value })}
                                    placeholder="如 claude、codex、gemini，或可执行文件的完整路径"
                                  />
                                </div>
                                <div className="span-2">
                                  <Input
                                    label="模型（可选）"
                                    description="填充参数中的 {model} 占位符；未写 {model} 时自动追加 --model"
                                    value={data.ai.agent_cli.model}
                                    onChange={(event) => updateAgentCLI({ model: event.currentTarget.value })}
                                    placeholder="例如 gpt-5 或 provider/model"
                                  />
                                </div>
                                <div className="span-2">
                                  <Input
                                    label="命令行参数（可选）"
                                    description="支持 {prompt} 与 {model} 占位符；未写 {prompt} 时提示词会追加到末尾"
                                    value={data.ai.agent_cli.extra_args}
                                    onChange={(event) => updateAgentCLI({ extra_args: event.currentTarget.value })}
                                    placeholder="如 -p {prompt} --model {model}（claude）或 exec --model {model} {prompt}（codex）"
                                  />
                                </div>
                              </div>
                            ) : data.ai.providers.length > 0 ? (
                              <>
                                <div className="settings-row">
                                  <Select
                                    label="当前使用"
                                    options={data.ai.providers.map((p, i) => ({ value: String(i), label: p.name || `服务商 ${i + 1}` }))}
                                    value={String(data.ai.active_index)}
                                    onValueChange={(value) => updateAI({ active_index: Number(value) })}
                                  />
                                  <Button variant="secondary" onClick={addProvider}>
                                    <Plus size={16} />
                                    添加服务商
                                  </Button>
                                </div>

                                {activeProvider ? (
                                  <div className="provider-card is-active">
                                    <div className="provider-head">
                                      <strong>
                                        {activeProvider.name.trim() || `服务商 ${data.ai.active_index + 1}`} · 使用中
                                      </strong>
                                      <Button
                                        variant="danger"
                                        size="sm"
                                        aria-label={`删除服务商 ${data.ai.active_index + 1}`}
                                        onClick={() => removeProvider(data.ai.active_index)}
                                      >
                                        <Trash2 size={16} />
                                      </Button>
                                    </div>
                                    <div className="grid grid-2">
                                      <Input
                                        label="名称"
                                        value={activeProvider.name}
                                        onChange={(event) => updateProvider(data.ai.active_index, { name: event.currentTarget.value })}
                                        placeholder="例如 DeepSeek"
                                      />
                                      <Select
                                        label="接口格式"
                                        options={[
                                          { value: "openai", label: "OpenAI 兼容" },
                                          { value: "anthropic", label: "Anthropic" },
                                        ]}
                                        value={activeProvider.style || "openai"}
                                        onValueChange={(value) => updateProvider(data.ai.active_index, { style: value })}
                                      />
                                      <div className="span-2">
                                        <Input
                                          label="接口地址"
                                          value={activeProvider.base_url}
                                          onChange={(event) =>
                                            updateProvider(data.ai.active_index, { base_url: event.currentTarget.value })
                                          }
                                          placeholder="例如 https://api.deepseek.com"
                                        />
                                      </div>
                                      <Input
                                        label="模型名"
                                        value={activeProvider.model}
                                        onChange={(event) => updateProvider(data.ai.active_index, { model: event.currentTarget.value })}
                                        placeholder="例如 deepseek-chat"
                                      />
                                      <PasswordField
                                        label="API Key"
                                        messages={PASSWORD_MESSAGES}
                                        value={activeProvider.token}
                                        onChange={(event) => updateProvider(data.ai.active_index, { token: event.currentTarget.value })}
                                        placeholder="sk-..."
                                      />
                                    </div>
                                  </div>
                                ) : null}
                              </>
                            ) : (
                              <p className="section-note">
                                还没有配置模型服务。添加一个服务商并填写接口地址、模型名与密钥，或切换到 Agent CLI。
                              </p>
                            )}

                            {data.ai.engine !== "agentcli" ? (
                              <Input
                                label="代理地址（可选）"
                                value={data.ai.proxy}
                                onChange={(event) => updateAI({ proxy: event.currentTarget.value })}
                                placeholder="例如 http://127.0.0.1:7897"
                                description="留空时使用系统代理与 HTTPS_PROXY 环境变量；填写后所有 AI 请求都走该代理，支持 http、https、socks5。"
                              />
                            ) : null}

                            {data.ai.engine !== "agentcli" && data.ai.providers.length === 0 ? (
                              <div className="row">
                                <Button variant="secondary" onClick={addProvider}>
                                  <Plus size={16} />
                                  添加服务商
                                </Button>
                              </div>
                            ) : null}
                            <p className="section-note">配置只保存在本机数据目录的 settings.json 中，不会发送到其他地方。</p>
                          </SettingsCard>
            ) : null}
            {activeSection === "settings-speech" ? (
              <SettingsCard
                            id="settings-speech"
                            tone="rose"
                            icon={<Volume2 size={18} strokeWidth={1.75} />}
                            eyebrow="语音朗读"
                            title="朗读音色"
                            description="古文赏析朗读时使用的语音。系统语音离线可用；云端语音通过上方 AI 模型中 openai 风格的服务合成，音质更好（DeepSeek 服务用 stella / tide 音色，MiMo 用 MiMo 预设音色）。"
                            meta={speechMeta}
                          >
                            <SegmentedControl
                              label="引擎"
                              options={[
                                { value: "system", label: "系统语音" },
                                { value: "cloud", label: "云端语音" },
                              ]}
                              value={data.speech.engine === "cloud" ? "cloud" : "system"}
                              onValueChange={(value) => updateSpeech({ engine: value })}
                            />

                            {data.speech.engine === "cloud" ? (
                              <div className="grid grid-2">
                                {voices && voices.cloud.length > 0 ? (
                                  <Select
                                    label="语音"
                                    options={voices.cloud.map((voice) => ({ value: voice.name, label: voice.label }))}
                                    value={
                                      voices.cloud.some((voice) => voice.name === data.speech.cloud_voice)
                                        ? data.speech.cloud_voice
                                        : voices.cloud[0].name
                                    }
                                    onValueChange={(value) => updateSpeech({ cloud_voice: value })}
                                  />
                                ) : (
                                  <Input
                                    label="语音"
                                    value={data.speech.cloud_voice}
                                    onChange={(event) => updateSpeech({ cloud_voice: event.currentTarget.value })}
                                    placeholder="例如 alloy"
                                  />
                                )}
                                <Input
                                  label="语音模型（可选）"
                                  value={data.speech.model}
                                  onChange={(event) => updateSpeech({ model: event.currentTarget.value })}
                                  placeholder="DeepSeek 无需填写；其他留空使用当前 AI 模型"
                                />
                              </div>
                            ) : voices && voices.system.length > 0 ? (
                              <Select
                                label="语音"
                                options={voices.system.map((voice) => ({ value: voice.name, label: voice.label }))}
                                value={data.speech.system_voice || voices.system[0]?.name || ""}
                                onValueChange={(value) => updateSpeech({ system_voice: value })}
                              />
                            ) : (
                              <Input
                                label="语音"
                                value={data.speech.system_voice}
                                onChange={(event) => updateSpeech({ system_voice: event.currentTarget.value })}
                                placeholder={voices ? "未找到系统中文语音" : "正在读取系统语音列表…"}
                              />
                            )}

                            {data.speech.engine === "cloud" && voices && !voices.cloud_available ? (
                              <p className="section-note">当前 AI 模型不是 openai 风格的服务，云端语音暂不可用。</p>
                            ) : null}
                            <p className="section-note">系统语音优先选择 zh_CN 语音；合成结果会缓存在本机数据目录。</p>
                          </SettingsCard>
            ) : null}
            {activeSection === "settings-recognize" ? (
              <SettingsCard
                            id="settings-recognize"
                            tone="green"
                            icon={<Mic size={18} strokeWidth={1.75} />}
                            eyebrow="语音搜索识别"
                            title="语音输入"
                            description="古文赏析搜索弹窗里的语音输入：优先用云端识别（复用上方 AI 模型中 openai 风格的服务；DeepSeek 服务走 /v1/tools/asr 并自动识别语种，MiMo 服务走 chat 接口的 mimo-v2.5-asr，其余走 /v1/audio/transcriptions，默认 whisper-1），不可用或失败时回退到本地 whisper 命令行。"
                            meta={recognizeMeta}
                          >
                            <div className="grid grid-2">
                              <Input
                                label="识别模型（可选）"
                                value={data.speech.recognize_model}
                                onChange={(event) => updateSpeech({ recognize_model: event.currentTarget.value })}
                                placeholder="留空：DeepSeek 无需填写；MiMo 用 mimo-v2.5-asr，其他用 whisper-1"
                              />
                              <Input
                                label="本地 Whisper 命令（可选）"
                                value={data.speech.whisper_command}
                                onChange={(event) => updateSpeech({ whisper_command: event.currentTarget.value })}
                                placeholder="留空自动查找 whisper-cli / whisper"
                              />
                              <div className="span-2">
                                <Input
                                  label="本地 Whisper 模型（可选）"
                                  value={data.speech.whisper_model}
                                  onChange={(event) => updateSpeech({ whisper_model: event.currentTarget.value })}
                                  placeholder="whisper-cli 填 ggml 文件名（自动在 ~/.x-nezha/models 下找）或完整路径；whisper 填模型名（默认 base）"
                                />
                              </div>
                            </div>
                            <p className="section-note">
                              首次点击麦克风时 macOS 会请求麦克风权限；需重新构建应用以写入麦克风用途说明。本地 whisper.cpp
                              可用 brew install whisper-cpp 安装，模型文件需自行下载；放到 ~/.x-nezha/models 后上方填文件名即可。
                            </p>
                          </SettingsCard>
            ) : null}
          </SettingsGroup>
        </div>
      </div>
    </div>
  );
}
