// What may be typed at the caret in an isolex source: node names, with
// their arguments as snippets, property names, and the names a value can
// take there, such as the palette's tokens after fill= or the icons one
// can extend.

import { tokenize, outline, type Definition } from './syntax';

/** What completion knows of the lexicon around the source. */
export interface Vocabulary {
  /** The palette's tokens, and category. */
  tokens: string[];
  /** What every other source defines (this one's is read from it). */
  definitions: Definition[];
  /** The icons the current build emits, variants among them. */
  icons: string[];
}

export interface Suggestion {
  label: string;
  /** What replaces the word being typed. */
  insert: string;
  /** A line saying what it is. */
  detail: string;
  /** The selection after inserting, within insert: a placeholder to type over. */
  select?: [number, number];
}

export interface Completion {
  /** The range the chosen suggestion replaces. */
  from: number;
  to: number;
  items: Suggestion[];
}

/** A node: its name, what it is, and its arguments as typed when chosen,
    with $ marking the placeholder selected afterwards: $name$. */
interface NodeSpec {
  name: string;
  detail: string;
  snippet: string;
}

const node = (name: string, detail: string, args = ''): NodeSpec => ({ name, detail, snippet: args ? `${name} ${args}` : name });

/** Nodes at the top of a source. */
const topNodes: NodeSpec[] = [
  node('icon', '其他人可以看到的图标', '"$name$" {\n  category "c"\n  footprint 1 1 1\n  part "body" {\n    box 0 0 0 1 1 1\n  }\n}'),
  node('base', '图标继承的几何基础，本身不会被绘制', '"$name$" {\n  \n}'),
  node('fragment', '可插入图标的几何片段，带自己的参数', '"$name$" {\n  \n}'),
  node('axis', '选择启用的图标可获得的变体轴', '"$name$" {\n  variant "v" {\n    \n  }\n}'),
  node('font', '用于排文字的字体字形', '"$name$" {\n  em 10\n  ascent 7\n  descent 3\n  kind "stroke"\n}'),
];

/** Nodes inside a definition. */
const defNodes: NodeSpec[] = [
  node('category', '它所属的分组', '"$c$"'),
  node('footprint', '以格子计的体积：宽、深、高', '$1$ 1 1'),
  node('canvas', '改为平面画布：宽和高', '$24$ 24'),
  node('describe', '用文字说明它是什么', '"$…$"'),
  node('extends', '它基于的图标或基础', '"$name$"'),
  node('param', '一个值：数字或 ("文本")，供继承它的图标设置', '$name$ 1'),
  node('part', '可被其他图标替换的命名几何', '"$name$" {\n  \n}'),
  node('replace', '以不同方式绘制继承来的部件', '"$part$" {\n  \n}'),
  node('remove', '不绘制继承来的某个部件', '"$part$"'),
  node('axes', '它从中取变体的轴', '"$state$"'),
  node('grant', '使用保留色板令牌绘制，并说明原因', '"$accent$" reason="…"'),
  node('badge', '另一个小图标，放在角落', '"$icon$" corner="ne" scale=0.5'),
  node('variant', '轴的一个变体', '"$name$" {\n  \n}'),
  node('emit-base', '是否也绘制不带变体的图标', '#$false$'),
  node('view', '绘制时看它的哪个方向：整体旋转四分之一圈', '$90$'),
  node('transform-bounds', "越出边框时变换的处理：报错、扩展、缩放或裁剪", '"$grow$"'),
];

/** Nodes inside a font. */
const fontNodes: NodeSpec[] = [
  node('em', '设计网格：每 em 的单位数', '$10$'),
  node('ascent', '基线上方的高度', '$7$'),
  node('descent', '基线下方的高度', '$3$'),
  node('kind', '沿中线描边（stroke）或填充（outline）', '"$stroke$"'),
  node('slant', '倾斜角度：-12 表示向右倾', '$-12$'),
  node('glyph', '某个文本的字形，在 em 网格中绘制，y 向上', '"$A$" advance=6 {\n  \n}'),
  node('notdef', '没有字形时的替代字符', 'advance=$6$ {\n  \n}'),
  node('kern', '相邻两个字形之间的间距', '"$A$" "V" -0.5'),
  node('describe', '用文字说明它是什么', '"$…$"'),
  node('param', '样式可设置的值，例如字重', '$weight$ 1'),
  node('axes', '样式取值的轴', '"$weight$"'),
];

