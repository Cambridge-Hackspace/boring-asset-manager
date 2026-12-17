import { describe, expect, it } from 'vitest';
import { amount, assetPayload, contentsOf, placeLink, placeOf, describeChange, describeEvent, dueDate, endOfDay, errorTarget, inputType, isWebURL, keptValues, linkChoices, stockDraft, stockPayload } from './assets';
import type { AssetChange, AssetEvent, AssetStock, EffectiveField, RelationType } from './models';

const ef = (key: string, required = false): EffectiveField => ({
  field: { id: key, key, label: key, validation_type: 'text', created_at: '', updated_at: '' },
  is_required: required,
});

describe('asset form helpers', () => {
  it('maps field types to inputs', () => {
    expect(inputType('number')).toBe('number');
    expect(inputType('date')).toBe('date');
    expect(inputType('url')).toBe('url');
    expect(inputType('text')).toBe('text');
  });

  it('sends every effective field and only non-blank codes', () => {
    const body = assetPayload(
      { name: ' Drill ', categoryIds: ['tools'], codes: { qr: ' D-1 ', code128: '  ' }, values: { serial: ' 42 ', old: 'x' } },
      [ef('serial'), ef('notes')],
    );
    expect(body).toEqual({
      name: 'Drill',
      category_ids: ['tools'],
      generator_keys: [{ generator_type: 'qr', assigned_code: 'D-1' }],
      field_values: { serial: '42', notes: '' },
    });
  });

  it('sends empty lists so they clear', () => {
    expect(assetPayload({ name: 'x', categoryIds: [], codes: {}, values: {} }, [])).toMatchObject({ category_ids: [], generator_keys: [] });
  });

  it("sends its own icon only when the draft says, null for its categories'", () => {
    expect(assetPayload({ name: 'x', categoryIds: [], codes: {}, values: {} }, [])).not.toHaveProperty('icon_name');
    expect(assetPayload({ name: 'x', categoryIds: [], codes: {}, values: {}, icon: 'crate' }, [])).toMatchObject({ icon_name: 'crate' });
    expect(assetPayload({ name: 'x', categoryIds: [], codes: {}, values: {}, icon: '' }, [])).toMatchObject({ icon_name: null });
  });

  it('lists values kept from former categories', () => {
    expect(keptValues({ serial: '42', old: 'x', blank: '' }, [ef('serial')])).toEqual([{ key: 'old', value: 'x' }]);
  });

  it('names kept values by their field, where it still exists', () => {
    const fields = [{ ...ef('old').field, label: 'Old shelf' }];
    expect(keptValues({ old: 'x', gone: 'y' }, [], fields)).toEqual([
      { key: 'old', label: 'Old shelf', value: 'x' },
      { key: 'gone', value: 'y' },
    ]);
  });

  it('finds the input a server error is about', () => {
    expect(errorTarget('required field "Serial" (serial) is missing', [ef('serial')], ['qr'])).toBe('field:serial');
    expect(errorTarget('a generator code of this type is already assigned to another active asset (qr: D-1)', [], ['qr', 'micro_qr'])).toBe('code:qr');
    expect(errorTarget('numeric micro_qr capacity is 1-35 digits (got 40)', [], ['qr', 'micro_qr'])).toBe('code:micro_qr');
    expect(errorTarget('something else', [ef('serial')], ['qr'])).toBeNull();
  });
});

describe('isWebURL', () => {
  it('only accepts http and https', () => {
    expect(isWebURL('https://example.com/manual.pdf')).toBe(true);
    expect(isWebURL('http://10.0.0.1')).toBe(true);
    expect(isWebURL('javascript:alert(1)')).toBe(false);
    expect(isWebURL('data:text/html,hi')).toBe(false);
    expect(isWebURL('not a url')).toBe(false);
  });
});

