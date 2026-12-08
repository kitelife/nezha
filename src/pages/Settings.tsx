import { useEffect, useState } from "react";
import { Button, Input, SegmentedControl, Select, Spinner } from "glisse";

import { Files, Settings as SettingsApi } from "../mygo";
import type { AIProviderSettings, COSSettings, SettingsData } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { ToolHeader } from "../components/ui";
import { FolderIcon, PlusIcon, TrashIcon, WarningIcon } from "../components/icons";

export type ThemeMode = "system" | "light" | "dark";

interface SettingsPageProps {
  themeMode: ThemeMode;
  onThemeModeChange: (mode: ThemeMode) => void;
}

export default function SettingsPage({ themeMode, onThemeModeChange }: SettingsPageProps) {
  const toast = useToast();
  const [data, setData] = useState<SettingsData | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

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

  const update = (patch: Partial<SettingsData>) => {
    setData((prev) => (prev ? { ...prev, ...patch } : prev));
  };

  const updateCOS = (patch: Partial<COSSettings>) => {
    setData((prev) => (prev ? { ...prev, cos: { ...prev.cos, ...patch } } : prev));
  };

  const updateAI = (patch: Partial<SettingsData["ai"]>) => {
    setData((prev) => (prev ? { ...prev, ai: { ...prev.ai, ...patch } } : prev));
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

  if (loading) {
    return (
      <div className="tool">
        <ToolHeader title="设置" hint="配置应用与各工具的默认行为，无需手动编辑配置文件。" />
        <div className="empty-state">
          <Spinner aria-label="加载中" />
          <span>正在读取设置…</span>
        </div>
      </div>
    );
  }

  if (!data) {
    return (
      <div className="tool">
        <ToolHeader title="设置" hint="配置应用与各工具的默认行为，无需手动编辑配置文件。" />
        <div className="empty-state">
          <WarningIcon />
          <span>读取设置失败：{error || "未知错误"}</span>
          <Button variant="glass" onClick={load}>
            重试
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="tool settings">
      <ToolHeader title="设置" hint="配置应用与各工具的默认行为，无需手动编辑配置文件。">
        <Button variant="filled" onClick={save} loading={saving}>
          保存设置
        </Button>
      </ToolHeader>

      <section className="settings-card">
        <div className="settings-head">
          <h2>外观</h2>
          <p>选择应用主题，更改立即生效。</p>
        </div>
        <SegmentedControl
          items={[
            { value: "system", label: "跟随系统" },
            { value: "light", label: "浅色" },
            { value: "dark", label: "深色" },
          ]}
          value={themeMode}
          onValueChange={(value) => onThemeModeChange(value as ThemeMode)}
        />
      </section>

      <section className="settings-card">
        <div className="settings-head">
          <h2>视频修复</h2>
          <p>指定 ffmpeg 可执行文件；留空时自动在 PATH 和常见安装目录中查找。</p>
        </div>
        <div className="field">
          <span className="field-label">ffmpeg 路径</span>
          <div className="field-inline">
            <Input
              value={data.ffmpeg_path}
              onValueChange={(value) => update({ ffmpeg_path: value })}
              placeholder="例如 /opt/homebrew/bin/ffmpeg"
              aria-label="ffmpeg 路径"
            />
            <Button icon={<FolderIcon />} onClick={() => chooseBinary("ffmpeg_path")} aria-label="选择 ffmpeg" />
          </div>
        </div>
      </section>

      <section className="settings-card">
        <div className="settings-head">
          <h2>压缩加密</h2>
          <p>指定 7z 可执行文件；留空时自动查找，未找到则使用 ZIP。</p>
        </div>
        <div className="field">
          <span className="field-label">7z 路径</span>
          <div className="field-inline">
            <Input
              value={data.seven_zip_path}
              onValueChange={(value) => update({ seven_zip_path: value })}
              placeholder="例如 /opt/homebrew/bin/7z"
              aria-label="7z 路径"
            />
            <Button icon={<FolderIcon />} onClick={() => chooseBinary("seven_zip_path")} aria-label="选择 7z" />
          </div>
        </div>
      </section>

      <section className="settings-card">
        <div className="settings-head">
          <h2>文件分享 · 腾讯云 COS</h2>
          <p>上传文件时使用。密钥只保存在本机数据目录，不会发送到其他地方。</p>
        </div>
        <div className="form-grid">
          <div className="field">
            <span className="field-label">SecretId</span>
            <Input
              value={data.cos.secret_id}
              onValueChange={(value) => updateCOS({ secret_id: value })}
              placeholder="AKID..."
              aria-label="SecretId"
            />
          </div>
          <div className="field">
            <span className="field-label">SecretKey</span>
            <Input
              type="password"
              value={data.cos.secret_key}
              onValueChange={(value) => updateCOS({ secret_key: value })}
              placeholder="SecretKey"
              aria-label="SecretKey"
            />
          </div>
          <div className="field">
            <span className="field-label">Bucket</span>
            <Input
              value={data.cos.bucket}
              onValueChange={(value) => updateCOS({ bucket: value })}
              placeholder="examplebucket-1250000000"
              aria-label="Bucket"
            />
          </div>
          <div className="field">
            <span className="field-label">Region</span>
            <Input
              value={data.cos.region}
              onValueChange={(value) => updateCOS({ region: value })}
              placeholder="ap-guangzhou"
              aria-label="Region"
            />
          </div>
          <div className="field field-wide">
            <span className="field-label">Prefix（可选）</span>
            <Input
              value={data.cos.prefix}
              onValueChange={(value) => updateCOS({ prefix: value })}
              placeholder="share"
              aria-label="Prefix"
            />
          </div>
        </div>
        <p className="settings-note">填写完整后保存即可上传文件；清空这些字段并保存会移除 COS 配置。</p>
      </section>

      <section className="settings-card">
        <div className="settings-head">
          <h2>AI 模型</h2>
          <p>古文赏析的 AI 问答与注释生成使用这里的模型。支持 OpenAI 兼容接口（DeepSeek、Moonshot、Ollama 等）与 Anthropic Messages 接口。</p>
        </div>

        {data.ai.providers.length > 0 ? (
          <>
            <div className="field">
              <span className="field-label">当前使用</span>
              <Select
                items={data.ai.providers.map((p, i) => ({ value: String(i), label: p.name || `服务商 ${i + 1}` }))}
                value={String(data.ai.active_index)}
                onValueChange={(value) => updateAI({ active_index: Number(value) })}
                aria-label="当前使用的 AI 服务商"
              />
            </div>

            {data.ai.providers.map((provider, index) => (
              <div className={`ai-provider${index === data.ai.active_index ? " is-active" : ""}`} key={index}>
                <div className="ai-provider-head">
                  <strong>
                    服务商 {index + 1}
                    {index === data.ai.active_index ? " · 使用中" : ""}
                  </strong>
                  <Button
                    variant="glass"
                    size="sm"
                    destructive
                    icon={<TrashIcon />}
                    onClick={() => removeProvider(index)}
                    aria-label={`删除服务商 ${index + 1}`}
                  />
                </div>
                <div className="form-grid">
                  <div className="field">
                    <span className="field-label">名称</span>
                    <Input
                      value={provider.name}
                      onValueChange={(value) => updateProvider(index, { name: value })}
                      placeholder="例如 DeepSeek"
                      aria-label="服务商名称"
                    />
                  </div>
                  <div className="field">
                    <span className="field-label">接口格式</span>
                    <Select
                      items={[
                        { value: "openai", label: "OpenAI 兼容" },
                        { value: "anthropic", label: "Anthropic" },
                      ]}
                      value={provider.style || "openai"}
                      onValueChange={(value) => updateProvider(index, { style: value })}
                      aria-label="接口格式"
                    />
                  </div>
                  <div className="field field-wide">
                    <span className="field-label">接口地址</span>
                    <Input
                      value={provider.base_url}
                      onValueChange={(value) => updateProvider(index, { base_url: value })}
                      placeholder="例如 https://api.deepseek.com"
                      aria-label="接口地址"
                    />
                  </div>
                  <div className="field">
                    <span className="field-label">模型名</span>
                    <Input
                      value={provider.model}
                      onValueChange={(value) => updateProvider(index, { model: value })}
                      placeholder="例如 deepseek-chat"
                      aria-label="模型名"
                    />
                  </div>
                  <div className="field">
                    <span className="field-label">API Key</span>
                    <Input
                      type="password"
                      value={provider.token}
                      onValueChange={(value) => updateProvider(index, { token: value })}
                      placeholder="sk-..."
                      aria-label="API Key"
                    />
                  </div>
                </div>
              </div>
            ))}
          </>
        ) : (
          <p className="settings-note">还没有配置模型。添加一个服务商并填写接口地址、模型名与密钥，即可在古文赏析中提问。</p>
        )}

        <div className="field">
          <span className="field-label">代理地址（可选）</span>
          <Input
            value={data.ai.proxy}
            onValueChange={(value) => updateAI({ proxy: value })}
            placeholder="例如 http://127.0.0.1:7897"
            aria-label="AI 代理地址"
          />
        </div>
        <p className="settings-note">留空时使用系统代理与 HTTPS_PROXY 环境变量；填写后所有 AI 请求都走该代理，支持 http、https、socks5。</p>

        <div className="row">
          <Button variant="glass" icon={<PlusIcon />} onClick={addProvider}>
            添加服务商
          </Button>
        </div>
        <p className="settings-note">密钥只保存在本机数据目录的 settings.json 中，不会发送到其他地方。</p>
      </section>
    </div>
  );
}
