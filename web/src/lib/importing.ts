// Helpers for CSV import and export (docs/csv.md).

import type { Field, GeneratorInfo, ImportPlan, ImportProblem, LinkChange } from './models';

export const IGNORE = 'ignore';

/** The most files imported as one set. */
export const MAX_FILES = 20;

export interface TargetOption {
  value: string;
  label: string;
  group: 'Asset' | 'Stock' | 'Codes' | 'Fields';
}

/** Everywhere a column can go, grouped for a select. */
export function targetOptions(fields: Field[], generators: GeneratorInfo[]): TargetOption[] {
  return [
    { value: 'id', label: 'ID（更新该资产）', group: 'Asset' },
    { value: 'name', label: '名称', group: 'Asset' },
    { value: 'categories', label: '分类', group: 'Asset' },
    { value: 'links', label: '链接（动词:资产，例如 contained_in:Bin A3）', group: 'Asset' },
    { value: 'quantity', label: '数量', group: 'Stock' },
    { value: 'unit', label: '单位', group: 'Stock' },
    { value: 'low_stock_threshold', label: '低库存阈值', group: 'Stock' },
    ...generators.map((g) => ({ value: `code.${g.type}`, label: g.name, group: 'Codes' as const })),
    ...[...fields]
      .sort((a, b) => a.label.localeCompare(b.label))
      .map((f) => ({ value: `field.${f.key}`, label: `${f.label} (${f.key})`, group: 'Fields' as const })),
  ];
}

/**
 * The form an import request sends; removeLinks removes links no row states,
 * sheet names a workbook's sheet, and confirm files the assets it adds as
 * confirmed where their categories use review states (docs/review.md).
 */
export function importForm(file: File, mapping?: string[], removeLinks = false, sheet = '', confirm = false): FormData {
  const form = new FormData();
  form.append('file', file);
  if (sheet) form.append('sheet', sheet);
  if (mapping) form.append('mapping', JSON.stringify(mapping));
  if (removeLinks) form.append('remove_links', 'true');
  if (confirm) form.append('confirm', 'true');
  return form;
}

/** What a file is, by its name: a CSV, an Excel workbook, or one of the spreadsheets not taken. */
export function fileKind(name: string): 'csv' | 'xlsx' | 'other' {
  const n = name.toLowerCase();
  if (n.endsWith('.xlsx')) return 'xlsx';
  if (n.endsWith('.xls') || n.endsWith('.ods') || n.endsWith('.numbers')) return 'other';
  return 'csv';
}

/** The import page's file picker accepts these. */
export const IMPORT_ACCEPT = '.csv,text/csv,.xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

const mappingKey = (userId: string, headers: string[]) => `bam.import.mapping.${userId}.${JSON.stringify(headers)}`;

/** The mapping this person last used for a file with these headers, if any. */
export function rememberedMapping(userId: string, headers: string[]): string[] | null {
  try {
    const raw = localStorage.getItem(mappingKey(userId, headers));
    const mapping: unknown = raw === null ? null : JSON.parse(raw);
    return Array.isArray(mapping) && mapping.length === headers.length && mapping.every((t) => typeof t === 'string') ? mapping : null;
  } catch {
    return null;
  }
}

/** Remembers a mapping for the next file with the same headers. */
export function rememberMapping(userId: string, headers: string[], mapping: string[]): void {
  try {
    localStorage.setItem(mappingKey(userId, headers), JSON.stringify(mapping));
  } catch {
    // Not remembered: the next file starts from the suggested mapping.
  }
}

/** The export address for the asset list's filters, as CSV or an Excel workbook. */
export function exportUrl(search: string, categoryId: string, format: 'csv' | 'xlsx' = 'csv'): string {
  const q = new URLSearchParams();
  if (search.trim()) q.set('search', search.trim());
  if (categoryId) q.set('category_id', categoryId);
  const query = q.toString();
  return `/api/v1/assets/export.${format}` + (query ? `?${query}` : '');
}

/** Columns used more than once, other than ignored ones. */
export function duplicateTargets(mapping: string[]): Set<string> {
  const seen = new Set<string>();
  const dups = new Set<string>();
  for (const t of mapping) {
    if (!t || t === IGNORE) continue;
    if (seen.has(t)) dups.add(t);
    seen.add(t);
  }
  return dups;
}

/** A problem as one line of text. */
export function describeProblem(p: ImportProblem): string {
  const where = p.row === 1 ? '表头' : `第 ${p.row} 行`;
  return p.column ? `${where}，${p.column}：${p.message}` : `${where}：${p.message}`;
}

/** A plan's outcome in a sentence. */
export function summarize(plan: ImportPlan): string {
  const rows = `${plan.rows} 行`;
  const links = linkCounts(plan.links_added, plan.links_moved, plan.links_removed);
  return `${rows}：新增 ${plan.create} 个，更新 ${plan.update} 个，保持不变 ${plan.unchanged} 个${links ? `；${links}` : ''}。`;
}

/** Link changes in words, or '' for none. */
export function linkCounts(added = 0, moved = 0, removed = 0): string {
  const parts: string[] = [];
  if (added) parts.push(`新增 ${added} 个链接`);
  if (moved) parts.push(`移动 ${moved} 个`);
  if (removed) parts.push(`移除 ${removed} 个`);
  return parts.join('，');
}

/** A link change as a line of the preview. */
export function describeLinkChange(c: LinkChange): string {
  const what = { add: '新增', move: '移动', remove: '移除' }[c.change];
  return `${what}：${c.asset} ${c.label} ${c.other}${c.row ? `（第 ${c.row} 行）` : ''}`;
}
