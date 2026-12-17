import { describe, expect, it } from 'vitest';
import { describeLinkChange, describeProblem, duplicateTargets, exportUrl, importForm, linkCounts, summarize, targetOptions } from './importing';
import type { Field, ImportPlan } from './models';

const field = (key: string, label: string): Field => ({ id: key, key, label, validation_type: 'text', created_at: '', updated_at: '' });

describe('importing helpers', () => {
  it('lists targets by group, fields by label', () => {
    const opts = targetOptions([field('serial', 'Serial'), field('color', 'Color')], [
      { type: 'qr', name: 'QR Code', error_correction_levels: [], code_rules: '', printable: true },
    ]);
    expect(opts.map((o) => o.value)).toEqual(['id', 'name', 'categories', 'links', 'quantity', 'unit', 'low_stock_threshold', 'code.qr', 'field.color', 'field.serial']);
    expect(opts.slice(0, 7).map((o) => o.label)).toEqual(['ID（更新该资产）', '名称', '分类', '链接（动词:资产，例如 contained_in:Bin A3）', '数量', '单位', '低库存阈值']);
    expect(opts.find((o) => o.value === 'field.serial')).toMatchObject({ label: 'Serial (serial)', group: 'Fields' });
  });

  it('builds the export address from the applied filters', () => {
    expect(exportUrl('', '')).toBe('/api/v1/assets/export.csv');
    expect(exportUrl(' drill ', 'c 1')).toBe('/api/v1/assets/export.csv?search=drill&category_id=c+1');
    expect(exportUrl(' drill ', 'c 1', 'xlsx')).toBe('/api/v1/assets/export.xlsx?search=drill&category_id=c+1');
  });

  it('sends the mapping only when there is one', () => {
    const file = new File(['name\nSaw\n'], 'a.csv');
    expect(importForm(file).has('mapping')).toBe(false);
    expect(importForm(file, ['name']).get('mapping')).toBe('["name"]');
    expect(importForm(file).get('file')).toBeInstanceOf(File);
  });

  it('finds columns sent to the same place', () => {
    expect([...duplicateTargets(['name', 'ignore', 'ignore', '', '', 'field.x', 'name'])]).toEqual(['name']);
  });

  it('describes problems and plans', () => {
    expect(describeProblem({ row: 1, column: 'Colour', message: 'not mapped' })).toBe('表头，Colour：not mapped');
    expect(describeProblem({ row: 7, message: 'too short' })).toBe('第 7 行：too short');
    const plan = { rows: 1, create: 1, update: 0, unchanged: 0 } as ImportPlan;
    expect(summarize(plan)).toBe('1 行：新增 1 个，更新 0 个，保持不变 0 个。');
    expect(summarize({ rows: 2, create: 0, update: 1, unchanged: 1, links_added: 1 } as ImportPlan)).toBe('2 行：新增 0 个，更新 1 个，保持不变 1 个；新增 1 个链接。');
  });
});

describe('import links', () => {
  it('counts and describes link changes, and sends the option', async () => {
    expect(linkCounts(2, 1, 0)).toBe('新增 2 个链接，移动 1 个');
    expect(linkCounts(0, 0, 1)).toBe('移除 1 个');
    expect(linkCounts()).toBe('');
    expect(describeLinkChange({ row: 3, change: 'move', asset: 'Bin B1', label: 'contains', other: 'M3 screws' })).toBe('移动：Bin B1 contains M3 screws（第 3 行）');
    expect(describeLinkChange({ change: 'add', asset: 'Drill', label: 'used with', other: 'Bits' })).toBe('新增：Drill used with Bits');
    expect(describeLinkChange({ change: 'remove', asset: 'Drill', label: 'used with', other: 'Bits' })).toBe('移除：Drill used with Bits');
    const form = importForm(new File(['x'], 'a.csv'), ['links'], true);
    expect(form.get('remove_links')).toBe('true');
    expect(importForm(new File(['x'], 'a.csv'), ['links']).get('remove_links')).toBeNull();
    expect(importForm(new File(['x'], 'a.csv'), ['name'], false, '', true).get('confirm')).toBe('true');
    expect(importForm(new File(['x'], 'a.csv'), ['name']).get('confirm')).toBeNull();
  });
});