/** Geometry. */
const shapeNodes: NodeSpec[] = [
  node('box', '盒子：x y z、宽、深、高', '$0$ 0 0 1 1 1'),
  node('tile', '平面片：x y z、宽、深', '$0$ 0 0 1 1'),
  node('cylinder', '圆柱：中心 x y、底部 z、半径、高度', '$0.5$ 0.5 0 0.4 1'),
  node('facerect', '某个面上的矩形：面、沿、向上、z、宽度、高度', '"$front$" 0.1 1 0.1 0.2 0.2'),
  node('poly3d', '格子空间中的多边形，由顶点定义', '{\n  pt $0$ 0 0\n  pt 1 0 0\n  pt 1 1 0\n}'),
  node('shadow', '柔和的落地阴影：中心、半径', '$0.5$ 0.5 0.48 0.48'),
  node('seg', '两个格子空间点之间的线', '$0$ 0 0 1 0 0'),
  node('at', '格子空间中的点，用于在其周围绘制平面形状（x, y）', '$0.5$ 0.5 1 {\n  \n}'),
  node('line', '屏幕上的线', '"$x-5$" "y" "x+5" "y"'),
  node('circle', '屏幕上的圆', '"$x$" "y" 4'),
  node('ellipse', '屏幕上的椭圆', '"$x$" "y" 6 4'),
  node('rect', '屏幕上的矩形', '"$x-5$" "y-5" 10 10'),
  node('arc', '圆弧：中心、半径、起始和结束角度', '"$x$" "y" 6 0 180'),
  node('path', 'SVG 路径；{expr} 会被计算，包括 x 和 y', 'd="$M{x},{y} h10$"'),
  node('poly', '平面多边形，由顶点定义', '{\n  pt $"x"$ "y-5"\n  pt "x+5" "y+5"\n  pt "x-5" "y+5"\n}'),
  node('pt', '多边形的一个顶点', '$0$ 0 0'),
  node('repeat', '相同内容重复多次，用变量计数', '$3$ "i" {\n  \n}'),
  node('insert', '插入片段及其参数', '"$fragment$"'),
  node('transform', '在屏幕上旋转、缩放、倾斜或镜像，或贴到某个面', 'rotate=$90$ origin="0 0" {\n  \n}'),
  node('turn', '在格子空间中旋转四分之一圈', '$90$ origin="0.5 0.5" {\n  \n}'),
  node('mirror-diagonal', '在格子空间中沿 x = y 镜像', 'origin="$0.5 0.5$" {\n  \n}'),
  node('text', '使用字体的文字行：x y 与文本内容', '"$x$" "y" "…" font="" size=8'),
];

/** Properties, by what takes them. */
const properties: Record<string, string> = {
  fill: '填充：色板令牌或 none',
  stroke: '描边：色板令牌或 none',
  width: '描边宽度',
  dash: '虚线样式，例如 "3 2.5"',
  opacity: '不透明度，0 到 1',
  fills: '盒子的绘制方式：body、virt（半透明）或 none（仅描边）',
  top: '圆柱顶部：色板令牌',
  side: '圆柱侧面：色板令牌',
  when: '仅当条件成立时绘制',
  extends: '它基于的图标或基础',
  corner: '角标位置：ne、nw、se 或 sw',
  scale: '角标大小，或变换的缩放比例',
  reason: '需要授权的原因',
  rx: '矩形的圆角半径',
  d: '路径，使用 SVG 路径数据',
  origin: '旋转、缩放和镜像的中心："x y"',
  translate: '按 "x y" 平移',
  rotate: '顺时针旋转角度',
  'skew-x': '沿 x 倾斜角度',
  'skew-y': '沿 y 倾斜角度',
  mirror: '镜像：横向或纵向',
  matrix: '完整变换矩阵："a b c d e f"',
  onto: '贴在盒子的哪个面：top、front 或 right',
  of: '面所属的盒子："box x y z w d h"',
  bounds: '越出边框时的处理：error、grow、scale 或 clip',
  strokes: '随它缩放或保持固定的描边',
  font: '使用的字体',
  style: '字体样式，例如 bold italic',
  size: '字号（em），按输出单位',
  anchor: 'x 沿文字的对齐位置：start、middle 或 end',
  baseline: 'y 在文字上的位置：alphabetic、top、middle 或 bottom',
  'max-width': '缩小以适应此宽度',
  advance: '笔前进的距离',
};

/**
 * The properties each node takes, as isolex checks them: any other is an
 * error there (isolex #39), so it is not offered here. insert's
 * properties are its fragment's params.
 */
