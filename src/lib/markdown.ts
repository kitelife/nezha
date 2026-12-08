declare global {
  interface Window {
    marked?: { parse(markdown: string): string };
  }
}

const ALLOWED_TAGS = new Set([
  "A",
  "P",
  "BR",
  "STRONG",
  "EM",
  "DEL",
  "CODE",
  "PRE",
  "BLOCKQUOTE",
  "UL",
  "OL",
  "LI",
  "H1",
  "H2",
  "H3",
  "H4",
  "H5",
  "H6",
  "HR",
  "TABLE",
  "THEAD",
  "TBODY",
  "TR",
  "TH",
  "TD",
]);

const DROPPED_TAGS = new Set([
  "SCRIPT",
  "STYLE",
  "IFRAME",
  "OBJECT",
  "EMBED",
  "LINK",
  "META",
  "SVG",
  "MATH",
  "FORM",
  "INPUT",
  "BUTTON",
  "TEXTAREA",
  "SELECT",
  "IMG",
  "VIDEO",
  "AUDIO",
  "CANVAS",
]);

function escapeHTML(text: string): string {
  return text
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function isSafeHref(value: string): boolean {
  return /^(https?:|mailto:|tel:|\/|#)/i.test(value.trim());
}

// sanitize keeps the tags and attributes the chat needs and drops everything
// that could execute or load remote content from a model reply.
function sanitize(html: string): string {
  const template = document.createElement("template");
  template.innerHTML = html;
  for (const element of Array.from(template.content.querySelectorAll("*"))) {
    if (DROPPED_TAGS.has(element.tagName)) {
      element.remove();
      continue;
    }
    if (!ALLOWED_TAGS.has(element.tagName)) {
      element.replaceWith(...Array.from(element.childNodes));
      continue;
    }
    for (const attr of Array.from(element.attributes)) {
      if (element.tagName === "A" && attr.name === "href" && isSafeHref(attr.value)) continue;
      element.removeAttribute(attr.name);
    }
  }
  return template.innerHTML;
}

// renderMarkdown turns a model reply into sanitized HTML. marked is loaded from
// public/marked.min.js; when it is missing the text is escaped and kept as-is.
export function renderMarkdown(source: string): string {
  const marked = window.marked;
  if (!marked) return escapeHTML(source).replace(/\n/g, "<br>");
  try {
    return sanitize(marked.parse(source));
  } catch {
    return escapeHTML(source);
  }
}
