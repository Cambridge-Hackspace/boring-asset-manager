// Contracts (docs/contracts.md): warranties, service and maintenance
// agreements, leases and licenses, as their pages, the asset page and
// history show them.

import type { AssetEvent, Billing, Contract, ContractCover, ContractKind, ContractRequest } from './models';

/** The kinds a contract may be, in the order the form offers them, with their labels. */
export const contractKinds: { key: ContractKind; label: string }[] = [
  { key: 'warranty', label: '保修' },
  { key: 'service', label: '服务' },
  { key: 'maintenance', label: '维护' },
  { key: 'lease', label: '租赁' },
  { key: 'license', label: '许可' },
  { key: 'other', label: '其他' },
];

/** How often a contract's cost may be paid, with their labels. */
export const billings: { key: Billing; label: string }[] = [
  { key: '', label: '未说明' },
  { key: 'once', label: '一次性' },
  { key: 'monthly', label: '每月' },
  { key: 'quarterly', label: '每季度' },
  { key: 'yearly', label: '每年' },
];

/** A kind as a label, such as Maintenance. */
export function kindLabel(kind: string): string {
  return contractKinds.find((k) => k.key === kind)?.label ?? kind;
}

/** How often it is paid, as a label; empty when not said. */
export function billingLabel(billing: string | undefined): string {
  return billing ? (billings.find((b) => b.key === billing)?.label ?? billing) : '';
}

const months = ['1 月', '2 月', '3 月', '4 月', '5 月', '6 月', '7 月', '8 月', '9 月', '10 月', '11 月', '12 月'];

/** A date written YYYY-MM-DD as its month and year, such as June 2027; as written when it is not one. */
export function monthYear(date: string): string {
  const m = /^(\d{4})-(\d{2})-\d{2}$/.exec(date);
  const name = m ? months[Number(m[2]) - 1] : undefined;
  return m && name ? `${m[1]} 年 ${name}` : date;
}

/** Today in the viewer's time, YYYY-MM-DD. */
export function todayOf(now = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
}

/** Whether a contract has ended by today: its end is past. */
export function contractEnded(c: { end_date: string }, today = todayOf()): boolean {
  return !!c.end_date && c.end_date < today;
}

/**
 * A contract covering an asset, in a sentence: "与 X 签有维护合同，有效期至
 * 2027 年 6 月"，或已结束时的 "与 X 的维护合同已于 2025 年 5 月结束"。
 */
export function coverSentence(c: Pick<ContractCover, 'kind' | 'vendor_name' | 'end_date'>, today = todayOf()): string {
  const vendor = c.vendor_name || '某供应商';
  if (contractEnded(c, today)) {
    const what = c.kind === 'warranty' ? '保修' : c.kind === 'other' ? '合同' : `${kindLabel(c.kind)}合同`;
    return `与 ${vendor} 的${what}已于 ${monthYear(c.end_date)}结束`;
  }
  let lead: string;
  switch (c.kind) {
    case 'warranty':
      lead = `享有 ${vendor} 的保修`;
      break;
    case 'lease':
      lead = `从 ${vendor} 租赁`;
      break;
    case 'license':
      lead = `从 ${vendor} 获得许可`;
      break;
    case 'other':
      lead = `与 ${vendor} 签有合同`;
      break;
    default:
      lead = `与 ${vendor} 签有${kindLabel(c.kind)}合同`;
  }
  return c.end_date ? `${lead}，有效期至 ${monthYear(c.end_date)}` : lead;
}

/** A cost with its currency and how often it is paid, such as "120.00 GBP，每年"; empty without a cost. */
export function costText(c: { cost?: string; currency?: string; billing?: string }): string {
  if (!c.cost) return '';
  const cost = `${c.cost} ${c.currency ?? ''}`.trim();
  const often = billingLabel(c.billing);
  return often ? `${cost}，${often}` : cost;
}

/** What a contract covers, in a few words: "2 个资产、1 个分类". */
export function coverageText(c: Pick<Contract, 'asset_ids' | 'category_ids'>): string {
  const parts: string[] = [];
  const a = c.asset_ids?.length ?? 0;
  const k = c.category_ids?.length ?? 0;
  if (a) parts.push(`${a} 个资产`);
  if (k) parts.push(`${k} 个分类`);
  return parts.length ? parts.join('、') : '暂无';
}