const style = ['fill', 'stroke', 'width', 'dash', 'opacity', 'when'];
const takes: Record<string, string[]> = {
  icon: ['extends'],
  base: ['extends'],
  grant: ['reason'],
  box: ['fills', 'opacity', 'when'],
  cylinder: ['top', 'side', 'opacity', 'when'],
  facerect: ['fill', 'opacity', 'when'],
  rect: [...style, 'rx'],
  path: [...style, 'd'],
  badge: ['corner', 'scale', 'when'],
  shadow: ['when'],
  at: ['when'],
  repeat: ['when'],
  transform: ['origin', 'translate', 'rotate', 'scale', 'skew-x', 'skew-y', 'mirror', 'matrix', 'onto', 'of', 'bounds', 'strokes', 'when'],
  turn: ['origin', 'when'],
  'mirror-diagonal': ['origin', 'when'],
  text: ['font', 'style', 'size', 'anchor', 'baseline', 'max-width', 'fill', 'bounds', 'when'],
  glyph: ['advance'],
  notdef: ['advance'],
  ...Object.fromEntries(['tile', 'poly3d', 'seg', 'line', 'circle', 'ellipse', 'arc', 'poly'].map((n) => [n, style])),
};

const tokenProps = new Set(['fill', 'stroke', 'top', 'side']);

const isWord = (c: string | undefined) => c !== undefined && /[A-Za-z0-9_.\-]/u.test(c);

