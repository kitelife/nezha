import type { Work } from "../mygo";

/** ClassicsExportOptions selects the reading aids printed with the poem. The
 *  original text is always included. */
export interface ClassicsExportOptions {
  pinyin: boolean;
  notes: boolean;
  translation: boolean;
  appreciation: boolean;
}

export type ClassicsExportFormat = "png" | "pdf";

/**
 * The artwork is laid out in a fixed logical coordinate space and rendered at
 * an integer scale, so the PNG stays sharp when printed and the PDF pages map
 * cleanly onto millimetres.
 */
const CANVAS_WIDTH = 1080;
const CONTENT_PAD = 106;
const CONTENT_WIDTH = CANVAS_WIDTH - CONTENT_PAD * 2;
const CONTENT_LEFT = CONTENT_PAD;
const CONTENT_RIGHT = CONTENT_PAD + CONTENT_WIDTH;
const FRAME_INSET = 46;
const MIN_HEIGHT = 1480;

const INK = "#2c2620";
const INK_SOFT = "#4b443a";
const MUTED = "#8b7d6a";
const HAIRLINE = "rgba(120, 100, 72, 0.18)";
const CINNABAR = "#b03a2e";
const PAPER_TOP = "#fcf8f0";
const PAPER_BOTTOM = "#f2e9d9";

const SERIF = '"Songti SC", "Noto Serif SC", "Source Han Serif SC", "STSong", "SimSun", serif';
const SANS = '"PingFang SC", "Noto Sans SC", "Segoe UI", "Helvetica Neue", Arial, sans-serif';

const HAN_CHARACTER = /\p{Script=Han}/u;
const PUNCTUATION = /\p{P}+/gu;
// Closing punctuation should not be pushed to the start of a wrapped line.
const NO_LINE_START = "，。、；：！？）」』】》〉”’·…—,.!?;:)]}";
// Opening punctuation should not be left dangling at the end of a wrapped line.
const NO_LINE_END = "（「『【《〈“‘([{";

interface Slot {
  char: string;
  syllable: string;
  width: number;
}

// A layout closure receives the final scaled context and paints in logical
// coordinates. Layout runs twice: once to measure, then once to paint.
type Paint = (ctx: CanvasRenderingContext2D) => void;

interface Layout {
  paint: Paint[];
  y: number;
  measure: CanvasRenderingContext2D;
  /** Logical y positions where the artwork may be split without cutting a
   *  line of text. Used to keep multi-page PDFs tidy. */
  breaks: number[];
}

const serifFont = (size: number, weight = 400) => `${weight} ${size}px ${SERIF}`;
const sansFont = (size: number, weight = 400) => `${weight} ${size}px ${SANS}`;

function createMeasureContext(): CanvasRenderingContext2D {
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 8;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("当前环境不支持 Canvas");
  return ctx;
}

function isHan(char: string): boolean {
  return HAN_CHARACTER.test(char);
}

function pinyinSyllables(line: string): string[] {
  return line
    .replace(PUNCTUATION, " ")
    .trim()
    .split(/\s+/)
    .filter(Boolean);
}

function trackedWidth(ctx: CanvasRenderingContext2D, text: string, tracking: number): number {
  const chars = Array.from(text);
  let width = 0;
  for (const char of chars) width += ctx.measureText(char).width;
  return width + tracking * Math.max(0, chars.length - 1);
}

// wrapText breaks a line by measured width, applying the basic Chinese rules
// that keep closing punctuation off the next line and opening punctuation off
// the end of a line.
function wrapText(ctx: CanvasRenderingContext2D, text: string, maxWidth: number): string[] {
  const chars = Array.from(text);
  const lines: string[] = [];
  let line = "";
  for (const char of chars) {
    if (line === "" || ctx.measureText(line + char).width <= maxWidth) {
      line += char;
      continue;
    }
    if (NO_LINE_START.includes(char)) {
      // Let the punctuation hang slightly rather than start the next line.
      line += char;
      continue;
    }
    let carry = "";
    if (NO_LINE_END.includes(line[line.length - 1])) {
      carry = line[line.length - 1];
      line = line.slice(0, -1);
    }
    lines.push(line);
    line = carry + char;
  }
  if (line) lines.push(line);
  return lines;
}

