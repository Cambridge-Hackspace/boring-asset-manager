import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import VendorPage from './VendorPage.svelte';
import { fakeApi } from '../../test/fetch';
import { router } from '../../lib/router.svelte';
import { session } from '../../lib/session.svelte';
import type { Category, Scope, Vendor } from '../../lib/models';
import type { VendorEvent } from '../../lib/vendors';

const acme: Vendor = {
  id: 'v1',
  name: 'Acme',
  website: 'https://acme.example',
  account_number: 'ACC-42',
  address: '1 High Street\nCambridge',
  notes: 'Ask for **trade** prices. [Price list](https://acme.example/prices) <script>alert(1)</script> [Bad](javascript:alert`1`)',
  contacts: [
    { id: 'c1', name: 'Ada', role: 'sales', email: 'ada@acme.example', phone: '+44 1223 555010' },
    { id: 'c2', name: 'Bob', role: 'support', email: 'bob@acme.example', phone: '' },
  ],
  scope_ids: ['w'],
  created_at: '',
  updated_at: '',
};
const cat = (id: string, name: string, vendorIds: string[] = []): Category => ({
  id, name, parent_id: null, color_hex: '#1d4ed8', is_consumable: true, unit: '', is_lendable: false, is_running_low: false, vendor_ids: vendorIds, created_at: '', updated_at: '',
});
const scopes: Scope[] = [
  { id: 'd', name: 'default', created_at: '', reserved: true, category_count: 0, role_count: 0, assignment_count: 0 },
  { id: 'w', name: 'workshop', created_at: '', reserved: false, category_count: 1, role_count: 0, assignment_count: 0 },
  { id: 'k', name: 'kitchen', created_at: '', reserved: false, category_count: 0, role_count: 0, assignment_count: 0 },
];
const events: VendorEvent[] = [
  { id: 'e2', kind: 'vendor.edited', created_at: '2026-11-05T10:00:00Z', payload: { actor: { id: 'u1', email: 'ada@example.org', name: 'Ada' }, changes: [{ what: 'account_number', from: 'ACC-1', to: 'ACC-42' }, { what: 'notes' }] } },
  { id: 'e1', kind: 'vendor.created', created_at: '2026-11-04T10:00:00Z', payload: { changes: [{ what: 'name', to: 'Acme' }] } },
];

// Opens the page at a tab, as a link to it would.
function at(tab: string) {
  history.replaceState(null, '', tab ? `/?tab=${tab}` : '/');
  router.path = location.pathname;
  router.search = location.search;
}