/** What fits at caret, or null for nothing to offer. */
export function complete(text: string, caret: number, vocab: Vocabulary): Completion | null {
  const ls = text.lastIndexOf('\n', caret - 1) + 1;
  const before = text.slice(ls, caret);
  const defs = [...vocab.definitions, ...outline(text)];

  // inside a string: a name to give
  const quote = openQuote(before);
  if (quote >= 0) {
    const from = ls + quote + 1;
    const typed = text.slice(from, caret);
    const head = before.slice(0, quote).trimEnd();
    const prop = /([A-Za-z-]+)=$/u.exec(head)?.[1];
    // the node this string belongs to: the last on the line to begin
    const nodeName = /^\s*([A-Za-z-]+)(?:\s|$)/u.exec(head.split(/[{;]/u).pop()!)?.[1];
    const names = valuesFor(prop ?? nodeName ?? '', prop !== undefined, text, caret, defs, vocab);
    return finish(from, caret, typed, names.map((n) => ({ label: n.label, insert: n.label, detail: n.detail })));
  }

  let start = caret;
  while (start > ls && isWord(text[start - 1])) start--;
  const typed = text.slice(start, caret);
  const lead = text.slice(ls, start);

  // after prop=, unquoted: a quoted value
  const prop = /([A-Za-z-]+)=$/u.exec(lead)?.[1];
  if (prop) {
    const names = valuesFor(prop, true, text, caret, defs, vocab);
    return finish(start, caret, typed, names.map((n) => ({ label: n.label, insert: `"${n.label}"`, detail: n.detail })));
  }

  if (/^\s*$/u.test(lead) || /[{;]\s*$/u.test(lead)) {
    const depth = depthAt(text, start);
    // a font holds its own nodes, and its glyphs shapes
    const inFont = enclosingKind(text, start) === 'font';
    const own = inFont ? fontNodes : defNodes;
    const specs = depth === 0 ? topNodes : depth === 1 ? (inFont ? own : [...own, ...shapeNodes]) : shapeNodes;
    return finish(start, caret, typed, specs.map(snippet));
  }

  // anywhere else on a node's line: a property it takes
  if (typed !== '') {
    const nodeName = /^\s*([A-Za-z-]+)(?:\s|$)/u.exec(lead.split(/[{;]/u).pop()!)?.[1] ?? '';
    const props = takes[nodeName] ?? [];
    return finish(start, caret, typed, props.map((p) => ({ label: p + '=', insert: p + '=', detail: properties[p]! })));
  }
  return null;
}

function snippet(spec: NodeSpec): Suggestion {
  const m = /\$([^$]*)\$/u.exec(spec.snippet);
  if (!m) return { label: spec.name, insert: spec.snippet, detail: spec.detail };
  const insert = spec.snippet.replace(m[0], m[1]!);
  return { label: spec.name, insert, detail: spec.detail, select: [m.index, m.index + m[1]!.length] };
}

function finish(from: number, to: number, typed: string, items: Suggestion[]): Completion | null {
  const t = typed.toLowerCase();
  const matching = items
    .filter((s) => s.label.toLowerCase().startsWith(t) && s.insert !== typed)
    .concat(items.filter((s) => !s.label.toLowerCase().startsWith(t) && t !== '' && s.label.toLowerCase().includes(t)));
  return matching.length > 0 ? { from, to, items: matching } : null;
}

/** Where on the line a string still open at its end began, or -1. */
function openQuote(line: string): number {
  let open = -1;
  for (let i = 0; i < line.length; i++) {
    const c = line[i];
    if (open < 0 && c === '/' && line[i + 1] === '/') return -1;
    if (c === '\\' && open >= 0) {
      i++;
      continue;
    }
    if (c === '"') open = open < 0 ? i : -1;
  }
  return open;
}

/** How many blocks are open at an offset. */
function depthAt(text: string, at: number): number {
  let depth = 0;
  for (const t of tokenize(text.slice(0, at))) {
    if (t.kind === 'punct' && text[t.start] === '{') depth++;
    if (t.kind === 'punct' && text[t.start] === '}') depth = Math.max(0, depth - 1);
  }
  return depth;
}

/** The kind of top-level definition a caret is inside. */
function enclosingKind(text: string, at: number): string | undefined {
  let depth = 0;
  let kind: string | undefined;
  for (const t of tokenize(text.slice(0, at))) {
    if (t.kind === 'punct' && text[t.start] === '{') depth++;
    if (t.kind === 'punct' && text[t.start] === '}') depth = Math.max(0, depth - 1);
    if (depth === 0 && t.kind === 'node') kind = text.slice(t.start, t.end);
  }
  return depth > 0 ? kind : undefined;
}

/** The definition a caret is inside. */
function enclosing(text: string, at: number): string | undefined {
  let depth = 0;
  let current: string | undefined;
  const tokens = tokenize(text.slice(0, at)).filter((t) => t.kind !== 'space' && t.kind !== 'comment');
  tokens.forEach((t, k) => {
    if (t.kind === 'punct' && text[t.start] === '{') depth++;
    if (t.kind === 'punct' && text[t.start] === '}') depth = Math.max(0, depth - 1);
    if (depth === 0 && t.kind === 'node' && /^(icon|base|fragment)$/u.test(text.slice(t.start, t.end)) && tokens[k + 1]?.kind === 'string') {
      current = tokens[k + 1]!.value;
    }
  });
  return depth > 0 ? current : undefined;
}

/** The parts what a definition extends has, all the way up. */
function inheritedParts(name: string | undefined, defs: Definition[]): string[] {
  const parts: string[] = [];
  const seen = new Set<string>();
  let def = defs.find((d) => d.name === name);
  let up = def?.extends;
  while (up && !seen.has(up)) {
    seen.add(up);
    def = defs.find((d) => d.name === up && d.kind !== 'axis');
    for (const p of def?.parts ?? []) if (!parts.includes(p)) parts.push(p);
    up = def?.extends;
  }
  return parts;
}

interface Named {
  label: string;
  detail: string;
}

function valuesFor(what: string, isProp: boolean, text: string, caret: number, defs: Definition[], vocab: Vocabulary): Named[] {
  const named = (list: string[], detail: string) => [...new Set(list)].map((label) => ({ label, detail }));
  if (isProp && tokenProps.has(what)) return named([...vocab.tokens, 'none'], '色板令牌');
  switch (what) {
    case 'grant':
      return named(vocab.tokens, '色板令牌');
    case 'fills':
      return [
        { label: 'body', detail: '主体颜色的令牌' },
        { label: 'virt', detail: '半透明' },
        { label: 'none', detail: '仅描边' },
      ];
    case 'corner':
      return named(['ne', 'nw', 'se', 'sw'], '角');
    case 'extends': {
      // never itself: the definition the caret is in, or whose line it is on
      const ls = text.lastIndexOf('\n', caret - 1) + 1;
      const self = enclosing(text, caret) ?? /^\s*(?:icon|base)\s+"([^"]*)"/u.exec(text.slice(ls, caret))?.[1];
      return named(
        defs.filter((d) => (d.kind === 'icon' || d.kind === 'base') && d.name !== self).map((d) => d.name),
        '图标或基础',
      );
    }
    case 'insert':
      return named(defs.filter((d) => d.kind === 'fragment').map((d) => d.name), '片段');
    case 'axes':
      return named(defs.filter((d) => d.kind === 'axis').map((d) => d.name), '轴');
    case 'badge':
      return named([...vocab.icons, ...defs.filter((d) => d.kind === 'icon').map((d) => d.name)], '图标');
    case 'replace':
    case 'remove':
      return named(inheritedParts(enclosing(text, caret), defs), '继承自上层定义的部件');
    case 'facerect':
      return named(['front', 'right'], '面');
    case 'font':
      return named(defs.filter((d) => d.kind === 'font').map((d) => d.name), '字体');
    case 'style':
      return named(defs.filter((d) => d.kind === 'axis').flatMap((d) => d.variants), '样式');
    case 'anchor':
      return named(['start', 'middle', 'end'], 'x 的对齐位置');
    case 'baseline':
      return named(['alphabetic', 'top', 'middle', 'bottom'], 'y 的基线位置');
    case 'bounds':
    case 'transform-bounds':
      return named(['error', 'grow', 'scale', 'clip'], '越出边框时');
    case 'strokes':
      return named(['scale', 'fixed'], '描边');
    case 'mirror':
      return named(['across', 'down'], '镜像方向');
    case 'onto':
      return named(['top', 'front', 'right'], '面');
    case 'kind':
      return named(['stroke', 'outline'], '字体类型');
  }
  return [];
}
