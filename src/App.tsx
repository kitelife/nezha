import { useCallback, useEffect, useRef, useState, type ComponentType, type ReactElement } from "react";
import {
  Glass,
  ScrollArea,
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
} from "glisse";

import Classics from "./pages/Classics";
import VideoFix from "./pages/VideoFix";
import QrCodeGenerator from "./pages/QrCodeGenerator";
import FileShare from "./pages/FileShare";
import JsonFormatter from "./pages/JsonFormatter";
import ZipEncrypt from "./pages/ZipEncrypt";
import SecretHash from "./pages/SecretHash";
import SettingsPage, { type ThemeMode } from "./pages/Settings";
import { ToastProvider } from "./components/Toast";
import {
  BookIcon,
  CodeIcon,
  KeyIcon,
  QrIcon,
  SettingsIcon,
  ShareIcon,
  SparkIcon,
  VideoIcon,
  ZipIcon,
} from "./components/icons";
import "./App.css";

interface Tool {
  key: string;
  label: string;
  icon: ReactElement;
  Component: ComponentType<{ active?: boolean }>;
}

const TOOLS: Tool[] = [
  { key: "classics", label: "古文赏析", icon: <BookIcon />, Component: Classics },
  { key: "video", label: "视频修复", icon: <VideoIcon />, Component: VideoFix },
  { key: "share", label: "文件分享", icon: <ShareIcon />, Component: FileShare },
  { key: "zip", label: "压缩加密", icon: <ZipIcon />, Component: ZipEncrypt },
  { key: "key", label: "应用密钥", icon: <KeyIcon />, Component: SecretHash },
  { key: "qr", label: "二维码生成", icon: <QrIcon />, Component: QrCodeGenerator },
  { key: "json", label: "JSON 格式化", icon: <CodeIcon />, Component: JsonFormatter },
];

function useTheme() {
  const [mode, setModeState] = useState<ThemeMode>(() => {
    try {
      const saved = localStorage.getItem("nezha-theme");
      return saved === "light" || saved === "dark" ? saved : "system";
    } catch {
      return "system";
    }
  });
  useEffect(() => {
    if (mode === "system") {
      delete document.documentElement.dataset.theme;
    } else {
      document.documentElement.dataset.theme = mode;
    }
  }, [mode]);

  const setMode = (next: ThemeMode) => {
    try {
      if (next === "system") {
        localStorage.removeItem("nezha-theme");
      } else {
        localStorage.setItem("nezha-theme", next);
      }
    } catch {
      // Private browsing: the choice lasts for this session.
    }
    setModeState(next);
  };

  return { mode, setMode };
}

function Backdrop() {
  return (
    <div className="wallpaper" data-glisse-backdrop="" aria-hidden="true">
      <span className="blob blob-1" />
      <span className="blob blob-2" />
      <span className="blob blob-3" />
      <span className="blob blob-4" />
      <span className="wallpaper-veil" />
    </div>
  );
}

const SETTINGS_KEY = "settings";

function App() {
  const [current, setCurrent] = useState(TOOLS[0].key);
  const [mounted, setMounted] = useState<string[]>(() => [TOOLS[0].key]);
  const { mode, setMode } = useTheme();
  const scrollRef = useRef<HTMLDivElement>(null);

  const selectTool = useCallback((key: string) => {
    setMounted((prev) => (prev.includes(key) ? prev : [...prev, key]));
    setCurrent(key);
  }, []);

  useEffect(() => {
    scrollRef.current?.scrollTo({ top: 0 });
  }, [current]);

  return (
    <ToastProvider>
      <Backdrop />
      <div className="app-shell">
        <div className="titlebar" aria-hidden="true" />
        <SidebarProvider className="app" breakpoint={860}>
          <Sidebar aria-label="小能手工具" value={current} onValueChange={selectTool} collapsible="offcanvas">
            <SidebarHeader>
              <div className="brand-row">
                <div className="brand">
                  <span className="brand-mark">
                    <SparkIcon />
                  </span>
                  <span className="brand-name">小能手</span>
                </div>
                <SidebarTrigger />
              </div>
            </SidebarHeader>
            <ScrollArea bar={64}>
              <SidebarContent>
                <SidebarGroup>
                  <SidebarGroupContent>
                    <SidebarMenu>
                      {TOOLS.map((item) => (
                        <SidebarMenuItem key={item.key}>
                          <SidebarMenuButton value={item.key} tooltip={item.label}>
                            {item.icon}
                            <span>{item.label}</span>
                          </SidebarMenuButton>
                        </SidebarMenuItem>
                      ))}
                    </SidebarMenu>
                  </SidebarGroupContent>
                </SidebarGroup>
              </SidebarContent>
            </ScrollArea>
            <SidebarFooter>
              <SidebarMenu>
                <SidebarMenuItem>
                  <SidebarMenuButton value={SETTINGS_KEY} tooltip="设置">
                    <SettingsIcon />
                    <span>设置</span>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              </SidebarMenu>
            </SidebarFooter>
          </Sidebar>

          <SidebarInset className="inset">
            <ScrollArea className="app-scroll" ref={scrollRef}>
              {TOOLS.map((item) =>
                mounted.includes(item.key) ? (
                  <div key={item.key} className="app-page" hidden={current !== item.key}>
                    <Glass className="panel">
                      <item.Component active={current === item.key} />
                    </Glass>
                  </div>
                ) : null,
              )}
              {mounted.includes(SETTINGS_KEY) ? (
                <div className="app-page" hidden={current !== SETTINGS_KEY}>
                  <Glass className="panel settings-panel">
                    <SettingsPage themeMode={mode} onThemeModeChange={setMode} />
                  </Glass>
                </div>
              ) : null}
            </ScrollArea>
          </SidebarInset>
        </SidebarProvider>
      </div>
    </ToastProvider>
  );
}

export default App;
