// Helpers for the asset form.

import type { AssetChange, AssetEvent, AssetLink, AssetStock, AssetWithDetails, Condition, EffectiveField, Field, FieldType, GeneratorKey, LinkedAsset, RelationType } from './models';
import { personName } from './people';
import { describeReviewEvent } from './review';

/** The HTML input type for a field type (select fields use <select>). */
export function inputType(type: FieldType): string {
  switch (type) {
    case 'number':
      return 'number';
    case 'date':
      return 'date';
    case 'url':
      return 'url';
    default:
      return 'text';
  }
}

/** A link a copy makes as its original has it (GET /assets/{id}/copy). */
export interface CopiedLink {
  type_id: string;
  /** The type's name read from the copy. */
  label: string;
  asset: LinkedAsset;
  outgoing: boolean;
  is_location: boolean;
}

/** A new asset like another, to change before it is created (docs/data-model.md). */
export interface AssetCopy {
  name: string;
  category_ids: string[];
  field_values: Record<string, string>;
  stock: { quantity: number | null; unit: string; low_stock_threshold: number | null } | null;
  /** The next codes in the series of the original's. */
  generator_keys: GeneratorKey[];
  links: CopiedLink[];
  /** The original's own icon, when the build still draws it. */
  icon_name?: string;
}

export interface AssetDraft {
  name: string;
  categoryIds: string[];
  /** Codes by generator type; blank means none. */
  codes: Record<string, string>;
  /** Values by field key. */
  values: Record<string, string>;
  stock?: StockDraft;
  /** Its own icon; '' for its categories', and absent to leave it as it is. */
  icon?: string;
}

/**
 * The request body for creating or updating an asset. Every effective field
 * is sent, so clearing an input removes its value; values kept from earlier
 * categories are not sent, so they stay. Category and code lists are always
 * sent in full: an empty list clears them. Stock is sent as stockPayload
 * says, given the asset's stock before the edit, and the icon when the
 * draft has one to say: null for its categories'.
 */
export function assetPayload(draft: AssetDraft, effective: EffectiveField[], originalStock?: AssetStock | null) {
  const generator_keys: GeneratorKey[] = Object.entries(draft.codes)
    .map(([generator_type, code]) => ({ generator_type, assigned_code: code.trim() }))
    .filter((k) => k.assigned_code !== '');
  const field_values: Record<string, string> = {};
  for (const e of effective) field_values[e.field.key] = (draft.values[e.field.key] ?? '').trim();
  const body: Record<string, unknown> = { name: draft.name.trim(), category_ids: [...draft.categoryIds], generator_keys, field_values };
  if (draft.stock) {
    const stock = stockPayload(draft.stock, originalStock);
    if (stock !== undefined) body.stock = stock;
  }
  if (draft.icon !== undefined) body.icon_name = draft.icon === '' ? null : draft.icon;
  return body;
}

/** A value kept from a former category: its field's label while the field still exists. */
export interface KeptValue {
  key: string;
  label?: string;
  value: string;
}

/**
 * Values the asset keeps from categories it no longer belongs to, each
 * with its field's label where the field is among these (#171).
 */
export function keptValues(values: Record<string, string>, effective: EffectiveField[], fields: Field[] = []): KeptValue[] {
  const current = new Set(effective.map((e) => e.field.key));
  return Object.entries(values)
    .filter(([key, value]) => !current.has(key) && value !== '')
    .map(([key, value]) => {
      const label = fields.find((f) => f.key === key)?.label;
      return label ? { key, label, value } : { key, value };
    });
}

/**
 * Finds which input a server error is about: field errors name the key in
 * parentheses, code errors name "(type: code)".
 */
export function errorTarget(message: string, effective: EffectiveField[], generatorTypes: string[]): string | null {
  for (const e of effective) {
    if (message.includes(`(${e.field.key})`) || message.includes(`"${e.field.key}"`)) return `field:${e.field.key}`;
  }
  for (const t of generatorTypes) {
    if (message.includes(`(${t}:`) || message.startsWith(`${t} `) || message.includes(` ${t} `)) return `code:${t}`;
  }
  return null;
}

/** Whether a value is safe to use as a link: http or https only. */
export function isWebURL(value: string): boolean {
  try {
    const url = new URL(value);
    return url.protocol === 'http:' || url.protocol === 'https:';
  } catch {
    return false;
  }
}

/** The stock part of the asset form. Number inputs give null when blank. */
export interface StockDraft {
  counted: boolean;
  quantity: number | null;
  unit: string;
  threshold: number | null;
}

