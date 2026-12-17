import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import AssetPage from './AssetPage.svelte';
import { fakeApi } from '../../test/fetch';
import { session } from '../../lib/session.svelte';
import type { AssetEvent, AssetWithDetails, Condition } from '../../lib/models';

const withStock = (quantity: number, low: boolean): AssetWithDetails => ({
  asset: {
    id: 'a1',
    name: 'M3 screws',
    created_at: '',
    updated_at: '',
    condition: 'ok',
    condition_note: '',
    stock: { quantity, unit: 'pcs', low_stock_threshold: 50, is_running_low: low },
  },
  categories: [],
  generator_keys: [],
  field_values: {},
  effective_fields: [],
  lendable: false,
  weighed: false,
  loan: null,
  links: [],
  location: [],
  suggested_relation_type_ids: [],
  scopes: ['default'],
  scan_template: { template_id: 'default' },
  label_template: { template_id: '' },
  hooks: [],
  photos: [],
});

const used: AssetEvent = {
  id: 'e1',
  kind: 'asset.quantity_changed',
  created_at: '2026-10-14T10:00:00Z',
  payload: { trigger: 'manual', quantity: 40, change: -60, unit: 'pcs', actor: { id: 'u', email: 'ada@hackspace.org' } },
};

beforeEach(() => {
  session.permissions = ['assets.read', 'stock.record'];
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('AssetPage stock', () => {
  it('uses stock, shows the result and history, and reports running out', async () => {
    let quantity = 100;
    const { sent } = fakeApi({
      'GET /assets/a1': () => ({ asset: withStock(quantity, false) }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: quantity === 100 ? [] : [used] }),
      'POST /assets/a1/quantity': (body) => {
        const adjust = (body as { adjust: number }).adjust;
        if (quantity + adjust < 0) return { status: 409, body: { error: `not enough stock: ${quantity} left` } };
        quantity += adjust;
        return { asset: withStock(quantity, quantity < 50) };
      },
    });
    render(AssetPage, { params: { id: 'a1' } });

    expect(await screen.findByText(/剩余 100 pcs；低于 50 pcs 时自动标记/)).toBeTruthy();
    expect(screen.queryByRole('heading', { name: '历史记录' })).toBeNull();
    await fireEvent.input(screen.getByLabelText('数量（pcs）'), { target: { value: '60' } });
    await fireEvent.click(screen.getByRole('button', { name: '领用' }));

    expect(await screen.findByText('已领用 60 pcs。')).toBeTruthy();
    expect(screen.getByText('库存偏低。')).toBeTruthy();
    expect(screen.getByText(/剩余 40 pcs/)).toBeTruthy();
    expect(await screen.findByText('已领用 60 pcs；剩余 40 pcs')).toBeTruthy();
    expect(screen.getByText(/· 未命名用户/)).toBeTruthy();
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({ adjust: -60 });

    await fireEvent.click(screen.getByRole('button', { name: '领用' }));
    expect(await screen.findByText(/not enough stock: 40 left/)).toBeTruthy();

    await fireEvent.input(screen.getByLabelText('数量（pcs）'), { target: { value: '0' } });
    await fireEvent.click(screen.getByRole('button', { name: '增加' }));
    expect(await screen.findByText(/请输入不小于 1 的整数/)).toBeTruthy();
    expect(sent.filter((r) => r.method === 'POST')).toHaveLength(2);
  });

  it('hides the stock actions from people who cannot record stock, even if they edit assets', async () => {
    session.permissions = ['assets.read', 'assets.write'];
    fakeApi({
      'GET /assets/a1': () => ({ asset: withStock(5, true) }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
    });
    render(AssetPage, { params: { id: 'a1' } });
    expect(await screen.findByText('库存偏低。')).toBeTruthy();
    expect(screen.queryByRole('button', { name: '领用' })).toBeNull();
    expect(screen.queryByRole('button', { name: '标记为已补货' })).toBeNull();
    expect(screen.getByRole('link', { name: '编辑' })).toBeTruthy();
    // Its sheet, for anyone who reads it.
    expect(screen.getByRole('link', { name: '资产单 PDF' }).getAttribute('href')).toBe('/api/v1/assets/a1/sheet.pdf');
  });
});

describe('AssetPage history', () => {
  it('lists what each edit changed, and pages back through older events', async () => {
    const edited: AssetEvent = {
      id: 'e2',
      kind: 'asset.edited',
      created_at: '2026-10-15T10:00:00Z',
      payload: {
        trigger: 'manual',
        actor: { id: 'u', email: 'ada@hackspace.org', name: 'Ada Lovelace' },
        changes: [{ what: 'name', from: 'Screws', to: 'M3 screws' }, { what: 'category', key: 'c1', to: 'Fixings' }],
      },
    };
    const created: AssetEvent = { id: 'e0', kind: 'asset.created', created_at: '2026-10-13T10:00:00Z', payload: { trigger: 'import' } };
    const { fetchMock } = fakeApi({
      'GET /assets/a1': () => ({ asset: withStock(40, true) }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => {
        const older = String(fetchMock.mock.calls.at(-1)![0]).endsWith('?before=e1');
        return older ? { events: [created], more: false } : { events: [edited, used], more: true };
      },
    });
    render(AssetPage, { params: { id: 'a1' } });

    expect(await screen.findByText('已编辑')).toBeTruthy();
    expect(screen.getByText('名称：Screws → M3 screws')).toBeTruthy();
    expect(screen.getByText('已加入 Fixings')).toBeTruthy();
    // By name, never by email.
    expect(screen.getByText(/· Ada Lovelace$/)).toBeTruthy();
    expect(screen.getByText(/· 未命名用户$/)).toBeTruthy();
    expect(screen.queryByText(/hackspace.org/)).toBeNull();
    expect(screen.queryByText('由导入创建')).toBeNull();

    await fireEvent.click(screen.getByRole('button', { name: '显示更早' }));
    expect(await screen.findByText('由导入创建')).toBeTruthy();
    expect(screen.getByText('已领用 60 pcs；剩余 40 pcs')).toBeTruthy();
    expect(screen.queryByRole('button', { name: '显示更早' })).toBeNull();
  });
});

describe('AssetPage archived', () => {
  it('offers only a restore, and says which codes another asset took', async () => {
    session.permissions = ['assets.read', 'assets.write', 'stock.record', 'assets.delete', 'labels.print'];
    const archived: AssetWithDetails = { ...withStock(40, false), asset: { ...withStock(40, false).asset, archived_at: '2026-10-15T10:00:00Z' } };
    const restored: AssetEvent = {
      id: 'e3',
      kind: 'asset.restored',
      created_at: '2026-10-15T11:00:00Z',
      payload: { trigger: 'manual', changes: [{ what: 'code', key: 'qr', label: 'QR Code', from: 'S-1' }] },
    };
    let restoredYet = false;
    const { sent } = fakeApi({
      'GET /assets/a1': () => ({ asset: archived }),
      'GET /generators': () => ({ generators: [{ type: 'qr', name: 'QR Code', error_correction_levels: [], code_rules: '', printable: true }] }),
      'GET /assets/a1/history': () => ({ events: restoredYet ? [restored] : [] }),
      'GET /templates': () => ({ templates: [] }),
      'GET /printers': () => ({ printers: [] }),
      'POST /assets/a1/restore': () => {
        restoredYet = true;
        return { asset: withStock(40, false), skipped_codes: [{ asset_id: 'a1', generator_type: 'qr', assigned_code: 'S-1' }] };
      },
    });
    render(AssetPage, { params: { id: 'a1' } });

    expect(await screen.findByText(/^已于 .*归档。其编号已释放/)).toBeTruthy();
    expect(screen.queryByRole('link', { name: '编辑' })).toBeNull();
    expect(screen.queryByRole('button', { name: '归档' })).toBeNull();
    expect(screen.queryByRole('button', { name: '领用' })).toBeNull();
    expect(screen.queryByRole('region', { name: 'Labels' })).toBeNull();

    await fireEvent.click(screen.getByRole('button', { name: '恢复' }));
    expect(await screen.findByText('已恢复。其他资产已占用 二维码 S-1，因此这些编号未能取回。')).toBeTruthy();
    expect(await screen.findByText('未取回 二维码 S-1：已被其他资产占用')).toBeTruthy();
    expect(screen.queryByText(/其编号已释放/)).toBeNull();
    expect(screen.getByRole('link', { name: '编辑' })).toBeTruthy();
    expect(screen.getByRole('button', { name: '领用' })).toBeTruthy();
    expect(sent.filter((r) => r.method === 'POST').map((r) => r.path)).toEqual(['/assets/a1/restore']);
  });
});

describe('AssetPage condition', () => {
  const broken = (asset: AssetWithDetails, condition: Condition, note: string): AssetWithDetails => ({
    ...asset,
    asset: { ...asset.asset, condition, condition_note: note },
  });

  it('lets a member report a problem but not clear it', async () => {
    session.permissions = ['assets.read', 'assets.report'];
    let current = withStock(5, false);
    const { sent } = fakeApi({
      'GET /assets/a1': () => ({ asset: current }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
      'PUT /assets/a1/condition': (body) => {
        const b = body as { condition: Condition; note: string };
        current = broken(current, b.condition, b.note);
        return { asset: current, changed: true };
      },
    });
    render(AssetPage, { params: { id: 'a1' } });
    await fireEvent.click(await screen.findByRole('button', { name: '报告问题' }));
    await fireEvent.click(screen.getByRole('radio', { name: /已停用，请勿使用/ }));
    await fireEvent.input(screen.getByLabelText('哪里有问题？'), { target: { value: 'Chuck slips' } });
    await fireEvent.click(screen.getByRole('button', { name: '提交报告' }));

    expect(await screen.findByText('已报告：已停用。')).toBeTruthy();
    // Reported, it offers to update the problem rather than report one.
    expect(screen.getByRole('button', { name: '更新问题' })).toBeTruthy();
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ condition: 'out_of_service', note: 'Chuck slips' });
    expect(screen.getByText('已停用')).toBeTruthy();
    expect(screen.getByText('Chuck slips')).toBeTruthy();
    expect(screen.queryByRole('button', { name: '标记为正常' })).toBeNull();
  });

  it('lets someone who edits assets mark it working again', async () => {
    session.permissions = ['assets.read', 'assets.write'];
    let current = broken(withStock(5, false), 'needs_maintenance', 'Blunt');
    const { sent } = fakeApi({
      'GET /assets/a1': () => ({ asset: current }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
      'PUT /assets/a1/condition': () => {
        current = broken(current, 'ok', '');
        return { asset: current, changed: true };
      },
    });
    render(AssetPage, { params: { id: 'a1' } });
    expect(await screen.findByText('需维修')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: '标记为正常' }));
    expect(await screen.findByText('已标记为正常。')).toBeTruthy();
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ condition: 'ok' });
    expect(screen.queryByText('需维修')).toBeNull();
  });
});

