<script lang="ts">
  import { stack } from '../../lib/stack';
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { PublicProviders, Role, RoleAssignment, Scope, UserWithRoles } from '../../lib/models';
  import { describeAssignment } from '../../lib/permissions';
  import { session } from '../../lib/session.svelte';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';
  import RolePicker from '../../components/RolePicker.svelte';
  import UserIdentities from './UserIdentities.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let users = $state<UserWithRoles[]>([]);
  // Finding someone among many, by name or email.
  let find = $state('');
  const shown = $derived.by(() => {
    const q = find.trim().toLowerCase();
    return q ? users.filter((u) => u.email.toLowerCase().includes(q) || (u.name ?? '').toLowerCase().includes(q)) : users;
  });
  let roles = $state<Role[]>([]);
  let scopes = $state<Scope[]>([]);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');
  let editingRoles = $state<string | null>(null);
  let renaming = $state<string | null>(null);
  let nameDraft = $state('');
  let roleDraft = $state<RoleAssignment[]>([]);
  // Setting someone's password, for one who has forgotten theirs.
  let settingPassword = $state<string | null>(null);
  // Whose identities at providers are shown.
  let showingIdentities = $state<string | null>(null);
  // While passwords are off, none is set here (docs/access.md#turning-passwords-off).
  let passwordsOn = $state(true);
  request<PublicProviders>('GET', '/auth/providers/public').then(
    (p) => (passwordsOn = p.local_passwords),
    () => {},
  );
  let passwordDraft = $state('');

  // Creating a user.
  let creating = $state(false);
  let newEmail = $state('');
  let newName = $state('');
  let newPassword = $state('');
  let newRoles = $state<RoleAssignment[]>([]);

  // Someone as this page names them: by email, or by name for a person
  // without an account who has none.
  const who = (u: UserWithRoles) => u.email || u.name || '未命名用户';
  // Adding a person without an account (docs/data-model.md#person-fields),
  // and merging one into another person.
  let addingPerson = $state(false);
  let personName = $state('');
  let personEmail = $state('');
  let merging = $state<string | null>(null);
  let mergeInto = $state('');

  async function addPerson(event: SubmitEvent) {
    event.preventDefault();
    const name = personName.trim();
    await act(async () => {
      await request('POST', '/people', { name, email: personEmail });
      addingPerson = false;
      personName = personEmail = '';
    }, `已添加 ${name}。在通过提供商加入或被设置密码之前，他们无法登录。`);
  }

  function merge(event: SubmitEvent, u: UserWithRoles) {
    event.preventDefault();
    const into = users.find((x) => x.id === mergeInto);
    if (!into) return;
    let changed = 0;
    void act(async () => {
      changed = (await request<{ assets: number }>('POST', `/users/${encodeURIComponent(u.id)}/merge`, { into: into.id })).assets;
      merging = null;
      mergeInto = '';
    }, () => `已将 ${who(u)} 合并到 ${who(into)}：${changed} 项资产已更改。`);
  }

  const roleName = (id: string) => roles.find((r) => r.id === id)?.name ?? id;
  const scopeName = (id: string) => scopes.find((s) => s.id === id)?.name ?? id;
  const described = (a: RoleAssignment) => describeAssignment(roleName(a.role_id), a.scope_ids.map(scopeName));

  async function load() {
    try {
      [users, roles, scopes] = await Promise.all([
        request<{ users: UserWithRoles[] }>('GET', '/users').then((r) => r.users ?? []),
        request<{ roles: Role[] }>('GET', '/roles').then((r) => (r.roles ?? []).filter((role) => !role.public)), // everyone holds the public role
        // Extra: without scopes, roles are given in every scope.
        request<{ scopes: Scope[] }>('GET', '/scopes').then((r) => r.scopes ?? [], () => []),
      ]);
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  // The server refuses changes that would leave no one able to manage users;
  // say so plainly.
  function explain(err: unknown): string {
    const msg = messageOf(err);
    return msg.includes('anti-lockout')
      ? '已拒绝：至少必须保留一名拥有“管理用户”权限的活动用户，而此更改将移除最后一名。'
      : msg;
  }

  async function act(action: () => Promise<unknown>, done: string | (() => string)) {
    error = status = '';
    try {
      await action();
      status = typeof done === 'function' ? done() : done;
      await load();
    } catch (err) {
      error = explain(err);
    }
  }

  /** Email an invitation to set a password, or sign in through a provider, instead (docs/access.md#invitations). */
  let newInvite = $state(false);

  async function create(event: SubmitEvent) {
    event.preventDefault();
    await act(async () => {
      const body = newInvite ? { email: newEmail, name: newName, invite: true } : { email: newEmail, name: newName, password: newPassword };
      const res = await request<{ user: { id: string } }>('POST', '/users', body);
      if (newRoles.length) await request('PUT', `/users/${encodeURIComponent(res.user.id)}/roles`, { roles: newRoles });
      creating = false;
      newEmail = newName = newPassword = '';
      newRoles = [];
    }, newInvite ? `用户已创建，并已通过电子邮件发送邀请。` : '用户已创建。');
  }

  function startRename(u: UserWithRoles) {
    renaming = u.id;
    nameDraft = u.name;
  }

  function saveName(event: SubmitEvent, u: UserWithRoles) {
    event.preventDefault();
    void act(async () => {
      await request('PUT', `/users/${encodeURIComponent(u.id)}/name`, { name: nameDraft });
      if (renaming === u.id) renaming = null;
    }, nameDraft.trim() ? `${who(u)} 现在显示为 ${nameDraft.trim()}。` : `${who(u)} 现在以电子邮件显示。`);
  }

  function savePassword(event: SubmitEvent, u: UserWithRoles) {
    event.preventDefault();
    void act(async () => {
      await request('PUT', `/users/${encodeURIComponent(u.id)}/password`, { password: passwordDraft });
      settingPassword = null;
      passwordDraft = '';
    }, `已为 ${who(u)} 设置密码。他们已在所有位置退出登录；请将新密码告知他们。`);
  }

  function startRoles(u: UserWithRoles) {
    editingRoles = u.id;
    roleDraft = u.roles.map((a) => ({ ...a, scope_ids: [...a.scope_ids] }));
  }
</script>

<PageHeader title="用户" lede="可以登录的人、没有账户但在字段中被引用的人，以及决定每个人能做什么的角色。">
  {#snippet actions()}
    {#if !addingPerson}<button type="button" class="btn-secondary" onclick={() => (addingPerson = true)}>添加无账户人员</button>{/if}
    {#if !creating}<button type="button" class="btn-primary" onclick={() => (creating = true)}>新建用户</button>{/if}
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if addingPerson}
  <form class="card mb-4 max-w-2xl space-y-4" onsubmit={addPerson}>
    <h2 class="text-lg font-semibold">添加无账户人员</h2>
    <p class="text-sm text-zinc-600 dark:text-zinc-400">
      一个可在人员字段中选择的名称。他们无法登录：当他们首次通过按已验证电子邮件关联的提供商登录时，会合并到此人员，其字段已归他们所有。
    </p>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="person-name">名称</label>
        <input id="person-name" class="input" required maxlength="255" autocomplete="off" bind:value={personName} />
      </div>
      <div>
        <label class="label" for="person-email">电子邮件（可选）</label>
        <input id="person-email" class="input" type="email" autocomplete="off" bind:value={personEmail} />
      </div>
    </div>
    <div class="flex gap-2">
      <button type="submit" class="btn-primary">添加人员</button>
      <button type="button" class="btn-secondary" onclick={() => (addingPerson = false)}>取消</button>
    </div>
  </form>
{/if}

{#if creating}
  <form class="card mb-4 max-w-2xl space-y-4" onsubmit={create}>
    <h2 class="text-lg font-semibold">新建用户</h2>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="new-email">电子邮件</label>
        <input id="new-email" class="input" type="email" required autocomplete="off" bind:value={newEmail} />
      </div>
      <div>
        <label class="label" for="new-name">名称</label>
        <input id="new-name" class="input" required maxlength="255" autocomplete="off" aria-describedby="new-name-help" bind:value={newName} />
        <p id="new-name-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">资产页面显示他们的方式；这些页面从不显示电子邮件。登录使用电子邮件。</p>
      </div>
      {#if !newInvite}
        <div>
          <label class="label" for="new-password">初始密码</label>
          <input id="new-password" class="input" type="password" required minlength="8" maxlength="72" autocomplete="new-password" aria-describedby="new-password-help" bind:value={newPassword} />
          <p id="new-password-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">8-72 个字符。登录后可自行更改。</p>
        </div>
      {/if}
    </div>
    <label class="flex items-start gap-2 text-sm">
      <input type="checkbox" class="mt-1" bind:checked={newInvite} />
      <span>
        通过电子邮件向他们发送邀请，而不是设置密码
        <span class="block text-xs text-zinc-600 dark:text-zinc-400">他们可以自行设置密码，或通过提供商登录。该链接仅可使用一次，有效期为七天。</span>
      </span>
    </label>
    <RolePicker id="new-roles" {roles} {scopes} bind:value={newRoles} />
    <div class="flex gap-2">
      <button type="submit" class="btn-primary">创建用户</button>
      <button type="button" class="btn-secondary" onclick={() => (creating = false)}>取消</button>
    </div>
  </form>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载用户…</p>
{:else}
  <div class="mb-4 max-w-sm">
    <label class="label" for="users-find">查找人员</label>
    <input id="users-find" class="input" type="search" placeholder="姓名或电子邮件" autocomplete="off" bind:value={find} />
  </div>
  <div class="overflow-x-auto">
    <table class="w-full text-left text-sm" use:stack>
      <thead class="border-b border-zinc-300 dark:border-zinc-700">
        <tr>
          <th scope="col" class="py-2 pr-4">名称</th>
          <th scope="col" class="py-2 pr-4">电子邮件</th>
          <th scope="col" class="py-2 pr-4">状态</th>
          <th scope="col" class="py-2 pr-4">角色</th>
          <th scope="col" class="py-2"><span class="sr-only">操作</span></th>
        </tr>
      </thead>
      <tbody>
        {#each shown as u (u.id)}
          <tr class="border-b border-zinc-200 align-top dark:border-zinc-800">
            <td class="py-2 pr-4">
              {#if renaming === u.id}
                <form class="flex flex-wrap gap-2" onsubmit={(event) => saveName(event, u)}>
                  <label class="sr-only" for="name-{u.id}">{who(u)} 的名称</label>
                  <input id="name-{u.id}" class="input w-48" required maxlength="255" bind:value={nameDraft} />
                  <button type="submit" class="btn-primary">保存名称</button>
                  <button type="button" class="btn-secondary" onclick={() => (renaming = null)}>取消</button>
                </form>
              {:else}
                {u.name || '—'}
              {/if}
            </td>
            <td class="py-2 pr-4 font-medium">{u.email || '—'}{#if u.id === session.user?.id}{' '}<span class="text-xs text-zinc-600 dark:text-zinc-400">（你）</span>{/if}</td>
            <td class="py-2 pr-4">
              {u.is_active ? '启用' : '已停用'}
              {#if u.can_sign_in === false}
                <span class="block text-xs text-zinc-600 dark:text-zinc-400">无账户：无法登录</span>
              {/if}
              {#if u.sign_in_delayed_until}
                <span class="block text-xs text-amber-900 dark:text-amber-200">密码错误次数过多：登录需等待至 {new Date(u.sign_in_delayed_until).toLocaleTimeString()}</span>
              {/if}
              {#if u.two_factor}
                <span class="block text-xs text-zinc-600 dark:text-zinc-400">双因素登录</span>
              {/if}
            </td>
            <td class="py-2 pr-4">
              {#if editingRoles === u.id}
                <RolePicker id="roles-{u.id}" legend="{who(u)} 的角色" {roles} {scopes} bind:value={roleDraft} />
                <div class="flex gap-2 pt-1">
                  <button type="button" class="btn-secondary" onclick={() => act(async () => { await request('PUT', `/users/${encodeURIComponent(u.id)}/roles`, { roles: roleDraft }); if (editingRoles === u.id) editingRoles = null; }, `已更新 ${who(u)} 的角色。`)}>保存角色</button>
                  <button type="button" class="btn-secondary" onclick={() => (editingRoles = null)}>取消</button>
                </div>
              {:else}
                {u.roles.map(described).join('；') || '无'}
              {/if}
            </td>
            <td class="py-2 text-right">
              <span class="inline-flex flex-wrap justify-end gap-2">
                {#if renaming !== u.id}
                  <button type="button" class="btn-secondary" aria-label="重命名 {who(u)}" onclick={() => startRename(u)}>重命名</button>
                {/if}
                {#if editingRoles !== u.id && u.can_sign_in !== false}
                  <button type="button" class="btn-secondary" aria-label="更改 {who(u)} 的角色" onclick={() => startRoles(u)}>更改角色</button>
                {/if}
                {#if u.can_sign_in === false && merging !== u.id}
                  <button type="button" class="btn-secondary" aria-label="将 {who(u)} 合并到其他人员" onclick={() => { merging = u.id; mergeInto = ''; }}>合并到…</button>
                {/if}
                {#if settingPassword !== u.id && passwordsOn}
                  <button type="button" class="btn-secondary" aria-label="为 {who(u)} 设置密码" onclick={() => { settingPassword = u.id; passwordDraft = ''; }}>设置密码</button>
                {/if}
                {#if showingIdentities !== u.id}
                  <button type="button" class="btn-secondary" aria-label="{who(u)} 的身份" onclick={() => (showingIdentities = u.id)}>身份</button>
                {/if}
                {#if u.is_active && u.email}
                  <button
                    type="button"
                    class="btn-secondary"
                    aria-label="向 {who(u)} 发送邀请"
                    onclick={() => act(() => request('POST', `/users/${encodeURIComponent(u.id)}/invite`), `已向 ${who(u)} 发送邀请。`)}>发送邀请</button>
                {/if}
                {#if u.sign_in_delayed_until}
                  <button
                    type="button"
                    class="btn-secondary"
                    aria-label="清除 {who(u)} 的登录延迟"
                    onclick={() => act(() => request('DELETE', `/users/${encodeURIComponent(u.id)}/sign-in-delay`), `${who(u)} 现在可以立即登录。`)}
                  >清除登录延迟</button>
                {/if}
                {#if u.two_factor}
                  <ConfirmButton
                    label="移除第二因素"
                    question="移除 {who(u)} 的第二因素？他们将在所有位置退出登录，并在重新设置之前只能使用密码登录。仅应对确实丢失了第二因素且身份已确认的人执行此操作。"
                    onconfirm={() => act(() => request('DELETE', `/users/${encodeURIComponent(u.id)}/factors`), `${who(u)} 现在只能使用密码登录。`)}
                  />
                {/if}
                <button
                  type="button"
                  class="btn-secondary"
                  aria-label="{u.is_active ? '停用' : '启用'} {who(u)}"
                  onclick={() => act(() => request('PATCH', `/users/${encodeURIComponent(u.id)}/status`, { is_active: !u.is_active }), `${who(u)} 已${u.is_active ? '停用' : '启用'}。`)}
                >
                  {u.is_active ? '停用' : '启用'}
                </button>
                <ConfirmButton
                  label="归档"
                  question="归档 {who(u)}？他们将退出登录，且无法再次登录。"
                  onconfirm={() => act(() => request('DELETE', `/users/${encodeURIComponent(u.id)}`), `${who(u)} 已归档。`)}
                />
              </span>
              {#if showingIdentities === u.id}
                <UserIdentities userId={u.id} email={who(u)} onclose={() => (showingIdentities = null)} />
              {/if}
              {#if merging === u.id}
                <form class="mt-2 flex flex-wrap justify-end gap-2" onsubmit={(event) => merge(event, u)}>
                  <label class="sr-only" for="merge-{u.id}">将 {who(u)} 合并到</label>
                  <select id="merge-{u.id}" class="input w-56" required bind:value={mergeInto}>
                    <option value="">合并到…</option>
                    {#each users.filter((x) => x.id !== u.id) as x (x.id)}<option value={x.id}>{x.name || x.email}{x.email && x.name ? ` (${x.email})` : ''}</option>{/each}
                  </select>
                  <button type="submit" class="btn-primary">合并</button>
                  <button type="button" class="btn-secondary" onclick={() => (merging = null)}>取消</button>
                </form>
              {/if}
              {#if settingPassword === u.id}
                <form class="mt-2 flex flex-wrap justify-end gap-2" onsubmit={(event) => savePassword(event, u)}>
                  <label class="sr-only" for="password-{u.id}">{who(u)} 的新密码</label>
                  <input id="password-{u.id}" class="input w-48" type="password" required minlength="8" maxlength="72" autocomplete="new-password" placeholder="8-72 个字符" bind:value={passwordDraft} />
                  <button type="submit" class="btn-primary">保存密码</button>
                  <button type="button" class="btn-secondary" onclick={() => (settingPassword = null)}>取消</button>
                </form>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>

  <p class="mt-6 text-sm">
    每个角色允许的操作在 <a class="underline" href="/roles">角色</a> 页面设置。仅授予某些范围的角色只能作用于这些范围内的资产，不能执行其他操作。
  </p>
  <p class="mt-2 text-sm text-zinc-600 dark:text-zinc-400">
    <strong>停用</strong>会阻止某人登录，直至再次启用。<strong>归档</strong>会永久移除他们；其历史操作记录仍会保留。
  </p>
{/if}
