import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import PrinterForm from './PrinterForm.svelte';
import UsersPage from './UsersPage.svelte';
import AccountPage from '../AccountPage.svelte';
import { fakeApi } from '../../test/fetch';
import { session } from '../../lib/session.svelte';
import type { DriverInfo } from '../../lib/models';

const drivers: DriverInfo[] = [
  {
    driver: 'brother_ql',
    models: ['QL-810W', 'QL-820NWB'],
    model_dpi: { 'QL-810W': 300, 'QL-820NWB': 300 },
    media: [{ id: 'dk-11201', name: 'DK-11201', width_mm: 29, length_mm: 90, die_cut: true }],
    options: [{ name: 'cut', type: 'bool', default: true, description: 'Cut each label.' }],
  },
  {
    driver: 'tspl',
    models: ['Rollo X1038'],
    model_dpi: { 'Rollo X1038': 203 },
    media: [{ id: '4x6', name: '4 × 6 in', width_mm: 101.6, length_mm: 152.4, die_cut: true }],
    custom_stock: { max_width_mm: { 'Rollo X1038': 105.6 }, min_length_mm: 10, max_length_mm: 1000 },
    options: [
      { name: 'density', type: 'int', default: null, description: 'Darkness.' },
      { name: 'rotate_180', type: 'bool', default: false, description: 'Flip.' },
    ],
  },
  {
    driver: 'zpl',
    models: ['Zebra GK420d'],
    model_dpi: { 'Zebra GK420d': 203 },
    media: [{ id: '4x6', name: '4 × 6 in', width_mm: 101.6, length_mm: 152.4, die_cut: true }],
    custom_stock: { max_width_mm: { 'Zebra GK420d': 105.6 }, min_length_mm: 10, max_length_mm: 1000 },
    options: [
      { name: 'print_mode', type: 'string', default: null, values: ['tear_off', 'peel_off', 'cutter'], description: 'After printing.' },
      { name: 'compress', type: 'bool', default: true, description: 'Compress.' },
    ],
  },
];

