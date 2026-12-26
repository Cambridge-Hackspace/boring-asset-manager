import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import RolesPage from './RolesPage.svelte';
import { fakeApi } from '../../test/fetch';
import { session } from '../../lib/session.svelte';
import { router } from '../../lib/router.svelte';
import type { Role, Scope } from '../../lib/models';

const admin: Role = { id: 'admin', name: 'admin', description: 'Everything', permissions: ['assets.read', 'users.manage'], user_count: 1, requires_two_factor: true, protected: true, public: false };
const stores: Role = { id: 'stores', name: 'Stores', description: '', permissions: ['assets.read', 'stock.record'], user_count: 2, requires_two_factor: false, protected: false, public: false };
const defaultScope: Scope = { id: 'd', name: 'default', created_at: '', reserved: true, category_count: 0, role_count: 0, assignment_count: 0 };
const tools: Scope = { id: 't', name: 'tools', created_at: '', reserved: false, category_count: 1, role_count: 1, assignment_count: 0 };

// Opens the page at a tab, as a link to it would.
function at(tab: string) {
  history.replaceState(null, '', tab ? `/roles?tab=${tab}` : '/roles');
  router.path = location.pathname;
  router.search = location.search;
}

beforeEach(() => {
  at('');
  session.permissions = ['users.manage'];
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('RolesPage', () => {
  it('creates, edits and deletes roles, leaving admin alone', async () => {
    let roles = [admin, stores];
    const { sent } = fakeApi({
      'GET /roles': () => ({ roles }),
      'GET /scopes': () => ({ scopes: [defaultScope] }),
      'POST /roles': (body) => {
        const r = { id: 'readers', user_count: 0, protected: false, ...(body as object) } as Role;
        roles = [...roles, r];
        return { status: 201, body: { role: r } };
      },
      'PUT /roles/stores': (body) => ({ role: { ...stores, ...(body as object) } }),
      'DELETE /roles/stores': () => {
        roles = roles.filter((r) => r.id !== 'stores');
        return { message: 'Role deleted' };
      },
    });
    render(RolesPage, { params: {} });

    const adminCard = (await screen.findByRole('heading', { name: 'admin' })).closest('li')!;
    expect(adminCard.textContent).toContain('always has every permission');
    expect(adminCard.textContent).toContain('Requires two-factor sign-in.');
    expect(within(adminCard).queryByRole('button', { name: /Edit|Delete/ })).toBeNull();
    const storesCard = screen.getByRole('heading', { name: 'Stores' }).closest('li')!;
    expect(storesCard.textContent).toContain('Held by 2 users.');
    expect(storesCard.textContent).toContain('Read assets, Record stock');

    // A new role starts with read access.
    await fireEvent.click(screen.getByRole('button', { name: 'New role' }));
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'Readers' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Create role' }));
    await screen.findByText('Created Readers.');
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({ name: 'Readers', description: '', permissions: ['assets.read'], requires_two_factor: false });

    await fireEvent.click(within(storesCard).getByRole('button', { name: 'Edit Stores' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: /^Print labels — / }));
    await fireEvent.click(screen.getByRole('button', { name: 'Save role' }));
    await screen.findByText('Saved Stores.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({
      name: 'Stores',
      description: '',
      permissions: ['assets.read', 'stock.record', 'labels.print'],
      requires_two_factor: false,
    });

    // Deleting warns how many hold it.
    await fireEvent.click(within(storesCard).getByRole('button', { name: 'Delete' }));
    const confirm = screen.getByRole('group', { name: 'Delete Stores? 2 users will lose what it allows.' });
    await fireEvent.click(within(confirm).getByRole('button', { name: 'Delete' }));
    await screen.findByText('Deleted Stores.');
    await vi.waitFor(() => expect(screen.queryByText('Stores')).toBeNull());
  });

  it('requires two-factor sign-in of a role, and stops requiring it of admin only when confirmed', async () => {
    let adminRole = admin;
    const { sent } = fakeApi({
      'GET /roles': () => ({ roles: [adminRole, stores] }),
      'GET /scopes': () => ({ scopes: [defaultScope] }),
      'PUT /roles/stores': (body) => ({ role: { ...stores, ...(body as object) } }),
      'PUT /roles/admin/two-factor': (body) => {
        adminRole = { ...admin, requires_two_factor: (body as { required: boolean }).required };
        return { role: adminRole };
      },
    });
    render(RolesPage, { params: {} });
    const storesCard = (await screen.findByRole('heading', { name: 'Stores' })).closest('li')!;
    await fireEvent.click(within(storesCard).getByRole('button', { name: 'Edit Stores' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: /Requires two-factor sign-in/ }));
    await fireEvent.click(screen.getByRole('button', { name: 'Save role' }));
    await screen.findByText('Saved Stores.');
    expect((sent.find((r) => r.method === 'PUT')!.body as { requires_two_factor: boolean }).requires_two_factor).toBe(true);

    // Turning it off for admin warns first, and is said once done.
    const adminCard = screen.getByRole('heading', { name: 'admin' }).closest('li')!;
    await fireEvent.click(within(adminCard).getByRole('button', { name: 'Stop requiring two-factor sign-in' }));
    expect(sent.some((r) => r.path === '/roles/admin/two-factor')).toBe(false);
    const confirm = screen.getByRole('group', { name: /Let admins sign in with a password alone\?.*recorded in history/ });
    await fireEvent.click(within(confirm).getByRole('button', { name: 'Stop requiring two-factor sign-in' }));
    await screen.findByText('admin no longer requires two-factor sign-in.');
    expect(sent.find((r) => r.path === '/roles/admin/two-factor')!.body).toEqual({ required: false });
    expect(await screen.findByRole('button', { name: 'Require two-factor sign-in' })).toBeTruthy();
  });

  it('explains an anti-lockout refusal', async () => {
    fakeApi({
      'GET /roles': () => ({ roles: [stores] }),
      'GET /scopes': () => ({ scopes: [defaultScope] }),
      'DELETE /roles/stores': () => ({ status: 400, body: { error: "anti-lockout guard: operation rejected because at least one active user must retain 'users.manage'" } }),
    });
    render(RolesPage, { params: {} });
    const card = (await screen.findByRole('heading', { name: 'Stores' })).closest('li')!;
    await fireEvent.click(within(card).getByRole('button', { name: 'Delete' }));
    await fireEvent.click(within(screen.getByRole('group')).getByRole('button', { name: 'Delete' }));
    expect((await screen.findByRole('alert')).textContent).toContain('would remove the last one');
  });

  it('gives an ordinary role permissions alone, and manages scopes', async () => {
    // Where a role applies is chosen when it is given (#440): an ordinary
    // role's form offers no scopes, and saves its permissions plainly.
    const keepers: Role = { id: 'keepers', name: 'Keepers', description: '', permissions: ['assets.read', 'assets.write'], user_count: 0, requires_two_factor: false, protected: false, public: false };
    let scopes = [defaultScope, tools];
    const { sent } = fakeApi({
      'GET /roles': () => ({ roles: [keepers] }),
      'GET /scopes': () => ({ scopes }),
      'PUT /roles/keepers': (body) => ({ role: { ...keepers, ...(body as object) } }),
      'POST /scopes': () => {
        scopes = [...scopes, { ...tools, id: 'k', name: 'kitchen', category_count: 0, role_count: 0 }];
        return { status: 201, body: {} };
      },
      'PUT /scopes/t': () => ({}),
      'DELETE /scopes/k': () => {
        scopes = scopes.filter((s) => s.id !== 'k');
        return { message: 'Scope deleted' };
      },
    });
    render(RolesPage, { params: {} });

    const card = (await screen.findByRole('heading', { name: 'Keepers' })).closest('li')!;
    await fireEvent.click(within(card).getByRole('button', { name: 'Edit Keepers' }));
    expect(screen.getByText(/Where a role applies is chosen when it is given to someone/)).toBeTruthy();
    for (const label of ['Read assets', 'Edit assets', 'Manage vendors']) {
      expect(screen.queryByRole('combobox', { name: `Where: ${label}` })).toBeNull();
    }
    await fireEvent.click(screen.getByRole('checkbox', { name: /^Print labels — / }));
    await fireEvent.click(screen.getByRole('button', { name: 'Save role' }));
    await screen.findByText('Saved Keepers.');
    expect((sent.find((r) => r.method === 'PUT')!.body as Role).permissions).toEqual(['assets.read', 'assets.write', 'labels.print']);

    // Scopes: the default cannot be changed; others are added, renamed and deleted.
    const defaultCard = screen.getByRole('heading', { name: 'default' }).closest('li')!;
    expect(within(defaultCard).queryByRole('button')).toBeNull();
    expect(screen.getByRole('heading', { name: 'tools' }).closest('li')!.textContent).toContain('On 1 category; used by 1 role.');
    await fireEvent.input(screen.getByLabelText('New scope'), { target: { value: 'kitchen' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Create scope' }));
    await screen.findByText('Created the scope kitchen.');
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({ name: 'kitchen' });

    await fireEvent.click(screen.getByRole('button', { name: 'Rename tools' }));
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'workshop' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Rename' }));
    await screen.findByText('Renamed the scope to workshop.');
    expect(sent.find((r) => r.method === 'PUT' && r.path === '/scopes/t')!.body).toEqual({ name: 'workshop' });

    const kitchen = (await screen.findByRole('heading', { name: 'kitchen' })).closest('li')!;
    await fireEvent.click(within(kitchen).getByRole('button', { name: 'Delete scope' }));
    await fireEvent.click(within(within(kitchen).getByRole('group')).getByRole('button', { name: 'Delete scope' }));
    await screen.findByText('Deleted the scope kitchen.');
  });

  it('counts the vendors on a scope', async () => {
    const keepers: Role = { id: 'keepers', name: 'Keepers', description: '', permissions: ['assets.read'], user_count: 0, requires_two_factor: false, protected: false, public: false };
    fakeApi({
      'GET /roles': () => ({ roles: [keepers] }),
      'GET /scopes': () => ({ scopes: [defaultScope, { ...tools, vendor_count: 2 }] }),
    });
    render(RolesPage, { params: {} });
    await screen.findByRole('heading', { name: 'Keepers' });
    expect(screen.getByRole('heading', { name: 'tools' }).closest('li')!.textContent).toContain('On 1 category and 2 vendors; used by 1 role.');
  });

  it('lets the public role only look, under its own name', async () => {
    const publicRole: Role = { id: 'p', name: 'public', description: 'Everyone, signed in or not', permissions: ['public:assets.read'], user_count: 0, requires_two_factor: false, protected: false, public: true };
    const publicScope: Scope = { ...tools, id: 'ps', name: 'public', reserved: true, category_count: 2, role_count: 1 };
    const { sent } = fakeApi({
      'GET /roles': () => ({ roles: [publicRole] }),
      'GET /scopes': () => ({ scopes: [defaultScope, publicScope, tools] }),
      'PUT /roles/p': (body) => ({ role: { ...publicRole, ...(body as object) } }),
    });
    render(RolesPage, { params: {} });
    // The role, then the scope of the same name.
    const card = (await screen.findAllByRole('heading', { name: 'public' }))[0]!.closest('li')!;
    expect(card.textContent).toContain('Held by everyone, signed in or not.');
    expect(card.textContent).toContain('Read assets in public');
    expect(within(card).queryByRole('button', { name: 'Delete' })).toBeNull();

    await fireEvent.click(within(card).getByRole('button', { name: 'Edit public' }));
    expect((screen.getByLabelText('Name') as HTMLInputElement).readOnly).toBe(true);
    const offered = screen.getAllByRole('checkbox', { name: / — / });
    // Looking, scanning and seeing prices, nothing else.
    expect(offered.map((c) => c.parentElement!.textContent!.trim().split(' — ')[0])).toEqual(['Read assets', 'Scan codes', 'See prices']);
    // The one role whose permissions say where: no one is given it.
    expect((screen.getByRole('combobox', { name: 'Where: Read assets' }) as HTMLSelectElement).value).toBe('some');
    expect((screen.getByRole('checkbox', { name: 'Read assets in public' }) as HTMLInputElement).checked).toBe(true);
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Read assets in tools' }));
    await fireEvent.click(screen.getByRole('button', { name: 'Save role' }));
    await screen.findByText('Saved public.');
    expect((sent.find((r) => r.method === 'PUT')!.body as Role).permissions).toEqual(['public:assets.read', 'tools:assets.read']);

    const scopeCard = screen.getAllByRole('heading', { name: 'public' })[1]!.closest('li')!;
    expect(scopeCard.textContent).toContain('make their assets public. On 2 categories.');
    expect(within(scopeCard).queryByRole('button')).toBeNull();
  });
});

describe('the access matrices (#436)', () => {
  const publicRole: Role = { id: 'p', name: 'public', description: '', permissions: ['public:assets.read'], user_count: 0, requires_two_factor: false, protected: false, public: true };

  it('shows each role by permission, and saves a role as a cell is ticked', async () => {
    const { sent } = fakeApi({
      'GET /roles': () => ({ roles: [admin, stores, publicRole] }),
      'GET /scopes': () => ({ scopes: [defaultScope, tools] }),
      'PUT /roles/stores': (body) => ({ role: { ...stores, ...(body as object) } }),
    });
    render(RolesPage, { params: {} });
    const matrix = await screen.findByRole('region', { name: 'Roles and their permissions' });
    const cell = (name: string) => within(matrix).getByRole('checkbox', { name }) as HTMLInputElement;
    expect(cell('Stores: Record stock').checked).toBe(true);
    expect(cell('Stores: Print labels').checked).toBe(false);
    // The admin role holds everything, and cannot change.
    expect(cell('admin: Manage settings').checked).toBe(true);
    expect(cell('admin: Manage settings').disabled).toBe(true);
    // The public role may only look, says where, and is changed in its form.
    expect(within(matrix).queryByRole('checkbox', { name: 'public: Edit assets' })).toBeNull();
    expect(cell('public: Read assets').checked).toBe(true);
    expect(cell('public: Read assets').disabled).toBe(true);
    expect(cell('public: Read assets').closest('td')!.textContent).toContain('public');

    await fireEvent.click(cell('Stores: Print labels'));
    await screen.findByText('Saved Stores.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ name: 'Stores', description: '', permissions: ['assets.read', 'stock.record', 'labels.print'] });
  });

  it('shows who holds which role, where, and changes one assignment', async () => {
    const reader: Role = { ...stores, id: 'readers', name: 'Readers', permissions: ['assets.read'] };
    const users = [
      { id: 'u1', email: 'ada@hackspace.org', name: 'Ada', role_ids: ['stores', 'readers'], roles: [{ role_id: 'stores', scope_ids: [] }, { role_id: 'readers', scope_ids: ['t'] }] },
      { id: 'u2', email: 'bo@hackspace.org', name: '', role_ids: [], roles: [] },
    ];
    const tokens = [
      { id: 'k1', name: 'Shelf scanner', role_ids: ['readers'], roles: [{ role_id: 'readers', scope_ids: ['t'] }], revoked_at: null },
      { id: 'k2', name: 'Wood shop kiosk', role_ids: ['stores'], roles: [{ role_id: 'stores', scope_ids: [] }], machine_id: 'm1', revoked_at: null },
      { id: 'k3', name: 'Ada laptop', role_ids: [], roles: [], user_id: 'u1', revoked_at: null },
      { id: 'k4', name: 'Old', role_ids: ['stores'], roles: [{ role_id: 'stores', scope_ids: [] }], revoked_at: '2026-01-01T00:00:00Z' },
    ];
    const { sent } = fakeApi({
      'GET /roles': () => ({ roles: [admin, stores, reader, publicRole] }),
      'GET /scopes': () => ({ scopes: [defaultScope, tools] }),
      'GET /users': () => ({ users }),
      'GET /tokens': () => ({ tokens }),
      // A user manager without settings.manage cannot list hooks; the page goes on without them.
      'GET /incoming': () => ({ status: 403, body: { error: 'Forbidden: insufficient permissions' } }),
      'PUT /users/u1/roles': () => ({}),
    });
    render(RolesPage, { params: {} });
    // People is a link to the page's second view, which keeps it in the address.
    expect((await screen.findByRole('link', { name: 'People' })).getAttribute('href')).toBe('/roles?tab=people');
    expect(sent.some((r) => r.path === '/users')).toBe(false); // not read until shown
    cleanup();
    at('people');
    render(RolesPage, { params: {} });
    const matrix = await screen.findByRole('region', { name: 'Who holds which role' });
    // The public role is everyone's: no column.
    expect(within(matrix).queryByRole('columnheader', { name: 'public' })).toBeNull();
    expect(within(matrix).getByRole('button', { name: 'Ada, Stores: everywhere' })).toBeTruthy();
    expect(within(matrix).getByRole('button', { name: 'Ada, Readers: tools' })).toBeTruthy();
    // No name: the email.
    expect(within(matrix).getByRole('button', { name: 'bo@hackspace.org, Stores: not held' })).toBeTruthy();
    // Tokens are shown and changed elsewhere; a kiosk on its machine. Personal and revoked ones are not rows.
    const scanner = within(matrix).getByRole('rowheader', { name: /Shelf scanner/ });
    expect(within(scanner).getByRole('link', { name: 'change on its page' }).getAttribute('href')).toBe('/tokens');
    const kiosk = within(matrix).getByRole('rowheader', { name: /Wood shop kiosk/ });
    expect(within(kiosk).getByRole('link').getAttribute('href')).toBe('/machines');
    expect(within(matrix).queryByRole('rowheader', { name: /Ada laptop/ })).toBeNull();
    expect(within(matrix).queryByRole('rowheader', { name: /^Old/ })).toBeNull();
    // What a token can do is asked of the server by its kind.
    await fireEvent.click(within(scanner).getByRole('button', { name: 'What Shelf scanner can do' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'GET' && r.path === '/access/token/k1')).toBe(true));
    // Its cells are text, not buttons: it is changed on its page.
    expect(within(matrix).queryByRole('button', { name: /^Shelf scanner, / })).toBeNull();

    // Ada's Stores, narrowed to tools; her Readers left as they were.
    await fireEvent.click(within(matrix).getByRole('button', { name: 'Ada, Stores: everywhere' }));
    const form = screen.getByRole('form', { name: 'Ada: Stores' });
    expect((within(form).getByRole('checkbox', { name: 'Holds Stores' }) as HTMLInputElement).checked).toBe(true);
    await fireEvent.click(within(form).getByRole('checkbox', { name: 'Stores in tools' }));
    await fireEvent.click(within(form).getByRole('button', { name: 'Save' }));
    await screen.findByText('Roles updated for Ada.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({
      roles: [
        { role_id: 'readers', scope_ids: ['t'] },
        { role_id: 'stores', scope_ids: ['t'] },
      ],
    });
  });

  it('takes a role away from someone', async () => {
    const users = [{ id: 'u1', email: 'ada@hackspace.org', name: 'Ada', role_ids: ['stores'], roles: [{ role_id: 'stores', scope_ids: [] }] }];
    const { sent } = fakeApi({
      'GET /roles': () => ({ roles: [stores] }),
      'GET /scopes': () => ({ scopes: [defaultScope] }),
      'GET /users': () => ({ users }),
      'GET /tokens': () => ({ tokens: [] }),
      'GET /incoming': () => ({ incoming_hooks: [] }),
      'PUT /users/u1/roles': () => ({}),
    });
    at('people');
    render(RolesPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: 'Ada, Stores: everywhere' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Holds Stores' }));
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByText('Roles updated for Ada.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ roles: [] });
  });
});

describe('access warnings (#439)', () => {
  it('lists what makes access other than it looks, and where to change it', async () => {
    const warnings = [
      { kind: 'empty_scope', scopes: ['machining'], scope_id: 's-m', holders: [{ kind: 'user', id: 'u3', name: 'matteo' }], message: 'The scope machining is on no category and no vendor.' },
      { kind: 'outranked', holder: { kind: 'user', id: 'u2', name: 'abby' }, role: 'admin', scopes: ['fiber_arts'], permissions: ['assets.read'], by: ['member'], message: 'abby holds admin in fiber_arts only, but member already gives assets.read in every scope.' },
    ];
    fakeApi({
      'GET /roles': () => ({ roles: [stores] }),
      'GET /scopes': () => ({ scopes: [defaultScope] }),
      'GET /access/warnings': () => ({ warnings }),
      'GET /users': () => ({ users: [] }),
      'GET /tokens': () => ({ tokens: [] }),
      'GET /incoming': () => ({ incoming_hooks: [] }),
    });
    render(RolesPage, { params: {} });
    const section = await screen.findByRole('region', { name: 'Access that is not what it looks like (2)' });
    expect(section.textContent).toContain('The scope machining is on no category');
    expect(within(section).getByRole('link', { name: 'Choose its categories' }).getAttribute('href')).toBe('/scopes/s-m');
    // An inline link to the page's People view (?tab=people, opened by address in the tests above).
    expect(within(section).getByRole('link', { name: 'See who holds what' }).getAttribute('href')).toBe('/roles?tab=people');
  });

  it('says nothing when there is nothing to say, or the warnings cannot be read', async () => {
    fakeApi({
      'GET /roles': () => ({ roles: [stores] }),
      'GET /scopes': () => ({ scopes: [defaultScope] }),
      'GET /access/warnings': () => ({ status: 403, body: { error: 'Forbidden' } }),
    });
    render(RolesPage, { params: {} });
    await screen.findByRole('region', { name: 'Roles and their permissions' });
    expect(screen.queryByRole('region', { name: /not what it looks like/ })).toBeNull();
  });
});
