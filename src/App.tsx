import { useCallback, useEffect, useRef, useState, type ComponentType, type ReactNode } from "react";
import { AnimatePresence, LayoutGroup, motion, useReducedMotion } from "motion/react";
import {
  Archive,
  BookOpen,
  Braces,
  Ellipsis,
  Film,
  GitPullRequest,
  KeyRound,
  QrCode,
  ScrollText,
  Settings as SettingsIcon,
  Share2,
} from "lucide-react";

import Classics from "./pages/Classics";
import FileShare from "./pages/FileShare";
import MrAnalysis from "./pages/MrAnalysis";
import JsonFormatter from "./pages/JsonFormatter";
import QrCodeGenerator from "./pages/QrCodeGenerator";
import SecretHash from "./pages/SecretHash";
import VideoFix from "./pages/VideoFix";
import ZipEncrypt from "./pages/ZipEncrypt";
import SettingsPage from "./pages/Settings";
import LogViewer from "./components/LogViewer";
import { ToastProvider } from "./components/Toast";
import { Button } from "./components/arc/button/button";
import { motionTokens } from "@/lib/motion-tokens";
import { useTheme } from "./lib/theme";
import "./App.css";

interface Tool {
  key: string;
  label: string;
  icon: ReactNode;
  Component: ComponentType<{ active?: boolean }>;
}

const MAIN_TOOLS: Tool[] = [
  { key: "classics", label: "古文赏析", icon: <BookOpen size={21} strokeWidth={1.75} />, Component: Classics },
  { key: "mr", label: "MR 分析", icon: <GitPullRequest size={21} strokeWidth={1.75} />, Component: MrAnalysis },
  { key: "share", label: "文件分享", icon: <Share2 size={21} strokeWidth={1.75} />, Component: FileShare },
  { key: "qr", label: "二维码生成", icon: <QrCode size={21} strokeWidth={1.75} />, Component: QrCodeGenerator },
];

const MORE_TOOLS: Tool[] = [
  { key: "video", label: "视频修复", icon: <Film size={20} strokeWidth={1.75} />, Component: VideoFix },
  { key: "zip", label: "压缩加密", icon: <Archive size={20} strokeWidth={1.75} />, Component: ZipEncrypt },
  { key: "key", label: "应用密钥", icon: <KeyRound size={20} strokeWidth={1.75} />, Component: SecretHash },
  { key: "json", label: "JSON 格式化", icon: <Braces size={20} strokeWidth={1.75} />, Component: JsonFormatter },
];

const ALL_TOOLS = [...MAIN_TOOLS, ...MORE_TOOLS];
const MORE_KEYS = MORE_TOOLS.map((tool) => tool.key);
const SETTINGS_KEY = "settings";

