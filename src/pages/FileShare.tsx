import { useState, useEffect } from "react";
import { onFileDrop } from "mygo-runtime";
import QRCode from "qrcode";
import { Plus, QrCode as QrCodeIcon, Share2, Trash2 } from "lucide-react";

import { Files, Share } from "../mygo";
import type { UploadedFile } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { DropZone, PageHeader, Spinner } from "../components/ui";
import { Button } from "../components/arc/button/button";
import { Dialog, DialogContent } from "../components/arc/dialog/dialog";
import { EmptyState } from "../components/arc/empty-state/empty-state";

function formatFileSize(bytes: number): string {
  if (bytes < 1024) return bytes + " B";
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + " KB";
  if (bytes < 1024 * 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  return (bytes / (1024 * 1024 * 1024)).toFixed(1) + " GB";
}

function QrThumb({ url, onPreview }: { url: string; onPreview: (url: string) => void }) {
  const [qrDataUrl, setQrDataUrl] = useState("");

  useEffect(() => {
    QRCode.toDataURL(url, { width: 96, margin: 1 }).then(setQrDataUrl);
  }, [url]);

  return qrDataUrl ? (
    <button type="button" className="qr-thumb" onClick={() => onPreview(url)} aria-label="预览二维码">
      <img alt="二维码" src={qrDataUrl} />
    </button>
  ) : (
    <span className="qr-thumb is-empty">
      <QrCodeIcon size={20} />
    </span>
  );
}

function QrDisplay({ url, name, size }: { url: string; name: string; size: number }) {
  const [qrDataUrl, setQrDataUrl] = useState("");

  useEffect(() => {
    QRCode.toDataURL(url, { width: 240, margin: 2 }).then(setQrDataUrl);
  }, [url]);

  return (
    <div className="share-current">
      <span className="share-label">最新上传</span>
      <div className="qr-frame">{qrDataUrl ? <img alt="二维码" src={qrDataUrl} /> : null}</div>
      <div className="share-meta">
        <strong title={name}>{name}</strong>
        <span>{formatFileSize(size)}</span>
      </div>
    </div>
  );
}

function FileShare({ active = true }: { active?: boolean }) {
  const toast = useToast();
  const [files, setFiles] = useState<UploadedFile[]>([]);
  const [loading, setLoading] = useState(false);
  const [current, setCurrent] = useState<UploadedFile | null>(null);
  const [previewQr, setPreviewQr] = useState("");
  const [previewOpen, setPreviewOpen] = useState(false);

  const loadFiles = async () => {
    try {
      setFiles(await Share.list());
    } catch (e) {
      toast.show("error", `加载列表失败：${errorMessage(e)}`);
    }
  };

  const handleUpload = async (filePath: string) => {
    setLoading(true);
    try {
      const file = await Share.upload(filePath);
      setCurrent(file);
      setFiles((prev) => [file, ...prev]);
      toast.show("success", "上传成功");
    } catch (e) {
      toast.show("error", `上传失败：${errorMessage(e)}`);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadFiles();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // The tool stays mounted while hidden, so only accept drops when it is the
  // visible page; otherwise several mounted pages would all react to one drop.
  useEffect(() => {
    if (!active) return;
    return onFileDrop(({ paths }) => {
      if (paths.length > 0) void handleUpload(paths[0]);
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active]);

  const onSelectFile = async () => {
    const selected = await Files.pickFile([]);
    if (selected) {
      await handleUpload(selected);
    }
  };

  const onDelete = async (fileId: number) => {
    try {
      await Share.delete(fileId);
      setFiles((prev) => prev.filter((item) => item.id !== fileId));
      setCurrent((prev) => (prev?.id === fileId ? null : prev));
      toast.show("success", "已删除");
    } catch (e) {
      toast.show("error", `删除失败：${errorMessage(e)}`);
    }
  };

  const showQrPreview = async (url: string) => {
    setPreviewQr(await QRCode.toDataURL(url, { width: 360, margin: 2 }));
    setPreviewOpen(true);
  };

  return (
    <div className="page">
      <PageHeader title="文件分享" hint="上传文件到云端，用二维码或链接快速分享。">
        <Button onClick={onSelectFile} disabled={loading}>
          <Plus size={16} />
          选择文件
        </Button>
      </PageHeader>

      <div className="share-grid">
        <DropZone
          icon={loading ? <Spinner label="上传中" /> : <Share2 size={24} strokeWidth={1.75} />}
          title={loading ? "正在上传…" : "拖拽文件到这里"}
          hint="或点击选择要上传的文件"
          onClick={onSelectFile}
          disabled={loading}
          className="share-drop"
        />
        {current ? (
          <QrDisplay url={current.url} name={current.name} size={current.size} />
        ) : (
          <div className="share-current is-empty">
            <QrCodeIcon size={26} strokeWidth={1.5} />
            <span>上传文件后显示二维码</span>
          </div>
        )}
      </div>

      <section className="stack">
        <div className="section-head">
          <h2>分享记录</h2>
          <span className="count">{files.length} 项</span>
        </div>
        {files.length === 0 ? (
          <EmptyState
            icon={<Share2 size={24} strokeWidth={1.5} />}
            title="还没有上传记录"
            description="拖拽或选择一个文件上传，成功后会自动加入这里。"
          />
        ) : (
          <div className="file-list">
            {files.map((file) => (
              <div className="file-row" key={file.id}>
                <QrThumb url={file.url} onPreview={showQrPreview} />
                <div className="file-meta">
                  <strong title={file.name}>{file.name}</strong>
                  <span>
                    {formatFileSize(file.size)} · {new Date(file.upload_time).toLocaleString()}
                  </span>
                </div>
                <Button variant="danger" size="sm" aria-label="删除" onClick={() => onDelete(file.id)}>
                  <Trash2 size={16} />
                </Button>
              </div>
            ))}
          </div>
        )}
      </section>

      <Dialog open={previewOpen} onOpenChange={setPreviewOpen}>
        <DialogContent title="二维码预览" description="扫描二维码即可下载这个文件。">
          <div className="dialog-qr">{previewQr ? <img alt="二维码" src={previewQr} /> : null}</div>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export default FileShare;
