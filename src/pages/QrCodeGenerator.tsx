import { useState } from "react";
import QRCode from "qrcode";
import { Button, Glass } from "glisse";

import { Desktop, QrCode } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { GlassTextarea, ToolHeader } from "../components/ui";
import { CopyIcon, DownloadIcon, QrIcon } from "../components/icons";

function QrCodeGenerator() {
  const toast = useToast();
  const [text, setText] = useState("");
  const [qrDataUrl, setQrDataUrl] = useState("");

  const onGenerate = async () => {
    if (!text.trim()) {
      toast.show("warning", "请先输入文本内容");
      return;
    }
    try {
      const url = await QRCode.toDataURL(text, {
        width: 320,
        margin: 2,
        color: { dark: "#000000", light: "#ffffff" },
      });
      setQrDataUrl(url);
    } catch {
      toast.show("error", "二维码生成失败");
    }
  };

  const onCopy = async () => {
    if (!qrDataUrl) return;
    try {
      await Desktop.copyImage(qrDataUrl);
      toast.show("success", "二维码已复制到剪贴板");
    } catch {
      toast.show("error", "复制失败，请右键保存图片");
    }
  };

  const onDownload = async () => {
    if (!qrDataUrl) return;
    try {
      const filePath = await QrCode.save(qrDataUrl);
      if (!filePath) return;
      toast.show("success", "二维码已保存");
    } catch (e) {
      toast.show("error", `保存失败：${errorMessage(e)}`);
    }
  };

  return (
    <div className="tool">
      <ToolHeader title="二维码生成" hint="把任意文本或链接生成可扫描的二维码。" />

      <GlassTextarea
        value={text}
        onValueChange={setText}
        placeholder="输入要生成二维码的文本或链接"
        aria-label="二维码内容"
        rows={5}
      />

      <div className="row row-end">
        <Button variant="filled" size="lg" icon={<QrIcon />} onClick={onGenerate}>
          生成二维码
        </Button>
      </div>

      {qrDataUrl ? (
        <Glass className="qr-card">
          <div className="qr-frame">
            <img alt="二维码" src={qrDataUrl} />
          </div>
          <div className="qr-actions">
            <Button icon={<CopyIcon />} onClick={onCopy}>
              复制到剪贴板
            </Button>
            <Button icon={<DownloadIcon />} onClick={onDownload}>
              保存图片
            </Button>
          </div>
        </Glass>
      ) : (
        <div className="empty-state">
          <QrIcon />
          <span>生成的二维码会显示在这里</span>
        </div>
      )}
    </div>
  );
}

export default QrCodeGenerator;
