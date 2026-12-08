import { useEffect, useState } from "react";
import { Button, Input, SegmentedControl, Spinner } from "glisse";

import { Files, Settings as SettingsApi } from "../mygo";
import type { COSSettings, SettingsData } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { ToolHeader } from "../components/ui";
import { FolderIcon, WarningIcon } from "../components/icons";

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
    </div>
  );
}