describe('AssetPage scopes', () => {
  it('offers what the reader holds in the asset’s scopes, and names them', async () => {
    session.permissions = ['assets.read', 'tools:assets.write', 'tools:stock.record'];
    const inScope = (scopes: string[]) => ({ ...withStock(10, false), scopes });

    fakeApi({
      'GET /assets/a1': () => ({ asset: inScope(['tools']) }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
    });
    render(AssetPage, { params: { id: 'a1' } });
    expect(await screen.findByRole('link', { name: '编辑' })).toBeTruthy();
    expect(screen.getByRole('button', { name: '领用' })).toBeTruthy();
    expect(screen.getByText('权限范围').nextElementSibling!.textContent).toBe('tools');
    cleanup();
    vi.unstubAllGlobals();

    fakeApi({
      'GET /assets/a1': () => ({ asset: inScope(['default']) }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
    });
    render(AssetPage, { params: { id: 'a1' } });
    await screen.findByRole('heading', { name: 'M3 screws' });
    expect(screen.queryByRole('link', { name: '编辑' })).toBeNull();
    expect(screen.queryByRole('button', { name: '领用' })).toBeNull();
    // The default scope alone is not worth naming.
    expect(screen.queryByText('Scopes')).toBeNull();
  });
});

describe('AssetPage, signed out', () => {
  it('asks a visitor to sign in to see an asset that is not public, rather than saying it does not exist', async () => {
    session.user = null;
    fakeApi({
      'GET /assets/a1': () => ({ status: 404, body: { error: 'Asset not found' } }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ status: 404, body: { error: 'Asset not found' } }),
    });
    render(AssetPage, { params: { id: 'a1' } });
    expect(await screen.findByRole('heading', { name: '登录后查看此资产', level: 1 })).toBeTruthy();
    expect(screen.queryByText('Asset not found')).toBeNull();
  });
});

describe('AssetPage kept values', () => {
  it('names values kept from former categories by their fields, and by key once a field is gone (#171)', async () => {
    const kept = { ...withStock(5, false), field_values: { old_shelf: 'B2', gone: 'x' } };
    fakeApi({
      'GET /assets/a1': () => ({ asset: kept }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
      'GET /fields': () => ({ fields: [{ id: 'f1', key: 'old_shelf', label: 'Old shelf', validation_type: 'text', created_at: '', updated_at: '' }] }),
    });
    render(AssetPage, { params: { id: 'a1' } });
    const shelf = await screen.findByText('Old shelf');
    expect(shelf.tagName).toBe('DT');
    expect(shelf.nextElementSibling!.textContent).toBe('B2');
    expect(screen.queryByText('old_shelf')).toBeNull();
    expect(screen.getByText('gone').classList.contains('font-mono')).toBe(true);
  });
});

describe('AssetPage purchase', () => {
  const page = (purchase: AssetWithDetails['purchase']) => {
    fakeApi({
      'GET /assets/a1': () => ({ asset: { ...withStock(5, false), purchase } }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
    });
    render(AssetPage, { params: { id: 'a1' } });
  };

  it('shows where it came from, linking its vendor and invoice', async () => {
    page({
      vendor_id: 'v1', vendor_name: 'Acme', order_date: '2026-01-05', received_date: '2026-01-09', warranty_end: '2099-01-09',
      price: '129.99', currency: 'GBP', order_number: 'PO-17', invoice_attachment_id: 'inv', invoice_name: 'invoice.pdf',
    });
    const section = (await screen.findByRole('heading', { name: '采购' })).closest('section')!;
    expect(section.textContent).toContain('129.99 GBP');
    expect(section.textContent).toContain('PO-17');
    expect(section.textContent).toContain('到期 2099-01-09');
    expect(screen.getByRole('link', { name: 'Acme' }).getAttribute('href')).toBe('/vendors/v1');
    expect(screen.getByRole('link', { name: 'invoice.pdf' }).getAttribute('href')).toBe('/api/v1/assets/a1/attachments/inv');
  });

  it('says when its price is hidden', async () => {
    page({ vendor_id: '', vendor_name: '', order_date: '2026-01-05', received_date: '', warranty_end: '', prices_hidden: true });
    expect(await screen.findByText(/其价格、订单号和发票已隐藏/)).toBeTruthy();
    expect(screen.queryByText('Price')).toBeNull();
  });

  it('has no section when nothing is recorded and it cannot be edited', async () => {
    page({ vendor_id: '', vendor_name: '', order_date: '', received_date: '', warranty_end: '' });
    await screen.findByText(/剩余 5 pcs/);
    expect(screen.queryByRole('heading', { name: '采购' })).toBeNull();
  });
});

describe('AssetPage contracts', () => {
  const page = (contracts: AssetWithDetails['contracts'], categories: AssetWithDetails['categories'] = []) => {
    fakeApi({
      'GET /assets/a1': () => ({ asset: { ...withStock(5, false), contracts, categories } }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
    });
    render(AssetPage, { params: { id: 'a1' } });
  };
  const cover = { id: 'k1', name: 'Upkeep', kind: 'maintenance' as const, vendor_id: 'v1', vendor_name: 'Acme', reference: 'MA-9', start_date: '', end_date: '2099-06-30', auto_renews: false };

  it('says what covers it, linking each contract', async () => {
    page([cover, { ...cover, id: 'k2', name: 'Old lease', kind: 'lease', end_date: '2001-05-31', category_id: 'c1' }], [
      { id: 'c1', name: 'Lasers', parent_id: null, color_hex: '#000000', is_consumable: false, unit: '', is_lendable: false, is_running_low: false, created_at: '', updated_at: '' },
    ]);
    const list = await screen.findByRole('list', { name: '涵盖此资产的合同' });
    const now = screen.getByRole('link', { name: '与 Acme 签有维护合同，有效期至 2099 年 6 月' });
    expect(now.getAttribute('href')).toBe('/contracts/k1');
    expect(screen.getByRole('link', { name: '与 Acme 的租赁合同已于 2001 年 5 月结束' }).getAttribute('href')).toBe('/contracts/k2');
    expect(list.textContent).toContain('Upkeep · MA-9');
    expect(list.textContent).toContain('通过 Lasers');
  });

  it('has no section when nothing covers it', async () => {
    page([]);
    await screen.findByText(/剩余 5 pcs/);
    expect(screen.queryByRole('heading', { name: '合同' })).toBeNull();
  });
});

describe('AssetPage pools', () => {
  const inPool = (quantity: number, there: number): AssetWithDetails => ({
    ...withStock(quantity, false),
    counts_in: [{ category_id: 'bolts', category_name: 'M5 bolts', through_id: 'drawer', through_name: 'Workshop drawer' }],
    pools: [{
      category_id: 'bolts', name: 'M5 bolts', unit: 'pcs', low_stock_threshold: 200, total: quantity + there,
      places: [
        { asset_id: 'a1', name: 'M3 screws', quantity, location: [] },
        { asset_id: 'bay', name: 'Bay bin', quantity: there, location: [{ id: 'room', name: 'Laser bay' }] },
      ],
    }],
  });

  it('says what it counts in through links, and where else the stock is', async () => {
    fakeApi({
      'GET /assets/a1': () => ({ asset: inPool(140, 300) }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
    });
    render(AssetPage, { params: { id: 'a1' } });
    const counts = await screen.findByRole('list', { name: '计入' });
    expect(counts.textContent?.replace(/\s+/g, ' ').trim()).toBe('M5 bolts （经由 Workshop drawer）');
    expect(screen.getByText('M5 bolts：440 pcs（阈值 200 pcs）')).toBeTruthy();
    const where = screen.getByRole('list', { name: 'M5 bolts 存放在哪里' });
    expect(within(where).getAllByRole('listitem').map((li) => li.textContent?.replace(/\s+/g, ' ').trim())).toEqual(['此处 140 pcs', 'Laser bay（Bay bin）：300 pcs']);
    expect(screen.getByRole('link', { name: 'Laser bay' }).getAttribute('href')).toBe('/assets/bay');
  });

  it('moves stock to it from another place, refusing more than there is', async () => {
    let here = 0;
    let there = 300;
    const { sent } = fakeApi({
      'GET /assets/a1': () => ({ asset: inPool(here, there) }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
      'POST /assets/bay/move': (body) => {
        const n = (body as { amount: number }).amount;
        if (n > there) return { status: 409, body: { error: `not enough stock: ${there} left` } };
        there -= n;
        here += n;
        return { from: {}, to: {} };
      },
    });
    render(AssetPage, { params: { id: 'a1' } });
    await fireEvent.click(await screen.findByRole('button', { name: '移到其他位置' }));
    const form = screen.getByRole('form', { name: '移到其他位置' });
    await fireEvent.click(screen.getByLabelText('从别处移到这里'));
    await fireEvent.change(screen.getByLabelText('位置'), { target: { value: 'bay' } });
    await fireEvent.input(screen.getByLabelText('移动数量（pcs）'), { target: { value: '400' } });
    await fireEvent.submit(form);
    expect(await screen.findByText(/not enough stock: 300 left/)).toBeTruthy();
    await fireEvent.input(screen.getByLabelText('移动数量（pcs）'), { target: { value: '100' } });
    await fireEvent.submit(form);
    expect(await screen.findByText('已从 Laser bay 移入 100 pcs。')).toBeTruthy();
    expect(sent.filter((r) => r.method === 'POST').at(-1)!.body).toEqual({ to: 'a1', amount: 100 });
    expect(screen.getByText('M5 bolts：300 pcs（阈值 200 pcs）')).toBeTruthy();
  });

  it('offers no move to those who cannot record stock', async () => {
    session.permissions = ['assets.read'];
    fakeApi({
      'GET /assets/a1': () => ({ asset: inPool(140, 300) }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
    });
    render(AssetPage, { params: { id: 'a1' } });
    expect(await screen.findByText('M5 bolts：440 pcs（阈值 200 pcs）')).toBeTruthy();
    expect(screen.queryByRole('button', { name: '移到其他位置' })).toBeNull();
  });
});

describe('AssetPage person fields', () => {
  const personField = (key: string, label: string) => ({
    field: { id: key, key, label, validation_type: 'person' as const, options: null, created_at: '', updated_at: '' },
    is_required: false,
  });

  it('names people by name, marking those who left, and says someone is set without saying who', async () => {
    const asset: AssetWithDetails = {
      ...withStock(5, false),
      effective_fields: [personField('keeper', 'Keeper'), personField('trained', 'Trained'), personField('ask', 'Ask about it')],
      field_values: { keeper: 'u1', trained: 'u2' },
      people: { u1: { id: 'u1', name: 'Ada', inactive: true }, u2: { id: 'u2', name: 'Cy', no_account: true } },
      hidden_people: { trained: 1, ask: 1 },
    };
    fakeApi({
      'GET /assets/a1': () => ({ asset }),
      'GET /generators': () => ({ generators: [] }),
      'GET /assets/a1/history': () => ({ events: [] }),
    });
    render(AssetPage, { params: { id: 'a1' } });
    const keeper = await screen.findByText('Keeper');
    expect(keeper.nextElementSibling!.textContent!.trim()).toBe('Ada（已不再活跃）');
    expect(screen.getByText('Trained').nextElementSibling!.textContent!.trim()).toBe('Cy（无账号）, 另一位');
    expect(screen.getByText('Ask about it').nextElementSibling!.textContent!.trim()).toBe('一位');
    expect(document.body.textContent).not.toContain('u1');
  });
});