function App() {
  const [current, setCurrent] = useState(MAIN_TOOLS[0].key);
  const [returnKey, setReturnKey] = useState(MAIN_TOOLS[0].key);
  const [mounted, setMounted] = useState<string[]>([MAIN_TOOLS[0].key]);
  const [trayOpen, setTrayOpen] = useState(false);
  const [lastMore, setLastMore] = useState(MORE_TOOLS[0].key);
  const [logsOpen, setLogsOpen] = useState(false);
  const { mode, setMode } = useTheme();
  const scrollRef = useRef<HTMLDivElement>(null);
  const reduce = useReducedMotion() ?? false;

  const selectTool = useCallback((key: string) => {
    setMounted((prev) => (prev.includes(key) ? prev : [...prev, key]));
    setCurrent(key);
    if (MORE_KEYS.includes(key)) {
      setTrayOpen(true);
      setLastMore(key);
    } else {
      setTrayOpen(false);
    }
  }, []);

  // The gear opens settings and also closes them when they are already shown,
  // so the button always offers a way back.
  const openSettings = () => {
    if (current === SETTINGS_KEY) {
      selectTool(returnKey);
      return;
    }
    setReturnKey(current);
    selectTool(SETTINGS_KEY);
  };

  const onPrimary = (key: string) => {
    if (key === "more") {
      if (trayOpen) {
        setTrayOpen(false);
        return;
      }
      if (!MORE_KEYS.includes(current)) selectTool(lastMore);
      else setTrayOpen(true);
      return;
    }
    selectTool(key);
  };

  useEffect(() => {
    scrollRef.current?.scrollTo({ top: 0 });
  }, [current]);

  const isMoreTool = MORE_KEYS.includes(current);
  const indicator = reduce ? { duration: 0 } : motionTokens.spring.morph;

  return (
    <ToastProvider>
      <div className="app-shell">
        <header className="app-header">
          <div className="brand">
            <img className="brand-icon" src="/icon.png" alt="" aria-hidden="true" />
            <span className="brand-name">哪吒</span>
          </div>
          <div className="header-actions">
            <Button
              variant="ghost"
              size="sm"
              aria-label="应用日志"
              aria-pressed={logsOpen}
              className="header-button"
              data-active={logsOpen ? "" : undefined}
              onClick={() => setLogsOpen(true)}
            >
              <ScrollText size={18} strokeWidth={1.75} />
            </Button>
            <Button
              variant="ghost"
              size="sm"
              aria-label="设置"
              aria-pressed={current === SETTINGS_KEY}
              className="header-button settings-trigger"
              data-active={current === SETTINGS_KEY ? "" : undefined}
              onClick={openSettings}
            >
              <SettingsIcon size={18} strokeWidth={1.75} />
            </Button>
          </div>
        </header>

        <div className="app-scroll" ref={scrollRef}>
          {ALL_TOOLS.map((tool) =>
            mounted.includes(tool.key) ? (
              <div key={tool.key} className="app-page" hidden={current !== tool.key}>
                <div className="page-frame">
                  <tool.Component active={current === tool.key} />
                </div>
              </div>
            ) : null,
          )}
          {mounted.includes(SETTINGS_KEY) ? (
            <div className="app-page" hidden={current !== SETTINGS_KEY}>
              <div className="page-frame">
                <SettingsPage
                  active={current === SETTINGS_KEY}
                  themeMode={mode}
                  onThemeModeChange={setMode}
                  onClose={() => selectTool(returnKey)}
                />
              </div>
            </div>
          ) : null}
        </div>

        <div className="dock-stack">
          <AnimatePresence initial={false}>
            {trayOpen ? (
              <motion.nav
                key="tray"
                className="dock-tray"
                aria-label="更多工具"
                initial={reduce ? { opacity: 0 } : { opacity: 0, y: 10, scale: 0.96 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                exit={reduce ? { opacity: 0 } : { opacity: 0, y: 8, scale: 0.97 }}
                transition={reduce ? { duration: 0 } : motionTokens.spring.smooth}
              >
                <LayoutGroup id="tray">
                  {MORE_TOOLS.map((tool) => {
                    const active = current === tool.key;
                    return (
                      <button
                        key={tool.key}
                        type="button"
                        className="tray-tab"
                        data-active={active ? "" : undefined}
                        aria-current={active ? "page" : undefined}
                        onClick={() => selectTool(tool.key)}
                      >
                        {active ? (
                          <motion.span
                            className="dock-indicator"
                            layoutId="tray-indicator"
                            transition={indicator}
                            aria-hidden="true"
                          />
                        ) : null}
                        <span className="tray-tab-icon">{tool.icon}</span>
                        <span className="tray-tab-label">{tool.label}</span>
                      </button>
                    );
                  })}
                </LayoutGroup>
              </motion.nav>
            ) : null}
          </AnimatePresence>

          <nav className="dock" aria-label="主导航">
            <LayoutGroup id="dock">
              {MAIN_TOOLS.map((tool) => {
                const active = current === tool.key;
                return (
                  <button
                    key={tool.key}
                    type="button"
                    className="dock-tab"
                    data-active={active ? "" : undefined}
                    aria-current={active ? "page" : undefined}
                    onClick={() => onPrimary(tool.key)}
                  >
                    {active ? (
                      <motion.span
                        className="dock-indicator"
                        layoutId="dock-indicator"
                        transition={indicator}
                        aria-hidden="true"
                      />
                    ) : null}
                    <span className="dock-tab-icon">{tool.icon}</span>
                    <span className="dock-tab-label">{tool.label}</span>
                  </button>
                );
              })}
              <button
                type="button"
                className="dock-tab"
                data-active={isMoreTool ? "" : undefined}
                aria-current={isMoreTool ? "page" : undefined}
                aria-expanded={trayOpen}
                onClick={() => onPrimary("more")}
              >
                {isMoreTool ? (
                  <motion.span
                    className="dock-indicator"
                    layoutId="dock-indicator"
                    transition={indicator}
                    aria-hidden="true"
                  />
                ) : null}
                <span className="dock-tab-icon">
                  <Ellipsis size={21} strokeWidth={1.75} />
                </span>
                <span className="dock-tab-label">更多</span>
              </button>
            </LayoutGroup>
          </nav>
        </div>
      </div>
      <LogViewer open={logsOpen} onOpenChange={setLogsOpen} />
    </ToastProvider>
  );
}

export default App;