function planTrackedCentered(
  layout: Layout,
  text: string,
  options: { font: string; tracking: number; color: string; baselineOffset: number },
) {
  const { font, tracking, color, baselineOffset } = options;
  layout.measure.font = font;
  const chars = Array.from(text);
  const widths = chars.map((char) => layout.measure.measureText(char).width);
  const total = widths.reduce((sum, width) => sum + width, 0) + tracking * Math.max(0, chars.length - 1);
  const startX = (CANVAS_WIDTH - total) / 2;
  const baseline = layout.y + baselineOffset;
  layout.paint.push((ctx) => {
    ctx.font = font;
    ctx.fillStyle = color;
    ctx.textAlign = "left";
    ctx.textBaseline = "alphabetic";
    let x = startX;
    chars.forEach((char, index) => {
      ctx.fillText(char, x, baseline);
      x += widths[index] + tracking;
    });
  });
}

function planCenteredLine(layout: Layout, text: string, font: string, color: string, baselineOffset: number) {
  layout.measure.font = font;
  const x = (CANVAS_WIDTH - layout.measure.measureText(text).width) / 2;
  const baseline = layout.y + baselineOffset;
  layout.paint.push((ctx) => {
    ctx.font = font;
    ctx.fillStyle = color;
    ctx.textAlign = "left";
    ctx.textBaseline = "alphabetic";
    ctx.fillText(text, x, baseline);
  });
}

function titleSize(title: string): number {
  const length = Array.from(title).length;
  if (length <= 5) return 68;
  if (length <= 9) return 60;
  if (length <= 15) return 52;
  return 44;
}

function planHeader(layout: Layout, work: Work) {
  const meta = [work.dynasty, work.author, work.genre].filter(Boolean).join("  ·  ");
  if (meta) {
    planTrackedCentered(layout, meta, {
      font: serifFont(21),
      tracking: 5,
      color: MUTED,
      baselineOffset: 20,
    });
    layout.y += 44;
  }

  const size = titleSize(work.title);
  const font = serifFont(size, 600);
  layout.measure.font = font;
  const titleLines = wrapText(layout.measure, work.title, CONTENT_WIDTH);
  const lineHeight = size * 1.34;
  titleLines.forEach((line) => {
    planTrackedCentered(layout, line, {
      font,
      tracking: size >= 52 ? 10 : 6,
      color: INK,
      baselineOffset: size * 0.94,
    });
    layout.y += lineHeight;
  });

  layout.y += 18;
  const centerY = layout.y + 10;
  layout.paint.push((ctx) => {
    ctx.strokeStyle = "rgba(176, 58, 46, 0.5)";
    ctx.lineWidth = 1.2;
    ctx.beginPath();
    ctx.moveTo(CANVAS_WIDTH / 2 - 150, centerY);
    ctx.lineTo(CANVAS_WIDTH / 2 - 26, centerY);
    ctx.moveTo(CANVAS_WIDTH / 2 + 26, centerY);
    ctx.lineTo(CANVAS_WIDTH / 2 + 150, centerY);
    ctx.stroke();

    ctx.fillStyle = CINNABAR;
    ctx.beginPath();
    ctx.moveTo(CANVAS_WIDTH / 2, centerY - 7);
    ctx.lineTo(CANVAS_WIDTH / 2 + 7, centerY);
    ctx.lineTo(CANVAS_WIDTH / 2, centerY + 7);
    ctx.lineTo(CANVAS_WIDTH / 2 - 7, centerY);
    ctx.closePath();
    ctx.fill();
  });
  layout.y += 36;
}

