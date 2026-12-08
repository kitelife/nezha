import { useState } from "react";
import { Button, Glass, Input } from "glisse";

import { Desktop } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { ToolHeader } from "../components/ui";
import { CopyIcon, KeyIcon } from "../components/icons";

async function sha256(message: string): Promise<string> {
  const msgBuffer = new TextEncoder().encode(message);
  const hashBuffer = await crypto.subtle.digest("SHA-256", msgBuffer);
  const hashArray = Array.from(new Uint8Array(hashBuffer));
  return hashArray.map((b) => b.toString(16).padStart(2, "0")).join("");
}

function SecretHash() {
  const toast = useToast();
  const [appKey, setAppKey] = useState("");
  const [hash, setHash] = useState("");

  const onGenerate = async () => {
    if (!appKey.trim()) {
      toast.show("warning", "请输入 app key");
      return;
    }
    const uuid = crypto.randomUUID();
    setHash(await sha256(appKey + uuid));
  };

  const onCopy = async () => {
    if (!hash) return;
    try {
      await Desktop.copyText(hash);
      toast.show("success", "已复制到剪贴板");
    } catch (e) {
      toast.show("error", `复制失败：${errorMessage(e)}`);
    }
  };

  return (
    <div className="tool">
      <ToolHeader title="应用密钥" hint="根据 app key 与随机 UUID 生成 SHA-256 密钥。" />

      <div className="inline-form">
        <Input
          value={appKey}
          onValueChange={setAppKey}
          placeholder="输入 app key"
          aria-label="app key"
          size="lg"
          onKeyDown={(event) => {
            if (event.key === "Enter") void onGenerate();
          }}
        />
        <Button variant="filled" size="lg" icon={<KeyIcon />} onClick={onGenerate}>
          生成
        </Button>
      </div>

      {hash ? (
        <Glass
          interactive
          role="button"
          tabIndex={0}
          className="hash-card"
          onClick={onCopy}
          onKeyDown={(event) => {
            if (event.key === "Enter" || event.key === " ") {
              event.preventDefault();
              void onCopy();
            }
          }}
        >
          <span className="hash-text mono">{hash}</span>
          <span className="hash-action">
            <CopyIcon />
            点击复制
          </span>
        </Glass>
      ) : (
        <div className="empty-state">
          <KeyIcon />
          <span>生成的密钥会显示在这里</span>
        </div>
      )}
    </div>
  );
}

export default SecretHash;
