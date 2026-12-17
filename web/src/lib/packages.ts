// Packages (docs/packages.md, #144): part of the instance, chosen as an
// installer's components are, with what it needs ticked and marked, then
// downloaded by the browser as the server writes it.

import { request } from './api';

/** What a package can be chosen from, each by ID. */
export interface Selection {
  categories?: string[];
  fields?: string[];
  hooks?: string[];
  relation_types?: string[];
  label_templates?: string[];
  scan_templates?: string[];
  reports?: string[];
  flows?: string[];
  scopes?: string[];
  /** Vendors, with their contacts and attachments (docs/vendors.md). */
  vendors?: string[];
  icons?: boolean;
  /** Assets, with their attachments (photos, as attachments grew out of them), links and history. */
  assets?: { all: boolean; photos: boolean; links: boolean; history: boolean };
  /** Leaves out the categories' and assets' attachments that are not images. */
  no_documents?: boolean;
  /** The categories' comments, without who wrote them (docs/comments.md). */
  comments?: boolean;
}

export type ItemKind =
  | 'category'
  | 'field'
  | 'hook'
  | 'relation_type'
  | 'label_template'
  | 'scan_template'
  | 'report'
  | 'flow'
  | 'scope'
  | 'vendor'
  | 'icon_library_file'
  | 'image'
  | 'printer'
  | 'printer_pool'
  | 'asset'
  | 'icons'
  | 'assets'
  | 'category_icon'
  | 'palette_token';

export interface Ref {
  kind: ItemKind;
  id: string;
  name: string;
}

export interface PlanItem extends Ref {
  chosen: boolean;
  needed_by: Ref[];
}

export interface Plan {
  items: PlanItem[];
  assets?: { assets: number; photos: number; links: number; events: number; unreadable: number };
  left_out: (Ref & { needed_by: Ref[]; reason: string })[];
}

/** The kinds a selection lists, each with its selection's key, in the order the page shows them. */
export const groups: { kind: ItemKind; key: keyof Selection; label: string }[] = [
  { kind: 'field', key: 'fields', label: '字段' },
  { kind: 'hook', key: 'hooks', label: '钩子' },
  { kind: 'relation_type', key: 'relation_types', label: '链接类型' },
  { kind: 'label_template', key: 'label_templates', label: '标签模板' },
  { kind: 'scan_template', key: 'scan_templates', label: '扫码模板' },
  { kind: 'report', key: 'reports', label: '报表' },
  { kind: 'flow', key: 'flows', label: '流程' },
  { kind: 'vendor', key: 'vendors', label: '供应商' },
  { kind: 'scope', key: 'scopes', label: '权限范围' },
];

/** Names of what a plan lists, for what needs what and what stays behind. */
export const kindNames: Record<ItemKind, string> = {
  category: '分类',
  field: '字段',
  hook: '钩子',
  relation_type: '链接类型',
  label_template: '标签模板',
  scan_template: '扫码模板',
  report: '报表',
  flow: '流程',
  scope: '权限范围',
  vendor: '供应商',
  icon_library_file: '图库文件',
  image: '图片',
  printer: '打印机',
  printer_pool: '打印机池',
  asset: '资产',
  icons: '图标',
  assets: '资产',
  category_icon: '分类图标',
  palette_token: '调色板颜色',
};

/** A kind's name, as it reads after an item. */
export function aKind(kind: ItemKind): string {
  return kindNames[kind];
}

export interface TreeNode {
  id: string;
  name: string;
  children: TreeNode[];
}

/** The categories as a tree, each level by name. */
export function categoryTree(categories: { id: string; name: string; parent_id?: string | null }[]): TreeNode[] {
  const nodes = new Map(categories.map((c) => [c.id, { id: c.id, name: c.name, children: [] as TreeNode[] }]));
  const roots: TreeNode[] = [];
  for (const c of categories) {
    const node = nodes.get(c.id)!;
    const parent = c.parent_id ? nodes.get(c.parent_id) : undefined;
    (parent ? parent.children : roots).push(node);
  }
  const sort = (list: TreeNode[]) => {
    list.sort((a, b) => a.name.localeCompare(b.name));
    list.forEach((n) => sort(n.children));
  };
  sort(roots);
  return roots;
}