function planPoem(layout: Layout, work: Work, options: ClassicsExportOptions) {
  const charSize = 40;
  const charLine = 56;
  const lineGap = 24;
  const pinyinSize = 19;
  const pinyinLine = 28;
  const rowGap = 16;
  const charFont = serifFont(charSize);
  const rubyFont = sansFont(pinyinSize);

  const showPinyin = options.pinyin && work.pinyin.length > 0 && work.pinyin.length === work.content.length;

  work.content.forEach((line, index) => {
    const pinyin = showPinyin ? (work.pinyin[index] ?? "") : "";
    const chars = Array.from(line);
    const syllables = pinyinSyllables(pinyin);
    const hanCount = chars.filter(isHan).length;
    const aligned = showPinyin && syllables.length > 0 && syllables.length === hanCount;

    if (aligned) {
      let next = 0;
      const slots: Slot[] = chars.map((char) => {
        const han = isHan(char);
        const syllable = han ? (syllables[next++] ?? "") : "";
        layout.measure.font = charFont;
        const charWidth = layout.measure.measureText(char).width;
        layout.measure.font = rubyFont;
        const rubyWidth = syllable ? layout.measure.measureText(syllable).width : 0;
        layout.measure.font = charFont;
        return { char, syllable, width: Math.max(charWidth, rubyWidth) + (han ? 7 : 3) };
      });

      const rows: Slot[][] = [];
      let row: Slot[] = [];
      let rowWidth = 0;
      for (const slot of slots) {
        const overflows = rowWidth + slot.width > CONTENT_WIDTH && row.length > 0;
        if (overflows && !NO_LINE_START.includes(slot.char)) {
          rows.push(row);
          row = [];
          rowWidth = 0;
        }
        row.push(slot);
        rowWidth += slot.width;
      }
      if (row.length > 0) rows.push(row);

      rows.forEach((slotsInRow, rowIndex) => {
        const width = slotsInRow.reduce((sum, slot) => sum + slot.width, 0);
        const rowTop = layout.y;
        const pinyinBaseline = rowTop + pinyinSize * 1.05;
        const charBaseline = rowTop + pinyinLine + charSize * 0.92;
        layout.paint.push((ctx) => {
          ctx.textAlign = "center";
          ctx.textBaseline = "alphabetic";
          let x = (CANVAS_WIDTH - width) / 2;
          for (const slot of slotsInRow) {
            const centerX = x + slot.width / 2;
            if (slot.syllable) {
              ctx.font = rubyFont;
              ctx.fillStyle = MUTED;
              ctx.fillText(slot.syllable, centerX, pinyinBaseline);
            }
            ctx.font = charFont;
            ctx.fillStyle = INK;
            ctx.fillText(slot.char, centerX, charBaseline);
            x += slot.width;
          }
        });
        layout.y += pinyinLine + charLine;
        if (rowIndex < rows.length - 1) layout.y += rowGap;
      });
      layout.y += lineGap;
      layout.breaks.push(layout.y);
      return;
    }

    // Unaligned pinyin is centered above the text, matching the reading view.
    if (showPinyin && pinyin) {
      layout.measure.font = rubyFont;
      const pinyinRows = wrapText(layout.measure, pinyin, CONTENT_WIDTH);
      pinyinRows.forEach((row) => {
        planCenteredLine(layout, row, rubyFont, MUTED, pinyinSize * 1.05);
        layout.y += pinyinLine;
      });
      layout.y += rowGap;
    }

    layout.measure.font = charFont;
    const textRows = wrapText(layout.measure, line, CONTENT_WIDTH);
    textRows.forEach((row) => {
      planCenteredLine(layout, row, charFont, INK, charSize * 0.92);
      layout.y += charLine;
    });
    layout.y += lineGap;
    layout.breaks.push(layout.y);
  });
}

function planSectionHeading(layout: Layout, title: string) {
  // Prefer to move a whole section to the next page rather than orphan its
  // heading at the bottom of one.
  layout.breaks.push(layout.y);
  layout.y += 60;
  const size = 28;
  const font = serifFont(size, 600);
  const tracking = 5;
  layout.measure.font = font;
  const textWidth = trackedWidth(layout.measure, title, tracking);
  const baseline = layout.y + size * 0.86;
  const textX = CONTENT_LEFT + 20;
  layout.paint.push((ctx) => {
    ctx.fillStyle = CINNABAR;
    ctx.fillRect(CONTENT_LEFT, baseline - 22, 4, 22);

    ctx.font = font;
    ctx.fillStyle = INK;
    ctx.textAlign = "left";
    ctx.textBaseline = "alphabetic";
    let x = textX;
    for (const char of Array.from(title)) {
      ctx.fillText(char, x, baseline);
      x += ctx.measureText(char).width + tracking;
    }

    const lineStart = textX + textWidth + 24;
    if (CONTENT_RIGHT - lineStart > 40) {
      ctx.strokeStyle = HAIRLINE;
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(lineStart, baseline - 9);
      ctx.lineTo(CONTENT_RIGHT, baseline - 9);
      ctx.stroke();
    }
  });
  layout.y = baseline + 30;
}

