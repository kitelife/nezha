import { useState, type ClipboardEvent } from "react";
import { Code, Copy, Eraser } from "lucide-react";

import { Desktop } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { PageHeader } from "../components/ui";
import { Button } from "../components/arc/button/button";
import { Textarea } from "../components/arc/textarea/textarea";

function isWhitespace(ch: string): boolean {
  return ch === " " || ch === "\n" || ch === "\r" || ch === "\t";
}

function nextNonWhitespace(text: string, from: number): string {
  for (let i = from; i < text.length; i++) {
    if (!isWhitespace(text[i])) return text[i];
  }
  return "";
}

function lastNonWhitespace(text: string): string {
  for (let i = text.length - 1; i >= 0; i--) {
    if (!isWhitespace(text[i])) return text[i];
  }
  return "";
}

function formatJson(raw: string): string {
  const input = raw.replace(/^\uFEFF/, "");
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
      case "[": {
        const close = ch === "{" ? "}" : "]";
        result += ch;
        level++;
        if (nextNonWhitespace(input, i + 1) !== close) {
          result += "\n" + indent.repeat(level);
        }
        break;
      }
      case "}":
      case "]": {
        const open = ch === "}" ? "{" : "[";
        level--;
        if (lastNonWhitespace(result) !== open) {
          result += "\n" + indent.repeat(level);
        }
        result += ch;
        break;
      }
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
  const escaped = json.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

  return escaped.replace(
    /("(?:\\.|[^"\\])*"\s*:)|("(?:\\.|[^"\\])*")|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)|(\btrue\b|\bfalse\b|\bnull\b)/g,
    (match, key, str, num, literal) => {
      if (key) return `<span class="json-key">${key}</span>`;
      if (str) return `<span class="json-string">${str}</span>`;
      if (num) return `<span class="json-number">${num}</span>`;
      if (literal) return `<span class="json-literal">${literal}</span>`;
      return match;
    },
  );
}

function JsonFormatter() {
  const toast = useToast();
  const [input, setInput] = useState("");
  const [output, setOutput] = useState("");

  const onFormat = () => {
    if (!input.trim()) {
      toast.show("warning", "请输入 JSON 字符串");
      return;
    }
    try {
      setOutput(formatJson(input));
    } catch (e) {
      toast.show("error", `JSON 解析失败：${errorMessage(e)}`);
    }
  };

  const onCopy = async () => {
    if (!output) return;
    try {
      await Desktop.copyText(output);
      toast.show("success", "已复制到剪贴板");
    } catch (e) {
      toast.show("error", `复制失败：${errorMessage(e)}`);
    }
  };

  const onClear = () => {
    setInput("");
    setOutput("");
  };

  const onPaste = (event: ClipboardEvent<HTMLTextAreaElement>) => {
    const pasted = event.clipboardData.getData("text");
    if (!pasted) return;
    const el = event.currentTarget;
    const start = el.selectionStart ?? input.length;
    const end = el.selectionEnd ?? input.length;
    const next = input.slice(0, start) + pasted + input.slice(end);
    try {
      const formatted = formatJson(next);
      event.preventDefault();
      setInput(next);
      setOutput(formatted);
    } catch {
      setOutput("");
    }
  };

  return (
    <div className="page">
      <PageHeader title="JSON 格式化" hint="校验并美化 JSON，支持复制与清空。">
        <Button onClick={onFormat}>
          <Code size={16} />
          格式化
        </Button>
      </PageHeader>

      <div className="json-grid">
        <section className="json-pane">
          <div className="json-pane-head">
            <h2>输入</h2>
          </div>
          <div className="json-input-wrap">
            <Textarea
              className="mono"
              label="JSON 输入"
              value={input}
              onChange={(event) => {
                const value = event.currentTarget.value;
                setInput(value);
                if (!value.trim()) setOutput("");
              }}
              onPaste={onPaste}
              placeholder='输入 JSON 字符串，例如：{"name":"foo","value":3.14} 或 [{"id":1},{"id":2}]'
              spellCheck={false}
            />
          </div>
        </section>

        <section className="json-pane">
          <div className="json-pane-head">
            <h2>结果</h2>
            <div className="json-pane-actions">
              <Button variant="secondary" size="sm" onClick={onClear} disabled={!input && !output}>
                <Eraser size={15} />
                清空
              </Button>
              <Button variant="secondary" size="sm" onClick={onCopy} disabled={!output}>
                <Copy size={15} />
                复制
              </Button>
            </div>
          </div>
          {output ? (
            <pre className="json-output mono" dangerouslySetInnerHTML={{ __html: highlightJson(output) }} />
          ) : (
            <div className="json-empty">格式化后的 JSON 将显示在这里</div>
          )}
        </section>
      </div>
    </div>
  );
}

export default JsonFormatter;