/** A node and every node under it. */
export function subtreeIds(node: TreeNode): string[] {
  return [node.id, ...node.children.flatMap(subtreeIds)];
}

/**
 * Ticks or unticks a category with everything under it, as an installer's
 * component list does, returning the categories chosen.
 */
export function toggleSubtree(chosen: string[], node: TreeNode, on: boolean): string[] {
  const ids = new Set(subtreeIds(node));
  const rest = chosen.filter((id) => !ids.has(id));
  return on ? [...rest, ...ids] : rest;
}

/** Whether a category and those under it are chosen: all, some or none. */
export function treeState(chosen: string[], node: TreeNode): 'all' | 'some' | 'none' {
  const ids = subtreeIds(node);
  const n = ids.filter((id) => chosen.includes(id)).length;
  return n === 0 ? 'none' : n === ids.length ? 'all' : 'some';
}

/** What the plan holds besides what was chosen, by kind:id, with what needs each. */
export function needed(plan: Plan | null): Map<string, Ref[]> {
  const out = new Map<string, Ref[]>();
  for (const it of plan?.items ?? []) {
    if (!it.chosen && it.needed_by.length > 0) out.set(`${it.kind}:${it.id}`, it.needed_by);
  }
  return out;
}

/** Says what needs something, such as "Tools 和 Lend a tool 需要它". */
export function neededBySaid(by: Ref[]): string {
  const names = by.map((r) => r.name);
  if (!names.length) return '你选择的内容需要它';
  if (names.length === 1) return `${names[0]} 需要它`;
  return `${names.slice(0, -1).join('、')} 和 ${names[names.length - 1]} 需要它`;
}

function count(n: number, unit: string): string {
  return `${n.toLocaleString()} ${unit}`;
}

/** Says what a plan holds, such as "包中包含 4 项内容，以及 2 个资产（含 1 个附件）。" */
export function planSummary(plan: Plan, withPhotos: boolean): string {
  const things = plan.items.filter((i) => i.kind !== 'assets' && i.kind !== 'icons').length;
  let s = `包中包含 ${count(things, '项内容')}`;
  if (plan.assets) {
    s += `，以及 ${count(plan.assets.assets, '个资产')}`;
    if (withPhotos) s += `（含 ${count(plan.assets.photos, '个附件')}）`;
  }
  s += '。';
  const unseen = plan.assets?.unreadable ?? 0;
  if (unseen > 0) s += `另有 ${count(unseen, '个资产')}你看不到，未包含在内。`;
  return s;
}

/** Whether anything is chosen. */
export function anyChosen(sel: Selection): boolean {
  return groups.some((g) => ((sel[g.key] as string[] | undefined)?.length ?? 0) > 0) || (sel.categories?.length ?? 0) > 0 || !!sel.icons || !!sel.assets;
}

export function planPackage(selection: Selection): Promise<Plan> {
  return request<Plan>('POST', '/exports/plan', { selection });
}

export interface PackageInfo {
  name: string;
  description: string;
  author: string;
  license: string;
  version: string;
  /** A preview image, base64, or empty. */
  preview: string;
}

export function createExport(selection: Selection, info: PackageInfo): Promise<{ id: string; download: string; plan: Plan }> {
  return request('POST', '/exports', { selection, ...info, preview: info.preview || undefined });
}

/** Reads a file as base64, without its data: URL's prefix. */
export function base64Of(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).replace(/^data:[^,]*,/, ''));
    reader.onerror = () => reject(reader.error ?? new Error('无法读取该文件'));
    reader.readAsDataURL(file);
  });
}

// Importing (docs/packages.md, #145): a package, or kinds of a backup, uploaded
// as backups are, checked to say what it would do, then imported as checked.

/** What an import does with one thing: what clashes with nothing is created. */
export type Choice = 'create' | 'existing' | 'copy' | 'skip' | 'replace';

export const choiceLabels: Record<Choice, string> = {
  create: '创建',
  existing: '使用此处已有的',
  copy: '作为副本导入',
  skip: '跳过',
  replace: '替换此处已有的',
};

