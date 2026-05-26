import { useState } from "react";
import QRCode from "qrcode";
import { Input, Button, message, Card } from "antd";
import { writeImage } from "@tauri-apps/plugin-clipboard-manager";

const { TextArea } = Input;

function base64ToUint8Array(base64: string): Uint8Array {
  const binaryString = atob(base64);
  const bytes = new Uint8Array(binaryString.length);
  for (let i = 0; i < binaryString.length; i++) {
    bytes[i] = binaryString.charCodeAt(i);
  }
  return bytes;
}

function QrCodeGenerator() {
  const [text, setText] = useState("");
  const [qrDataUrl, setQrDataUrl] = useState("");
  const [messageApi, contextHolder] = message.useMessage();

  const onGenerate = async () => {
    if (!text.trim()) {
      messageApi.open({ type: "warning", content: "请先输入文本内容" });
      return;
    }
    try {
      const url = await QRCode.toDataURL(text, {
        width: 200,
        margin: 2,
        color: { dark: "#000000", light: "#ffffff" },
      });
      setQrDataUrl(url);
    } catch {
      messageApi.open({ type: "error", content: "二维码生成失败" });
    }
  };

  const onCopy = async () => {
    if (!qrDataUrl) return;
    try {
      const base64 = qrDataUrl.replace(/^data:image\/png;base64,/, "");
      const imageBytes = base64ToUint8Array(base64);
      await writeImage(imageBytes);
      messageApi.open({ type: "success", content: "二维码已复制到剪贴板" });
    } catch (e) {
      console.error("复制失败:", e);
      messageApi.open({ type: "error", content: "复制失败，请右键保存图片" });
    }
  };

  return (
    <>
      {contextHolder}
      <div style={{ width: "100%" }}>
        <TextArea
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder="输入要生成二维码的文本"
          autoSize={{ minRows: 3, maxRows: 10 }}
        />
        <div style={{ display: "flex", justifyContent: "flex-end", marginTop: 8 }}>
          <Button type="primary" onClick={onGenerate}>
            生成二维码
          </Button>
        </div>
        {qrDataUrl && (
          <Card
            style={{ marginTop: 24, textAlign: "center" }}
            cover={
              <img
                alt="QR Code"
                src={qrDataUrl}
                style={{ width: 200, height: 200, margin: "16px auto 0" }}
              />
            }
            actions={[
              <Button key="copy" type="link" onClick={onCopy}>
                复制到剪贴板
              </Button>,
              <a key="download" href={qrDataUrl} download="qrcode.png">
                <Button type="link">下载图片</Button>
              </a>,
            ]}
          />
        )}
      </div>
    </>
  );
}

export default QrCodeGenerator;
