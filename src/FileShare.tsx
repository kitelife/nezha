import { useState, useEffect } from "react";
import { invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import { open } from "@tauri-apps/plugin-dialog";
import QRCode from "qrcode";
import { Button, Table, Modal, Spin, message } from "antd";
import { DeleteOutlined, QrcodeOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";

interface UploadedFile {
  id: number;
  name: string;
  size: number;
  url: string;
  upload_time: string;
}

function formatFileSize(bytes: number): string {
  if (bytes < 1024) return bytes + " B";
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + " KB";
  if (bytes < 1024 * 1024 * 1024)
    return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  return (bytes / (1024 * 1024 * 1024)).toFixed(1) + " GB";
}

function FileShare() {
  const [files, setFiles] = useState<UploadedFile[]>([]);
  const [loading, setLoading] = useState(false);
  const [currentUrl, setCurrentUrl] = useState("");
  const [currentName, setCurrentName] = useState("");
  const [currentSize, setCurrentSize] = useState(0);
  const [previewQr, setPreviewQr] = useState("");
  const [previewVisible, setPreviewVisible] = useState(false);
  const [messageApi, contextHolder] = message.useMessage();

  useEffect(() => {
    loadFiles();
    const unlisten = listen<{ paths: string[] }>("tauri://drag-drop", (e) => {
      const paths = e.payload.paths;
      if (paths.length > 0) {
        handleUpload(paths[0]);
      }
    });
    return () => {
      unlisten.then((fn) => fn());
    };
  }, []);

  const loadFiles = async () => {
    try {
      const result = await invoke<UploadedFile[]>("list_uploaded_files");
      setFiles(result);
    } catch (e) {
      messageApi.open({ type: "error", content: `加载列表失败: ${e}` });
    }
  };

  const handleUpload = async (filePath: string) => {
    setLoading(true);
    setCurrentUrl("");
    try {
      const file = await invoke<UploadedFile>("upload_file_to_cos", {
        filePath,
      });
      setCurrentName(file.name);
      setCurrentSize(file.size);
      setCurrentUrl(file.url);
      setFiles((prev) => [file, ...prev]);
      messageApi.open({ type: "success", content: "上传成功" });
    } catch (e) {
      messageApi.open({ type: "error", content: `上传失败: ${e}` });
    } finally {
      setLoading(false);
    }
  };

  const onSelectFile = async () => {
    const selected = await open({ multiple: false, directory: false });
    if (selected) {
      handleUpload(selected);
    }
  };

  const onDelete = async (fileId: number) => {
    try {
      await invoke("delete_uploaded_file", { fileId });
      setFiles((prev) => prev.filter((f) => f.id !== fileId));
      messageApi.open({ type: "success", content: "已删除" });
    } catch (e) {
      messageApi.open({ type: "error", content: `删除失败: ${e}` });
    }
  };

  const showQrPreview = async (url: string) => {
    const qrDataUrl = await QRCode.toDataURL(url, {
      width: 300,
      margin: 2,
    });
    setPreviewQr(qrDataUrl);
    setPreviewVisible(true);
  };

  const columns: ColumnsType<UploadedFile> = [
    {
      title: "文件名",
      dataIndex: "name",
      ellipsis: true,
    },
    {
      title: "大小",
      dataIndex: "size",
      width: 100,
      render: (size: number) => formatFileSize(size),
    },
    {
      title: "上传时间",
      dataIndex: "upload_time",
      width: 180,
      render: (t: string) => new Date(t).toLocaleString(),
    },
    {
      title: "二维码",
      width: 80,
      render: (_: unknown, record: UploadedFile) => (
        <QrThumb url={record.url} onPreview={showQrPreview} />
      ),
    },
    {
      title: "操作",
      width: 60,
      render: (_: unknown, record: UploadedFile) => (
        <Button
          type="text"
          danger
          icon={<DeleteOutlined />}
          onClick={() => onDelete(record.id)}
        />
      ),
    },
  ];

  return (
    <>
      {contextHolder}
      <div style={{ display: "flex", gap: 16 }}>
        <div
          style={{
            flex: 1,
            border: "2px dashed #d9d9d9",
            borderRadius: 8,
            padding: 32,
            textAlign: "center",
            cursor: "pointer",
            minHeight: 160,
            display: "flex",
            flexDirection: "column",
            justifyContent: "center",
          }}
          onClick={onSelectFile}
        >
          <Spin spinning={loading}>
            <p style={{ fontSize: 40, color: "#d9d9d9", margin: 0 }}>+</p>
            <p style={{ color: "#999", margin: "8px 0 0" }}>
              拖拽文件到此处或点击选择
            </p>
          </Spin>
        </div>
        <div style={{ flex: 1, textAlign: "center" }}>
          {currentUrl ? (
            <QrDisplay
              url={currentUrl}
              name={currentName}
              size={currentSize}
            />
          ) : (
            <div
              style={{
                border: "1px solid #d9d9d9",
                borderRadius: 8,
                padding: 24,
                color: "#999",
                minHeight: 160,
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
              }}
            >
              上传文件后显示二维码
            </div>
          )}
        </div>
      </div>
      <Table
        style={{ marginTop: 16 }}
        dataSource={files}
        columns={columns}
        rowKey="id"
        size="small"
        pagination={false}
      />
      <Modal
        open={previewVisible}
        onCancel={() => setPreviewVisible(false)}
        footer={null}
        width={340}
      >
        {previewQr && (
          <img
            alt="QR"
            src={previewQr}
            style={{ width: "100%", display: "block" }}
          />
        )}
      </Modal>
    </>
  );
}

function QrDisplay(props: {
  url: string;
  name: string;
  size: number;
}) {
  const [qrDataUrl, setQrDataUrl] = useState("");

  useEffect(() => {
    QRCode.toDataURL(props.url, { width: 200, margin: 2 }).then(setQrDataUrl);
  }, [props.url]);

  return (
    <div
      style={{
        border: "1px solid #d9d9d9",
        borderRadius: 8,
        padding: 16,
      }}
    >
      {qrDataUrl && (
        <img
          alt="QR"
          src={qrDataUrl}
          style={{ width: 160, height: 160, margin: "0 auto", display: "block" }}
        />
      )}
      <p
        style={{
          marginTop: 8,
          marginBottom: 0,
          fontSize: 12,
          color: "#666",
          wordBreak: "break-all",
        }}
      >
        {props.name} ({formatFileSize(props.size)})
      </p>
    </div>
  );
}

function QrThumb(props: {
  url: string;
  onPreview: (url: string) => void;
}) {
  const [qrDataUrl, setQrDataUrl] = useState("");

  useEffect(() => {
    QRCode.toDataURL(props.url, { width: 60, margin: 1 }).then(setQrDataUrl);
  }, [props.url]);

  return qrDataUrl ? (
    <img
      alt="QR"
      src={qrDataUrl}
      style={{ width: 40, height: 40, cursor: "pointer" }}
      onClick={() => props.onPreview(props.url)}
    />
  ) : (
    <QrcodeOutlined style={{ color: "#999" }} />
  );
}

export default FileShare;
