import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import RolePicker from './RolePicker.svelte';
import { fakeApi } from '../test/fetch';
import type { Access, Role, Scope } from '../lib/models';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const editors: Role = { id: 'r-ed', name: 'Editors', description: '', permissions: ['assets.read', 'assets.write', 'labels.print'], user_count: 0, requires_two_factor: false, protected: false, public: false };
const members: Role = { id: 'r-mem', name: 'Members', description: '', permissions: ['assets.read', 'assets.write'], user_count: 0, requires_two_factor: false, protected: false, public: false };
const tools: Scope = { id: 's-tools', name: 'tools', created_at: '', reserved: false, category_count: 1, role_count: 0, assignment_count: 0 };

// What the server answers: the test writes it, so what it checks is how the
// picker asks and what it shows, not the reckoning (internal/api covers that).
const everywhere: Access = {
  kind: 'preview',
  active: true,
  grants: [
    { permission: 'assets.write', everywhere: true, from: [{ role_id: 'r-mem', role_name: 'Members' }] },
    { permission: 'assets.read', everywhere: true, from: [{ role_id: 'r-mem', role_name: 'Members' }, { role_id: 'p', role_name: 'public' }] },
  ],
  assignments: [{ role_id: 'r-mem', role_name: 'Members', grants: ['assets.read', 'assets.write'] }],
};
const narrowed: Access = {
  kind: 'preview',
  active: true,
  grants: [{ permission: 'assets.write', everywhere: false, scopes: ['tools'], from: [{ role_id: 'r-ed', role_name: 'Editors', scopes: ['tools'] }] }],
  assignments: [{ role_id: 'r-ed', role_name: 'Editors', scopes: ['tools'], grants: ['tools:assets.write'], left_out: ['labels.print'] }],
};