describe('stock', () => {
  const stock: AssetStock = { quantity: 40, unit: 'g', low_stock_threshold: 50, is_running_low: true };

  it('starts counting with the quantity given, or 0', () => {
    expect(stockPayload({ counted: true, quantity: 200, unit: ' pcs ', threshold: 50 })).toEqual({
      quantity: 200,
      unit: 'pcs',
      low_stock_threshold: 50,
    });
    expect(stockPayload({ counted: true, quantity: null, unit: '', threshold: null })).toEqual({
      quantity: 0,
      unit: '',
      low_stock_threshold: null,
    });
  });

  it('sends a quantity on edit only when it was changed', () => {
    expect(stockPayload({ ...stockDraft(stock), unit: 'kg' }, stock)).toEqual({ unit: 'kg', low_stock_threshold: 50 });
    expect(stockPayload({ ...stockDraft(stock), quantity: null }, stock)).toEqual({ unit: 'g', low_stock_threshold: 50 });
    expect(stockPayload({ ...stockDraft(stock), quantity: 7 }, stock)).toEqual({ quantity: 7, unit: 'g', low_stock_threshold: 50 });
  });

  it('stops counting only an asset that was counted', () => {
    expect(stockPayload({ ...stockDraft(stock), counted: false }, stock)).toBeNull();
    expect(stockPayload(stockDraft(null), null)).toBeUndefined();
    const body = assetPayload({ name: 'Drill', categoryIds: [], codes: {}, values: {}, stock: stockDraft(null) }, []);
    expect('stock' in body).toBe(false);
  });

  it('treats a blank or zero threshold as none', () => {
    expect(stockPayload({ counted: true, quantity: 1, unit: '', threshold: 0 })!.low_stock_threshold).toBeNull();
  });

  it('describes quantities and history', () => {
    expect(amount(3, '')).toBe('3');
    expect(amount(3, 'pcs')).toBe('3 pcs');
    const event = (kind: string, payload: Partial<AssetEvent['payload']>): AssetEvent => ({
      id: 'e', kind, created_at: '', payload: { trigger: 'manual', ...payload },
    });
    expect(describeEvent(event('asset.quantity_changed', { quantity: 200, unit: 'pcs' }))).toBe('开始计数：200 pcs');
    const move = { from: { id: 'a', name: 'Bay bin' }, to: { id: 'b', name: 'Drawer bin' } };
    expect(describeEvent(event('asset.quantity_changed', { quantity: 200, change: -100, unit: 'pcs', move }))).toBe('已将 100 pcs 移到 Drawer bin；剩余 200 pcs');
    expect(describeEvent(event('asset.quantity_changed', { quantity: 240, change: 100, unit: 'pcs', move }))).toBe('已从 Bay bin 移入 100 pcs；现有 240 pcs');
    expect(describeEvent(event('comment.added', { comment: { id: 'c', on: 'asset', text: 'Belt   ordered' } }))).toBe('评论：“Belt ordered”');
    expect(describeEvent(event('comment.added', { comment: { id: 'c', on: 'loan', loan_id: 'l', text: 'x' } }))).toBe('评论了其借出记录：“x”');
    expect(describeEvent(event('comment.edited', { comment: { id: 'c', on: 'filing', flow: { slug: 'leave', name: 'Leave it' } } }))).toBe('评论文本已编辑（归档记录：Leave it）');
    expect(describeChange({ what: 'comment', from: 'old', to: 'new' }, 'comment.edited')).toBe('原为“old”，现为“new”');
    expect(describeChange({ what: 'comment', from: 'gone' }, 'comment.deleted')).toBe('原内容为“gone”');
    expect(describeEvent(event('asset.quantity_changed', { quantity: 40, change: -60, unit: 'g' }))).toBe('已领用 60 g；剩余 40 g');
    expect(describeEvent(event('asset.quantity_changed', { quantity: 70, change: 30 }))).toBe('已增加 30；现有 70');
    expect(describeEvent(event('asset.running_low', { trigger: 'threshold', quantity: 40, threshold: 50, unit: 'g' }))).toBe(
      '库存偏低：低于阈值 50 g',
    );
    expect(describeEvent(event('asset.restocked', {}))).toBe('已标记为已补货');
    expect(describeEvent(event('asset.created', { trigger: 'import' }))).toBe('由导入创建');
    expect(describeEvent(event('asset.edited', {}))).toBe('已编辑');
    expect(describeEvent(event('asset.edited', { note: 'Merged Cy into Ada.' }))).toBe('Merged Cy into Ada');
    expect(describeChange({ what: 'person', key: 'keeper', label: 'Keeper', from: 'Cy', to: 'Ada' }, 'asset.edited')).toBe(
      describeChange({ what: 'field', key: 'keeper', label: 'Keeper', from: 'Cy', to: 'Ada' }, 'asset.edited'),
    );
    expect(describeEvent(event('asset.restored', {}))).toBe('已恢复');
    const condition = (to: string, note?: string) =>
      describeEvent(event('asset.condition_changed', { changes: [{ what: 'condition', from: 'ok', to }], note }));
    expect(condition('out_of_service', 'Chuck slips')).toBe('已报告：已停用：“Chuck slips”');
    expect(condition('needs_maintenance')).toBe('已报告：需要维修');
    expect(condition('ok')).toBe('已标记为正常');
    expect(describeChange({ what: 'condition', from: 'out_of_service', to: 'ok' }, 'asset.condition_changed')).toBe('状态从「已停用」改为「正常」');
    const printed = (label: NonNullable<AssetEvent['payload']['label']>) => describeEvent(event('asset.label_printed', { label }));
    expect(printed({ template: 'Shelf', printer: 'Front desk', copies: 1 })).toBe('已用 Front desk 打印其标签（Shelf）');
    expect(printed({ template: 'Shelf', printer: 'Front desk', copies: 3 })).toBe('已用 Front desk 打印3 个标签（Shelf）');
    expect(printed({ template: 'Tag', download: true, copies: 2 })).toBe('已下载2 个标签（Tag）');
    expect(printed({ template: 'Tag', printer: 'Workshop laser', material: 'Birch plywood, 3 mm', copies: 1 })).toBe('已用 Workshop laser 将标签雕刻在 Birch plywood, 3 mm 上（Tag）');
    expect(describeEvent(event('asset.hook', { hook: { key: 'identify', label: 'Identify' } }))).toBe('Identify 已触发');
    expect(describeEvent(event('asset.hook', { hook: { key: 'identify', label: 'Identify', trigger: 'event', cause: { id: 'e1', kind: 'asset.checked_out' } } }))).toBe('Identify 已触发（在借出时）');
    expect(describeEvent(event('asset.hook', { hook: { key: 'identify', label: 'Identify', trigger: 'schedule' } }))).toBe('Identify 按计划触发');
  });

  it('describes the changes an edit made', () => {
    const lines = (kind: string, ...changes: AssetChange[]) => changes.map((c) => describeChange(c, kind));
    expect(
      lines(
        'asset.edited',
        { what: 'name', from: 'Drill', to: 'Cordless drill' },
        { what: 'category', key: 'c1', to: 'Power tools' },
        { what: 'category', key: 'c2', from: 'Bench' },
        { what: 'field', key: 'serial', label: 'Serial', to: 'SN-1' },
        { what: 'field', key: 'serial', label: 'Serial', from: 'SN-1' },
        { what: 'code', key: 'qr', label: 'QR Code', from: 'D-1', to: 'D-2' },
        { what: 'stock', to: 'counted' },
        { what: 'unit', from: 'pcs', to: 'g' },
        { what: 'threshold', to: '5' },
      ),
    ).toEqual([
      '名称：Drill → Cordless drill',
      '已加入 Power tools',
      '已从 Bench 移除',
      'Serial：SN-1',
      'Serial：已移除 SN-1',
      '二维码：D-1 → D-2',
      '开始统计库存',
      '单位：pcs → g',
      '低库存阈值：5',
    ]);
    expect(lines('asset.archived', { what: 'code', key: 'qr', label: 'QR Code', from: 'S-1' })).toEqual(['已释放 二维码 S-1']);
    expect(
      lines(
        'asset.restored',
        { what: 'code', key: 'code128', label: 'Code 128', to: 'C-1' },
        { what: 'code', key: 'qr', label: 'QR Code', from: 'S-1' },
      ),
    ).toEqual(['已取回 Code 128 C-1', '未取回 二维码 S-1：已被其他资产占用']);
  });
});

