import { useState } from "react";
import { Channel } from "mygo-runtime";
import { FolderOpen, Wrench } from "lucide-react";

import { Video, Files } from "../mygo";
import type { FixProgress } from "../mygo";
import { useToast } from "../components/Toast";
import { Banner, PageHeader } from "../components/ui";
import { Button } from "../components/arc/button/button";
import { Textarea } from "../components/arc/textarea/textarea";
import { Progress } from "../components/arc/progress/progress";

function VideoFix() {
  const toast = useToast();
  const [videos, setVideos] = useState("");
  const [running, setRunning] = useState(false);
  const [percent, setPercent] = useState(0);
  const [result, setResult] = useState<{ ok: boolean; failed: string[] } | null>(null);

  const onSelect = async () => {
    try {
      const files = await Files.pickVideos();
      if (files.length === 0) {
        toast.show("warning", "请选择问题视频文件");
        return;
      }
      setResult(null);
      setVideos(files.join("\n"));
    } catch (e) {
      toast.show("error", `选择文件失败：${e instanceof Error ? e.message : String(e)}`);
    }
  };

  const onFix = async () => {
    const inputs = videos
      .split("\n")
      .map((line) => line.trim())
      .filter((line) => line.length > 0);
    if (inputs.length === 0) {
      toast.show("warning", "请先选择问题视频文件");
      return;
    }

    setResult(null);
    setRunning(true);
    setPercent(0);

    const progress = new Channel<FixProgress>((value) => {
      setPercent(value.total > 0 ? Math.round((value.done / value.total) * 100) : 0);
    });

    let failed: string[] = [];
    try {
      const results = await Video.fix(inputs, progress);
      failed = results.filter((item) => !item.ok).map((item) => item.input);
      setResult({ ok: failed.length === 0, failed });
    } catch (e) {
      toast.show("error", `修复失败：${e instanceof Error ? e.message : String(e)}`);
      setResult({ ok: false, failed: [] });
    } finally {
      setRunning(false);
    }

    if (failed.length > 0) {
      toast.show("warning", `修复失败：${failed.join("、")}`);
    }
  };

  return (
    <div className="page">
      <PageHeader title="视频修复" hint="用 ffmpeg 重新封装损坏的视频，修复后文件保存在原目录。">
        <Button variant="secondary" onClick={onSelect} disabled={running}>
          <FolderOpen size={16} />
          选择视频
        </Button>
      </PageHeader>

      <section className="card">
        <Textarea
          label="视频路径（每行一个）"
          description="点击右上角选择视频，或直接粘贴路径。"
          value={videos}
          onChange={(event) => setVideos(event.currentTarget.value)}
          placeholder="选择问题视频，或粘贴视频路径（每行一个）"
          rows={8}
        />
        <div className="row row-end">
          <Button size="lg" loading={running} onClick={onFix}>
            <Wrench size={16} />
            开始修复
          </Button>
        </div>
      </section>

      {running ? (
        <section className="card progress-card">
          <Progress label="正在修复" value={percent} max={100} showValue />
        </section>
      ) : null}

      {result ? (
        <Banner ok={result.ok}>
          {result.ok
            ? "全部修复成功"
            : result.failed.length > 0
              ? `有 ${result.failed.length} 个文件修复失败`
              : "修复失败"}
        </Banner>
      ) : null}
    </div>
  );
}

export default VideoFix;