describe('RolePicker', () => {
  it('shows what the roles chosen add up to, asked of the server as they change', async () => {
    const answers: Record<string, Access> = { '': everywhere, 's-tools': narrowed };
    const { sent } = fakeApi({
      'POST /access/preview': (body) => {
        const roles = (body as { roles: { role_id: string; scope_ids: string[] }[] }).roles;
        return { access: answers[roles.find((r) => r.role_id === 'r-ed')?.scope_ids.join(',') ?? ''] ?? everywhere };
      },
    });
    render(RolePicker, { roles: [editors, members], scopes: [tools], value: [{ role_id: 'r-mem', scope_ids: [] }], id: 'p' });
    const table = await screen.findByRole('table', { name: 'What these roles would allow' });
    // In the order roles list permissions, with where and from.
    const rows = within(table)
      .getAllByRole('row')
      .slice(1)
      .map((r) => Array.from(r.children, (c) => c.textContent!.trim()).join(' | '));
    expect(rows).toEqual(['Read assets | everywhere | Members; everyone (public)', 'Edit assets | everywhere | Members']);
    expect(sent[0]).toMatchObject({ method: 'POST', path: '/access/preview', body: { roles: [{ role_id: 'r-mem', scope_ids: [] }] } });

    // Editors, narrowed to tools: asked again with the narrowing, and what it leaves out is said.
    const editorsBox = screen.getByRole('checkbox', { name: 'Editors' });
    await fireEvent.click(editorsBox);
    await fireEvent.click(within(editorsBox.closest('div')!).getByRole('checkbox', { name: 'tools' }));
    await waitFor(() => expect(screen.getByRole('table', { name: 'What these roles would allow' }).textContent).toContain('Editors (in tools)'));
    const narrowedRows = within(screen.getByRole('table', { name: 'What these roles would allow' }))
      .getAllByRole('row')
      .slice(1)
      .map((r) => Array.from(r.children, (c) => c.textContent!.trim()).join(' | '));
    expect(narrowedRows).toEqual(['Edit assets | tools | Editors (in tools)']);
    expect(sent.at(-1)!.body).toEqual({ roles: [{ role_id: 'r-mem', scope_ids: [] }, { role_id: 'r-ed', scope_ids: ['s-tools'] }] });
    expect(screen.getByText(/Editors, given in tools only, does not give: Print labels\./)).toBeTruthy();
  });

  it('says when a role given in a scope is outranked by one given everywhere (#439)', async () => {
    const outranked: Access = {
      kind: 'preview',
      active: true,
      grants: [{ permission: 'assets.write', everywhere: true, from: [{ role_id: 'r-mem', role_name: 'Members' }, { role_id: 'r-ed', role_name: 'Editors', scopes: ['tools'] }] }],
      assignments: [
        { role_id: 'r-ed', role_name: 'Editors', scopes: ['tools'], grants: ['tools:assets.read', 'tools:assets.write'], left_out: ['labels.print'] },
        { role_id: 'r-mem', role_name: 'Members', grants: ['assets.write'] },
      ],
    };
    fakeApi({ 'POST /access/preview': () => ({ access: outranked }) });
    render(RolePicker, { roles: [editors, members], scopes: [tools], value: [{ role_id: 'r-mem', scope_ids: [] }], id: 'o' });
    const note = await screen.findByRole('note');
    expect(note.textContent!.replace(/\s+/g, ' ')).toContain('Editors, given in tools only, is not limited for Edit assets: Members already gives it everywhere.');
  });

  it('flags nothing when no role given everywhere gives the same', async () => {
    // Two roles narrowed to different scopes share a permission: neither outranks the other.
    const both: Access = {
      ...narrowed,
      assignments: [...narrowed.assignments, { role_id: 'r-mem', role_name: 'Members', scopes: ['wood'], grants: ['wood:assets.write'] }],
    };
    fakeApi({ 'POST /access/preview': () => ({ access: both }) });
    render(RolePicker, { roles: [editors], scopes: [tools], value: [{ role_id: 'r-ed', scope_ids: ['s-tools'] }], id: 'n' });
    await screen.findByRole('table', { name: 'What these roles would allow' });
    expect(screen.queryByRole('note')).toBeNull();
  });

  it('shows the answer to the last question, not the slowest', async () => {
    // The first preview is answered after the second: what shows must be the second's.
    let first: (v: unknown) => void = () => {};
    let calls = 0;
    fakeApi({
      'POST /access/preview': () => {
        calls += 1;
        if (calls === 1) return new Promise((resolve) => (first = resolve));
        return { access: narrowed };
      },
    });
    render(RolePicker, { roles: [editors, members], scopes: [tools], value: [{ role_id: 'r-mem', scope_ids: [] }], id: 's' });
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Editors' }));
    await waitFor(() => expect(screen.getByRole('table', { name: 'What these roles would allow' }).textContent).toContain('Editors'));
    first({ access: everywhere });
    await new Promise((r) => setTimeout(r, 20));
    const text = screen.getByRole('table', { name: 'What these roles would allow' }).textContent!;
    expect(text).toContain('Editors');
    expect(text).not.toContain('Members');
  });

  it('shows nothing to someone who may not ask, and asks nothing when told not to', async () => {
    const { sent } = fakeApi({ 'POST /access/preview': () => ({ status: 403, body: { error: 'Forbidden: insufficient permissions' } }) });
    render(RolePicker, { roles: [members], scopes: [], value: [{ role_id: 'r-mem', scope_ids: [] }], id: 'a' });
    await waitFor(() => expect(sent.length).toBe(1));
    expect(screen.queryByRole('table')).toBeNull();
    cleanup();

    const quiet = fakeApi({});
    render(RolePicker, { roles: [members], scopes: [], value: [{ role_id: 'r-mem', scope_ids: [] }], id: 'b', preview: false });
    await new Promise((r) => setTimeout(r, 20));
    expect(quiet.sent).toEqual([]);
  });
});