beforeEach(() => {
  session.permissions = ['assets.read'];
  at('');
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function api(canManage: boolean, extra: Record<string, (b: unknown) => unknown> = {}) {
  return fakeApi({
    'GET /vendors/v1': () => ({ vendor: acme, can_manage: canManage }),
    'GET /vendors/v1/history': () => ({ events, more: false }),
    'GET /vendors/v1/attachments': () => ({ attachments: [], limits: { max_file_bytes: 1, max_image_bytes: 1, max_per_object: 3, allowed_types: [] } }),
    'GET /categories': () => ({ categories: [cat('paint', 'Paint', ['v1']), cat('glue', 'Glue', ['v2']), cat('tape', 'Tape', ['v2', 'v1'])] }),
    'GET /scopes': () => ({ scopes }),
    ...extra,
  });
}

describe('VendorPage', () => {
  it('shows its details, contacts, safe notes and the categories it is preferred for', async () => {
    api(false);
    render(VendorPage, { params: { id: 'v1' } });
    const tabs = await screen.findByRole('navigation', { name: '供应商页面分区' });
    // Those who do not manage vendors, categories or users see no scopes.
    expect(within(tabs).getAllByRole('link').map((a) => a.textContent?.trim())).toEqual(['详情', '采购目录', '资产', '合同', '订单', '附件', '历史记录']);

    const site = screen.getByRole('link', { name: 'https://acme.example' });
    expect([site.getAttribute('href'), site.getAttribute('rel'), site.getAttribute('target')]).toEqual(['https://acme.example', 'noopener noreferrer', '_blank']);
    expect(screen.getByText('ACC-42')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'ada@acme.example' }).getAttribute('href')).toBe('mailto:ada@acme.example');
    expect(screen.getByRole('link', { name: '+44 1223 555010' }).getAttribute('href')).toBe('tel:+441223555010');

    // Notes are Markdown, with nothing written becoming markup or a script link.
    const notes = screen.getByRole('heading', { name: '备注' }).closest('section')!;
    expect(within(notes).getByText('trade').tagName).toBe('STRONG');
    expect(within(notes).getByRole('link', { name: 'Price list' }).getAttribute('href')).toBe('https://acme.example/prices');
    expect(within(notes).queryByRole('link', { name: 'Bad' })).toBeNull();
    expect(notes.querySelector('script')).toBeNull();
    expect(notes.textContent).toContain('<script>alert(1)</script>');

    const preferred = screen.getByRole('heading', { name: '优先用于' }).closest('section')!;
    expect(within(preferred).getAllByRole('link').map((a) => a.textContent?.trim())).toEqual(['Paint', 'Tape']);
    // Only those who may change it are offered to.
    expect(screen.queryByRole('button', { name: '编辑' })).toBeNull();
    expect(screen.queryByRole('button', { name: '删除' })).toBeNull();
  });

  it('shows its history, as an asset’s', async () => {
    api(false);
    at('history');
    render(VendorPage, { params: { id: 'v1' } });
    const section = (await screen.findByRole('heading', { name: '历史记录' })).closest('section')!;
    const items = within(section).getAllByRole('listitem');
    expect(items[0]!.textContent).toContain('已编辑');
    expect(items[0]!.textContent).toContain('账户编号：ACC-1 → ACC-42');
    expect(items[0]!.textContent).toContain('备注已更改');
    expect(items[0]!.textContent).toContain('Ada');
    expect(section.textContent).toContain('名称：Acme');
  });

  it('edits its details and contacts: adding, reordering and removing them, keeping their IDs', async () => {
    session.permissions = ['assets.read', 'vendors.manage'];
    const { sent } = api(true, { 'PUT /vendors/v1': (body) => ({ vendor: { ...acme, ...(body as object) } }) });
    render(VendorPage, { params: { id: 'v1' } });
    await fireEvent.click(await screen.findByRole('button', { name: '编辑' }));
    await fireEvent.input(screen.getByLabelText('账户编号（可选）'), { target: { value: 'ACC-43' } });
    expect(await screen.findByText(/尚未保存：详情/)).toBeTruthy();

    await fireEvent.click(screen.getByRole('button', { name: '添加联系人' }));
    const form = screen.getByRole('form', { name: '其详情' });
    const names = () => within(form).getAllByLabelText('名称').slice(1) as HTMLInputElement[];
    await fireEvent.input(names()[2]!, { target: { value: 'Cy' } });
    await fireEvent.click(screen.getByRole('button', { name: '上移 Cy' }));
    await fireEvent.click(screen.getByRole('button', { name: '移除 Ada' }));
    expect(names().map((n) => n.value)).toEqual(['Cy', 'Bob']);

    await fireEvent.submit(screen.getByRole('button', { name: '保存' }));
    await screen.findByText('已保存。');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({
      name: 'Acme',
      website: 'https://acme.example',
      account_number: 'ACC-43',
      address: '1 High Street\nCambridge',
      notes: acme.notes,
      contacts: [
        { name: 'Cy', role: '', email: '', phone: '' },
        { id: 'c2', name: 'Bob', role: 'support', email: 'bob@acme.example', phone: '' },
      ],
      scope_ids: ['w'],
    });
    // Saved, it shows as it is again.
    expect(screen.queryByRole('form', { name: '其详情' })).toBeNull();
    expect(screen.queryByText(/尚未保存/)).toBeNull();
  });

  it('puts it in scopes, leaving the default out, and saves them alone', async () => {
    session.permissions = ['assets.read', 'vendors.manage'];
    const { sent } = api(true, { 'PUT /vendors/v1': (body) => ({ vendor: { ...acme, ...(body as object) } }) });
    at('scopes');
    render(VendorPage, { params: { id: 'v1' } });
    const section = (await screen.findByRole('heading', { name: '谁可以查看' })).closest('section')!;
    const boxes = within(section).getAllByRole('checkbox') as HTMLInputElement[];
    expect(boxes.map((b) => [b.parentElement!.textContent!.trim(), b.checked])).toEqual([['workshop', true], ['kitchen', false]]);
    await fireEvent.click(within(section).getByRole('checkbox', { name: 'kitchen' }));
    await fireEvent.submit(within(section).getByRole('button', { name: '保存权限范围' }));
    await screen.findByText('权限范围已保存。');
    expect(sent.find((r) => r.method === 'PUT')!.body).toMatchObject({ name: 'Acme', contacts: acme.contacts, scope_ids: ['w', 'k'] });
  });

  it('shows its scopes, but not to change, to a category manager who cannot change it', async () => {
    session.permissions = ['assets.read', 'categories.manage'];
    api(false);
    at('scopes');
    render(VendorPage, { params: { id: 'v1' } });
    const section = (await screen.findByRole('heading', { name: '谁可以查看' })).closest('section')!;
    expect((within(section).getAllByRole('checkbox') as HTMLInputElement[]).every((b) => b.disabled)).toBe(true);
    expect(within(section).queryByRole('button')).toBeNull();
  });

  it('deletes it after asking', async () => {
    session.permissions = ['assets.read', 'vendors.manage'];
    const { sent } = api(true, { 'DELETE /vendors/v1': () => ({ message: 'Vendor deleted' }) });
    render(VendorPage, { params: { id: 'v1' } });
    await fireEvent.click(await screen.findByRole('button', { name: '删除' }));
    await fireEvent.click(within(screen.getByRole('group')).getByRole('button', { name: '删除' }));
    await vi.waitFor(() => expect(router.path).toBe('/vendors'));
    expect(sent.some((r) => r.method === 'DELETE' && r.path === '/vendors/v1')).toBe(true);
  });

  it('creates one with a contact and scopes, then opens it', async () => {
    session.permissions = ['assets.read', 'workshop:vendors.manage'];
    const { sent } = api(true, { 'POST /vendors': (body) => ({ status: 201, body: { vendor: { ...acme, ...(body as object), id: 'v9' } } }) });
    render(VendorPage, { params: {} });
    expect(await screen.findByRole('heading', { level: 1, name: '新建供应商' })).toBeTruthy();
    await fireEvent.input(await screen.findByLabelText('名称'), { target: { value: ' Zed Supplies ' } });
    await fireEvent.input(screen.getByLabelText('网站（可选）'), { target: { value: 'https://zed.example' } });
    await fireEvent.click(screen.getByRole('button', { name: '添加联系人' }));
    await fireEvent.input(screen.getAllByLabelText('名称')[1]!, { target: { value: 'Zoe' } });
    await fireEvent.input(screen.getByLabelText('邮箱（可选）'), { target: { value: 'zoe@zed.example' } });
    await fireEvent.click(screen.getByRole('checkbox', { name: 'workshop' }));
    await fireEvent.submit(screen.getByRole('button', { name: '创建供应商' }));
    await vi.waitFor(() => expect(router.path).toBe('/vendors/v9'));
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({
      name: 'Zed Supplies',
      website: 'https://zed.example',
      account_number: '',
      address: '',
      notes: '',
      contacts: [{ name: 'Zoe', role: '', email: 'zoe@zed.example', phone: '' }],
      scope_ids: ['w'],
    });
  });

  it('says when it is not found', async () => {
    fakeApi({ 'GET /vendors/v1': () => ({ status: 404, body: { error: 'Vendor not found' } }) });
    render(VendorPage, { params: { id: 'v1' } });
    expect((await screen.findByRole('alert')).textContent).toContain('Vendor not found');
  });
});