beforeEach(() => {
  session.permissions = ['settings.manage', 'users.manage'];
  session.user = { id: 'me', email: 'me@hackspace.org', name: '', is_active: true, created_at: '', updated_at: '' };
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('PrinterForm', () => {
  it('reaches a printer through a relay', async () => {
    const { sent } = fakeApi({ 'POST /printers': () => ({ status: 201, body: {} }) });
    const onsaved = vi.fn();
    render(PrinterForm, { drivers, relays: ['front-desk'], onsaved, oncancel: () => {} });

    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'Desk' } });
    await fireEvent.input(screen.getByLabelText('地址'), { target: { value: '192.168.1.40' } });
    await fireEvent.change(screen.getByLabelText('通过以下方式访问'), { target: { value: 'front-desk' } });
    expect(screen.getByText(/在 front-desk 的网络上/)).toBeTruthy();
    await fireEvent.submit(screen.getByRole('button', { name: '创建打印机' }));

    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    expect((sent[0]!.body as { connection: object }).connection).toEqual({ type: 'tcp', address: '192.168.1.40', relay: 'front-desk' });
  });

  it('reaches a Bluetooth LE printer, with the service and characteristics it gives', async () => {
    const { sent } = fakeApi({ 'POST /printers': () => ({ status: 201, body: {} }) });
    const onsaved = vi.fn();
    render(PrinterForm, { drivers, onsaved, oncancel: () => {} });

    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'Pocket' } });
    expect(screen.queryByLabelText('Service')).toBeNull();
    await fireEvent.change(screen.getByLabelText('类型'), { target: { value: 'ble' } });
    expect(screen.getByText(/\[printers\] bluetooth 设置/)).toBeTruthy();
    // This driver has no profile of its own, so the fields say they are needed.
    expect((screen.getByLabelText('服务') as HTMLInputElement).placeholder).toBe('必填');
    expect(screen.getByText(/此驱动没有自带 UUID/)).toBeTruthy();
    await fireEvent.input(screen.getByLabelText('地址'), { target: { value: '7C:2F:80:A1:B2:C3' } });
    await fireEvent.input(screen.getByLabelText('服务'), { target: { value: 'fff0' } });
    await fireEvent.input(screen.getByLabelText('写入特征'), { target: { value: 'fff2' } });
    await fireEvent.submit(screen.getByRole('button', { name: '创建打印机' }));

    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    expect((sent[0]!.body as { connection: object }).connection).toEqual({ type: 'ble', address: '7C:2F:80:A1:B2:C3?service=fff0&write=fff2' });
  });

  it('reaches a printer from a browser’s Bluetooth, with no address of its own and never through a relay', async () => {
    const { sent } = fakeApi({ 'POST /printers': () => ({ status: 201, body: {} }) });
    const onsaved = vi.fn();
    render(PrinterForm, { drivers, relays: ['front-desk'], onsaved, oncancel: () => {} });

    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'Phone Rollo' } });
    expect(screen.queryByLabelText('每次写入的字节数')).toBeNull();
    await fireEvent.change(screen.getByLabelText('类型'), { target: { value: 'browser' } });
    expect(screen.getByText(/届时由打印的人选择打印机/)).toBeTruthy();
    expect(screen.queryByLabelText('Address')).toBeNull();
    expect(screen.queryByLabelText('通过以下方式访问')).toBeNull();
    expect((screen.getByLabelText('每次写入的字节数') as HTMLInputElement).placeholder).toBe('20');
    await fireEvent.input(screen.getByLabelText('服务'), { target: { value: 'fff0' } });
    await fireEvent.input(screen.getByLabelText('写入特征'), { target: { value: 'fff2' } });
    await fireEvent.input(screen.getByLabelText('每次写入的字节数'), { target: { value: '180' } });
    await fireEvent.submit(screen.getByRole('button', { name: '创建打印机' }));

    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    expect((sent[0]!.body as { connection: object }).connection).toEqual({ type: 'browser', address: '?service=fff0&write=fff2&chunk=180' });
  });

  it('shows a Bluetooth LE driver’s defaults, and keeps what the printer overrides', async () => {
    const { sent } = fakeApi({
      'POST /printers/p1/changes': () => ({ changes: { stranded: [], categories: [], pools: [] } }),
      'PUT /printers/p1': () => ({}),
    });
    const onsaved = vi.fn();
    const withBLE: DriverInfo[] = [
      { ...drivers[1]!, ble: { service: '0000fff0-0000-1000-8000-00805f9b34fb', write: '0000fff2-0000-1000-8000-00805f9b34fb', ack: true } },
    ];
    const printer = {
      id: 'p1', name: 'Pocket', driver: 'tspl', model: 'Rollo X1038', media: '4x6',
      connection: { type: 'ble' as const, address: '7C:2F:80:A1:B2:C3?write=0000ae01-0000-1000-8000-00805f9b34fb&ack=false' },
      created_at: '', updated_at: '',
    };
    render(PrinterForm, { printer, drivers: withBLE, onsaved, oncancel: () => {} });

    expect((screen.getByLabelText('地址') as HTMLInputElement).value).toBe('7C:2F:80:A1:B2:C3');
    expect((screen.getByLabelText('服务') as HTMLInputElement).placeholder).toBe('0000fff0-0000-1000-8000-00805f9b34fb');
    expect((screen.getByLabelText('写入特征') as HTMLInputElement).value).toBe('0000ae01-0000-1000-8000-00805f9b34fb');
    expect((screen.getByLabelText('通知特征') as HTMLInputElement).placeholder).toBe('无');
    expect(screen.getByText(/留空则使用驱动自带的 UUID/)).toBeTruthy();
    await fireEvent.submit(screen.getByRole('button', { name: '保存' }));

    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    // What the form does not show, such as ack, is kept as it was.
    expect((sent.find((r) => r.method === 'PUT')!.body as { connection: object }).connection).toEqual({
      type: 'ble',
      address: '7C:2F:80:A1:B2:C3?write=0000ae01-0000-1000-8000-00805f9b34fb&ack=false',
    });
  });

  it('offers no relay where there are none', () => {
    render(PrinterForm, { drivers, onsaved: () => {}, oncancel: () => {} });
    expect(screen.queryByLabelText('通过以下方式访问')).toBeNull();
  });

  it('builds its fields from the chosen driver and sends only changed options', async () => {
    const { sent } = fakeApi({ 'POST /printers': () => ({ status: 201, body: {} }) });
    const onsaved = vi.fn();
    render(PrinterForm, { drivers, onsaved, oncancel: () => {} });

    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'Rollo' } });
    // One list of models, grouped by make, chooses the driver too.
    await fireEvent.change(screen.getByLabelText('打印机型号'), { target: { value: 'tspl|Rollo X1038' } });
    expect(screen.getByRole('group', { name: 'TSPL' })).toBeTruthy();
    expect(screen.getByRole('option', { name: 'Rollo X1038 (203 DPI)' })).toBeTruthy();
    expect((screen.getByLabelText('已装载卷材') as HTMLSelectElement).value).toBe('4x6');
    expect(screen.queryByLabelText('cut')).toBeNull();

    await fireEvent.change(screen.getByLabelText('类型'), { target: { value: 'device' } });
    expect(screen.getByText(/\[printers\] devices 设置/)).toBeTruthy();
    await fireEvent.input(screen.getByLabelText('地址'), { target: { value: '/dev/usb/lp0' } });
    await fireEvent.input(screen.getByLabelText('浓度'), { target: { value: '10' } });
    await fireEvent.submit(screen.getByRole('button', { name: '创建打印机' }));

    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    expect(sent[0]!.body).toEqual({
      name: 'Rollo',
      driver: 'tspl',
      model: 'Rollo X1038',
      media: '4x6',
      connection: { type: 'device', address: '/dev/usb/lp0' },
      options: { density: 10 },
    });
  });
});