/** The form's stock for an asset's stock, or for none. */
export function stockDraft(stock: AssetStock | null | undefined): StockDraft {
  return stock
    ? { counted: true, quantity: stock.quantity, unit: stock.unit, threshold: stock.low_stock_threshold }
    : { counted: false, quantity: 0, unit: '', threshold: null };
}

export interface StockPayload {
  quantity?: number;
  unit: string;
  low_stock_threshold: number | null;
}

/**
 * The stock to send (docs/stock-and-lending.md): undefined leaves it as it is, null stops
 * counting it. An edit sends the quantity only when it was changed, so saving
 * cannot undo a use someone made while the form was open.
 */
export function stockPayload(draft: StockDraft, original?: AssetStock | null): StockPayload | null | undefined {
  if (!draft.counted) return original ? null : undefined;
  const payload: StockPayload = { unit: draft.unit.trim(), low_stock_threshold: draft.threshold ? draft.threshold : null };
  if (!original) payload.quantity = draft.quantity ?? 0;
  else if (draft.quantity !== null && draft.quantity !== original.quantity) payload.quantity = draft.quantity;
  return payload;
}

/** A quantity with its unit, if it has one. */
export function amount(quantity: number, unit: string | undefined): string {
  return unit ? `${quantity} ${unit}` : String(quantity);
}

/** What fired a hook, as "… fired" ends, by the kind of event (docs/hooks.md). */
const hookCauses: Record<string, string> = {
  'asset.created': '在添加时',
  'asset.edited': '在编辑时',
  'asset.restored': '在恢复时',
  'asset.quantity_changed': '在数量变化时',
  'asset.running_low': '在库存偏低时',
  'asset.restocked': '在补货时',
  'asset.condition_changed': '在状态变化时',
  'asset.checked_out': '在借出时',
  'asset.checked_in': '在归还时',
  'asset.overdue': '在借出逾期时',
  'asset.flow_overdue': '在超过日期时',
  'asset.label_printed': '在打印标签时',
  'asset.review_due': '在审核到期时',
};

/** What an event in an asset's history says, without who did it. */
export function describeEvent(e: AssetEvent): string {
  const p = e.payload;
  const of = (n: number | undefined) => amount(n ?? 0, p.unit);
  switch (e.kind) {
    case 'asset.quantity_changed':
      if (p.change === undefined) return `开始计数：${of(p.quantity)}`;
      if (p.move) {
        return p.change < 0
          ? `已将 ${of(-p.change)} 移到 ${p.move.to.name}；剩余 ${of(p.quantity)}`
          : `已从 ${p.move.from.name} 移入 ${of(p.change)}；现有 ${of(p.quantity)}`;
      }
      if (p.change < 0) return `已领用 ${of(-p.change)}；剩余 ${of(p.quantity)}`;
      return `已增加 ${of(p.change)}；现有 ${of(p.quantity)}`;
    case 'asset.running_low':
      return p.trigger === 'threshold' ? `库存偏低：低于阈值 ${of(p.threshold)}` : '已标记为库存偏低';
    case 'asset.restocked':
      return p.trigger === 'threshold' ? `已补货：恢复到阈值 ${of(p.threshold)} 或以上` : '已标记为已补货';
    case 'asset.created':
      return p.trigger === 'import' ? '由导入创建' : '已创建';
    case 'asset.edited':
      // A merge of people says so (docs/data-model.md#person-fields).
      if (p.note) return p.note.replace(/\.$/, '');
      return p.trigger === 'import' ? '由导入编辑' : '已编辑';
    case 'asset.archived':
      return '已归档';
    case 'asset.restored':
      return '已恢复';
    case 'asset.condition_changed': {
      const to = p.changes?.[0]?.to;
      const said = p.note ? `：“${p.note}”` : '';
      if (to === 'out_of_service') return `已报告：已停用${said}`;
      if (to === 'needs_maintenance') return `已报告：需要维修${said}`;
      return '已标记为正常';
    }
    case 'asset.checked_out': {
      const due = p.due_at ? `，归还日期为 ${dueDate(p.due_at)}` : '';
      return `已借给 ${p.borrower ? personName(p.borrower) : '某人'}${due}`;
    }
    case 'asset.checked_in':
      return `已由 ${p.borrower ? personName(p.borrower) : '某人'} 归还`;
    case 'asset.overdue':
      return `已逾期：${p.borrower ? personName(p.borrower) : '借用人'} 应于 ${p.due_at ? dueDate(p.due_at) : ''} 归还`.trim();
    case 'asset.hook': {
      const label = p.hook?.label ?? '钩子';
      if (p.hook?.trigger === 'schedule') return `${label} 按计划触发`;
      if (p.hook?.trigger === 'event') return `${label} 已触发（${hookCauses[p.hook.cause?.kind ?? ''] ?? '由事件触发'}）`;
      return `${label} 已触发`;
    }
    case 'comment.added':
      return `${commentOn(p.comment)}：“${clipped(p.comment?.text ?? '')}”`;
    case 'comment.edited':
      return `评论文本已编辑${commentWhere(p.comment)}`;
    case 'comment.deleted':
      return `评论已删除${commentWhere(p.comment)}`;
    case 'asset.review_changed':
    case 'asset.review_due':
      return describeReviewEvent(e);
    case 'warranty.expiring':
      // The day it ends, as written: a date, not a moment.
      return p.due_at ? `保修将于 ${p.due_at.slice(0, 10)} 到期` : '保修即将到期';
    case 'asset.label_printed': {
      const l = p.label;
      if (!l) return '已打印标签';
      const what = l.copies === 1 ? '其标签' : `${l.copies} 个标签`;
      if (l.material) return `已用 ${l.printer} 将标签雕刻在 ${l.material} 上（${l.template}）`;
      return l.download ? `已下载${what}（${l.template}）` : `已用 ${l.printer} 打印${what}（${l.template}）`;
    }
    default:
      return e.kind;
  }
}

