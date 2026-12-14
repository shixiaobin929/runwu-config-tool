// 润物AI 配置工具 使用说明（Word 图文手册）
const fs = require('fs');
const path = require('path');
const sizeOf = f => { const b = fs.readFileSync(f); return { w: b.readUInt32BE(16), h: b.readUInt32BE(20) }; };
const {
  Document, Packer, Paragraph, TextRun, ImageRun, Table, TableRow, TableCell, WidthType, ShadingType,
  AlignmentType, BorderStyle, LevelFormat, HeadingLevel, Footer, Header, PageNumber, PageBreak, TabStopType,
} = require('docx');

const IMG = '/tmp/rec/doc/img/';
const GREEN = '189B4A', GREEN_D = '0F7A38', GREEN_T = 'EAF6EF', TX = '1F2937', TX2 = '5B6B62', AMBER = 'B45309', AMBER_T = 'FDF3E7', RED = 'DC2626';
const FONT = { ascii: 'Microsoft YaHei', hAnsi: 'Microsoft YaHei', eastAsia: 'Microsoft YaHei', cs: 'Microsoft YaHei' };
const CONTENT_W = 9638; // A4 宽 11906 - 左右各 1134

/* ---------- 文本 ---------- */
// 简易标记：**粗体**、「」内的按钮名自动绿色加粗
function runs(text, base = {}) {
  const out = [];
  const parts = text.split(/(\*\*[^*]+\*\*|「[^」]+」)/g).filter(Boolean);
  for (const p of parts) {
    if (p.startsWith('**')) out.push(new TextRun({ text: p.slice(2, -2), bold: true, font: FONT, ...base }));
    else if (p.startsWith('「')) out.push(new TextRun({ text: p, bold: true, color: GREEN_D, font: FONT, ...base }));
    else out.push(new TextRun({ text: p, font: FONT, ...base }));
  }
  return out;
}
const P = (text, o = {}) => new Paragraph({ children: runs(text, o.run), spacing: { after: 120, line: 360, ...(o.spacing || {}) }, alignment: o.align, keepNext: o.keepNext, indent: o.indent });
const bullet = (text, level = 0) => new Paragraph({ children: runs(text), numbering: { reference: 'dot', level }, spacing: { after: 80, line: 340 } });
const num = (text, ref) => new Paragraph({ children: runs(text), numbering: { reference: ref, level: 0 }, spacing: { after: 80, line: 340 } });
const H1 = text => new Paragraph({ heading: HeadingLevel.HEADING_1, children: [new TextRun({ text, font: FONT })] });
const H2 = text => new Paragraph({ heading: HeadingLevel.HEADING_2, children: [new TextRun({ text, font: FONT })] });
const H3 = text => new Paragraph({ heading: HeadingLevel.HEADING_3, children: [new TextRun({ text, font: FONT })] });
const pageBreak = () => new Paragraph({ children: [new PageBreak()] });

// 步骤标题：绿色序号块 + 标题
function stepTitle(n, title, sub) {
  return new Paragraph({
    keepNext: true, spacing: { before: 360, after: 160 },
    children: [
      new TextRun({ text: ` 第 ${n} 步 `, bold: true, color: 'FFFFFF', shading: { type: ShadingType.CLEAR, fill: GREEN, color: 'auto' }, font: FONT, size: 24 }),
      new TextRun({ text: '  ' + title, bold: true, color: TX, font: FONT, size: 28 }),
      ...(sub ? [new TextRun({ text: '   ' + sub, color: TX2, font: FONT, size: 20 })] : []),
    ],
  });
}

/* ---------- 图片 ---------- */
function img(file, widthPx, caption) {
  const f = IMG + file, s = sizeOf(f);
  const h = Math.round(widthPx * s.h / s.w);
  const out = [new Paragraph({
    alignment: AlignmentType.CENTER, spacing: { before: 120, after: caption ? 40 : 200 }, keepNext: !!caption,
    children: [new ImageRun({ type: 'png', data: fs.readFileSync(f), transformation: { width: widthPx, height: h }, altText: { title: caption || file, description: caption || file, name: file } })],
  })];
  if (caption) out.push(new Paragraph({ alignment: AlignmentType.CENTER, spacing: { after: 220 }, children: [new TextRun({ text: caption, color: TX2, size: 18, font: FONT })] }));
  return out;
}

/* ---------- 提示框 ---------- */
const none = { style: BorderStyle.NONE, size: 0, color: 'FFFFFF' };
function box(kind, title, lines) {
  const fill = kind === 'warn' ? AMBER_T : GREEN_T;
  const bar = kind === 'warn' ? 'F59E0B' : GREEN;
  const tcolor = kind === 'warn' ? AMBER : GREEN_D;
  const children = [];
  if (title) children.push(new Paragraph({ spacing: { after: 60 }, children: [new TextRun({ text: title, bold: true, color: tcolor, font: FONT, size: 22 })] }));
  for (const l of lines) children.push(new Paragraph({ spacing: { after: 40, line: 320 }, children: runs(l, { size: 20 }) }));
  return new Table({
    width: { size: CONTENT_W, type: WidthType.DXA }, columnWidths: [CONTENT_W],
    rows: [new TableRow({ cantSplit: true, children: [new TableCell({
      width: { size: CONTENT_W, type: WidthType.DXA },
      shading: { type: ShadingType.CLEAR, fill, color: 'auto' },
      margins: { top: 140, bottom: 140, left: 240, right: 240 },
      borders: { top: none, bottom: none, right: none, left: { style: BorderStyle.SINGLE, size: 24, color: bar } },
      children,
    })] })],
  });
}
const gap = (after = 120) => new Paragraph({ spacing: { after }, children: [] });

/* ---------- 表格 ---------- */
function table(cols, rows, head = true) {
  const total = cols.reduce((a, b) => a + b, 0);
  const border = { style: BorderStyle.SINGLE, size: 4, color: 'DDE5E0' };
  const borders = { top: border, bottom: border, left: border, right: border };
  const mk = (cells, isHead) => new TableRow({
    tableHeader: isHead, cantSplit: true,
    children: cells.map((c, i) => new TableCell({
      width: { size: cols[i], type: WidthType.DXA }, borders,
      shading: isHead ? { type: ShadingType.CLEAR, fill: GREEN, color: 'auto' } : (i === 0 ? { type: ShadingType.CLEAR, fill: 'F4F8F5', color: 'auto' } : undefined),
      margins: { top: 90, bottom: 90, left: 140, right: 140 },
      children: [new Paragraph({ spacing: { line: 320 }, alignment: /^\d$/.test(c) ? AlignmentType.CENTER : undefined, children: isHead ? [new TextRun({ text: c, bold: true, color: 'FFFFFF', font: FONT, size: 20 })] : runs(c, { size: 20, bold: i === 0 ? true : undefined, color: /^\d$/.test(c) ? 'D97706' : undefined }) })],
    })),
  });
  return new Table({ width: { size: total, type: WidthType.DXA }, columnWidths: cols, rows: [...(head ? [mk(rows[0], true)] : []), ...rows.slice(head ? 1 : 0).map(r => mk(r, false))] });
}

module.exports = { P, bullet, num, H1, H2, H3, pageBreak, stepTitle, img, box, gap, table, runs, FONT, GREEN, GREEN_D, TX, TX2, RED, CONTENT_W,
  Document, Packer, Paragraph, TextRun, AlignmentType, LevelFormat, HeadingLevel, Footer, Header, PageNumber, BorderStyle, TabStopType, ShadingType };