describe('PrinterForm for a Zebra', () => {
  it('keeps the printer default for a list option until one is chosen, in words', async () => {
    const { sent } = fakeApi({ 'POST /printers': () => ({ status: 201, body: {} }) });
    const onsaved = vi.fn();
    render(PrinterForm, { drivers, onsaved, oncancel: () => {} });

    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'Shipping' } });
    await fireEvent.change(screen.getByLabelText('打印机型号'), { target: { value: 'zpl|Zebra GK420d' } });
    expect(screen.getByRole('group', { name: 'Zebra ZPL' })).toBeTruthy();
    const mode = screen.getByLabelText('每张标签打印后的操作') as HTMLSelectElement;
    expect(mode.value).toBe('');
    expect(within(mode).getByRole('option', { name: '剥离' })).toBeTruthy();
    await fireEvent.input(screen.getByLabelText('地址'), { target: { value: 'zebra.lan' } });
    await fireEvent.change(mode, { target: { value: 'peel_off' } });
    await fireEvent.change(mode, { target: { value: '' } });
    await fireEvent.change(mode, { target: { value: 'cutter' } });
    await fireEvent.submit(screen.getByRole('button', { name: '创建打印机' }));

    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    expect((sent[0]!.body as { options: object }).options).toEqual({ print_mode: 'cutter' });
  });
});