describe('loans', () => {
  it('describes lending in history', () => {
    const event = (kind: string, payload: Partial<AssetEvent['payload']>): AssetEvent => ({ id: 'e', kind, created_at: '', payload: { trigger: 'manual', ...payload } });
    const bo = { id: 'u', email: 'bo@hackspace.org', name: 'Bo' };
    expect(describeEvent(event('asset.checked_out', { borrower: bo }))).toBe('已借给 Bo');
    // In the reader's own format, whatever their locale.
    expect(describeEvent(event('asset.checked_out', { borrower: bo, due_at: '2026-10-20T12:00:00Z' }))).toBe(`已借给 Bo，归还日期为 ${dueDate('2026-10-20T12:00:00Z')}`);
    expect(dueDate('2026-10-20T12:00:00Z')).toMatch(/20.*2026|2026.*20/);
    expect(describeEvent(event('asset.checked_in', { borrower: { id: 'u', email: 'bo@hackspace.org' } }))).toBe('已由 未命名用户 归还');
    expect(describeEvent(event('asset.overdue', { borrower: bo, due_at: '2026-10-20T12:00:00Z' }))).toBe(`已逾期：Bo 应于 ${dueDate('2026-10-20T12:00:00Z')} 归还`);
  });

  it('makes a loan due at the end of the chosen day, where the person is', () => {
    const due = new Date(endOfDay('2026-10-20'));
    expect([due.getFullYear(), due.getMonth(), due.getDate(), due.getHours(), due.getMinutes()]).toEqual([2026, 9, 20, 23, 59]);
  });
});