/** The form's starting values: a contract's details, or a new one's with a vendor. */
export function contractRequest(c: Contract | null, vendorId = ''): ContractRequest {
  return {
    vendor_id: c?.vendor_id ?? vendorId,
    kind: c?.kind ?? 'service',
    name: c?.name ?? '',
    reference: c?.reference ?? '',
    start_date: c?.start_date ?? '',
    end_date: c?.end_date ?? '',
    auto_renews: c?.auto_renews ?? false,
    notice_days: c?.notice_days ?? 0,
    cost: c?.cost ?? '',
    currency: c?.currency ?? '',
    billing: c?.billing ?? '',
    notes: c?.notes ?? '',
  };
}

/** A problem with a contract as typed, or '' when it will do. */
export function contractProblem(r: ContractRequest): string {
  if (!r.name.trim()) return '请为合同填写名称。';
  if (!r.vendor_id) return '请选择该合同的供应商。';
  if (r.start_date && r.end_date && r.end_date < r.start_date) return '结束日期不能早于开始日期。';
  if (r.auto_renews && !r.end_date) return '自动续约的合同需要填写结束日期，即续约日期。';
  const cost = r.cost.trim();
  if (cost && !/^\d*\.?\d+$/.test(cost)) return '请将费用写为数字（例如 120.00），不要带货币符号。';
  if (cost && !/^[A-Za-z]{3}$/.test(r.currency.trim())) return '请填写费用所用币种的三字母代码，例如 GBP。';
  return '';
}

/** Orders contracts by when they end, soonest first and those with no end last; descending reverses those with ends, still leaving those without last. */
export function byEnd(list: Contract[], descending = false): Contract[] {
  return [...list].sort((a, b) => {
    if (a.end_date !== b.end_date) {
      if (!a.end_date) return 1;
      if (!b.end_date) return -1;
      return descending ? b.end_date.localeCompare(a.end_date) : a.end_date.localeCompare(b.end_date);
    }
    return a.name.localeCompare(b.name);
  });
}

/** One change to a contract, as it read then; an absent from or to means none. */
export interface ContractChange {
  what: string;
  key?: string;
  from?: string;
  to?: string;
}

/** An event in a contract's history. */
export interface ContractEvent {
  id: string;
  kind: string;
  created_at: string;
  payload: { actor?: AssetEvent['payload']['actor']; changes?: ContractChange[]; due_at?: string };
}

/** What an event in a contract's history was. */
export function describeContractEvent(e: ContractEvent): string {
  switch (e.kind) {
    case 'contract.created':
      return '已创建';
    case 'contract.edited':
      return '已编辑';
    case 'contract.expiring':
      return e.payload.due_at ? `提醒：到期或发出通知的截止日期为 ${e.payload.due_at.slice(0, 10)}` : '已发送提醒';
    case 'contract.expired':
      return '已结束';
    default:
      return e.kind;
  }
}

const detailLabels: Record<string, string> = {
  vendor: '供应商',
  kind: '类型',
  name: '名称',
  reference: '参考编号',
  start_date: '开始日期',
  end_date: '结束日期',
  auto_renews: '自动续约',
  notice_days: '通知期限（天）',
  cost: '费用',
  billing: '付款方式',
};

/** One line of what a contract's event changed. */
export function describeContractChange(c: ContractChange): string {
  switch (c.what) {
    case 'notes':
      return '备注已更改';
    case 'asset':
      return c.to ? `已覆盖资产：${c.to}` : `不再覆盖资产：${c.from}`;
    case 'category':
      return c.to ? `已覆盖分类：${c.to}` : `不再覆盖分类：${c.from}`;
    case 'photo':
      return c.to ? `已添加照片：${c.to}` : `已移除照片：${c.from}`;
    case 'attachment':
      return c.to ? `已添加附件：${c.to}` : `已移除附件：${c.from}`;
    default: {
      const label = detailLabels[c.what] ?? c.what;
      const show = (v?: string) => (c.what === 'kind' && v ? kindLabel(v) : c.what === 'billing' && v ? billingLabel(v) : v);
      if (!c.from) return `${label}：${show(c.to)}`;
      if (!c.to) return `${label}：已移除 ${show(c.from)}`;
      return `${label}：${show(c.from)} → ${show(c.to)}`;
    }
  }
}