describe('PrinterForm with custom stock', () => {
  const stock = [
    { id: 's1', name: 'Bin labels', width_mm: 60, length_mm: 40, gap_mm: 3, printers: [], created_at: '', updated_at: '' },
    { id: 's2', name: 'Banner', width_mm: 150, length_mm: 0, gap_mm: 0, printers: [], created_at: '', updated_at: '' },
  ];

  it('offers the custom stock a model takes, and none to a Brother', async () => {
    const { sent } = fakeApi({ 'POST /printers': () => ({ status: 201, body: {} }) });
    const onsaved = vi.fn();
    render(PrinterForm, { drivers, stock, onsaved, oncancel: () => {} });

    expect(screen.queryByRole('option', { name: /Bin labels/ })).toBeNull();
    expect(screen.getByText(/此驱动仅支持其自带的卷材。/)).toBeTruthy();

    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'Rollo' } });
    await fireEvent.change(screen.getByLabelText('打印机型号'), { target: { value: 'tspl|Rollo X1038' } });
    expect(screen.getByRole('option', { name: 'Bin labels (60 × 40 mm，间距 3 mm)' })).toBeTruthy();
    // Too wide for the Rollo's head.
    expect(screen.queryByRole('option', { name: /Banner/ })).toBeNull();
    expect(screen.getByText(/宽度不超过 105.6 mm 的自定义标签纸/)).toBeTruthy();

    await fireEvent.change(screen.getByLabelText('已装载卷材'), { target: { value: 's1' } });
    await fireEvent.input(screen.getByLabelText('地址'), { target: { value: 'rollo.lan' } });
    await fireEvent.submit(screen.getByRole('button', { name: '创建打印机' }));
    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    expect((sent[0]!.body as { media: string }).media).toBe('s1');
  });
});

describe('PrinterForm changing a roll', () => {
  const printer = {
    id: 'p1', name: 'Front desk', driver: 'brother_ql', model: 'QL-810W', media: 'dk-11201',
    connection: { type: 'tcp' as const, address: 'ql.lan' }, created_at: '', updated_at: '',
  };
  const twoRolls: DriverInfo[] = [{
    ...drivers[0]!,
    media: [...drivers[0]!.media, { id: 'dk-22205', name: 'DK-22205', width_mm: 62, die_cut: false }],
  }];

  it('says what saving would affect, and saves only when asked again', async () => {
    const { sent } = fakeApi({
      'POST /printers/p1/changes': () => ({
        changes: { stranded: [{ template_id: 't', template_name: 'Bin tag', destination: 'printer:p1', target: 'Front desk', labels: 3 }], categories: [], pools: [] },
      }),
      'PUT /printers/p1': () => ({ printer }),
    });
    const onsaved = vi.fn();
    render(PrinterForm, { printer, drivers: twoRolls, onsaved, oncancel: () => {} });
    await fireEvent.change(screen.getByLabelText('已装载卷材'), { target: { value: 'dk-22205' } });
    await fireEvent.submit(screen.getByRole('button', { name: '保存' }));

    const group = await screen.findByRole('group', { name: '保存此更改将影响：' });
    expect(group.textContent).toContain('3 张使用 Bin tag、等待发往 Front desk 的标签将不再适用。');
    expect(sent.some((r) => r.method === 'PUT')).toBe(false);

    await fireEvent.submit(screen.getByRole('button', { name: '仍然保存' }));
    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    expect((sent.find((r) => r.method === 'PUT')!.body as { media: string }).media).toBe('dk-22205');
  });

  it('saves at once when nothing is affected', async () => {
    const { sent } = fakeApi({
      'POST /printers/p1/changes': () => ({ changes: { stranded: [], categories: [], pools: [] } }),
      'PUT /printers/p1': () => ({ printer }),
    });
    const onsaved = vi.fn();
    render(PrinterForm, { printer, drivers: twoRolls, onsaved, oncancel: () => {} });
    await fireEvent.submit(screen.getByRole('button', { name: '保存' }));
    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    expect(sent.map((r) => r.method)).toEqual(['POST', 'PUT']);
  });
});

