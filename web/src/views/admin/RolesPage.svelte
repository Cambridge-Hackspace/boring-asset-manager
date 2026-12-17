<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Permission, PermissionKey, Role, Scope } from '../../lib/models';
  import { describeKey, heldIn, permissions, publicAllowed, scopable, setHeld } from '../../lib/permissions';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let roles = $state<Role[]>([]);
  let scopes = $state<Scope[]>([]);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');

  // The role being edited: null for none, '' for a new one.
  let editing = $state<string | null>(null);
  let draft = $state<{ name: string; description: string; permissions: PermissionKey[]; requires_two_factor: boolean }>({
    name: '',
    description: '',
    permissions: [],
    requires_two_factor: false,
  });

  async function load() {
    try {
      const [r, s] = await Promise.all([
        request<{ roles: Role[] }>('GET', '/roles'),
        request<{ scopes: Scope[] }>('GET', '/scopes'),
      ]);
      roles = r.roles ?? [];
      scopes = s.scopes ?? [];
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

  // The public role, being edited: it keeps its name and may only read.
  let editingPublic = $state(false);
  const offered = $derived(editingPublic ? permissions.filter((p) => publicAllowed.includes(p.key)) : permissions);

  function start(role?: Role) {
    error = status = '';
    editing = role?.id ?? '';
    editingPublic = !!role?.public;
    onlySome = [];
    draft = role
      ? { name: role.name, description: role.description, permissions: [...role.permissions], requires_two_factor: role.requires_two_factor }
      : { name: '', description: '', permissions: ['assets.read'], requires_two_factor: false };
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    try {
      if (editing) await request('PUT', `/roles/${encodeURIComponent(editing)}`, draft);
      else await request('POST', '/roles', draft);
      status = editing ? `已保存 ${draft.name.trim()}。` : `已创建 ${draft.name.trim()}。`;
      editing = null;
      await load();
    } catch (err) {
      error = explain(err);
    }
  }

  // Whether a role requires two-factor sign-in: how the admin role's is
  // changed, and recorded in history when turned off.
  async function requireTwoFactor(role: Role, required: boolean) {
    error = status = '';
    try {
      await request('PUT', `/roles/${encodeURIComponent(role.id)}/two-factor`, { required });
      status = required ? `${role.name} 要求双因素登录。` : `${role.name} 不再要求双因素登录。`;
      await load();
    } catch (err) {
      error = explain(err);
    }
  }

  async function remove(role: Role) {
    error = status = '';
    try {
      await request('DELETE', `/roles/${encodeURIComponent(role.id)}`);
      status = `已删除 ${role.name}。`;
      if (editing === role.id) editing = null;
      await load();
    } catch (err) {
      error = explain(err);
    }
  }

  const holders = (n: number) => (n === 1 ? '1 位用户' : `${n} 位用户`);

  // Scopes matter once there is one besides the default.
  const scoped = $derived(scopes.length > 1);

  // Permissions set to "Only in…", which stay chosen while no scope is ticked yet.
  let onlySome = $state<Permission[]>([]);
  const chosen = (p: Permission, held: 'all' | string[]) => held === 'all' || held.length > 0 || onlySome.includes(p);

  function toggle(p: Permission, on: boolean) {
    onlySome = onlySome.filter((x) => x !== p);
    draft.permissions = setHeld(draft.permissions, p, on ? 'all' : []);
  }

  function choose(p: Permission, where: string) {
    onlySome = where === 'all' ? onlySome.filter((x) => x !== p) : [...onlySome, p];
    draft.permissions = setHeld(draft.permissions, p, where === 'all' ? 'all' : []);
  }

  function toggleScope(p: Permission, scope: string, on: boolean) {
    const held = heldIn(draft.permissions, p);
    const now = held === 'all' ? [] : held;
    draft.permissions = setHeld(draft.permissions, p, on ? [...now, scope] : now.filter((s) => s !== scope));
  }

  // Scopes themselves: the one being renamed, and a new one's name.
  let renaming = $state<string | null>(null);
  let scopeName = $state('');
  let newScope = $state('');

  async function saveScope(event: SubmitEvent, id?: string) {
    event.preventDefault();
    error = status = '';
    const name = (id ? scopeName : newScope).trim();
    try {
      if (id) await request('PUT', `/scopes/${encodeURIComponent(id)}`, { name });
      else await request('POST', '/scopes', { name });
      status = id ? `已将范围重命名为 ${name}。` : `已创建范围 ${name}。`;
      renaming = null;
      newScope = '';
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function removeScope(scope: Scope) {
    error = status = '';
    try {
      await request('DELETE', `/scopes/${encodeURIComponent(scope.id)}`);
      status = `已删除范围 ${scope.name}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
</script>

<PageHeader title="角色" lede="角色是一组权限。人员可以拥有任意数量的角色，并可执行其中任何角色允许的所有操作。">
  {#snippet actions()}
    {#if editing === null}<button type="button" class="btn-primary" onclick={() => start()}>新建角色</button>{/if}
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if editing !== null}
  <form class="card mb-6 max-w-2xl space-y-4" onsubmit={save}>
    <h2 class="text-lg font-semibold">{editing ? '编辑角色' : '新建角色'}</h2>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="role-name">名称</label>
        <input id="role-name" class="input" required maxlength="64" readonly={editingPublic} bind:value={draft.name} />
      </div>
      <div>
        <label class="label" for="role-description">描述（可选）</label>
        <input id="role-description" class="input" maxlength="255" bind:value={draft.description} />
      </div>
    </div>
    {#if !editingPublic}
      <label class="flex items-start gap-2 text-sm">
        <input type="checkbox" class="mt-1" bind:checked={draft.requires_two_factor} />
        <span>
          <span class="font-medium">要求双因素登录</span>
          <span class="text-zinc-600 dark:text-zinc-400">
            — 持有该角色的人登录时必须使用第二因素；尚未设置的人需在下次登录时先设置第二因素，才能进行其他操作。
          </span>
        </span>
      </label>
    {/if}
    <fieldset class="space-y-2">
      <legend class="label">权限</legend>
      {#if editingPublic}
        <p class="text-sm text-zinc-600 dark:text-zinc-400">无论是否登录，每个人都拥有此角色，因此它只能查看。</p>
      {/if}
      {#each offered as p (p.key)}
        {@const held = heldIn(draft.permissions, p.key)}
        <div>
          <label class="flex items-start gap-2 text-sm">
            <input
              class="mt-1"
              type="checkbox"
              checked={chosen(p.key, held)}
              onchange={(e) => toggle(p.key, e.currentTarget.checked)}
            />
            <span><span class="font-medium">{p.label}</span> <span class="text-zinc-600 dark:text-zinc-400">— {p.description}</span></span>
          </label>
          {#if scoped && scopable.includes(p.key) && chosen(p.key, held)}
            <div class="mt-1 ml-6 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
              <select
                class="input w-auto"
                aria-label="适用范围：{p.label}"
                value={held === 'all' ? 'all' : 'some'}
                onchange={(e) => choose(p.key, e.currentTarget.value)}
              >
                <option value="all">所有范围</option>
                <option value="some">仅在…</option>
              </select>
              {#if held !== 'all'}
                {#each scopes as s (s.id)}
                  <label class="flex items-center gap-1">
                    <input
                      type="checkbox"
                      aria-label="{s.name} 中的 {p.label}"
                      checked={held.includes(s.name)}
                      onchange={(e) => toggleScope(p.key, s.name, e.currentTarget.checked)}
                    />
                    {s.name}
                  </label>
                {/each}
              {/if}
            </div>
          {/if}
        </div>
      {/each}
    </fieldset>
    <div class="flex gap-2">
      <button type="submit" class="btn-primary">{editing ? '保存角色' : '创建角色'}</button>
      <button type="button" class="btn-secondary" onclick={() => (editing = null)}>取消</button>
    </div>
  </form>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载角色…</p>
{:else}
  <ul class="space-y-3">
    {#each roles as r (r.id)}
      <li class="card">
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 class="font-semibold">{r.name}</h2>
            {#if r.description}<p class="text-sm text-zinc-600 dark:text-zinc-400">{r.description}</p>{/if}
            <p class="text-sm">{r.public ? '无论是否登录，每个人都拥有此角色。' : `由 ${holders(r.user_count)} 持有。`}</p>
            {#if r.requires_two_factor}<p class="text-sm font-medium">要求双因素登录。</p>{/if}
          </div>
          {#if r.protected}
            <span class="inline-flex flex-col items-end gap-2">
              <p class="text-sm text-zinc-600 dark:text-zinc-400">内置：始终拥有所有权限。</p>
              {#if r.requires_two_factor}
                <ConfirmButton
                  label="停止要求双因素登录"
                  question="让管理员仅凭密码登录？任何知道其密码的人届时将拥有所有权限。此操作会记录在历史中。"
                  onconfirm={() => requireTwoFactor(r, false)}
                />
              {:else}
                <button type="button" class="btn-secondary" onclick={() => requireTwoFactor(r, true)}>要求双因素登录</button>
              {/if}
            </span>
          {:else}
            <span class="inline-flex flex-wrap gap-2">
              <button type="button" class="btn-secondary" aria-label="编辑 {r.name}" onclick={() => start(r)}>编辑</button>
              {#if !r.public}
                <ConfirmButton
                  label="删除"
                  question={r.user_count
                    ? `删除 ${r.name}？${holders(r.user_count)}将失去该角色允许的所有权限。`
                    : `删除 ${r.name}？`}
                  onconfirm={() => remove(r)}
                />
              {/if}
            </span>
          {/if}
        </div>
        <p class="mt-2 text-sm">
          {r.protected ? '所有权限' : r.permissions.map(describeKey).join('、') || '无权限'}
        </p>
      </li>
    {/each}
  </ul>
{/if}

<section class="mt-8 max-w-2xl" aria-labelledby="scopes-heading">
  <h2 id="scopes-heading" class="mb-2 text-xl font-semibold">范围</h2>
  <p class="mb-4 text-sm text-zinc-600 dark:text-zinc-400">
    范围是分类上的标签，会传递给其子分类。角色可以仅在部分范围中拥有资产权限，此时它只作用于这些范围内的资产。不属于其他范围的资产位于 <span class="font-mono">default</span> 中。
  </p>
  <form class="mb-4 flex flex-wrap items-end gap-2" onsubmit={(e) => saveScope(e)}>
    <div>
      <label class="label" for="new-scope">新建范围</label>
      <input id="new-scope" class="input" required maxlength="64" placeholder="例如 workshop" bind:value={newScope} />
    </div>
    <button type="submit" class="btn-secondary">创建范围</button>
  </form>
  <ul class="space-y-2">
    {#each scopes as s (s.id)}
      <li class="card flex flex-wrap items-center justify-between gap-2">
        {#if renaming === s.id}
          <form class="flex flex-wrap items-end gap-2" onsubmit={(e) => saveScope(e, s.id)}>
            <div>
              <label class="label" for="scope-{s.id}">名称</label>
              <input id="scope-{s.id}" class="input" required maxlength="64" bind:value={scopeName} />
            </div>
            <button type="submit" class="btn-primary">重命名</button>
            <button type="button" class="btn-secondary" onclick={() => (renaming = null)}>取消</button>
          </form>
        {:else}
          <div>
            <h3 class="font-mono font-semibold">{s.name}</h3>
            <p class="text-sm text-zinc-600 dark:text-zinc-400">
              {s.name === 'public'
                ? `内置：所有人（无论是否登录）都可查看的内容。将其用于分类可使分类中的资产公开。应用于 ${count(s.category_count, '个分类', '个分类')}${s.vendor_count ? ` 和 ${count(s.vendor_count, '个供应商', '个供应商')}` : ''}。`
                : s.reserved
                ? '内置：未归入其他范围的资产。'
                : `应用于 ${count(s.category_count, '个分类', '个分类')}${s.vendor_count ? ` 和 ${count(s.vendor_count, '个供应商', '个供应商')}` : ''}；被 ${count(s.role_count, '个角色', '个角色')} 使用${s.assignment_count ? `；已在此范围内授予人员和令牌 ${count(s.assignment_count, '次', '次')}` : ''}。`}
            </p>
          </div>
          {#if !s.reserved}
            <span class="inline-flex flex-wrap gap-2">
              <button type="button" class="btn-secondary" aria-label="重命名 {s.name}" onclick={() => ((renaming = s.id), (scopeName = s.name))}>
                重命名
              </button>
              <ConfirmButton label="删除范围" question="删除范围 {s.name}？" onconfirm={() => removeScope(s)} />
            </span>
          {/if}
        {/if}
      </li>
    {/each}
  </ul>
</section>
