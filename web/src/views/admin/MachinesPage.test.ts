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
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({ name: 'press', jobs: { relay: true } });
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