describe('UsersPage', () => {
  function api(rolesPut: () => unknown) {
    return fakeApi({
      'GET /users': () => ({
        users: [
          { id: 'me', email: 'me@hackspace.org', name: '', is_active: true, created_at: '', updated_at: '', role_ids: ['admin'], roles: [{ role_id: 'admin', scope_ids: [] }] },
          { id: 'u2', email: 'bo@hackspace.org', name: 'Bo', is_active: true, created_at: '', updated_at: '', role_ids: [], roles: [] },
        ],
      }),
      'GET /roles': () => ({
        roles: [
          { id: 'admin', name: 'admin', description: '', permissions: ['users.manage'] },
          { id: 'viewer', name: 'viewer', description: '', permissions: ['assets.read'] },
        ],
      }),
      'PUT /users/me/roles': rolesPut,
      'PUT /users/u2/roles': () => ({ role_ids: ['viewer'] }),
      'PUT /users/u2/name': (body) => ({ user: { id: 'u2', email: 'bo@hackspace.org', ...(body as object) } }),
    });
  }

  it('sets roles, and explains an anti-lockout refusal', async () => {
    const { sent } = api(() => ({ status: 400, body: { error: "anti-lockout guard: operation rejected because at least one active user must retain 'users.manage'" } }));
    render(UsersPage, { params: {} });

    const bo = (await screen.findByRole('cell', { name: 'bo@hackspace.org' })).closest('tr')!;
    await fireEvent.click(within(bo).getByRole('button', { name: '更改 bo@hackspace.org 的角色' }));
    await fireEvent.click(within(bo).getByRole('checkbox', { name: 'viewer' }));
    await fireEvent.click(within(bo).getByRole('button', { name: '保存角色' }));
    await vi.waitFor(() => expect(sent.some((r) => r.path === '/users/u2/roles')).toBe(true));
    expect(sent.find((r) => r.path === '/users/u2/roles')!.body).toEqual({ roles: [{ role_id: 'viewer', scope_ids: [] }] });
    await screen.findByText('已更新 bo@hackspace.org 的角色。');

    const me = screen.getByRole('cell', { name: 'me@hackspace.org （你）' }).closest('tr')!;
    await fireEvent.click(within(me).getByRole('button', { name: '更改 me@hackspace.org 的角色' }));
    await fireEvent.click(within(me).getByRole('checkbox', { name: 'admin' }));
    await fireEvent.click(within(me).getByRole('button', { name: '保存角色' }));
    expect((await screen.findByRole('alert')).textContent).toContain('此更改将移除最后一名');
  });

  it('invites someone in place of setting a password, and sends an invitation again', async () => {
    const { sent } = fakeApi({
      'GET /users': () => ({ users: [{ id: 'u2', email: 'bo@hackspace.org', name: 'Bo', is_active: true, created_at: '', updated_at: '', role_ids: [], roles: [] }] }),
      'GET /roles': () => ({ roles: [] }),
      'POST /users': () => ({ status: 201, body: { user: { id: 'u3' }, invited: true } }),
      'POST /users/u2/invite': () => ({ message: 'Invitation sent to bo@hackspace.org' }),
    });
    render(UsersPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '新建用户' }));
    await fireEvent.input(screen.getByLabelText('电子邮件'), { target: { value: 'cy@hackspace.org' } });
    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'Cy' } });
    await fireEvent.click(screen.getByLabelText(/通过电子邮件向他们发送邀请/));
    expect(screen.queryByLabelText('初始密码')).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: '创建用户' }));
    expect(await screen.findByText('用户已创建，并已通过电子邮件发送邀请。')).toBeTruthy();
    expect(sent.find((r) => r.method === 'POST' && r.path === '/users')!.body).toEqual({ email: 'cy@hackspace.org', name: 'Cy', invite: true });

    await fireEvent.click(screen.getByRole('button', { name: '向 bo@hackspace.org 发送邀请' }));
    expect(await screen.findByText('已向 bo@hackspace.org 发送邀请。')).toBeTruthy();
  });

  it('shows who wrong passwords hold back, and lets them sign in again at once', async () => {
    const { sent } = fakeApi({
      'GET /users': () => ({
        users: [
          { id: 'u2', email: 'bo@hackspace.org', name: 'Bo', is_active: true, created_at: '', updated_at: '', role_ids: [], roles: [], sign_in_delayed_until: '2026-11-02T12:00:00Z' },
          { id: 'u3', email: 'cy@hackspace.org', name: 'Cy', is_active: true, created_at: '', updated_at: '', role_ids: [], roles: [] },
        ],
      }),
      'GET /roles': () => ({ roles: [] }),
      'DELETE /users/u2/sign-in-delay': () => ({ message: 'They can sign in again at once' }),
    });
    render(UsersPage, { params: {} });

    const bo = (await screen.findByRole('cell', { name: 'bo@hackspace.org' })).closest('tr')!;
    expect(bo.textContent).toContain('密码错误次数过多：登录需等待至');
    const cy = screen.getByRole('cell', { name: 'cy@hackspace.org' }).closest('tr')!;
    expect(within(cy).queryByRole('button', { name: /清除.*登录延迟/ })).toBeNull();

    await fireEvent.click(within(bo).getByRole('button', { name: '清除 bo@hackspace.org 的登录延迟' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'DELETE' && r.path === '/users/u2/sign-in-delay')).toBe(true));
    await screen.findByText('bo@hackspace.org 现在可以立即登录。');
  });

  it('gives a role in some scopes only, saying what that leaves out', async () => {
    const { sent } = fakeApi({
      'GET /users': () => ({
        users: [{ id: 'u2', email: 'bo@hackspace.org', name: 'Bo', is_active: true, created_at: '', updated_at: '', role_ids: ['viewer'], roles: [{ role_id: 'viewer', scope_ids: ['s-tools'] }] }],
      }),
      'GET /roles': () => ({
        roles: [
          { id: 'viewer', name: 'viewer', description: '', permissions: ['assets.read'] },
          { id: 'editor', name: 'editor', description: '', permissions: ['assets.write', 'labels.print'] },
        ],
      }),
      'GET /scopes': () => ({ scopes: [{ id: 's-tools', name: 'tools' }, { id: 's-kitchen', name: 'kitchen' }] }),
      'PUT /users/u2/roles': () => ({}),
    });
    render(UsersPage, { params: {} });

    const bo = (await screen.findByRole('cell', { name: 'bo@hackspace.org' })).closest('tr')!;
    expect(bo.textContent).toContain('viewer（范围：tools）');
    await fireEvent.click(within(bo).getByRole('button', { name: '更改 bo@hackspace.org 的角色' }));
    // What it holds now is ticked, and only a ticked role offers scopes.
    const viewerScopes = within(bo).getAllByRole('group', { name: '仅在这些范围' });
    expect(viewerScopes).toHaveLength(1);
    expect((within(viewerScopes[0]!).getByRole('checkbox', { name: 'tools' }) as HTMLInputElement).checked).toBe(true);

    await fireEvent.click(within(bo).getByRole('checkbox', { name: 'editor' }));
    const editorScopes = within(bo).getAllByRole('group', { name: '仅在这些范围' })[1]!;
    expect(editorScopes.textContent).toContain('未勾选：在其权限覆盖的所有范围内生效。');
    await fireEvent.click(within(editorScopes).getByRole('checkbox', { name: 'kitchen' }));
    expect(editorScopes.textContent).toContain('不包含：打印标签。');

    await fireEvent.click(within(bo).getByRole('button', { name: '保存角色' }));
    await vi.waitFor(() => expect(sent.some((r) => r.path === '/users/u2/roles')).toBe(true));
    expect(sent.find((r) => r.path === '/users/u2/roles')!.body).toEqual({
      roles: [
        { role_id: 'viewer', scope_ids: ['s-tools'] },
        { role_id: 'editor', scope_ids: ['s-kitchen'] },
      ],
    });
  });

  it('shows names, and renames someone in place', async () => {
    const { sent } = api(() => ({}));
    render(UsersPage, { params: {} });

    const bo = (await screen.findByRole('cell', { name: 'bo@hackspace.org' })).closest('tr')!;
    expect(within(bo).getByRole('cell', { name: 'Bo' })).toBeTruthy();
    await fireEvent.click(within(bo).getByRole('button', { name: '重命名 bo@hackspace.org' }));
    const input = within(bo).getByLabelText('bo@hackspace.org 的名称') as HTMLInputElement;
    expect(input.value).toBe('Bo');
    await fireEvent.input(input, { target: { value: 'Bo Diddley' } });
    await fireEvent.click(within(bo).getByRole('button', { name: '保存名称' }));
    await screen.findByText('bo@hackspace.org 现在显示为 Bo Diddley。');
    expect(sent.find((r) => r.path === '/users/u2/name')!.body).toEqual({ name: 'Bo Diddley' });
  });

  it('marks people without accounts, adds one, and merges one into someone', async () => {
    const { sent } = fakeApi({
      'GET /users': () => ({
        users: [
          { id: 'u2', email: 'bo@hackspace.org', name: 'Bo', is_active: true, can_sign_in: true, created_at: '', updated_at: '', role_ids: [], roles: [] },
          { id: 'u3', email: '', name: 'Cy', is_active: true, can_sign_in: false, created_at: '', updated_at: '', role_ids: [], roles: [] },
        ],
      }),
      'GET /roles': () => ({ roles: [] }),
      'POST /people': () => ({ status: 201, body: { person: { id: 'u4', name: 'Dee', no_account: true } } }),
      'POST /users/u3/merge': () => ({ assets: 2 }),
    });
    render(UsersPage, { params: {} });
    const cy = (await screen.findByRole('cell', { name: 'Cy' })).closest('tr')!;
    expect(within(cy).getByText('无账户：无法登录')).toBeTruthy();
    expect(within(cy).queryByRole('button', { name: /更改.*的角色/ })).toBeNull();
    expect(within(cy).queryByRole('button', { name: /发送邀请/ })).toBeNull();

    await fireEvent.click(within(cy).getByRole('button', { name: '将 Cy 合并到其他人员' }));
    await fireEvent.change(within(cy).getByLabelText('将 Cy 合并到'), { target: { value: 'u2' } });
    await fireEvent.click(within(cy).getByRole('button', { name: '合并' }));
    expect(await screen.findByText('已将 Cy 合并到 bo@hackspace.org：2 项资产已更改。')).toBeTruthy();
    expect(sent.find((r) => r.path === '/users/u3/merge')!.body).toEqual({ into: 'u2' });

    await fireEvent.click(screen.getByRole('button', { name: '添加无账户人员' }));
    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'Dee' } });
    await fireEvent.click(screen.getByRole('button', { name: '添加人员' }));
    await screen.findByText(/已添加 Dee/);
    expect(sent.find((r) => r.path === '/people')!.body).toEqual({ name: 'Dee', email: '' });
  });

  it('finds someone by name or email', async () => {
    api(() => ({}));
    render(UsersPage, { params: {} });
    await screen.findByRole('cell', { name: 'bo@hackspace.org' });
    const find = screen.getByRole('searchbox', { name: '查找人员' });
    await fireEvent.input(find, { target: { value: 'BO' } });
    expect(screen.queryByRole('cell', { name: /me@hackspace.org/ })).toBeNull();
    expect(screen.getByRole('cell', { name: 'bo@hackspace.org' })).toBeTruthy();
    await fireEvent.input(find, { target: { value: 'me@' } });
    expect(screen.queryByRole('cell', { name: 'bo@hackspace.org' })).toBeNull();
    expect(screen.getByRole('cell', { name: /me@hackspace.org/ })).toBeTruthy();
  });
});

