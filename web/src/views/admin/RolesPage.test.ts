import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import RolesPage from './RolesPage.svelte';
import { fakeApi } from '../../test/fetch';
import { session } from '../../lib/session.svelte';
import type { Role, Scope } from '../../lib/models';

const admin: Role = { id: 'admin', name: 'admin', description: 'Everything', permissions: ['assets.read', 'users.manage'], user_count: 1, requires_two_factor: true, protected: true, public: false };
const stores: Role = { id: 'stores', name: 'Stores', description: '', permissions: ['assets.read', 'stock.record'], user_count: 2, requires_two_factor: false, protected: false, public: false };
const defaultScope: Scope = { id: 'd', name: 'default', created_at: '', reserved: true, category_count: 0, role_count: 0, assignment_count: 0 };
const tools: Scope = { id: 't', name: 'tools', created_at: '', reserved: false, category_count: 1, role_count: 1, assignment_count: 0 };

beforeEach(() => {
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
    expect(adminCard.textContent).toContain('始终拥有所有权限');
    expect(adminCard.textContent).toContain('要求双因素登录。');
    expect(within(adminCard).queryByRole('button', { name: /编辑|删除/ })).toBeNull();
    const storesCard = screen.getByRole('heading', { name: 'Stores' }).closest('li')!;
    expect(storesCard.textContent).toContain('由 2 位用户 持有。');
    expect(storesCard.textContent).toContain('查看资产、记录库存');

    // A new role starts with read access.
    await fireEvent.click(screen.getByRole('button', { name: '新建角色' }));
    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'Readers' } });
    await fireEvent.click(screen.getByRole('button', { name: '创建角色' }));
    await screen.findByText('已创建 Readers。');
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({ name: 'Readers', description: '', permissions: ['assets.read'], requires_two_factor: false });

    await fireEvent.click(within(storesCard).getByRole('button', { name: '编辑 Stores' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: /打印标签/ }));
    await fireEvent.click(screen.getByRole('button', { name: '保存角色' }));
    await screen.findByText('已保存 Stores。');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({
      name: 'Stores',
      description: '',
      permissions: ['assets.read', 'stock.record', 'labels.print'],
      requires_two_factor: false,
    });

    // Deleting warns how many hold it.
    await fireEvent.click(within(storesCard).getByRole('button', { name: '删除' }));
    const confirm = screen.getByRole('group', { name: '删除 Stores？2 位用户将失去该角色允许的所有权限。' });
    await fireEvent.click(within(confirm).getByRole('button', { name: '删除' }));
    await screen.findByText('已删除 Stores。');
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
    await fireEvent.click(within(storesCard).getByRole('button', { name: '编辑 Stores' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: /要求双因素登录/ }));
    await fireEvent.click(screen.getByRole('button', { name: '保存角色' }));
    await screen.findByText('已保存 Stores。');
    expect((sent.find((r) => r.method === 'PUT')!.body as { requires_two_factor: boolean }).requires_two_factor).toBe(true);

    // Turning it off for admin warns first, and is said once done.
    const adminCard = screen.getByRole('heading', { name: 'admin' }).closest('li')!;
    await fireEvent.click(within(adminCard).getByRole('button', { name: '停止要求双因素登录' }));
    expect(sent.some((r) => r.path === '/roles/admin/two-factor')).toBe(false);
    const confirm = screen.getByRole('group', { name: /让管理员仅凭密码登录？.*会记录在历史中/ });
    await fireEvent.click(within(confirm).getByRole('button', { name: '停止要求双因素登录' }));
    await screen.findByText('admin 不再要求双因素登录。');
    expect(sent.find((r) => r.path === '/roles/admin/two-factor')!.body).toEqual({ required: false });
    expect(await screen.findByRole('button', { name: '要求双因素登录' })).toBeTruthy();
  });

  it('explains an anti-lockout refusal', async () => {
    fakeApi({
      'GET /roles': () => ({ roles: [stores] }),
      'GET /scopes': () => ({ scopes: [defaultScope] }),
      'DELETE /roles/stores': () => ({ status: 400, body: { error: "anti-lockout guard: operation rejected because at least one active user must retain 'users.manage'" } }),
    });
    render(RolesPage, { params: {} });
    const card = (await screen.findByRole('heading', { name: 'Stores' })).closest('li')!;
    await fireEvent.click(within(card).getByRole('button', { name: '删除' }));
    await fireEvent.click(within(screen.getByRole('group')).getByRole('button', { name: '删除' }));
    expect((await screen.findByRole('alert')).textContent).toContain('此更改将移除最后一名');
  });

  it('gives permissions in some scopes only, and manages scopes', async () => {
    const keepers: Role = { id: 'keepers', name: 'Keepers', description: '', permissions: ['assets.read', 'tools:assets.write'], user_count: 0, requires_two_factor: false, protected: false, public: false };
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
    expect(card.textContent).toContain('查看资产、tools 中的编辑资产');

    // Editing in the default scope as well as the tools.
    await fireEvent.click(within(card).getByRole('button', { name: '编辑 Keepers' }));
    expect((screen.getByRole('combobox', { name: '适用范围：查看资产' }) as HTMLSelectElement).value).toBe('all');
    expect((screen.getByRole('combobox', { name: '适用范围：编辑资产' }) as HTMLSelectElement).value).toBe('some');
    expect((screen.getByRole('checkbox', { name: 'tools 中的 编辑资产' }) as HTMLInputElement).checked).toBe(true);
    await fireEvent.click(screen.getByRole('checkbox', { name: 'default 中的 编辑资产' }));
    // Unscoped permissions offer no choice.
    await fireEvent.click(screen.getByRole('checkbox', { name: /打印标签/ }));
    expect(screen.queryByRole('combobox', { name: '适用范围：打印标签' })).toBeNull();
    // Narrowing reading to some scopes keeps it chosen until one is ticked.
    await fireEvent.change(screen.getByRole('combobox', { name: '适用范围：查看资产' }), { target: { value: 'some' } });
    expect((screen.getByRole('checkbox', { name: /^查看资产 — / }) as HTMLInputElement).checked).toBe(true);
    await fireEvent.click(screen.getByRole('checkbox', { name: 'tools 中的 查看资产' }));
    await fireEvent.click(screen.getByRole('button', { name: '保存角色' }));
    await screen.findByText('已保存 Keepers。');
    expect((sent.find((r) => r.method === 'PUT')!.body as Role).permissions).toEqual([
      'tools:assets.write',
      'default:assets.write',
      'labels.print',
      'tools:assets.read',
    ]);

    // Scopes: the default cannot be changed; others are added, renamed and deleted.
    const defaultCard = screen.getByRole('heading', { name: 'default' }).closest('li')!;
    expect(within(defaultCard).queryByRole('button')).toBeNull();
    expect(screen.getByRole('heading', { name: 'tools' }).closest('li')!.textContent).toContain('应用于 1 个分类；被 1 个角色 使用。');
    await fireEvent.input(screen.getByLabelText('新建范围'), { target: { value: 'kitchen' } });
    await fireEvent.click(screen.getByRole('button', { name: '创建范围' }));
    await screen.findByText('已创建范围 kitchen。');
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({ name: 'kitchen' });

    await fireEvent.click(screen.getByRole('button', { name: '重命名 tools' }));
    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'workshop' } });
    await fireEvent.click(screen.getByRole('button', { name: '重命名' }));
    await screen.findByText('已将范围重命名为 workshop。');
    expect(sent.find((r) => r.method === 'PUT' && r.path === '/scopes/t')!.body).toEqual({ name: 'workshop' });

    const kitchen = (await screen.findByRole('heading', { name: 'kitchen' })).closest('li')!;
    await fireEvent.click(within(kitchen).getByRole('button', { name: '删除范围' }));
    await fireEvent.click(within(within(kitchen).getByRole('group')).getByRole('button', { name: '删除范围' }));
    await screen.findByText('已删除范围 kitchen。');
  });

  it('gives managing vendors in some scopes only, and counts the vendors on a scope', async () => {
    const keepers: Role = { id: 'keepers', name: 'Keepers', description: '', permissions: ['assets.read'], user_count: 0, requires_two_factor: false, protected: false, public: false };
    const { sent } = fakeApi({
      'GET /roles': () => ({ roles: [keepers] }),
      'GET /scopes': () => ({ scopes: [defaultScope, { ...tools, vendor_count: 2 }] }),
      'PUT /roles/keepers': (body) => ({ role: { ...keepers, ...(body as object) } }),
    });
    render(RolesPage, { params: {} });
    const card = (await screen.findByRole('heading', { name: 'Keepers' })).closest('li')!;
    expect(screen.getByRole('heading', { name: 'tools' }).closest('li')!.textContent).toContain('应用于 1 个分类 和 2 个供应商；被 1 个角色 使用。');

    await fireEvent.click(within(card).getByRole('button', { name: '编辑 Keepers' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: /^管理供应商 — / }));
    await fireEvent.change(screen.getByRole('combobox', { name: '适用范围：管理供应商' }), { target: { value: 'some' } });
    await fireEvent.click(screen.getByRole('checkbox', { name: 'tools 中的 管理供应商' }));
    await fireEvent.click(screen.getByRole('button', { name: '保存角色' }));
    await screen.findByText('已保存 Keepers。');
    expect((sent.find((r) => r.method === 'PUT')!.body as Role).permissions).toEqual(['assets.read', 'tools:vendors.manage']);
  });

  it('lets the public role only look, under its own name', async () => {
    const publicRole: Role = { id: 'p', name: 'public', description: 'Everyone, signed in or not', permissions: ['public:assets.read'], user_count: 0, requires_two_factor: false, protected: false, public: true };
    const publicScope: Scope = { ...tools, id: 'ps', name: 'public', reserved: true, category_count: 2, role_count: 1 };
    fakeApi({
      'GET /roles': () => ({ roles: [publicRole] }),
      'GET /scopes': () => ({ scopes: [defaultScope, publicScope] }),
    });
    render(RolesPage, { params: {} });
    // The role, then the scope of the same name.
    const card = (await screen.findAllByRole('heading', { name: 'public' }))[0]!.closest('li')!;
    expect(card.textContent).toContain('无论是否登录，每个人都拥有此角色。');
    expect(card.textContent).toContain('public 中的查看资产');
    expect(within(card).queryByRole('button', { name: '删除' })).toBeNull();

    await fireEvent.click(within(card).getByRole('button', { name: '编辑 public' }));
    expect((screen.getByLabelText('名称') as HTMLInputElement).readOnly).toBe(true);
    const offered = screen.getAllByRole('checkbox', { name: / — / });
    // Looking, scanning and seeing prices, nothing else.
    expect(offered.map((c) => c.parentElement!.textContent!.trim().split(' — ')[0])).toEqual(['查看资产', '扫描代码', '查看价格']);

    const scopeCard = screen.getAllByRole('heading', { name: 'public' })[1]!.closest('li')!;
    expect(scopeCard.textContent).toContain('将其用于分类可使分类中的资产公开。应用于 2 个分类。');
    expect(within(scopeCard).queryByRole('button')).toBeNull();
  });
});