function planNotes(layout: Layout, notes: string[]) {
  const size = 25;
  const lineHeight = 45;
  const font = serifFont(size);
  const textX = CONTENT_LEFT + 26;
  const maxWidth = CONTENT_WIDTH - 26;

  notes.forEach((note, index) => {
    layout.measure.font = font;
    const lines = wrapText(layout.measure, note, maxWidth);
    const bulletY = layout.y + size * 0.62;
    layout.paint.push((ctx) => {
      ctx.fillStyle = CINNABAR;
      ctx.beginPath();
      ctx.arc(CONTENT_LEFT + 6, bulletY, 3, 0, Math.PI * 2);
      ctx.fill();
    });
    lines.forEach((row, rowIndex) => {
      const baseline = layout.y + rowIndex * lineHeight + size * 0.98;
      layout.paint.push((ctx) => {
        ctx.font = font;
        ctx.fillStyle = INK_SOFT;
        ctx.textAlign = "left";
        ctx.textBaseline = "alphabetic";
        ctx.fillText(row, textX, baseline);
      });
    });
    layout.y += lines.length * lineHeight + (index < notes.length - 1 ? 10 : 0);
    layout.breaks.push(layout.y);
  });
}

function planProse(layout: Layout, paragraphs: string[]) {
  const size = 25;
  const lineHeight = 46;
  const paragraphGap = 22;
  const font = serifFont(size);

  paragraphs.forEach((paragraph, index) => {
    const text = paragraph.replace(/\s*\n\s*/g, "");
    if (!text) return;
    layout.measure.font = font;
    const lines = wrapText(layout.measure, text, CONTENT_WIDTH);
    lines.forEach((row, rowIndex) => {
      const baseline = layout.y + rowIndex * lineHeight + size * 0.98;
      layout.paint.push((ctx) => {
        ctx.font = font;
        ctx.fillStyle = INK_SOFT;
        ctx.textAlign = "left";
        ctx.textBaseline = "alphabetic";
        ctx.fillText(row, CONTENT_LEFT, baseline);
      });
    });
    layout.y += lines.length * lineHeight;
    if (index < paragraphs.length - 1) layout.y += paragraphGap;
    layout.breaks.push(layout.y);
  });
}

function roundedRect(ctx: CanvasRenderingContext2D, x: number, y: number, width: number, height: number, radius: number) {
  const r = Math.min(radius, width / 2, height / 2);
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + width, y, x + width, y + height, r);
  ctx.arcTo(x + width, y + height, x, y + height, r);
  ctx.arcTo(x, y + height, x, y, r);
  ctx.arcTo(x, y, x + width, y, r);
  ctx.closePath();
}

function planSeal(layout: Layout, x: number, y: number, size = 46) {
  layout.paint.push((ctx) => {
    ctx.save();
    ctx.translate(x + size / 2, y + size / 2);
    ctx.rotate((-3 * Math.PI) / 180);
    ctx.fillStyle = CINNABAR;
    roundedRect(ctx, -size / 2, -size / 2, size, size, 5);
    ctx.fill();
    ctx.fillStyle = "#f8efdf";
    ctx.font = serifFont(19, 600);
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.fillText("古", 0, -11);
    ctx.fillText("文", 0, 11);
    ctx.restore();
  });
}

function formatDate(date: Date): string {
  return `${date.getFullYear()} 年 ${date.getMonth() + 1} 月 ${date.getDate()} 日`;
}

function planFooter(layout: Layout, baseline: number) {
  layout.paint.push((ctx) => {
    ctx.strokeStyle = HAIRLINE;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(CANVAS_WIDTH / 2 - 110, baseline - 40);
    ctx.lineTo(CANVAS_WIDTH / 2 + 110, baseline - 40);
    ctx.stroke();
  });
  layout.y = baseline - 22;
  planTrackedCentered(layout, `小能手 · 古文赏析 · ${formatDate(new Date())}`, {
    font: serifFont(17),
    tracking: 3,
    color: MUTED,
    baselineOffset: 22,
  });
  planSeal(layout, CONTENT_RIGHT - 46, baseline - 34);
}

