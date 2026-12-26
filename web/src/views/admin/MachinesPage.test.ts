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
    expect(row('wood-shop').textContent).toContain('Paired; last heard from');
    expect(row('wood-shop').textContent).toContain('v0.22.0');
    expect(row('wood-shop').textContent).toContain('192.168.1.162');
    expect(within(row('wood-shop')).getAllByRole('cell')[2]!.textContent).toBe('No');
    expect(within(row('wood-shop')).getByRole('button', { name: 'Give the relay job' })).toBeTruthy();
    expect(within(row('press')).getAllByRole('cell')[2]!.textContent).toBe('Yes, online');
    expect(within(row('press')).getByRole('button', { name: 'Take the relay job away' })).toBeTruthy();
    expect(within(row('press')).queryByRole('button', { name: 'Give the relay job' })).toBeNull();
    expect(within(row('cellar')).getAllByRole('cell')[2]!.textContent).toBe('Yes, not linked');
    // Never heard from since it paired, it says when it paired.
    expect(row('cellar').textContent).toMatch(/Paired \d/);
    expect(row('front-desk').textContent).toContain('Waiting to pair, with a code that works until');
    expect(within(row('front-desk')).getByRole('button', { name: 'Remove' })).toBeTruthy();
    expect(row('late').textContent).toContain('Waiting to pair; its code has expired');
    // A revoked machine is listed until its name is free, and nothing can be done to it.
    expect(row('old-pi').textContent).toContain('its name is free after');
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
    await screen.findByText('No machines yet.');
    await fireEvent.click(screen.getByRole('button', { name: 'Add machine' }));
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: ' press ' } });
    await fireEvent.click(screen.getByRole('checkbox', { name: /^Relay:/ }));
    await fireEvent.click(screen.getByRole('button', { name: 'Add and make a code' }));

    const command = (await screen.findByLabelText('The command that pairs the machine')) as HTMLInputElement;
    expect(command.value).toBe('bam join https://bam.example.org ABCD-EFGH-JKMN-PQRS');
    expect(screen.getByRole('heading', { name: 'Pair press' })).toBeTruthy();
    expect(sent.find((r) => r.method === 'POST' && r.path !== '/access/preview')!.body).toEqual({ name: 'press', jobs: { relay: true } });
    // Shown once: done with, it is gone, and the form is ready for another, with no job ticked.
    await fireEvent.click(screen.getByRole('button', { name: 'Done' }));
    expect(screen.queryByLabelText('The command that pairs the machine')).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: 'Add machine' }));
    expect((screen.getByRole('checkbox', { name: /^Relay:/ }) as HTMLInputElement).checked).toBe(false);
    expect((screen.getByLabelText('Name') as HTMLInputElement).value).toBe('');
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

    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: 'Give the relay job' }));
    expect((await screen.findByRole('status')).textContent).toBe('wood-shop has the relay job.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ relay: true });

    // Taking it away asks first.
    await fireEvent.click(await within(row('wood-shop')).findByRole('button', { name: 'Take the relay job away' }));
    expect(sent.filter((r) => r.method === 'PUT')).toHaveLength(1);
    expect(screen.getByText('Take the relay job from wood-shop? It stops reaching printers at once, and stays paired.')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Take away' }));
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('wood-shop no longer has the relay job.'));
    expect(sent.filter((r) => r.method === 'PUT').at(-1)!.body).toEqual({ relay: false });

    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: 'New code' }));
    expect(((await screen.findByLabelText('The command that pairs the machine')) as HTMLInputElement).value).toBe('bam join https://bam.example.org WXYZ');

    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: 'Revoke' }));
    expect(screen.getByText('Revoke wood-shop? Every job it has ends at once.')).toBeTruthy();
    expect(sent.some((r) => r.method === 'DELETE')).toBe(false);
    await fireEvent.click(within(row('wood-shop')).getAllByRole('button', { name: 'Revoke' }).at(-1)!);
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('Revoked wood-shop.'));
    // The code of a machine since revoked is no longer shown.
    expect(screen.queryByLabelText('The command that pairs the machine')).toBeNull();
    expect(screen.getByText('No machines yet.')).toBeTruthy();
  });

  it('says what the relay job needs where it cannot be given, and offers it nowhere', async () => {
    fakeApi({ 'GET /machines': () => listing([base], { secret_key: false, relays: false }) });
    render(MachinesPage, { params: {} });
    await screen.findByRole('cell', { name: 'wood-shop' });
    expect(within(row('wood-shop')).queryByRole('button', { name: 'Give the relay job' })).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: 'Add machine' }));
    const relay = screen.getByRole('checkbox', { name: /^Relay:/ }) as HTMLInputElement;
    expect(relay.disabled).toBe(true);
    expect(document.getElementById(relay.getAttribute('aria-describedby')!)!.textContent).toContain('The relay job needs [auth] secret_key');
  });

  it('says relays are off, where the job can be given and nothing will link', async () => {
    fakeApi({ 'GET /machines': () => listing([], { relays: false }) });
    render(MachinesPage, { params: {} });
    await screen.findByText('No machines yet.');
    await fireEvent.click(screen.getByRole('button', { name: 'Add machine' }));
    const relay = screen.getByRole('checkbox', { name: /^Relay:/ }) as HTMLInputElement;
    expect(relay.disabled).toBe(false);
    expect(document.getElementById(relay.getAttribute('aria-describedby')!)!.textContent).toContain('Relays are off on this server');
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
    expect(within(row('wood-shop')).getAllByRole('cell')[3]!.textContent).toBe('No');

    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: 'Give the kiosk job' }));
    const form = screen.getByRole('form', { name: 'Give wood-shop the kiosk job' });
    // With no role it could do nothing: it cannot be given so.
    const give = within(form).getByRole('button', { name: 'Give the kiosk job' }) as HTMLButtonElement;
    expect(give.disabled).toBe(true);
    // Everyone holds the public role: it is not one to give.
    expect(within(form).queryByRole('checkbox', { name: 'Public' })).toBeNull();
    await fireEvent.click(within(form).getByRole('checkbox', { name: 'Members' }));
    await fireEvent.click(within(form).getByRole('checkbox', { name: 'woodshop' }));
    expect(give.disabled).toBe(false);
    await fireEvent.click(give);
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('wood-shop has the kiosk job.'));
    expect(puts()).toEqual([{ kiosk: { roles: [{ role_id: 'r-members', scope_ids: ['s-wood'] }] } }]);
    expect(screen.queryByRole('form')).toBeNull();
    // What it may do is said in words: its role, where.
    expect(within(row('wood-shop')).getAllByRole('cell')[3]!.textContent).toBe('Members in woodshop');

    // Changing its roles starts from those it has.
    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: 'Change its kiosk roles' }));
    const change = screen.getByRole('form', { name: 'What wood-shop may do as a kiosk' });
    expect((within(change).getByRole('checkbox', { name: 'Members' }) as HTMLInputElement).checked).toBe(true);
    expect((within(change).getByRole('checkbox', { name: 'woodshop' }) as HTMLInputElement).checked).toBe(true);
    await fireEvent.click(within(change).getByRole('checkbox', { name: 'woodshop' }));
    await fireEvent.click(within(change).getByRole('button', { name: 'Save its roles' }));
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('Changed what wood-shop may do as a kiosk.'));
    expect(puts().at(-1)).toEqual({ kiosk: { roles: [{ role_id: 'r-members', scope_ids: [] }] } });
    expect(within(row('wood-shop')).getAllByRole('cell')[3]!.textContent).toBe('Members');

    // Taking it away asks first.
    await fireEvent.click(within(row('wood-shop')).getByRole('button', { name: 'Take the kiosk job away' }));
    expect(puts()).toHaveLength(2);
    expect(screen.getByText('Take the kiosk job from wood-shop? It may run nothing at once, and stays paired.')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Take away' }));
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('wood-shop no longer has the kiosk job.'));
    expect(puts().at(-1)).toEqual({ kiosk: null });
    expect(within(row('wood-shop')).getAllByRole('cell')[3]!.textContent).toBe('No');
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
    await fireEvent.click(await screen.findByRole('button', { name: 'Add machine' }));
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'front-desk' } });
    const add = screen.getByRole('button', { name: 'Add and make a code' }) as HTMLButtonElement;
    // Its roles are asked for only once the job is wanted.
    expect(screen.queryByRole('checkbox', { name: 'Members' })).toBeNull();
    expect(add.disabled).toBe(false);
    await fireEvent.click(screen.getByRole('checkbox', { name: /^Kiosk: run flows as itself/ }));
    // With no role it could do nothing: it cannot be added so.
    expect(add.disabled).toBe(true);
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Members' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: 'woodshop' }));
    expect(add.disabled).toBe(false);
    await fireEvent.click(add);
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('front-desk is added, with the kiosk job.'));
    // Added without the job, which is then given by its own request.
    const changed = sent.filter((r) => r.method !== 'GET' && r.path !== '/access/preview').map((r) => [r.method, r.path, r.body]);
    expect(changed).toEqual([
      ['POST', '/machines', { name: 'front-desk', jobs: { relay: false } }],
      ['PUT', '/machines/m9/jobs', { kiosk: { roles: [{ role_id: 'r-members', scope_ids: ['s-wood'] }] } }],
    ]);
    expect((screen.getByLabelText('The command that pairs the machine') as HTMLInputElement).value).toBe('bam join https://bam.example.org ABCD-EFGH-JKMN-PQRS');
    expect(within(row('front-desk')).getAllByRole('cell')[3]!.textContent).toBe('Members in woodshop');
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
    await fireEvent.click(await screen.findByRole('button', { name: 'Add machine' }));
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'front-desk' } });
    await fireEvent.click(screen.getByRole('checkbox', { name: /^Kiosk: run flows as itself/ }));
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Members' }));
    await fireEvent.click(screen.getByRole('button', { name: 'Add and make a code' }));
    expect(
      await screen.findByText("front-desk is added, but without the kiosk job: Giving the kiosk job needs a signed-in person. Give it from the machine's row below."),
    ).toBeTruthy();
    // Its code is shown once, so it is shown now.
    expect((screen.getByLabelText('The command that pairs the machine') as HTMLInputElement).value).toContain('ABCD-EFGH-JKMN-PQRS');
    await screen.findByRole('cell', { name: 'front-desk' });
    expect(within(row('front-desk')).getByRole('button', { name: 'Give the kiosk job' })).toBeTruthy();
  });

  it('says who gives the kiosk job, in the form that adds a machine, to someone who may not (#423)', async () => {
    const { sent } = fakeApi({
      ...withRoles,
      'GET /machines': () => listing([]),
      'POST /machines': () => ({ machine: { ...base, id: 'm9', name: 'front-desk' }, code: 'ABCD', expires_at: soon, command: 'bam join x ABCD' }),
    });
    render(MachinesPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: 'Add machine' }));
    const kiosk = screen.getByRole('checkbox', { name: /^Kiosk: run flows as itself/ }) as HTMLInputElement;
    expect(kiosk.disabled).toBe(true);
    expect(screen.getByText(/it is given by someone who may make API tokens/)).toBeTruthy();
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'front-desk' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Add and make a code' }));
    await screen.findByLabelText('The command that pairs the machine');
    expect(sent.filter((r) => r.method === 'PUT')).toEqual([]);
  });

  it('offers the kiosk job only to those who may make API tokens, and taking it away to anyone managing machines', async () => {
    const kiosk: Machine = { ...base, jobs: { relay: false, kiosk: { token_id: 't1', roles: [{ role_id: 'r-members', scope_ids: [] }] } } };
    const plain: Machine = { ...base, id: 'm2', name: 'press' };
    fakeApi({ ...withRoles, 'GET /machines': () => listing([kiosk, plain]) });
    render(MachinesPage, { params: {} });
    await screen.findByRole('cell', { name: 'wood-shop' });
    // session.permissions is settings.manage alone here.
    expect(within(row('press')).queryByRole('button', { name: 'Give the kiosk job' })).toBeNull();
    expect(within(row('wood-shop')).queryByRole('button', { name: 'Change its kiosk roles' })).toBeNull();
    expect(within(row('wood-shop')).getByRole('button', { name: 'Take the kiosk job away' })).toBeTruthy();
  });

  it('names a kiosk role it cannot read by its ID, where roles cannot be listed', async () => {
    const kiosk: Machine = { ...base, jobs: { relay: false, kiosk: { token_id: 't1', roles: [{ role_id: 'r-members', scope_ids: ['s-wood'] }] } } };
    fakeApi({ 'GET /machines': () => listing([kiosk]) });
    render(MachinesPage, { params: {} });
    await screen.findByRole('cell', { name: 'wood-shop' });
    expect(within(row('wood-shop')).getAllByRole('cell')[3]!.textContent).toBe('r-members in s-wood');
  });

  it('says what the server refuses', async () => {
    fakeApi({
      'GET /machines': () => listing([]),
      'POST /machines': () => ({ status: 409, body: { error: 'A machine named press already exists' } }),
    });
    render(MachinesPage, { params: {} });
    await screen.findByText('No machines yet.');
    await fireEvent.click(screen.getByRole('button', { name: 'Add machine' }));
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'press' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Add and make a code' }));
    expect((await screen.findByRole('alert')).textContent).toContain('A machine named press already exists');
  });
});
