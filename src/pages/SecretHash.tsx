import { useState } from "react";
import { Copy, KeyRound } from "lucide-react";

import { Desktop } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { PageHeader } from "../components/ui";
import { Button } from "../components/arc/button/button";
import { Input } from "../components/arc/input/input";
import { EmptyState } from "../components/arc/empty-state/empty-state";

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
    <div className="page">
      <PageHeader title="应用密钥" hint="根据 app key 与随机 UUID 生成 SHA-256 密钥。" />

      <div className="inline-form">
        <Input
          label="app key"
          value={appKey}
          onChange={(event) => setAppKey(event.currentTarget.value)}
          placeholder="输入 app key"
          onKeyDown={(event) => {
            if (event.key === "Enter") void onGenerate();
          }}
        />
        <Button onClick={onGenerate}>
          <KeyRound size={16} />
          生成
        </Button>
      </div>

      {hash ? (
        <button type="button" className="hash-card" onClick={onCopy}>
          <span className="hash-text">{hash}</span>
          <span className="hash-action">
            <Copy size={15} />
            点击复制
          </span>
        </button>
      ) : (
        <EmptyState
          icon={<KeyRound size={24} strokeWidth={1.5} />}
          title="还没有生成密钥"
          description="输入 app key 后点击「生成」，得到的密钥会显示在这里。"
        />
      )}
    </div>
  );
}

export default SecretHash;
