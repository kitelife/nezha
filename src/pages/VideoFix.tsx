import { useState } from "react";
import { Button, Glass, Progress } from "glisse";
import { Channel } from "mygo-runtime";

import { Video, Files } from "../mygo";
import type { FixProgress } from "../mygo";
import { useToast } from "../components/Toast";
import { Banner, GlassTextarea, ToolHeader } from "../components/ui";
import { VideoIcon } from "../components/icons";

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
    <div className="tool">
      <ToolHeader title="视频修复" hint="用 ffmpeg 重新封装损坏的视频，修复后文件保存在原目录。">
        <Button onClick={onSelect} icon={<VideoIcon />}>
          选择视频
        </Button>
      </ToolHeader>

      <GlassTextarea
        value={videos}
        onValueChange={setVideos}
        placeholder="点击选择问题视频，或粘贴视频路径（每行一个）"
        aria-label="视频路径"
        rows={8}
        onClick={onSelect}
      />

      <div className="row row-end">
        <Button variant="filled" size="lg" loading={running} onClick={onFix}>
          开始修复
        </Button>
      </div>

      {running && (
        <Glass className="progress-card">
          <div className="progress-label">
            <span>正在修复…</span>
            <span className="tabnum">{percent}%</span>
          </div>
          <Progress aria-label="修复进度" value={percent} max={100} />
        </Glass>
      )}

      {result && (
        <Banner ok={result.ok}>
          {result.ok ? "全部修复成功" : result.failed.length > 0 ? `有 ${result.failed.length} 个文件修复失败` : "修复失败"}
        </Banner>
      )}
    </div>
  );
}

export default VideoFix;
