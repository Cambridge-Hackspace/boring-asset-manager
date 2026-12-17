// Review states (docs/review.md): draft, confirmed and verified assets, the
// dates they are due to be reviewed by, and changes an assistant made that
// wait for someone to accept or reject them.

import type { AssetEvent, AssetReview, Category, CategoryReview, ReviewRules, ReviewState } from './models';

/** A review state in words. */
export function reviewLabel(state: ReviewState): string {
  return { draft: '草稿', confirmed: '已确认', verified: '已验证' }[state] ?? state;
}

/** The chip class a state shows with. */
export function reviewChip(state: ReviewState): string {
  return state === 'draft' ? 'chip-muted' : 'chip';
}

/** The asset list's review filters, as ?review= takes them. */
export const reviewFilters: { value: string; label: string }[] = [
  { value: '', label: '全部审核状态' },
  { value: 'draft', label: '草稿' },
  { value: 'confirmed', label: '已确认' },
  { value: 'verified', label: '已验证' },
  { value: 'due', label: '审核到期' },
  { value: 'overdue', label: '审核逾期' },
  { value: 'proposed', label: '助理修改' },
];

/** A date as written: the day, not a moment. */
const day = (iso: string) => iso.slice(0, 10);

/** When an asset's review is due, in words: empty when it never is. */
export function dueText(r: AssetReview): string {
  if (!r.due_at) return '';
  if (r.overdue) return `审核已逾期（自 ${day(r.due_at)}）`;
  if (r.due) return `审核到期：${day(r.due_at)}`;
  return `下次审核：${day(r.due_at)}`;
}

/** What an asset's history says of a review event, without who did it. */
export function describeReviewEvent(e: AssetEvent): string {
  const p = e.payload;
  if (e.kind === 'asset.review_due') return p.due_at ? `审核到期：${day(p.due_at)}` : '审核到期';
  const r = p.review;
  if (!r) return '审核状态已变更';
  const said = p.note ? `：备注“${p.note}”` : '';
  switch (r.cause) {
    case 'create':
      return `创建时设为${reviewLabel(r.to)}`;
    case 'edit':
      return '编辑后退回草稿';
    case 'assistant':
      return '经助手修改：在有人接受或拒绝之前为草稿';
    case 'accept':
      return r.from === r.to ? '助理修改已接受' : `助理修改已接受，现为${reviewLabel(r.to)}`;
    case 'reject':
      return `助理修改已拒绝${said}`;
  }
  if (r.to === 'draft') return `退回草稿${said}`;
  return `${reviewLabel(r.to)}${said}`;
}

/** The settings a category's own review settings leave as they are: each taken from its parent. */
export const inheritAll: CategoryReview = { enabled: null, months: null, on_edit: null, self_verify: null };

/** The review settings in effect for a category, as the server works them out, from a category list. */
export function effectiveReview(categories: Category[], id: string): ReviewRules {
  const byId = new Map(categories.map((c) => [c.id, c]));
  const out: { enabled?: boolean; months?: number; on_edit?: 'draft' | 'keep'; self_verify?: boolean } = {};
  for (let c = byId.get(id), depth = 0; c && depth < 100; c = c.parent_id ? byId.get(c.parent_id) : undefined, depth++) {
    const own = c.review ?? inheritAll;
    out.enabled ??= own.enabled ?? undefined;
    out.months ??= own.months ?? undefined;
    out.on_edit ??= own.on_edit ?? undefined;
    out.self_verify ??= own.self_verify ?? undefined;
  }
  return { enabled: out.enabled ?? false, months: out.months ?? 0, on_edit: out.on_edit ?? 'draft', self_verify: out.self_verify ?? false };
}

/** Whether an asset in these categories would use review states. */
export function usesReview(categories: Category[], ids: string[]): boolean {
  return ids.some((id) => effectiveReview(categories, id).enabled);
}

/** Months between reviews in words. */
export function monthsText(months: number): string {
  if (months <= 0) return '不设审核日期';
  return months === 1 ? '每月' : `每 ${months} 个月`;
}
