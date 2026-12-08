import { useState } from "react";
import { Button, Glass } from "glisse";

import { Desktop } from "../mygo";
import { errorMessage } from "../lib/errors";
import { useToast } from "../components/Toast";
import { GlassTextarea, ToolHeader } from "../components/ui";
import { CodeIcon, CopyIcon } from "../components/icons";

function formatJson(input: string): string {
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

  return (
    <div className="tool">
      <ToolHeader title="JSON 格式化" hint="校验并美化 JSON，支持复制格式化结果。">
        <Button variant="filled" icon={<CodeIcon />} onClick={onFormat}>
          格式化
        </Button>
      </ToolHeader>

      <div className="split">
        <section className="pane">
          <div className="pane-head">
            <h2>输入</h2>
          </div>
          <GlassTextarea
            value={input}
            onValueChange={setInput}
            placeholder='输入 JSON 字符串，例如：{"name":"foo","value":3.14}'
            aria-label="JSON 输入"
            rows={14}
            mono
          />
        </section>

        <section className="pane">
          <div className="pane-head">
            <h2>结果</h2>
            <Button size="sm" icon={<CopyIcon />} onClick={onCopy} disabled={!output}>
              复制
            </Button>
          </div>
          <Glass className="json-pane">
            {output ? (
              <pre className="json-output mono" dangerouslySetInnerHTML={{ __html: highlightJson(output) }} />
            ) : (
              <span className="json-empty">格式化后的 JSON 将显示在这里</span>
            )}
          </Glass>
        </section>
      </div>
    </div>
  );
}

export default JsonFormatter;
