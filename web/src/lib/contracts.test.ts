import { describe, expect, it } from 'vitest';
import {
  billingLabel,
  byEnd,
  contractEnded,
  contractProblem,
  contractRequest,
  costText,
  coverageText,
  coverSentence,
  describeContractChange,
  describeContractEvent,
  kindLabel,
  monthYear,
} from './contracts';
import type { Contract } from './models';

const contract = (over: Partial<Contract> = {}): Contract => ({
  id: 'k1', vendor_id: 'v1', vendor_name: 'Acme', kind: 'maintenance', name: 'Upkeep', reference: '', start_date: '', end_date: '2027-06-30',
  auto_renews: false, notice_days: 0, notes: '', asset_ids: [], category_ids: [], assets: [], categories: [], created_at: '', updated_at: '', ...over,
});
const today = '2026-11-06';

describe('contracts', () => {
  it('says what covers an asset, by kind, and when it ends or ended', () => {
    expect(coverSentence({ kind: 'maintenance', vendor_name: 'X', end_date: '2027-06-30' }, today)).toBe('与 X 签有维护合同，有效期至 2027 年 6 月');
    expect(coverSentence({ kind: 'service', vendor_name: 'X', end_date: '' }, today)).toBe('与 X 签有服务合同');
    expect(coverSentence({ kind: 'warranty', vendor_name: 'X', end_date: '2027-01-31' }, today)).toBe('享有 X 的保修，有效期至 2027 年 1 月');
    expect(coverSentence({ kind: 'lease', vendor_name: 'X', end_date: '2027-01-31' }, today)).toBe('从 X 租赁，有效期至 2027 年 1 月');
    expect(coverSentence({ kind: 'license', vendor_name: 'X', end_date: '' }, today)).toBe('从 X 获得许可');
    expect(coverSentence({ kind: 'other', vendor_name: 'X', end_date: '2027-01-31' }, today)).toBe('与 X 签有合同，有效期至 2027 年 1 月');
    // Ended, it says so.
    expect(coverSentence({ kind: 'maintenance', vendor_name: 'X', end_date: '2025-05-31' }, today)).toBe('与 X 的维护合同已于 2025 年 5 月结束');
    expect(coverSentence({ kind: 'warranty', vendor_name: 'X', end_date: '2025-05-31' }, today)).toBe('与 X 的保修已于 2025 年 5 月结束');
    expect(coverSentence({ kind: 'other', vendor_name: 'X', end_date: '2025-05-31' }, today)).toBe('与 X 的合同已于 2025 年 5 月结束');
    // It is in force through its last day.
    expect(contractEnded({ end_date: today }, today)).toBe(false);
    expect(contractEnded({ end_date: '' }, today)).toBe(false);
  });

  it('writes months, kinds, billing, costs and coverage', () => {
    expect(monthYear('2027-12-01')).toBe('2027 年 12 月');
    expect(monthYear('soon')).toBe('soon');
    expect(kindLabel('license')).toBe('许可');
    expect(billingLabel('quarterly')).toBe('每季度');
    expect(billingLabel('')).toBe('');
    expect(costText({ cost: '120.00', currency: 'GBP', billing: 'yearly' })).toBe('120.00 GBP，每年');
    expect(costText({ cost: '5', currency: 'JPY' })).toBe('5 JPY');
    expect(costText({})).toBe('');
    expect(coverageText(contract({ asset_ids: ['a'], category_ids: ['c', 'd'] }))).toBe('1 个资产、2 个分类');
    expect(coverageText(contract())).toBe('暂无');
  });

  it('orders by end, soonest first or last, those with none last either way', () => {
    const list = [contract({ id: 'a', name: 'A', end_date: '' }), contract({ id: 'b', name: 'B', end_date: '2028-01-01' }), contract({ id: 'c', name: 'C', end_date: '2027-01-01' })];
    expect(byEnd(list).map((c) => c.id)).toEqual(['c', 'b', 'a']);
    expect(byEnd(list, true).map((c) => c.id)).toEqual(['b', 'c', 'a']);
  });

  it('checks the form before it is sent', () => {
    const ok = contractRequest(contract());
    expect(contractProblem(ok)).toBe('');
    expect(contractProblem({ ...ok, name: ' ' })).toMatch(/名称/);
    expect(contractProblem({ ...ok, vendor_id: '' })).toMatch(/供应商/);
    expect(contractProblem({ ...ok, start_date: '2028-01-01' })).toMatch(/早于/);
    expect(contractProblem({ ...ok, auto_renews: true, end_date: '' })).toMatch(/需要填写结束日期/);
    expect(contractProblem({ ...ok, cost: '£5' })).toMatch(/数字/);
    expect(contractProblem({ ...ok, cost: '5' })).toMatch(/币种/);
    expect(contractProblem({ ...ok, cost: '5', currency: 'gbp' })).toBe('');
    expect(contractRequest(null, 'v9')).toMatchObject({ vendor_id: 'v9', kind: 'service', name: '' });
  });

  it('describes its history', () => {
    expect(describeContractEvent({ id: 'e', kind: 'contract.created', created_at: '', payload: {} })).toBe('已创建');
    expect(describeContractEvent({ id: 'e', kind: 'contract.expired', created_at: '', payload: {} })).toBe('已结束');
    expect(describeContractEvent({ id: 'e', kind: 'contract.expiring', created_at: '', payload: { due_at: '2027-06-30T00:00:00Z' } })).toBe(
      '提醒：到期或发出通知的截止日期为 2027-06-30',
    );
    expect(describeContractChange({ what: 'kind', from: 'service', to: 'maintenance' })).toBe('类型：服务 → 维护');
    expect(describeContractChange({ what: 'end_date', to: '2027-06-30' })).toBe('结束日期：2027-06-30');
    expect(describeContractChange({ what: 'asset', key: 'a1', to: 'Laser' })).toBe('已覆盖资产：Laser');
    expect(describeContractChange({ what: 'category', key: 'c1', from: 'Tools' })).toBe('不再覆盖分类：Tools');
    expect(describeContractChange({ what: 'notes' })).toBe('备注已更改');
    expect(describeContractChange({ what: 'attachment', to: 'contract.pdf' })).toBe('已添加附件：contract.pdf');
  });
});
