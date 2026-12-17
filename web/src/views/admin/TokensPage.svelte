<script lang="ts">
  import { stack } from '../../lib/stack';
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { APIToken, LiveConnection, Role, RoleAssignment, Scope } from '../../lib/models';
  import { describeAssignment } from '../../lib/permissions';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';
  import RolePicker from '../../components/RolePicker.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let tokens = $state<APIToken[]>([]);
  let roles = $state<Role[]>([]);
  let scopes = $state<Scope[]>([]);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');

  // Making a token, and the secret of the one just made, shown once.
  let creating = $state(false);
  let name = $state('');
  let assigned = $state<RoleAssignment[]>([]);
  let lifetime = $state('90');
  let made = $state<{ name: string; secret: string } | null>(null);
  let copied = $state(false);

  const lifetimes: [string, string][] = [
    ['30', '30 天'],
    ['90', '90 天'],
    ['365', '1 年'],
    ['', '永不过期'],
  ];

  const roleName = (id: string) => roles.find((r) => r.id === id)?.name ?? id;
  const scopeName = (id: string) => scopes.find((s) => s.id === id)?.name ?? id;
  const described = (a: RoleAssignment) => describeAssignment(roleName(a.role_id), a.scope_ids.map(scopeName));
  const when = (iso: string | null) => (iso ? new Date(iso).toLocaleDateString() : '');

  // Live connections each token holds open now, on any server (docs/hooks.md).
  let connections = $state<LiveConnection[]>([]);
  const liveFor = (id: string) => connections.filter((c) => c.token_id === id);

  async function load() {
    try {
      [tokens, roles, scopes, connections] = await Promise.all([
        request<{ tokens: APIToken[] }>('GET', '/tokens').then((r) => r.tokens ?? []),
        request<{ roles: Role[] }>('GET', '/roles').then((r) => (r.roles ?? []).filter((role) => !role.public)), // everyone holds the public role
        // Extra: without scopes, roles are given in every scope.
        request<{ scopes: Scope[] }>('GET', '/scopes').then((r) => r.scopes ?? [], () => []),
        // Extra: the tokens show without it.
        request<{ connections: LiveConnection[] }>('GET', '/tokens/connections').then((r) => r.connections ?? [], () => []),
      ]);
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  function standing(t: APIToken): string {
    if (t.revoked_at) return `已于 ${when(t.revoked_at)} 撤销`;
    if (t.expires_at && new Date(t.expires_at) <= new Date()) return `已于 ${when(t.expires_at)} 过期`;
    return t.expires_at ? `${when(t.expires_at)} 过期` : '永不过期';
  }

  function startCreate() {
    creating = true;
    made = null;
  }

  async function create(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    const days = Number(lifetime);
    const expires_at = lifetime ? new Date(Date.now() + days * 86_400_000).toISOString() : null;
    try {
      const res = await request<{ token: APIToken; secret: string }>('POST', '/tokens', { name, roles: assigned, expires_at });
      made = { name: res.token.name, secret: res.secret };
      copied = false;
      creating = false;
      name = '';
      assigned = [];
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function copy() {
    if (!made) return;
    try {
      await navigator.clipboard.writeText(made.secret);
      copied = true;
    } catch {
      error = '无法复制；请选中令牌并手动复制。';
    }
  }

  async function revoke(t: APIToken) {
    error = status = '';
    try {
      await request('DELETE', `/tokens/${encodeURIComponent(t.id)}`);
      status = `已撤销 ${t.name}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<PageHeader title="API 令牌">
  {#snippet lede()}
    令牌让脚本和仪表板能够使用 API，发送时使用 <code>Authorization: Bearer &lt;token&gt;</code>。令牌可执行其角色允许的操作，其更改会以其名称记录。令牌不能创建令牌或更改任何人的账户；拥有 users.manage 权限的令牌可以列出并撤销令牌。个人令牌由人们在账户页面为其助手创建，此时令牌以该用户的身份行事（<a class="underline" href="/help/assistants">助手</a>）。
  {/snippet}
  {#snippet actions()}
    {#if !creating}<button type="button" class="btn-primary" onclick={startCreate}>新建令牌</button>{/if}
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if made}
  <section class="card mb-6 max-w-2xl space-y-2 border-amber-400" aria-labelledby="made-heading">
    <h2 id="made-heading" class="text-lg font-semibold">{made.name} 的令牌</h2>
    <p class="text-sm">请立即复制：它不会再次显示。任何持有它的人都可以执行其角色允许的操作。</p>
    <label class="sr-only" for="made-secret">新令牌</label>
    <input id="made-secret" class="input font-mono" readonly value={made.secret} onfocus={(e) => e.currentTarget.select()} />
    <div class="flex gap-2">
      <button type="button" class="btn-secondary" onclick={copy}>{copied ? '已复制' : '复制'}</button>
      <button type="button" class="btn-secondary" onclick={() => (made = null)}>完成</button>
    </div>
  </section>
{/if}

{#if creating}
  <form class="card mb-6 max-w-2xl space-y-4" onsubmit={create}>
    <h2 class="text-lg font-semibold">新建令牌</h2>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="token-name">名称</label>
        <input id="token-name" class="input" required maxlength="255" placeholder="库存仪表盘" bind:value={name} />
      </div>
      <div>
        <label class="label" for="token-lifetime">有效期</label>
        <select id="token-lifetime" class="input" bind:value={lifetime}>
          {#each lifetimes as [value, label] (value)}<option {value}>{label}</option>{/each}
        </select>
      </div>
    </div>
    <RolePicker id="token-roles" {roles} {scopes} bind:value={assigned} />
    <div class="flex gap-2">
      <button type="submit" class="btn-primary">创建令牌</button>
      <button type="button" class="btn-secondary" onclick={() => (creating = false)}>取消</button>
    </div>
  </form>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载令牌…</p>
{:else if tokens.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">尚无令牌。</p>
{:else}
  <div class="overflow-x-auto">
    <table class="w-full text-left text-sm" use:stack>
      <thead class="border-b border-zinc-300 dark:border-zinc-700">
        <tr>
          <th scope="col" class="py-2 pr-4">名称</th>
          <th scope="col" class="py-2 pr-4">角色</th>
          <th scope="col" class="py-2 pr-4">创建时间</th>
          <th scope="col" class="py-2 pr-4">上次使用</th>
          <th scope="col" class="py-2 pr-4">状态</th>
          <th scope="col" class="py-2"><span class="sr-only">操作</span></th>
        </tr>
      </thead>
      <tbody>
        {#each tokens as t (t.id)}
          <tr class="border-b border-zinc-200 dark:border-zinc-800">
            <td class="py-2 pr-4 font-medium">{t.name}</td>
            <td class="py-2 pr-4">{t.user_id ? `个人：以 ${t.user_name || '未命名用户'} 的身份行事` : t.roles.map(described).join('；') || '无'}</td>
            <td class="py-2 pr-4 whitespace-nowrap">{when(t.created_at)}</td>
            <td class="py-2 pr-4 whitespace-nowrap">{when(t.last_used_at) || '从未使用'}</td>
            <td class="py-2 pr-4 whitespace-nowrap">
              {standing(t)}
              {#if liveFor(t.id).length}
                <span class="block text-xs text-zinc-600 dark:text-zinc-400">
                  {liveFor(t.id).length === 1 ? '已实时连接' : `${liveFor(t.id).length} 个实时连接`}，自 {new Date(liveFor(t.id).at(-1)!.opened_at).toLocaleString()} 起
                </span>
              {/if}
            </td>
            <td class="py-2 text-right">
              {#if !t.revoked_at}
                <ConfirmButton label="撤销" question="撤销 {t.name}？使用它的脚本将立即停止工作。" onconfirm={() => revoke(t)} />
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