function paintPaper(ctx: CanvasRenderingContext2D, width: number, height: number) {
  const gradient = ctx.createLinearGradient(0, 0, 0, height);
  gradient.addColorStop(0, PAPER_TOP);
  gradient.addColorStop(1, PAPER_BOTTOM);
  ctx.fillStyle = gradient;
  ctx.fillRect(0, 0, width, height);

  const vignette = ctx.createRadialGradient(
    width / 2,
    height * 0.42,
    Math.min(width, height) * 0.16,
    width / 2,
    height * 0.42,
    Math.max(width, height) * 0.78,
  );
  vignette.addColorStop(0, "rgba(255, 255, 255, 0)");
  vignette.addColorStop(1, "rgba(122, 94, 55, 0.09)");
  ctx.fillStyle = vignette;
  ctx.fillRect(0, 0, width, height);

  // A very light paper grain keeps the flat fills from looking digital.
  const tile = document.createElement("canvas");
  tile.width = tile.height = 96;
  const tileCtx = tile.getContext("2d");
  if (tileCtx) {
    const image = tileCtx.createImageData(96, 96);
    for (let i = 0; i < image.data.length; i += 4) {
      image.data[i] = 96;
      image.data[i + 1] = 78;
      image.data[i + 2] = 48;
      image.data[i + 3] = Math.random() > 0.8 ? 11 : 0;
    }
    tileCtx.putImageData(image, 0, 0);
    const pattern = ctx.createPattern(tile, "repeat");
    if (pattern) {
      ctx.fillStyle = pattern;
      ctx.fillRect(0, 0, width, height);
    }
  }
}

function paintFrame(ctx: CanvasRenderingContext2D, height: number) {
  ctx.strokeStyle = "rgba(120, 97, 64, 0.3)";
  ctx.lineWidth = 1;
  ctx.strokeRect(FRAME_INSET, FRAME_INSET, CANVAS_WIDTH - FRAME_INSET * 2, height - FRAME_INSET * 2);

  const inner = FRAME_INSET + 9;
  ctx.strokeStyle = "rgba(120, 97, 64, 0.15)";
  ctx.lineWidth = 1;
  ctx.strokeRect(inner, inner, CANVAS_WIDTH - inner * 2, height - inner * 2);

  ctx.strokeStyle = "rgba(176, 58, 46, 0.38)";
  ctx.lineWidth = 2;
  const length = 18;
  const corners: [number, number, number, number][] = [
    [inner, inner, 1, 1],
    [CANVAS_WIDTH - inner, inner, -1, 1],
    [inner, height - inner, 1, -1],
    [CANVAS_WIDTH - inner, height - inner, -1, -1],
  ];
  for (const [x, y, sx, sy] of corners) {
    ctx.beginPath();
    ctx.moveTo(x + sx * length, y);
    ctx.lineTo(x, y);
    ctx.lineTo(x, y + sy * length);
    ctx.stroke();
  }
}

export interface ClassicsArtwork {
  canvas: HTMLCanvasElement;
  scale: number;
  /** Logical y positions where a PDF page may end without splitting a line. */
  pageBreaks: number[];
}

/**
 * renderClassicsArtwork lays out the poem and its chosen reading aids on a
 * fixed-width canvas and returns it at the given pixel scale. The artwork is
 * sized to its content, with a minimum height so short poems still look like
 * a composed page.
 */
export function renderClassicsArtwork(
  work: Work,
  options: ClassicsExportOptions,
  scale = 2,
  minHeight = MIN_HEIGHT,
): ClassicsArtwork {
  const layout: Layout = { paint: [], y: 124, measure: createMeasureContext(), breaks: [] };

  planHeader(layout, work);
  layout.breaks.push(layout.y);
  planPoem(layout, work, options);

  if (options.notes && work.notes.length > 0) {
    planSectionHeading(layout, "注释");
    planNotes(layout, work.notes);
  }
  if (options.translation && work.translation.length > 0) {
    planSectionHeading(layout, "译文");
    planProse(layout, work.translation);
  }
  if (options.appreciation && work.appreciation.trim()) {
    planSectionHeading(layout, "赏析");
    planProse(layout, work.appreciation.split(/\n{2,}/));
  }

  const footerBaseline = Math.max(layout.y + 76, minHeight - 96);
  planFooter(layout, footerBaseline);
  const height = Math.max(footerBaseline + 96, minHeight);

  const canvas = document.createElement("canvas");
  canvas.width = Math.round(CANVAS_WIDTH * scale);
  canvas.height = Math.round(height * scale);
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("当前环境不支持 Canvas");

  paintPaper(ctx, canvas.width, canvas.height);
  ctx.save();
  ctx.scale(scale, scale);
  paintFrame(ctx, height);
  for (const paint of layout.paint) paint(ctx);
  ctx.restore();

  return { canvas, scale, pageBreaks: layout.breaks };
}