describe('links', () => {
  it('describes link changes from the asset whose history it is', () => {
    expect(describeChange({ what: 'link', label: 'contained in', to: 'Bin A3' }, 'asset.edited')).toBe('包含于：Bin A3');
    expect(describeChange({ what: 'link', label: 'contains', from: 'M3 screws' }, 'asset.edited')).toBe('不再包含：M3 screws');
  });

  it('offers each relation from both ends, suggested ones first', () => {
    const type = (id: string, name: string, inverse: string, symmetric = false): RelationType => ({
      id, name, inverse_name: inverse, is_symmetric: symmetric, is_single: false, is_location: false, is_followed: false, created_at: '', updated_at: '', link_count: 0,
    });
    const choices = linkChoices([type('c', 'contains', 'contained in'), type('u', 'used with', 'used with', true)], ['u']);
    expect(choices.map((c) => [c.label, c.outgoing, c.suggested])).toEqual([
      ['与…一起使用', true, true],
      ['包含', true, false],
      ['包含于', false, false],
    ]);
  });
});

describe('icons in history', () => {
  it('names the icon given, changed or dropped', () => {
    expect(describeChange({ what: 'icon', to: 'crate' }, 'asset.edited')).toBe('自有图标：crate');
    expect(describeChange({ what: 'icon', from: 'crate', to: 'crate-down' }, 'asset.edited')).toBe('自有图标：crate → crate-down');
    expect(describeChange({ what: 'icon', from: 'crate' }, 'asset.edited')).toBe("已移除自有图标 crate：恢复使用其分类的图标");
  });
});

describe('placements in history', () => {
  it('says where a thing was placed, moved or put back', () => {
    expect(describeChange({ what: 'place', label: 'Lab', to: '1, 2, 0' }, 'asset.edited')).toBe('已放入 Lab：1, 2, 0');
    expect(describeChange({ what: 'place', label: 'Lab', from: '1, 2, 0', to: '0, 2, 0.25' }, 'asset.edited')).toBe('在 Lab 中移动：1, 2, 0 → 0, 2, 0.25');
    expect(describeChange({ what: 'place', label: 'Lab', from: '1, 2, 0' }, 'asset.edited')).toBe('已放回 Lab 的其余位置');
  });
});

describe('photos in history', () => {
  it('names the photo added or removed', () => {
    expect(describeChange({ what: 'photo', key: 'p1', to: 'front.jpg' }, 'asset.edited')).toBe('已添加照片：front.jpg');
    expect(describeChange({ what: 'photo', key: 'p1', from: 'front.jpg' }, 'asset.edited')).toBe('已移除照片：front.jpg');
  });

  it('names the other attachments added or removed', () => {
    expect(describeChange({ what: 'attachment', key: 'a1', to: 'Manual' }, 'asset.edited')).toBe('已添加附件：Manual');
    expect(describeChange({ what: 'attachment', key: 'a1', from: 'Manual' }, 'asset.edited')).toBe('已移除附件：Manual');
  });
});

describe('where things are', () => {
  const contains = { id: 'c', is_location: true } as RelationType;
  const usedWith = { id: 'u', is_location: false } as RelationType;
  const link = (id: string, type_id: string, outgoing: boolean, asset: string) => ({ id, type_id, outgoing, label: '', asset: { id: asset, name: asset } });
  const box = {
    location: [{ id: 'room', name: 'Room' }, { id: 'shelf', name: 'Shelf A' }],
    links: [link('l1', 'c', false, 'shelf'), link('l2', 'c', true, 'drill'), link('l3', 'u', true, 'saw'), link('l4', 'c', true, 'bits')],
  };
  it('finds the place it is directly in, and the link that puts it there', () => {
    expect(placeOf(box)).toEqual({ id: 'shelf', name: 'Shelf A' });
    expect(placeLink(box, [contains, usedWith])?.id).toBe('l1');
    expect(placeOf({ location: [] })).toBeNull();
  });
  it('lists what it holds', () => {
    expect(contentsOf(box, [contains, usedWith]).map((l) => l.asset.id)).toEqual(['drill', 'bits']);
  });
});