describe('VendorPage assets', () => {
  it('lists the assets bought from it that the viewer may read, with their prices where shown', async () => {
    const asset = (id: string, name: string, purchase: object) => ({ asset: { id, name }, purchase });
    const { sent } = api(false, {
      'GET /assets': () => ({
        assets: [
          asset('a2', 'Saw', { vendor_id: 'v1', vendor_name: 'Acme', order_date: '', received_date: '2026-02-01', warranty_end: '', prices_hidden: true }),
          asset('a1', 'Drill', { vendor_id: 'v1', vendor_name: 'Acme', order_date: '2026-01-05', received_date: '', warranty_end: '2028-01-09', price: '129.99', currency: 'GBP' }),
        ],
      }),
    });
    at('assets');
    render(VendorPage, { params: { id: 'v1' } });
    const section = (await screen.findByRole('heading', { name: '从其采购的资产' })).closest('section')!;
    await vi.waitFor(() => expect(within(section).getAllByRole('row')).toHaveLength(3));
    const rows = within(section).getAllByRole('row').slice(1).map((r) => within(r).getAllByRole('cell').map((c) => c.textContent?.trim()).join('|'));
    expect(rows[0]).toBe('Drill|2026-01-05|129.99 GBP|2028-01-09');
    expect(rows[1]).toBe('Saw|2026-02-01||');
    expect(within(section).getByRole('link', { name: 'Drill' }).getAttribute('href')).toBe('/assets/a1');
    expect(sent.some((r) => r.method === 'GET' && r.path === '/assets')).toBe(true);
  });

  it('says when none was bought from it', async () => {
    api(false, { 'GET /assets': () => ({ assets: [] }) });
    at('assets');
    render(VendorPage, { params: { id: 'v1' } });
    expect(await screen.findByText(/你可见的资产中没有从此供应商采购的/)).toBeTruthy();
  });
});

