import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import MachinesPage from './MachinesPage.svelte';
import { fakeApi } from '../../test/fetch';
import { session } from '../../lib/session.svelte';
import type { Machine, MachineList } from '../../lib/models';

const soon = new Date(Date.now() + 3_600_000).toISOString();
const base: Machine = {
  id: 'm1',
  name: 'wood-shop',
  paired: true,
  paired_at: '2026-12-01T00:00:00Z',
  seen_at: '2026-12-14T09:00:00Z',
  version: 'v0.22.0',
  address: '192.168.1.162',
  jobs: { relay: false },
  online: false,
  created_at: '2026-12-01T00:00:00Z',
};

function listing(machines: Machine[], more: Partial<MachineList> = {}): MachineList {
  return { machines, url: 'https://bam.example.org', relays: true, secret_key: true, ...more };
}

beforeEach(() => {
  session.permissions = ['settings.manage'];
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const row = (name: string) => screen.getByRole('cell', { name }).closest('tr')!;

describe('MachinesPage', () => {
  it('lists each machine with where it stands and the jobs it has', async () => {
    const relay: Machine = { ...base, id: 'm2', name: 'press', jobs: { relay: true }, online: true };
    const unlinked: Machine = { ...base, id: 'm3', name: 'cellar', jobs: { relay: true }, online: false, seen_at: null };
    const waiting: Machine = { ...base, id: 'm4', name: 'front-desk', paired: false, paired_at: null, seen_at: null, code_expires_at: soon, version: '', address: '' };
    const lapsed: Machine = { ...waiting, id: 'm5', name: 'late', code_expires_at: '2020-01-01T00:00:00Z' };
    const revoked: Machine = { ...relay, id: 'm6', name: 'old-pi', online: false, revoked_at: '2026-12-10T00:00:00Z', held_until: '2026-12-17T00:00:00Z' };
    fakeApi({ 'GET /machines': () => listing([base, relay, unlinked, waiting, lapsed, revoked]) });
    render(MachinesPage, { params: {} });

    await screen.findByRole('cell', { name: 'wood-shop' });
    expect(row('wood-shop').textContent).toContain('已配对；上次联系时间');
    expect(row('wood-shop').textContent).toContain('v0.22.0');
    expect(row('wood-shop').textContent).toContain('192.168.1.162');
    expect(within(row('wood-shop')).getAllByRole('cell')[2]!.textContent).toBe('否');
    expect(within(row('wood-shop')).getByRole('button', { name: '授予中继任务' })).toBeTruthy();
    expect(within(row('press')).getAllByRole('cell')[2]!.textContent).toBe('是，在线');
    expect(within(row('press')).getByRole('button', { name: '收回中继任务' })).toBeTruthy();
    expect(within(row('press')).queryByRole('button', { name: '授予中继任务' })).toBeNull();
    expect(within(row('cellar')).getAllByRole('cell')[2]!.textContent).toBe('是，未连接');
    // Never heard from since it paired, it says when it paired.
    expect(row('cellar').textContent).toMatch(/已于 \d.*配对/);
    expect(row('front-desk').textContent).toContain('等待配对，配对的代码有效期至');
    expect(within(row('front-desk')).getByRole('button', { name: '移除' })).toBeTruthy();
    expect(row('late').textContent).toContain('等待配对；其代码已过期');
    // A revoked machine is listed until its name is free, and nothing can be done to it.
    expect(row('old-pi').textContent).toContain('后可重新使用');
    expect(within(row('old-pi')).queryByRole('button')).toBeNull();
  });

  it('adds a machine, with the relay job or without, and shows the command that pairs it, once', async () => {
    let machines: Machine[] = [];
    const { sent } = fakeApi({
      'GET /machines': () => listing(machines),
      'POST /machines': (body) => {
        const b = body as { name: string; jobs: { relay: boolean } };
        const m: Machine = { ...base, id: 'new', name: b.name, paired: false, paired_at: null, seen_at: null, code_expires_at: soon, jobs: b.jobs };
        machines = [m];
        return { status: 201, body: { machine: m, code: 'ABCD-EFGH-JKMN-PQRS', expires_at: soon, command: 'bam join https://bam.example.org ABCD-EFGH-JKMN-PQRS' } };
      },
    });
    render(MachinesPage, { params: {} });
    await screen.findByText('尚无机器。');
    await fireEvent.click(screen.getByRole('button', { name: '添加机器' }));
    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: ' press ' } });
    await fireEvent.click(screen.getByRole('checkbox', { name: /^中继：/ }));
    await fireEvent.click(screen.getByRole('button', { name: '添加并生成代码' }));

    const command = (await screen.findByLabelText('用于配对机器的命令')) as HTMLInputElement;
    expect(command.value).toBe('bam join https://bam.example.org ABCD-EFGH-JKMN-PQRS');
    expect(screen.getByRole('heading', { name: '配对 press' })).toBeTruthy();
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({ name: 'press', jobs: { relay: true } });
    // Shown once: done with, it is gone, and the form is ready for another, with no job ticked.
    await fireEvent.click(screen.getByRole('button', { name: '完成' }));
    expect(screen.queryByLabelText('用于配对机器的命令')).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: '添加机器' }));
    expect((screen.getByRole('checkbox', { name: /^中继：/ }) as HTMLInputElement).checked).toBe(false);
    expect((screen.getByLabelText('名称') as HTMLInputElement).value).toBe('');
  });

  it('gives the relay job, takes it away after asking, gives a new code, and revokes', async () => {
    let machines: Machine[] = [base];
    const { sent } = fakeApi({
      'GET /machines': () => listing(machines),
      'PUT /machines/m1/jobs': (body) => {
        machines = [{ ...machines[0]!, jobs: body as { relay: boolean } }];
        return { machine: machines[0] };
      },
      'POST /machines/m1/code': () => ({ machine: machines[0], code: 'WXYZ', expires_at: soon, command: 'bam join https://bam.example.org WXYZ' }),
      'DELETE /machines/m1': () => {
        machines = [];
        return { machine: base };
      },
    });
    render(MachinesPage, { params: {} });
    await screen.findByRole('cell', { name: 'wood-shop' });

    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: '授予中继任务' }));
    expect((await screen.findByRole('status')).textContent).toBe('wood-shop 已获得中继任务。');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ relay: true });

    // Taking it away asks first.
    await fireEvent.click(await within(row('wood-shop')).findByRole('button', { name: '收回中继任务' }));
    expect(sent.filter((r) => r.method === 'PUT')).toHaveLength(1);
    expect(screen.getByText('从 wood-shop 收回中继任务？它将立即无法访问打印机，但仍保持配对。')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: '收回' }));
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('wood-shop 不再拥有中继任务。'));
    expect(sent.filter((r) => r.method === 'PUT').at(-1)!.body).toEqual({ relay: false });

    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: '新代码' }));
    expect(((await screen.findByLabelText('用于配对机器的命令')) as HTMLInputElement).value).toBe('bam join https://bam.example.org WXYZ');

    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: '撤销' }));
    expect(screen.getByText('撤销 wood-shop？它的所有任务将立即终止。')).toBeTruthy();
    expect(sent.some((r) => r.method === 'DELETE')).toBe(false);
    await fireEvent.click(within(row('wood-shop')).getAllByRole('button', { name: '撤销' }).at(-1)!);
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('已撤销 wood-shop。'));
    // The code of a machine since revoked is no longer shown.
    expect(screen.queryByLabelText('用于配对机器的命令')).toBeNull();
    expect(screen.getByText('尚无机器。')).toBeTruthy();
  });

  it('says what the relay job needs where it cannot be given, and offers it nowhere', async () => {
    fakeApi({ 'GET /machines': () => listing([base], { secret_key: false, relays: false }) });
    render(MachinesPage, { params: {} });
    await screen.findByRole('cell', { name: 'wood-shop' });
    expect(within(row('wood-shop')).queryByRole('button', { name: '授予中继任务' })).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: '添加机器' }));
    const relay = screen.getByRole('checkbox', { name: /^中继：/ }) as HTMLInputElement;
    expect(relay.disabled).toBe(true);
    expect(document.getElementById(relay.getAttribute('aria-describedby')!)!.textContent).toContain('中继任务需要在 BAM! 配置中设置 [auth] secret_key');
  });

  it('says relays are off, where the job can be given and nothing will link', async () => {
    fakeApi({ 'GET /machines': () => listing([], { relays: false }) });
    render(MachinesPage, { params: {} });
    await screen.findByText('尚无机器。');
    await fireEvent.click(screen.getByRole('button', { name: '添加机器' }));
    const relay = screen.getByRole('checkbox', { name: /^中继：/ }) as HTMLInputElement;
    expect(relay.disabled).toBe(false);
    expect(document.getElementById(relay.getAttribute('aria-describedby')!)!.textContent).toContain('此服务器已关闭中继');
  });

  const members = { id: 'r-members', name: 'Members', public: false, permissions: ['flows.run', 'assets.write'] };
  const everyone = { id: 'r-public', name: 'Public', public: true, permissions: [] };
  const woodshop = { id: 's-wood', name: 'woodshop' };
  const withRoles = { 'GET /roles': () => ({ roles: [members, everyone] }), 'GET /scopes': () => ({ scopes: [woodshop] }) };

  it('gives the kiosk job with roles narrowed to scopes, changes them, and takes it away after asking (#412)', async () => {
    session.permissions = ['settings.manage', 'users.manage'];
    let machines: Machine[] = [base];
    const { sent } = fakeApi({
      ...withRoles,
      'GET /machines': () => listing(machines),
      'PUT /machines/m1/jobs': (body) => {
        const b = body as { kiosk: { roles: { role_id: string; scope_ids: string[] }[] } | null };
        machines = [{ ...machines[0]!, jobs: { relay: false, kiosk: b.kiosk ? { token_id: 't1', roles: b.kiosk.roles } : null } }];
        return { machine: machines[0] };
      },
    });
    const puts = () => sent.filter((r) => r.method === 'PUT').map((r) => r.body);
    render(MachinesPage, { params: {} });
    await screen.findByRole('cell', { name: 'wood-shop' });
    expect(within(row('wood-shop')).getAllByRole('cell')[3]!.textContent).toBe('否');

    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: '授予自助终端任务' }));
    const form = screen.getByRole('form', { name: '为 wood-shop 授予自助终端任务' });
    // With no role it could do nothing: it cannot be given so.
    const give = within(form).getByRole('button', { name: '授予自助终端任务' }) as HTMLButtonElement;
    expect(give.disabled).toBe(true);
    // Everyone holds the public role: it is not one to give.
    expect(within(form).queryByRole('checkbox', { name: 'Public' })).toBeNull();
    await fireEvent.click(within(form).getByRole('checkbox', { name: 'Members' }));
    await fireEvent.click(within(form).getByRole('checkbox', { name: 'woodshop' }));
    expect(give.disabled).toBe(false);
    await fireEvent.click(give);
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('wood-shop 已获得自助终端任务。'));
    expect(puts()).toEqual([{ kiosk: { roles: [{ role_id: 'r-members', scope_ids: ['s-wood'] }] } }]);
    expect(screen.queryByRole('form')).toBeNull();
    // What it may do is said in words: its role, where.
    expect(within(row('wood-shop')).getAllByRole('cell')[3]!.textContent).toBe('Members（范围：woodshop）');

    // Changing its roles starts from those it has.
    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: '更改自助终端角色' }));
    const change = screen.getByRole('form', { name: 'wood-shop 作为自助终端可执行的操作' });
    expect((within(change).getByRole('checkbox', { name: 'Members' }) as HTMLInputElement).checked).toBe(true);
    expect((within(change).getByRole('checkbox', { name: 'woodshop' }) as HTMLInputElement).checked).toBe(true);
    await fireEvent.click(within(change).getByRole('checkbox', { name: 'woodshop' }));
    await fireEvent.click(within(change).getByRole('button', { name: '保存其角色' }));
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('已更改 wood-shop 作为自助终端可执行的操作。'));
    expect(puts().at(-1)).toEqual({ kiosk: { roles: [{ role_id: 'r-members', scope_ids: [] }] } });
    expect(within(row('wood-shop')).getAllByRole('cell')[3]!.textContent).toBe('Members');

    // Taking it away asks first.
    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: '收回自助终端任务' }));
    expect(puts()).toHaveLength(2);
    expect(screen.getByText('从 wood-shop 收回自助终端任务？它将立即无法运行任何内容，但仍保持配对。')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: '收回' }));
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('wood-shop 不再拥有自助终端任务。'));
    expect(puts().at(-1)).toEqual({ kiosk: null });
    expect(within(row('wood-shop')).getAllByRole('cell')[3]!.textContent).toBe('否');
  });

  it('gives the kiosk job as a machine is added, with its roles, and shows the code all the same (#423)', async () => {
    session.permissions = ['settings.manage', 'users.manage'];
    let machines: Machine[] = [];
    const fresh: Machine = { ...base, id: 'm9', name: 'front-desk', paired: false, paired_at: null, seen_at: null, code_expires_at: soon };
    const { sent } = fakeApi({
      ...withRoles,
      'GET /machines': () => listing(machines),
      'POST /machines': () => {
        machines = [fresh];
        return { machine: fresh, code: 'ABCD-EFGH-JKMN-PQRS', expires_at: soon, command: 'bam join https://bam.example.org ABCD-EFGH-JKMN-PQRS' };
      },
      'PUT /machines/m9/jobs': (body) => {
        const b = body as { kiosk: { roles: { role_id: string; scope_ids: string[] }[] } };
        machines = [{ ...fresh, jobs: { relay: false, kiosk: { token_id: 't9', roles: b.kiosk.roles } } }];
        return { machine: machines[0] };
      },
    });
    render(MachinesPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '添加机器' }));
    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'front-desk' } });
    const add = screen.getByRole('button', { name: '添加并生成代码' }) as HTMLButtonElement;
    // Its roles are asked for only once the job is wanted.
    expect(screen.queryByRole('checkbox', { name: 'Members' })).toBeNull();
    expect(add.disabled).toBe(false);
    await fireEvent.click(screen.getByRole('checkbox', { name: /^自助终端：以自身身份为走到它面前的任何人运行流程/ }));
    // With no role it could do nothing: it cannot be added so.
    expect(add.disabled).toBe(true);
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Members' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: 'woodshop' }));
    expect(add.disabled).toBe(false);
    await fireEvent.click(add);
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('front-desk 已添加，并已配置自助终端任务。'));
    // Added without the job, which is then given by its own request.
    const changed = sent.filter((r) => r.method !== 'GET').map((r) => [r.method, r.path, r.body]);
    expect(changed).toEqual([
      ['POST', '/machines', { name: 'front-desk', jobs: { relay: false } }],
      ['PUT', '/machines/m9/jobs', { kiosk: { roles: [{ role_id: 'r-members', scope_ids: ['s-wood'] }] } }],
    ]);
    expect((screen.getByLabelText('用于配对机器的命令') as HTMLInputElement).value).toBe('bam join https://bam.example.org ABCD-EFGH-JKMN-PQRS');
    expect(within(row('front-desk')).getAllByRole('cell')[3]!.textContent).toBe('Members（范围：woodshop）');
  });

  it('adds the machine and shows its code where the kiosk job is then refused, saying so (#423)', async () => {
    session.permissions = ['settings.manage', 'users.manage'];
    const fresh: Machine = { ...base, id: 'm9', name: 'front-desk', paired: false, paired_at: null, seen_at: null, code_expires_at: soon };
    let machines: Machine[] = [];
    fakeApi({
      ...withRoles,
      'GET /machines': () => listing(machines),
      'POST /machines': () => {
        machines = [fresh];
        return { machine: fresh, code: 'ABCD-EFGH-JKMN-PQRS', expires_at: soon, command: 'bam join https://bam.example.org ABCD-EFGH-JKMN-PQRS' };
      },
      'PUT /machines/m9/jobs': () => ({ status: 403, body: { error: 'Giving the kiosk job needs a signed-in person.' } }),
    });
    render(MachinesPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '添加机器' }));
    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'front-desk' } });
    await fireEvent.click(screen.getByRole('checkbox', { name: /^自助终端：以自身身份为走到它面前的任何人运行流程/ }));
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Members' }));
    await fireEvent.click(screen.getByRole('button', { name: '添加并生成代码' }));
    expect(
      await screen.findByText('front-desk 已添加，但未配置自助终端任务：Giving the kiosk job needs a signed-in person. 请在下方该机器的行中授予此任务。'),
    ).toBeTruthy();
    // Its code is shown once, so it is shown now.
    expect((screen.getByLabelText('用于配对机器的命令') as HTMLInputElement).value).toContain('ABCD-EFGH-JKMN-PQRS');
    await screen.findByRole('cell', { name: 'front-desk' });
    expect(within(row('front-desk')).getByRole('button', { name: '授予自助终端任务' })).toBeTruthy();
  });

  it('says who gives the kiosk job, in the form that adds a machine, to someone who may not (#423)', async () => {
    const { sent } = fakeApi({
      ...withRoles,
      'GET /machines': () => listing([]),
      'POST /machines': () => ({ machine: { ...base, id: 'm9', name: 'front-desk' }, code: 'ABCD', expires_at: soon, command: 'bam join x ABCD' }),
    });
    render(MachinesPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '添加机器' }));
    const kiosk = screen.getByRole('checkbox', { name: /^自助终端：以自身身份为走到它面前的任何人运行流程/ }) as HTMLInputElement;
    expect(kiosk.disabled).toBe(true);
    expect(screen.getByText(/需由可创建 API 令牌的人/)).toBeTruthy();
    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'front-desk' } });
    await fireEvent.click(screen.getByRole('button', { name: '添加并生成代码' }));
    await screen.findByLabelText('用于配对机器的命令');
    expect(sent.filter((r) => r.method === 'PUT')).toEqual([]);
  });

  it('offers the kiosk job only to those who may make API tokens, and taking it away to anyone managing machines', async () => {
    const kiosk: Machine = { ...base, jobs: { relay: false, kiosk: { token_id: 't1', roles: [{ role_id: 'r-members', scope_ids: [] }] } } };
    const plain: Machine = { ...base, id: 'm2', name: 'press' };
    fakeApi({ ...withRoles, 'GET /machines': () => listing([kiosk, plain]) });
    render(MachinesPage, { params: {} });
    await screen.findByRole('cell', { name: 'wood-shop' });
    // session.permissions is settings.manage alone here.
    expect(within(row('press')).queryByRole('button', { name: '授予自助终端任务' })).toBeNull();
    expect(within(row('wood-shop')).queryByRole('button', { name: '更改自助终端角色' })).toBeNull();
    expect(within(row('wood-shop')).getByRole('button', { name: '收回自助终端任务' })).toBeTruthy();
  });

  it('names a kiosk role it cannot read by its ID, where roles cannot be listed', async () => {
    const kiosk: Machine = { ...base, jobs: { relay: false, kiosk: { token_id: 't1', roles: [{ role_id: 'r-members', scope_ids: ['s-wood'] }] } } };
    fakeApi({ 'GET /machines': () => listing([kiosk]) });
    render(MachinesPage, { params: {} });
    await screen.findByRole('cell', { name: 'wood-shop' });
    expect(within(row('wood-shop')).getAllByRole('cell')[3]!.textContent).toBe('r-members（范围：s-wood）');
  });

  it('says what the server refuses', async () => {
    fakeApi({
      'GET /machines': () => listing([]),
      'POST /machines': () => ({ status: 409, body: { error: 'A machine named press already exists' } }),
    });
    render(MachinesPage, { params: {} });
    await screen.findByText('尚无机器。');
    await fireEvent.click(screen.getByRole('button', { name: '添加机器' }));
    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'press' } });
    await fireEvent.click(screen.getByRole('button', { name: '添加并生成代码' }));
    expect((await screen.findByRole('alert')).textContent).toContain('A machine named press already exists');
  });
});