/** What a comment event's comment was on, as its history says. */
function commentOn(c: AssetEvent['payload']['comment']): string {
  if (c?.on === 'loan') return '评论了其借出记录';
  if (c?.on === 'filing') return `评论了其归档记录${c.flow ? `（${c.flow.name}）` : ''}`;
  return '评论';
}

function commentWhere(c: AssetEvent['payload']['comment']): string {
  if (c?.on === 'loan') return '（借出记录）';
  if (c?.on === 'filing') return `（归档记录${c.flow ? `：${c.flow.name}` : ''}）`;
  return '';
}

/** Text cut to a line's length, for history. */
function clipped(text: string): string {
  const flat = text.replace(/\s+/g, ' ').trim();
  return flat.length > 120 ? `${flat.slice(0, 119)}…` : flat;
}

/** One line of what a created, edited, archived or restored event changed. */
export function describeChange(c: AssetChange, kind: string): string {
  switch (c.what) {
    case 'category':
      return c.to ? `已加入 ${c.to}` : `已从 ${c.from} 移除`;
    case 'stock':
      return c.to ? '开始统计库存' : '停止统计库存';
    case 'code':
      if (kind === 'asset.archived') return `已释放 ${codeTypeLabel(c.key ?? '', c.label ?? c.key)} ${c.from}`;
      if (kind === 'asset.restored') {
        const name = codeTypeLabel(c.key ?? '', c.label ?? c.key);
        return c.to ? `已取回 ${name} ${c.to}` : `未取回 ${name} ${c.from}：已被其他资产占用`;
      }
      return fromTo(codeTypeLabel(c.key ?? '', c.label ?? c.key ?? '编号'), c);
    case 'field':
    case 'person':
      return fromTo(c.label ?? c.key ?? '字段', c);
    case 'unit':
      return fromTo('单位', c);
    case 'threshold':
      return fromTo('低库存阈值', c);
    case 'photo':
      return c.to ? `已添加照片：${c.to}` : `已移除照片：${c.from}`;
    case 'attachment':
      return c.to ? `已添加附件：${c.to}` : `已移除附件：${c.from}`;
    case 'comment':
      // Its text before: an edit's earlier version, or what a deleted one said.
      return c.to ? `原为“${clipped(c.from ?? '')}”，现为“${clipped(c.to)}”` : `原内容为“${clipped(c.from ?? '')}”`;
    case 'icon':
      if (!c.to) return `已移除自有图标 ${c.from}：恢复使用其分类的图标`;
      return fromTo('自有图标', c);
    case 'place':
      if (!c.to) return `已放回 ${c.label} 的其余位置`;
      return c.from ? `在 ${c.label} 中移动：${c.from} → ${c.to}` : `已放入 ${c.label}：${c.to}`;
    case 'link': {
      const label = relationLabel(c.label ?? '关联到');
      return c.to ? `${label}：${c.to}` : `不再${label}：${c.from}`;
    }
    case 'vendor':
      return fromTo('供应商', c);
    case 'order_date':
      return fromTo('下单日期', c);
    case 'received_date':
      return fromTo('到货日期', c);
    case 'price':
      return fromTo('价格', c);
    case 'order_number':
      return fromTo('订单号', c);
    case 'warranty_end':
      return fromTo('保修截止', c);
    case 'invoice':
      return c.to ? `发票：${c.to}` : `已移除发票：${c.from}`;
    case 'condition':
      return `状态从「${conditionLabel((c.from ?? 'ok') as Condition)}」改为「${conditionLabel((c.to ?? 'ok') as Condition)}」`;
    default:
      return fromTo('名称', c);
  }
}

