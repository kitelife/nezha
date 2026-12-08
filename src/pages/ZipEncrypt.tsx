import { useState, useEffect } from "react";
import { onFileDrop } from "mygo-runtime";
import { FolderOpen, Inbox, Package } from "lucide-react";

import { Archive, Desktop, Files } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { Banner, DropZone, PageHeader } from "../components/ui";
import { Button } from "../components/arc/button/button";
import { Input } from "../components/arc/input/input";
import { Switch } from "../components/arc/switch/switch";
import { PasswordField } from "../components/arc/password-field/password-field";

function ZipEncrypt({ active = true }: { active?: boolean }) {
  const toast = useToast();
  const [use7z, setUse7z] = useState(false);
  const [sourcePath, setSourcePath] = useState("");
  const [archiveName, setArchiveName] = useState("");
  const [outputDir, setOutputDir] = useState("");
  const [encrypt, setEncrypt] = useState(false);
  const [password, setPassword] = useState("");
  const [compressing, setCompressing] = useState(false);
  const [result, setResult] = useState<boolean | null>(null);

  const ext = use7z ? ".7z" : ".zip";

  const pickSource = (path: string) => {
    setSourcePath(path);
    setResult(null);
    const trimmed = path.replace(/[/\\]$/, "");
    const sep = path.includes("\\") ? "\\" : "/";
    const last = trimmed.split(/[/\\]/).pop() || "archive";
    const name = last.includes(".") ? last.substring(0, last.lastIndexOf(".")) : last;
    setArchiveName(name);
    setOutputDir(trimmed.substring(0, trimmed.lastIndexOf(sep)));
  };

  useEffect(() => {
    Archive.detect7z()
      .then(setUse7z)
      .catch(() => setUse7z(false));
  }, []);

  // The tool stays mounted while hidden, so only react to drops when visible.
  useEffect(() => {
    if (!active) return;
    return onFileDrop(({ paths }) => {
      if (paths.length > 0) {
        pickSource(paths[0]);
      }
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active]);

  const selectFile = async () => {
    const selected = await Files.pickFile([]);
    if (selected) {
      pickSource(selected);
    }
  };

  const selectOutputDir = async () => {
    const selected = await Files.pickFolder();
    if (selected) {
      setOutputDir(selected);
    }
  };

  const onCompress = async () => {
    if (!sourcePath) {
      toast.show("warning", "请先选择要压缩的文件或文件夹");
      return;
    }
    if (encrypt && !password) {
      toast.show("warning", "请输入加密密码");
      return;
    }
    const targetDir = outputDir.replace(/[/\\]+$/, "");
    if (!targetDir) {
      toast.show("warning", "请选择压缩包的存放位置");
      return;
    }
    const sep = targetDir.includes("\\") ? "\\" : "/";
    setCompressing(true);
    setResult(null);
    try {
      await Archive.compress({
        source: sourcePath,
        output: `${targetDir}${sep}${archiveName}${ext}`,
        password: encrypt ? password : "",
        use7z,
      });
      setResult(true);
      toast.show("success", "压缩完成");
      await Desktop.openFolder(targetDir);
    } catch (e) {
      setResult(false);
      toast.show("error", `压缩失败：${errorMessage(e)}`);
    } finally {
      setCompressing(false);
    }
  };

  return (
    <div className="page">
      <PageHeader title="压缩加密" hint="把文件或文件夹打包为 ZIP，可选 AES-256 加密。">
        <span className="tag">{use7z ? "7z 可用" : "使用 ZIP"}</span>
      </PageHeader>

      <DropZone
        icon={<Inbox size={24} strokeWidth={1.75} />}
        title={sourcePath ? "已选择来源" : "拖拽文件或文件夹到这里"}
        hint={sourcePath || "或点击选择要压缩的内容"}
        onClick={selectFile}
        disabled={compressing}
      />

      <div className="grid grid-2">
        <Input
          label={`压缩包名称（${ext}）`}
          value={archiveName}
          onChange={(event) => setArchiveName(event.currentTarget.value)}
          disabled={compressing}
          placeholder="archive"
        />
        <div className="settings-row">
          <Input
            label="存放位置"
            value={outputDir}
            onChange={(event) => setOutputDir(event.currentTarget.value)}
            disabled={compressing}
            placeholder="选择压缩包存放目录"
          />
          <Button
            variant="secondary"
            aria-label="选择目录"
            onClick={selectOutputDir}
            disabled={compressing}
          >
            <FolderOpen size={16} />
          </Button>
        </div>
      </div>

      <section className="card option-card">
        <div className="option-row">
          <div>
            <strong>加密压缩</strong>
            <p>需要密码才能解压，使用 AES-256 加密。</p>
            <p>请使用 7-Zip、Keka 或 The Unarchiver 解压；系统自带解压工具可能不支持。</p>
          </div>
          <Switch
            aria-label="加密压缩"
            checked={encrypt}
            onCheckedChange={setEncrypt}
            disabled={compressing}
          />
        </div>
        {encrypt ? (
          <PasswordField
            label="压缩密码"
            messages={{ showPassword: "显示密码", hidePassword: "隐藏密码" }}
            value={password}
            onChange={(event) => setPassword(event.currentTarget.value)}
            placeholder="输入密码"
            disabled={compressing}
          />
        ) : null}
      </section>

      <div className="row row-end">
        <Button size="lg" loading={compressing} onClick={onCompress}>
          <Package size={16} />
          开始压缩
        </Button>
      </div>

      {result !== null ? <Banner ok={result}>{result ? "压缩成功" : "压缩失败"}</Banner> : null}
    </div>
  );
}

export default ZipEncrypt;
