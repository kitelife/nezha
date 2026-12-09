import { useCallback, useEffect, useRef, useState } from "react";
import { RefreshCw } from "lucide-react";

import { System } from "../mygo";
import type { LogEntry } from "../mygo";
import { errorMessage } from "../lib/errors";
import { Button } from "./arc/button/button";
import { Dialog, DialogContent } from "./arc/dialog/dialog";
import { Spinner } from "./ui";

interface LogViewerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export default function LogViewer({ open, onOpenChange }: LogViewerProps) {
  const [entries, setEntries] = useState<LogEntry[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const listRef = useRef<HTMLDivElement>(null);
  const requestRef = useRef(0);

  const load = useCallback(async () => {
    const token = ++requestRef.current;
    setLoading(true);
    try {
      const list = await System.logs();
      if (token !== requestRef.current) return;
      setEntries(list);
      setError("");
    } catch (e) {
      if (token !== requestRef.current) return;
      setError(errorMessage(e));
    } finally {
      if (token === requestRef.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!open) {
      requestRef.current += 1;
      return;
    }
    void load();
  }, [open, load]);

  // New logs are appended, so keep the newest line in view.
  useEffect(() => {
    const node = listRef.current;
    if (node) node.scrollTop = node.scrollHeight;
  }, [entries]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="logs-dialog"
        title="运行日志"
        description="最近 1 小时的应用运行日志，按时间从早到晚排列。"
      >
        <div className="logs-viewer">
          <div className="logs-toolbar">
            <span>
              {entries ? `共 ${entries.length} 条` : "正在读取…"}
              {loading && entries ? " · 刷新中" : ""}
            </span>
            <Button variant="secondary" size="sm" loading={loading} onClick={() => void load()}>
              <RefreshCw size={15} />
              刷新
            </Button>
          </div>

          {error ? (
            <div className="logs-error" role="alert">
              <p>读取日志失败：{error}</p>
              <Button variant="secondary" size="sm" onClick={() => void load()}>
                重试
              </Button>
            </div>
          ) : entries === null ? (
            <div className="logs-empty">
              <Spinner />
            </div>
          ) : entries.length === 0 ? (
            <p className="logs-empty">最近 1 小时没有运行日志。</p>
          ) : (
            <div className="logs-list" ref={listRef} role="log" aria-label="运行日志">
              {entries.map((entry, index) => (
                <div className="log-entry" key={`${entry.time}-${index}`}>
                  <time>{entry.time}</time>
                  <p>{entry.message}</p>
                </div>
              ))}
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