const PDF_PAGE_WIDTH = 210;
const PDF_PAGE_HEIGHT = 297;
const PDF_MARGIN = 14;
const PDF_CONTENT_WIDTH = PDF_PAGE_WIDTH - PDF_MARGIN * 2;
const PDF_CONTENT_HEIGHT = PDF_PAGE_HEIGHT - PDF_MARGIN * 2;
const MM_PER_UNIT = PDF_CONTENT_WIDTH / CANVAS_WIDTH;
const UNITS_PER_PAGE = PDF_CONTENT_HEIGHT / MM_PER_UNIT;

// pickBreak chooses the largest safe break that still fits on the page. A
// break below 35% of the page would leave too much white space, and one near
// the end would strand the footer alone on a page, so both are ignored and
// the slice is cut at the page edge instead.
function pickBreak(breaks: number[], start: number, end: number, height: number): number {
  // The last page holds the footer, so use the remaining height in full.
  if (end >= height - 0.5) return end;
  let chosen = end;
  for (const point of breaks) {
    if (point <= start + UNITS_PER_PAGE * 0.35) continue;
    if (point >= end) break;
    if (height - point < 180) continue;
    chosen = point;
  }
  return chosen;
}

/**
 * canvasToPdfDataUrl slices the artwork across A4 pages at print resolution
 * and returns the PDF as a data URL. Pages end at safe breaks whenever one is
 * available, so no line of text is cut in half, and each page keeps a warm
 * margin so page breaks do not read as white seams.
 */
export async function canvasToPdfDataUrl(artwork: ClassicsArtwork, title: string): Promise<string> {
  // jsPDF is a sizeable dependency; load it only when a PDF is exported.
  const { jsPDF } = await import("jspdf");
  const { canvas, scale, pageBreaks } = artwork;
  const pdf = new jsPDF({ orientation: "portrait", unit: "mm", format: "a4", compress: true });
  pdf.setProperties({ title, creator: "小能手 · 古文赏析" });

  const heightInUnits = canvas.height / scale;
  let start = 0;
  let firstPage = true;
  while (start < heightInUnits - 0.5) {
    if (!firstPage) pdf.addPage();
    pdf.setFillColor(248, 242, 231);
    pdf.rect(0, 0, PDF_PAGE_WIDTH, PDF_PAGE_HEIGHT, "F");

    const end = pickBreak(pageBreaks, start, Math.min(start + UNITS_PER_PAGE, heightInUnits), heightInUnits);
    const startPx = Math.round(start * scale);
    const endPx = Math.round(end * scale);
    const sliceHeight = Math.max(1, endPx - startPx);
    const slice = document.createElement("canvas");
    slice.width = canvas.width;
    slice.height = sliceHeight;
    const ctx = slice.getContext("2d");
    if (!ctx) throw new Error("当前环境不支持 Canvas");
    ctx.drawImage(canvas, 0, startPx, canvas.width, sliceHeight, 0, 0, canvas.width, sliceHeight);

    pdf.addImage(
      slice.toDataURL("image/png"),
      "PNG",
      PDF_MARGIN,
      PDF_MARGIN,
      PDF_CONTENT_WIDTH,
      (end - start) * MM_PER_UNIT,
      undefined,
      "FAST",
    );

    start = end;
    firstPage = false;
  }

  return pdf.output("datauristring");
}

/** Which reading aids this work can export. */
export function classicsExportAvailability(work: Work): ClassicsExportOptions {
  return {
    pinyin: work.pinyin.length > 0 && work.pinyin.length === work.content.length,
    notes: work.notes.length > 0,
    translation: work.translation.length > 0,
    appreciation: work.appreciation.trim() !== "",
  };
}