export interface ImportItem extends Ref {
  action: Choice;
  /** Its key, name, address or path here, when that is not its own. */
  as?: string;
  /** What it clashes with here. */
  existing?: Ref;
  identical?: boolean;
  /** What may be chosen for it; none when nothing clashes. */
  choices?: Choice[];
  note?: string;
}

/** The kinds of a backup an import can merge. */
export const mergeable = ['catalog', 'labels', 'reports', 'icons', 'flows', 'assets'] as const;
export type MergeKind = (typeof mergeable)[number];

export interface ImportPlan {
  header: {
    type: string;
    created_at: string;
    kinds: string[];
    package?: { name: string; description?: string; author?: string; license?: string; version?: string };
  };
  kinds: string[];
  anchor: Ref | null;
  items: ImportItem[];
  assets?: { assets: number; photos: number; links: number; events: number; values_dropped: number; links_dropped: number; codes_taken: number };
  files: number;
  file_bytes: number;
  permissions: string[];
  missing: string[];
  warnings: string[];
  problems: string[];
  fingerprint: string;
}

export interface ImportRequest {
  upload_id: string;
  anchor: string;
  choices: Record<string, Choice>;
  kinds?: MergeKind[];
  fingerprint?: string;
}

/** What a check or an import came to: its plan, even when refused, and why it was. */
export interface ImportOutcome {
  plan: ImportPlan | null;
  error: string;
}

interface ImportJob {
  id: string;
  done: boolean;
  error?: string;
  result?: { plan: ImportPlan | null };
}

/** Checks an upload, or imports it as checked, waiting for the job. */
export async function importJob(
  path: '/import/check' | '/import',
  body: ImportRequest,
  opts: { sleep?: (ms: number) => Promise<void> } = {},
): Promise<ImportOutcome> {
  const sleep = opts.sleep ?? ((ms: number) => new Promise<void>((r) => setTimeout(r, ms)));
  let job = await request<ImportJob>('POST', path, body);
  for (let wait = 250; !job.done; wait = Math.min(wait * 2, 3000)) {
    await sleep(wait);
    job = await request<ImportJob>('GET', `/import/jobs/${encodeURIComponent(job.id)}`);
  }
  return { plan: job.result?.plan ?? null, error: job.error ?? '' };
}

/** The key a choice is made by. */
export function itemKey(it: Ref): string {
  return `${it.kind}:${it.id}`;
}

/** What clashes with something here, to choose for. */
export function clashes(plan: ImportPlan | null): ImportItem[] {
  return (plan?.items ?? []).filter((it) => (it.choices?.length ?? 0) > 0);
}

/** Says what an import does with one thing. */
export function actionSaid(it: ImportItem): string {
  switch (it.action) {
    case 'create':
      return it.as ? `已创建为 ${it.as}` : '已创建';
    case 'existing':
      return it.existing?.name ? `使用此处已有的 ${it.existing.name}` : '使用此处已有的';
    case 'copy':
      return `已作为副本导入：${it.as}`;
    case 'skip':
      return '已跳过';
    case 'replace':
      return '已替换此处已有的';
  }
}

/** Says what a plan does: "创建 4 项内容（其中 1 项为副本），使用此处已有的 1 项，并带入 2 个资产、1 个附件和 0 个链接。" */
export function importSummary(plan: ImportPlan): string {
  const n = (a: Choice) => plan.items.filter((i) => i.action === a).length;
  const copies = n('copy');
  const parts = [`创建 ${count(n('create') + copies, '项内容')}`];
  if (copies > 0) parts[0] += `（其中 ${copies.toLocaleString()} 项为副本）`;
  if (n('replace') > 0) parts.push(`替换 ${n('replace').toLocaleString()} 项`);
  if (n('existing') > 0) parts.push(`使用此处已有的 ${n('existing').toLocaleString()} 项`);
  if (n('skip') > 0) parts.push(`跳过 ${n('skip').toLocaleString()} 项`);
  let s = parts.join('，');
  if (plan.assets) {
    s += `，并带入 ${count(plan.assets.assets, '个资产')}、${count(plan.assets.photos, '个附件')}和 ${count(plan.assets.links, '个链接')}`;
  }
  return s + '。';
}
