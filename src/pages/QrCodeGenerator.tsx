import { useState } from "react";
import QRCode from "qrcode";
import { Copy, Download, QrCode as QrCodeIcon } from "lucide-react";

import { Desktop, QrCode } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { PageHeader } from "../components/ui";
import { Button } from "../components/arc/button/button";
import { Textarea } from "../components/arc/textarea/textarea";
import { EmptyState } from "../components/arc/empty-state/empty-state";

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
      await QrCode.save(qrDataUrl);
      toast.show("success", "二维码已保存");
    } catch (e) {
      toast.show("error", `保存失败：${errorMessage(e)}`);
    }
  };

  return (
    <div className="page">
      <PageHeader title="二维码生成" hint="把任意文本或链接生成可扫描的二维码。" />

      <div className="qr-layout">
        <section className="card">
          <Textarea
            label="二维码内容"
            description="支持纯文本或链接，生成后可复制图片或保存到本地。"
            value={text}
            onChange={(event) => setText(event.currentTarget.value)}
            placeholder="输入要生成二维码的文本或链接"
            rows={6}
          />
          <div className="row row-end">
            <Button size="lg" onClick={onGenerate}>
              <QrCodeIcon size={16} />
              生成二维码
            </Button>
          </div>
        </section>

        {qrDataUrl ? (
          <div className="qr-preview">
            <div className="qr-frame">
              <img alt="二维码" src={qrDataUrl} />
            </div>
            <div className="qr-actions">
              <Button variant="secondary" onClick={onCopy}>
                <Copy size={16} />
                复制到剪贴板
              </Button>
              <Button variant="secondary" onClick={onDownload}>
                <Download size={16} />
                保存图片
              </Button>
            </div>
          </div>
        ) : (
          <EmptyState
            icon={<QrCodeIcon size={24} strokeWidth={1.5} />}
            title="还没有二维码"
            description="输入内容并点击「生成二维码」，结果会显示在这里。"
          />
        )}
      </div>
    </div>
  );
}

export default QrCodeGenerator;