function fromTo(label: string, c: AssetChange): string {
  if (!c.from) return `${label}：${c.to}`;
  if (!c.to) return `${label}：已移除 ${c.from}`;
  return `${label}：${c.from} → ${c.to}`;
}

/** How a code generator reads, by its type or the API's English name. */
export function codeTypeLabel(typeOrName: string, fallback?: string): string {
  switch (typeOrName) {
    case 'qr':
    case 'QR Code':
      return '二维码';
    case 'micro_qr':
    case 'Micro QR Code':
      return '微型二维码';
    case 'code128':
    case 'Code 128':
      return 'Code 128';
    default:
      return fallback ?? (typeOrName || '编号');
  }
}

/** The code rules sentence, in Chinese for the generator types the server describes. */
export function codeRulesLabel(type: string, rules: string): string {
  switch (type) {
    case 'qr':
      return '任意文本，最多 2953 字节。';
    case 'micro_qr':
      return '最多 35 位数字，或最多 21 个字符，只能使用 0-9、A-Z、空格和 $%*+-./:。';
    case 'code128':
      return '最多 80 个可打印 ASCII 字符。';
    case 'nfc':
      return '贴在资产上的 NFC 标签序列号，4、7 或 10 字节的十六进制，例如 04:A2:3B:1C:5D:80:00。';
    default:
      return rules;
  }
}

/** How a default relation type reads from either end. */
export function relationLabel(name: string): string {
  switch (name) {
    case 'contains':
      return '包含';
    case 'contained in':
      return '包含于';
    case 'depends on':
      return '依赖于';
    case 'needed by':
      return '被依赖于';
    case 'has part':
      return '有部件';
    case 'part of':
      return '是…的一部分';
    case 'used with':
      return '与…一起使用';
    default:
      return name;
  }
}

/** How a condition reads. */
export function conditionLabel(c: Condition): string {
  switch (c) {
    case 'needs_maintenance':
      return '需维修';
    case 'out_of_service':
      return '已停用';
    default:
      return '正常';
  }
}

/** A loan's due date, as the person reading it would write it. */
export function dueDate(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
}

/**
 * The end of a day picked in a date input, in the browser's time zone, as
 * the API takes it: a loan due on a day is due by the end of it.
 */
export function endOfDay(day: string): string {
  const [y, m, d] = day.split('-').map(Number);
  return new Date(y!, m! - 1, d!, 23, 59, 59).toISOString();
}

function capitalized(s: string): string {
  return s.charAt(0).toUpperCase() + s.slice(1);
}

/**
 * The ways one asset can be linked to another, read from it: each type's
 * name and, unless it reads the same both ways, its inverse. Types the
 * asset's categories suggest come first.
 */
export function linkChoices(types: RelationType[], suggested: string[]): { key: string; typeId: string; outgoing: boolean; label: string; suggested: boolean }[] {
  const choices = types.flatMap((t) => {
    const s = suggested.includes(t.id);
    const out = { key: `${t.id}:out`, typeId: t.id, outgoing: true, label: relationLabel(t.name), suggested: s };
    return t.is_symmetric ? [out] : [out, { key: `${t.id}:in`, typeId: t.id, outgoing: false, label: relationLabel(t.inverse_name), suggested: s }];
  });
  return [...choices.filter((c) => c.suggested), ...choices.filter((c) => !c.suggested)];
}

/** The asset something is directly in, or null when it is in nothing. */
export function placeOf(a: Pick<AssetWithDetails, 'location'>): LinkedAsset | null {
  return a.location.at(-1) ?? null;
}

/** The link putting an asset where it is: from the place, of a type that makes locations. */
export function placeLink(a: Pick<AssetWithDetails, 'location' | 'links'>, types: RelationType[]): AssetLink | null {
  const place = placeOf(a);
  const located = new Set(types.filter((t) => t.is_location).map((t) => t.id));
  return a.links.find((l) => !l.outgoing && located.has(l.type_id) && l.asset.id === place?.id) ?? null;
}

/** What an asset holds: the assets its location links lead to. */
export function contentsOf(a: Pick<AssetWithDetails, 'links'>, types: RelationType[]): AssetLink[] {
  const located = new Set(types.filter((t) => t.is_location).map((t) => t.id));
  return a.links.filter((l) => l.outgoing && located.has(l.type_id));
}