describe('AccountPage', () => {
  // The Assistants section reads the account's personal tokens, and the
  // two-factor section its factors.
  const assistants = {
    'GET /auth/tokens': () => ({ tokens: [] }),
    'GET /info': () => ({ mcp: true, base_url: 'https://bam.example.org' }),
    'GET /auth/me/factors': () => ({ factors: [], available: true }),
  };
  const changes = <R extends { method: string }>(sent: R[]) => sent.filter((r) => r.method !== 'GET');

  it('refuses mismatched passwords without asking the server', async () => {
    const { sent } = fakeApi({ ...assistants });
    render(AccountPage, { params: {} });
    await fireEvent.input(screen.getByLabelText('当前密码'), { target: { value: 'OldPass123!' } });
    await fireEvent.input(screen.getByLabelText('新密码'), { target: { value: 'NewPass123!' } });
    await fireEvent.input(screen.getByLabelText('重复新密码'), { target: { value: 'NewPass124!' } });
    await fireEvent.submit(screen.getByRole('button', { name: '更改密码' }));
    expect(screen.getByRole('alert').textContent).toContain('两次输入的新密码不一致。');
    expect(changes(sent)).toHaveLength(0);
  });

  it('sets your own name, and shows it where you are named', async () => {
    const { sent } = fakeApi({
      ...assistants,
      'PUT /auth/name': (body) => ({ user: { ...session.user, ...(body as object) } }),
    });
    render(AccountPage, { params: {} });
    await fireEvent.input(screen.getByLabelText('你的姓名'), { target: { value: 'Ada Lovelace' } });
    await fireEvent.click(screen.getByRole('button', { name: '保存姓名' }));
    await screen.findByText('姓名已保存。');
    expect(changes(sent)[0]!.body).toEqual({ name: 'Ada Lovelace' });
    expect(session.user!.name).toBe('Ada Lovelace');
  });

  it('turns off email sent to your roles, and back on', async () => {
    const { sent } = fakeApi({
      ...assistants,
      'PUT /auth/email': (body) => ({ user: { ...session.user, email_notifications: (body as { notifications: boolean }).notifications } }),
    });
    render(AccountPage, { params: {} });
    const box = screen.getByRole('checkbox', { name: '接收通知渠道发送给我所属角色的邮件' }) as HTMLInputElement;
    expect(box.checked).toBe(true);
    await fireEvent.click(box);
    await screen.findByText('发送给你所拥有角色的邮件将不再送达你。');
    expect(changes(sent)[0]!.body).toEqual({ notifications: false });
    expect(session.user!.email_notifications).toBe(false);
    await fireEvent.click(box);
    await screen.findByText('发送给你所拥有角色的邮件会送达你。');
    expect(changes(sent)[1]!.body).toEqual({ notifications: true });
  });

  it('turns their loan reminders off and on', async () => {
    const { sent } = fakeApi({
      ...assistants,
      'PUT /auth/loan-reminders': (body) => ({ user: { ...session.user, loan_reminders: (body as { reminders: boolean }).reminders } }),
    });
    render(AccountPage, { params: {} });
    const box = screen.getByRole('checkbox', { name: '在借用物品到期前，以及逾期后，提醒我应归还的物品' }) as HTMLInputElement;
    expect(box.checked).toBe(true);
    await fireEvent.click(box);
    await screen.findByText('你将不再收到借用物品的提醒邮件。');
    expect(changes(sent)[0]!.body).toEqual({ reminders: false });
    expect(session.user!.loan_reminders).toBe(false);
  });

  it('turns their mention emails off and on', async () => {
    const { sent } = fakeApi({
      ...assistants,
      'PUT /auth/mention-emails': (body) => ({ user: { ...session.user, mention_emails: (body as { mentions: boolean }).mentions } }),
    });
    render(AccountPage, { params: {} });
    const box = screen.getByRole('checkbox', { name: '有人评论提及我时，给我发送邮件' }) as HTMLInputElement;
    expect(box.checked).toBe(true);
    await fireEvent.click(box);
    await screen.findByText('有人提及你时，系统将不再给你发送邮件。');
    expect(changes(sent)[0]!.body).toEqual({ mentions: false });
    expect(session.user!.mention_emails).toBe(false);
    await fireEvent.click(box);
    await screen.findByText('有人提及你时，系统会给你发送邮件。');
    expect(changes(sent)[1]!.body).toEqual({ mentions: true });
  });
});
