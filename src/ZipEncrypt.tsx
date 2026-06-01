import { useState, useEffect } from "react";
import { invoke } from "@tauri-apps/api/core";
import { getCurrentWindow } from "@tauri-apps/api/window";
import { open } from "@tauri-apps/plugin-dialog";
import { Button, Checkbox, Input, Result, Spin, message } from "antd";
import { InboxOutlined } from "@ant-design/icons";

function ZipEncrypt() {
  const [messageApi, contextHolder] = message.useMessage();
  const [use7z, setUse7z] = useState(false);
  const [sourcePath, setSourcePath] = useState("");
  const [archiveName, setArchiveName] = useState("");
  const [outputDir, setOutputDir] = useState("");
  const [encrypt, setEncrypt] = useState(false);
  const [password, setPassword] = useState("");
  const [compressing, setCompressing] = useState(false);
  const [isDragging, setIsDragging] = useState(false);
  const [resultHidden, setResultHidden] = useState(true);
  const [resultStatus, setResultStatus] = useState(false);

  const ext = use7z ? ".7z" : ".zip";

  useEffect(() => {
    invoke<boolean>("detect_7z")
      .then(setUse7z)
      .catch(() => setUse7z(false));

    const setup = async () => {
      const win = getCurrentWindow();
      const unlisten = await win.onDragDropEvent((event) => {
        if (event.payload.type === "over") {
          setIsDragging(true);
        } else if (event.payload.type === "drop") {
          setIsDragging(false);
          const paths = event.payload.paths;
          if (paths && paths.length > 0) {
            pickSource(paths[0]);
          }
        } else {
          setIsDragging(false);
        }
      });
      return unlisten;
    };

    const p = setup();
    return () => {
      p.then((fn) => fn());
    };
  }, []);

  const pickSource = (path: string) => {
    setSourcePath(path);
    setResultHidden(true);
    const trimmed = path.replace(/[/\\]$/, "");
    const sep = path.includes("\\") ? "\\" : "/";
    const last = trimmed.split(/[/\\]/).pop() || "archive";
    const name = last.includes(".") ? last.substring(0, last.lastIndexOf(".")) : last;
    setArchiveName(name);
    setOutputDir(trimmed.substring(0, trimmed.lastIndexOf(sep)));
  };

  const selectFile = async () => {
    const selected = await open({ multiple: false });
    if (selected) {
      pickSource(selected as string);
    }
  };

  const selectOutputDir = async () => {
    const selected = await open({ directory: true, multiple: false });
    if (selected) {
      setOutputDir(selected as string);
    }
  };

  const onCompress = async () => {
    if (!sourcePath) {
      messageApi.warning("请先选择要压缩的文件或文件夹");
      return;
    }
    if (encrypt && !password) {
      messageApi.warning("请输入加密密码");
      return;
    }
    setCompressing(true);
    setResultHidden(true);
    await new Promise((r) => setTimeout(r, 50));
    try {
      await invoke("compress_folder", {
        source: sourcePath,
        output: `${outputDir}/${archiveName}${ext}`,
        password: encrypt ? password : "",
        use7z: use7z,
      });
      setResultStatus(true);
      setResultHidden(false);
      messageApi.success("压缩完成");
      await invoke("open_folder", { path: outputDir });
    } catch (e) {
      setResultStatus(false);
      setResultHidden(false);
      messageApi.error(`压缩失败: ${e}`);
    }
    setCompressing(false);
  };

  return (
    <>
      {contextHolder}
      <main className="container" style={{ paddingTop: 0 }}>
        <Spin spinning={compressing} tip="压缩中，请稍候...">
          <div
            className={`drop-zone${isDragging ? " drop-zone-active" : ""}`}
            onClick={compressing ? undefined : selectFile}
            onDragOver={(e) => e.preventDefault()}
            style={{
              border: "2px dashed #d9d9d9",
              borderRadius: 8,
              padding: "96px 20px",
              textAlign: "center",
              cursor: compressing ? "default" : "pointer",
              background: isDragging ? "#e6f4ff" : "#fafafa",
              transition: "background 0.2s, border-color 0.2s",
              borderColor: isDragging ? "#1677ff" : "#d9d9d9",
              opacity: compressing ? 0.6 : 1,
            }}
          >
            <p style={{ fontSize: 36, marginBottom: 4, marginTop: 0, lineHeight: 1 }}>
              <InboxOutlined style={{ color: isDragging ? "#1677ff" : "#999" }} />
            </p>
            <p style={{ fontSize: 14, color: "#666", margin: 0 }}>
              {sourcePath
                ? `已选择: ${sourcePath}`
                : "拖拽文件或文件夹到此处，或点击选择文件"}
            </p>
          </div>

          <div style={{ marginTop: 35, display: "flex", alignItems: "center", gap: 24 }}>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <span style={{ whiteSpace: "nowrap" }}>压缩包名称：</span>
              <Input
                value={archiveName}
                onChange={(e) => setArchiveName(e.target.value)}
                disabled={compressing}
                style={{ width: 160 }}
              />
              <span>{ext}</span>
            </div>
            <div style={{ display: "flex", alignItems: "center", gap: 8, flex: 1 }}>
              <span style={{ whiteSpace: "nowrap" }}>存放位置：</span>
              <Input
                value={outputDir}
                onChange={(e) => setOutputDir(e.target.value)}
                disabled={compressing}
                style={{ flex: 1 }}
              />
              <Button onClick={selectOutputDir} disabled={compressing}>选择</Button>
            </div>
          </div>

          <div style={{ marginTop: 16, display: "flex", alignItems: "center", gap: 8 }}>
            <Checkbox checked={encrypt} onChange={(e) => setEncrypt(e.target.checked)} disabled={compressing}>
              加密压缩（需要密码）
            </Checkbox>
            <Input.Password
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="输入密码"
              disabled={!encrypt || compressing}
              style={{ width: 180, visibility: encrypt ? "visible" : "hidden" }}
            />
          </div>

          <Button
            type="primary"
            size="large"
            onClick={onCompress}
            loading={compressing}
            style={{ marginTop: 20, alignSelf: "center" }}
          >
            开始压缩
          </Button>

          {!resultHidden && (
            <Result
              status={resultStatus ? "success" : "error"}
              title={resultStatus ? "压缩成功" : "压缩失败"}
            />
          )}
        </Spin>
      </main>
    </>
  );
}

export default ZipEncrypt;