describe('VendorPage contracts', () => {
  it('lists the contracts with it, offering a new one to those who manage it', async () => {
    session.permissions = ['assets.read', 'vendors.manage'];
    const contract = {
      id: 'k1', vendor_id: 'v1', vendor_name: 'Acme', kind: 'maintenance', name: 'Laser upkeep', reference: '', start_date: '', end_date: '2027-06-30',
      auto_renews: false, notice_days: 0, notes: '', asset_ids: ['a1'], category_ids: [], assets: [{ id: 'a1', name: 'Laser' }], categories: [], created_at: '', updated_at: '',
    };
    const { sent } = api(true, { 'GET /contracts': () => ({ contracts: [contract] }) });
    at('contracts');
    render(VendorPage, { params: { id: 'v1' } });
    const section = (await screen.findByRole('heading', { name: '与此供应商的合同' })).closest('section')!;
    await vi.waitFor(() => expect(within(section).getAllByRole('row')).toHaveLength(2));
    const cells = within(within(section).getAllByRole('row')[1]!).getAllByRole('cell').map((c) => c.textContent?.trim());
    expect(cells).toEqual(['Laser upkeep', '维护', '2027-06-30', '1 个资产']);
    expect(within(section).getByRole('link', { name: 'Laser upkeep' }).getAttribute('href')).toBe('/contracts/k1');
    expect(within(section).getByRole('link', { name: '新建合同' }).getAttribute('href')).toBe('/contracts/new?vendor_id=v1');
    expect(sent.some((r) => r.method === 'GET' && r.path === '/contracts')).toBe(true);
  });
});

describe('VendorPage orders', () => {
  it('lists the purchase orders to it, offering a new one to those who manage it', async () => {
    session.permissions = ['assets.read', 'vendors.manage'];
    const order = {
      id: 'o1', number: 12, reference: 'PO-0012', vendor_id: 'v1', vendor_name: 'Acme', state: 'ordered', vendor_reference: '', ordered_on: '2026-11-01',
      expected_on: '', received_on: '', deliver_to: '', notes: '', currency: 'GBP', total: '13.50', lines: [], can_manage: true, created_at: '', updated_at: '',
    };
    const { sent } = api(true, { 'GET /purchase-orders': () => ({ orders: [order] }) });
    at('orders');
    render(VendorPage, { params: { id: 'v1' } });
    const section = (await screen.findByRole('heading', { name: '给此供应商的订单' })).closest('section')!;
    await vi.waitFor(() => expect(within(section).getAllByRole('row')).toHaveLength(2));
    const cells = within(within(section).getAllByRole('row')[1]!).getAllByRole('cell').map((c) => c.textContent?.trim());
    expect(cells).toEqual(['PO-0012', '已下单', '2026-11-01', '13.50 GBP']);
    expect(within(section).getByRole('link', { name: '新建订单' }).getAttribute('href')).toBe('/orders/new?vendor_id=v1');
    expect(sent.some((r) => r.method === 'GET' && r.path === '/purchase-orders')).toBe(true);
  });
});
