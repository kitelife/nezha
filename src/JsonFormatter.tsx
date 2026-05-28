import { useState } from "react";
import { Input, Button, message } from "antd";
import { CopyOutlined } from "@ant-design/icons";
import { writeText } from "@tauri-apps/plugin-clipboard-manager";

const { TextArea } = Input;

const monoFont = '"Anthropic Mono", "Google Sans Flex", monospace';

function formatJson(input: string): string {
  // Validate only; formatting stays at string level to preserve number literals
  JSON.parse(input);

  const indent = "  ";
  let result = "";
  let level = 0;
  let inString = false;
  let escape = false;

  for (let i = 0; i < input.length; i++) {
    const ch = input[i];

    if (escape) {
      result += ch;
      escape = false;
      continue;
    }

    if (ch === "\\" && inString) {
      result += ch;
      escape = true;
      continue;
    }

    if (ch === '"') {
      result += ch;
      inString = !inString;
      continue;
    }

    if (inString) {
      result += ch;
      continue;
    }

    switch (ch) {
      case "{":
      case "[":
        result += ch;
        level++;
        result += "\n" + indent.repeat(level);
        break;
      case "}":
      case "]":
        level--;
        result += "\n" + indent.repeat(level) + ch;
        break;
      case ",":
        result += ch + "\n" + indent.repeat(level);
        break;
      case ":":
        result += ": ";
        break;
      case " ":
      case "\n":
      case "\r":
      case "\t":
        break;
      default:
        result += ch;
        break;
    }
  }

  return result;
}

function highlightJson(json: string): string {
  const escaped = json
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");

  return escaped.replace(
    /("(?:\\.|[^"\\])*"\s*:)|("(?:\\.|[^"\\])*")|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)|(\btrue\b|\bfalse\b|\bnull\b)/g,
    (match, key, str, num, literal) => {
      if (key) return `<span class="json-key">${key}</span>`;
      if (str) return `<span class="json-string">${str}</span>`;
      if (num) return `<span class="json-number">${num}</span>`;
      if (literal) return `<span class="json-literal">${literal}</span>`;
      return match;
    }
  );
}

function JsonFormatter() {
  const [input, setInput] = useState("");
  const [output, setOutput] = useState("");
  const [messageApi, contextHolder] = message.useMessage();

  const onFormat = () => {
    if (!input.trim()) {
      messageApi.open({ type: "warning", content: "请输入 JSON 字符串" });
      return;
    }
    try {
      const formatted = formatJson(input);
      setOutput(formatted);
    } catch (e) {
      messageApi.open({ type: "error", content: `JSON 解析失败: ${e}` });
    }
  };

  const onCopy = async () => {
    if (!output) return;
    try {
      await writeText(output);
      messageApi.open({ type: "success", content: "已复制到剪贴板" });
    } catch (e) {
      console.error("复制失败:", e);
      messageApi.open({ type: "error", content: "复制失败" });
    }
  };

  return (
    <>
      {contextHolder}
      <div style={{ display: "flex", gap: 16, height: "100%" }}>
        <div style={{ flex: 1, display: "grid", gridTemplateRows: "auto 1fr" }}>
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 8 }}>
            <h3 style={{ margin: 0 }}>输入</h3>
            <Button type="primary" onClick={onFormat}>
              格式化
            </Button>
          </div>
          <TextArea
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder='输入 JSON 字符串，例如：{"name":"foo","value":3.14}'
            style={{
              fontFamily: monoFont,
              resize: "none",
              height: "100%",
            }}
          />
        </div>
        <div style={{ flex: 1, display: "grid", gridTemplateRows: "auto 1fr" }}>
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 8 }}>
            <h3 style={{ margin: 0 }}>结果</h3>
            <Button icon={<CopyOutlined />} onClick={onCopy} disabled={!output}>
              复制
            </Button>
          </div>
          {output ? (
            <pre
              className="json-output"
              style={{
                margin: 0,
                padding: 12,
                border: "1px solid #d9d9d9",
                borderRadius: 6,
                overflow: "auto",
                fontFamily: monoFont,
                fontSize: 14,
                lineHeight: 1.6,
                background: "#fafafa",
                whiteSpace: "pre",
              }}
              dangerouslySetInnerHTML={{ __html: highlightJson(output) }}
            />
          ) : (
            <div
              style={{
                padding: 12,
                border: "1px solid #d9d9d9",
                borderRadius: 6,
                background: "#fafafa",
                color: "#999",
                fontFamily: monoFont,
              }}
            >
              格式化后的 JSON 将显示在这里
            </div>
          )}
        </div>
      </div>
    </>
  );
}

export default JsonFormatter;
