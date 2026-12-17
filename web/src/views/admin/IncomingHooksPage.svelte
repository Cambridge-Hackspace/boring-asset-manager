<script lang="ts">
  import { stack } from '../../lib/stack';
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { AssetHook, Field, IncomingAction, IncomingAsset, IncomingHook, Role, RoleAssignment, Scope } from '../../lib/models';
  import type { Flow } from '../../lib/flows';
  import { describeAssignment } from '../../lib/permissions';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';
  import RolePicker from '../../components/RolePicker.svelte';

  // Incoming hooks (docs/hooks.md#incoming-hooks): URLs that let something
  // outside BAM! act on it. Their secrets are shown once, as tokens' are.

  let { params: _params }: { params: Record<string, string> } = $props();

  let incoming = $state<IncomingHook[]>([]);
  let roles = $state<Role[]>([]);
  let scopes = $state<Scope[]>([]);
  let hooks = $state<AssetHook[]>([]);
  let flows = $state<Flow[]>([]);
  let fields = $state<Field[]>([]);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');

  // The hook being made (id '') or changed, or null.
  let editing = $state<string | null>(null);
  let name = $state('');
  let enabled = $state(true);
  let auth = $state<'bearer' | 'hmac'>('bearer');
  let action = $state<IncomingAction>('hook');
  let hookKey = $state('');
  let flowId = $state('');
  let fieldRows = $state<{ field: string; path: string }[]>([]);
  let asset = $state<IncomingAsset>({ by: 'code', path: 'code' });
  let rateLimit = $state(60);
  let assigned = $state<RoleAssignment[]>([]);

  // The secret of the hook just made or given a new one, shown once.
  let made = $state<{ name: string; secret: string; url: string; auth: string } | null>(null);
  let copied = $state(false);

  const actions: [IncomingAction, string][] = [
    ['hook', '触发钩子'],
    ['quantity', '记录一次使用或补货'],
    ['fields', '设置字段'],
    ['flow', '运行流程'],
  ];
  const actionLabel = (a: IncomingAction) => actions.find(([v]) => v === a)?.[1] ?? a;
  const roleName = (id: string) => roles.find((r) => r.id === id)?.name ?? id;
  const scopeName = (id: string) => scopes.find((s) => s.id === id)?.name ?? id;
  const described = (a: RoleAssignment) => describeAssignment(roleName(a.role_id), a.scope_ids.map(scopeName));
  const when = (iso: string | null) => (iso ? new Date(iso).toLocaleString() : '');

  function what(h: IncomingHook): string {
    switch (h.action) {
      case 'hook':
        return `触发 ${hooks.find((k) => k.key === h.hook)?.label ?? h.hook}`;
      case 'flow':
        return `运行 ${flows.find((f) => f.id === h.flow_id)?.name ?? '某个流程'}`;
      default:
        return actionLabel(h.action);
    }
  }

  function found(a: IncomingAsset): string {
    switch (a.by) {
      case 'fixed':
        return '固定一个资产';
      case 'id':
        return `按 ID，位于 ${a.path}`;
      case 'code':
        return `按代码，位于 ${a.path}`;
      case 'field':
        return `按字段 ${a.field}，位于 ${a.path}`;
      default:
        return '无';
    }
  }

  async function load() {
    try {
      [incoming, roles, scopes, hooks, flows, fields] = await Promise.all([
        request<{ incoming_hooks: IncomingHook[] }>('GET', '/incoming').then((r) => r.incoming_hooks ?? []),
        // Extra: each needs a permission of its own; without one, its choices are empty.
        request<{ roles: Role[] }>('GET', '/roles').then((r) => (r.roles ?? []).filter((role) => !role.public), () => []),
        request<{ scopes: Scope[] }>('GET', '/scopes').then((r) => r.scopes ?? [], () => []),
        request<{ hooks: AssetHook[] }>('GET', '/hooks').then((r) => r.hooks ?? [], () => []),
        request<{ flows: Flow[] }>('GET', '/flows').then((r) => r.flows ?? [], () => []),
        request<{ fields: Field[] }>('GET', '/fields').then((r) => r.fields ?? [], () => []),
      ]);
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  function startCreate() {
    editing = '';
    made = null;
    name = '';
    enabled = true;
    auth = 'bearer';
    action = 'hook';
    hookKey = hooks[0]?.key ?? '';
    flowId = flows[0]?.id ?? '';
    fieldRows = [];
    asset = { by: 'code', path: 'code' };
    rateLimit = 60;
    assigned = [];
  }

  function startEdit(h: IncomingHook) {
    editing = h.id;
    made = null;
    name = h.name;
    enabled = h.enabled;
    auth = h.auth;
    action = h.action;
    hookKey = h.hook ?? '';
    flowId = h.flow_id ?? '';
    fieldRows = Object.entries(h.fields ?? {}).map(([field, path]) => ({ field, path }));
    asset = { ...h.asset };
    rateLimit = h.rate_limit;
    assigned = h.roles.map((a) => ({ ...a, scope_ids: [...a.scope_ids] }));
  }

  function body(newSecret = false) {
    const mapped = Object.fromEntries(fieldRows.filter((r) => r.field && r.path).map((r) => [r.field, r.path]));
    return {
      name,
      enabled,
      auth,
      action,
      hook: action === 'hook' ? hookKey : '',
      flow_id: action === 'flow' ? flowId : '',
      fields: action === 'fields' ? mapped : {},
      asset,
      rate_limit: Number(rateLimit),
      roles: assigned,
      new_secret: newSecret,
    };
  }

  function showSecret(res: { incoming_hook: IncomingHook; secret?: string }) {
    if (res.secret) {
      made = { name: res.incoming_hook.name, secret: res.secret, url: res.incoming_hook.url, auth: res.incoming_hook.auth };
      copied = false;
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    try {
      const res = editing
        ? await request<{ incoming_hook: IncomingHook; secret?: string }>('PUT', `/incoming/${encodeURIComponent(editing)}`, body())
        : await request<{ incoming_hook: IncomingHook; secret?: string }>('POST', '/incoming', body());
      showSecret(res);
      if (!res.secret) status = `已保存 ${res.incoming_hook.name}。`;
      editing = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function newSecret(h: IncomingHook) {
    error = status = '';
    startEdit(h);
    editing = null;
    try {
      const res = await request<{ incoming_hook: IncomingHook; secret?: string }>('PUT', `/incoming/${encodeURIComponent(h.id)}`, body(true));
      showSecret(res);
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function remove(h: IncomingHook) {
    error = status = '';
    try {
      await request('DELETE', `/incoming/${encodeURIComponent(h.id)}`);
      status = `已删除 ${h.name}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = true;
    } catch {
      error = '无法复制；请选中并手动复制。';
    }
  }

  function setBy(by: IncomingAsset['by']) {
    asset = by === 'fixed' ? { by, asset_id: '' } : by === 'field' ? { by, field: fields[0]?.key ?? '', path: asset.path || 'value' } : by ? { by, path: asset.path || by } : { by };
  }
</script>

<PageHeader title="入站钩子">
  {#snippet lede()}
    入站钩子是一个 URL，让 BAM! 之外的东西无需 API 客户端就能对它执行操作：例如柜子上的按钮、Home Assistant
    自动化、其他网站上的表单或电子秤。每个入站钩子都会以所分配的角色，对其找到的资产触发钩子、记录使用或补货、设置字段或运行流程。
    它的更改会以其名称记录（<a class="underline" href="/help/hooks">钩子</a>）。
  {/snippet}
  {#snippet actions()}
    {#if editing === null}<button type="button" class="btn-primary" onclick={startCreate}>新建入站钩子</button>{/if}
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if made}
  <section class="card mb-6 max-w-2xl space-y-2 border-amber-400" aria-labelledby="made-heading">
    <h2 id="made-heading" class="text-lg font-semibold">{made.name} 的密钥</h2>
    <p class="text-sm">
      请立即复制：此后不会再次显示。{made.auth === 'hmac'
        ? '发送方用它为每个请求签名，放在 BAM-Signature 中。'
        : '发送方将其作为 Authorization: Bearer <secret> 发送。'}
    </p>
    <label class="sr-only" for="made-secret">新密钥</label>
    <input id="made-secret" class="input font-mono" readonly value={made.secret} onfocus={(e) => e.currentTarget.select()} />
    <p class="text-sm">它会被发送到 <code class="break-all">{made.url}</code></p>
    <div class="flex gap-2">
      <button type="button" class="btn-secondary" onclick={() => copy(made!.secret)}>{copied ? '已复制' : '复制'}</button>
      <button type="button" class="btn-secondary" onclick={() => (made = null)}>完成</button>
    </div>
  </section>
{/if}

{#if editing !== null}
  <form class="card mb-6 max-w-2xl space-y-4" onsubmit={save}>
    <h2 class="text-lg font-semibold">{editing ? `修改 ${name}` : '新建入站钩子'}</h2>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="incoming-name">名称</label>
        <input id="incoming-name" class="input" required maxlength="255" placeholder="3 号货架上的电子秤" bind:value={name} />
      </div>
      <div>
        <label class="label" for="incoming-auth">身份验证</label>
        <select id="incoming-auth" class="input" bind:value={auth}>
          <option value="bearer">作为持有者令牌（Bearer token）发送的密钥</option>
          <option value="hmac">用密钥对请求签名</option>
        </select>
      </div>
      <div>
        <label class="label" for="incoming-action">执行的操作</label>
        <select id="incoming-action" class="input" bind:value={action}>
          {#each actions as [value, label] (value)}<option {value}>{label}</option>{/each}
        </select>
      </div>
      {#if action === 'hook'}
        <div>
          <label class="label" for="incoming-hook">钩子</label>
          <select id="incoming-hook" class="input" required bind:value={hookKey}>
            {#each hooks as h (h.id)}<option value={h.key}>{h.label}</option>{/each}
          </select>
        </div>
      {:else if action === 'flow'}
        <div>
          <label class="label" for="incoming-flow">流程</label>
          <select id="incoming-flow" class="input" required bind:value={flowId}>
            {#each flows as f (f.id)}<option value={f.id}>{f.name}</option>{/each}
          </select>
        </div>
      {/if}
    </div>

    {#if action === 'fields'}
      <fieldset class="space-y-2">
        <legend class="label">要设置的字段</legend>
        <p class="text-sm text-zinc-600 dark:text-zinc-400">
          每一项对应请求 JSON 中的一个路径，例如 <code>data.grams</code>。若一项都不设置，则使用请求自带的 <code>field_values</code>。
        </p>
        {#each fieldRows as row, i (i)}
          <div class="flex gap-2">
            <label class="sr-only" for="incoming-field-{i}">字段 {i + 1}</label>
            <select id="incoming-field-{i}" class="input" bind:value={row.field}>
              {#each fields as f (f.id)}<option value={f.key}>{f.label}</option>{/each}
            </select>
            <label class="sr-only" for="incoming-field-path-{i}">字段 {i + 1} 的路径</label>
            <input id="incoming-field-path-{i}" class="input font-mono" placeholder="data.grams" bind:value={row.path} />
            <button type="button" class="btn-secondary" onclick={() => (fieldRows = fieldRows.filter((_, j) => j !== i))}>移除</button>
          </div>
        {/each}
        <button type="button" class="btn-secondary" onclick={() => (fieldRows = [...fieldRows, { field: fields[0]?.key ?? '', path: '' }])}>添加字段</button>
      </fieldset>
    {/if}

    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="incoming-by">如何查找资产</label>
        <select id="incoming-by" class="input" value={asset.by} onchange={(e) => setBy(e.currentTarget.value as IncomingAsset['by'])}>
          <option value="code">根据请求中的代码</option>
          <option value="id">根据请求中的资产 ID</option>
          <option value="field">根据请求中某个字段的值</option>
          <option value="fixed">始终是同一个资产</option>
          {#if action === 'flow'}<option value="">无：由流程查找或归档</option>{/if}
        </select>
      </div>
      {#if asset.by === 'fixed'}
        <div>
          <label class="label" for="incoming-asset">资产 ID</label>
          <input id="incoming-asset" class="input font-mono" required bind:value={asset.asset_id} />
        </div>
      {:else if asset.by}
        {#if asset.by === 'field'}
          <div>
            <label class="label" for="incoming-asset-field">字段</label>
            <select id="incoming-asset-field" class="input" bind:value={asset.field}>
              {#each fields as f (f.id)}<option value={f.key}>{f.label}</option>{/each}
            </select>
          </div>
        {/if}
        <div>
          <label class="label" for="incoming-path">在请求中的位置</label>
          <input id="incoming-path" class="input font-mono" required placeholder="data.code" bind:value={asset.path} />
        </div>
      {/if}
      <div>
        <label class="label" for="incoming-rate">每分钟最多请求次数</label>
        <input id="incoming-rate" class="input" type="number" min="1" max="600" required bind:value={rateLimit} />
      </div>
    </div>
    <label class="inline-flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={enabled} /> 启用</label>
    <RolePicker id="incoming-roles" legend="执行身份" {roles} {scopes} bind:value={assigned} />
    <div class="flex gap-2">
      <button type="submit" class="btn-primary">{editing ? '保存' : '创建入站钩子'}</button>
      <button type="button" class="btn-secondary" onclick={() => (editing = null)}>取消</button>
    </div>
  </form>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载入站钩子…</p>
{:else if incoming.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">尚无入站钩子。</p>
{:else}
  <div class="overflow-x-auto">
    <table class="w-full text-left text-sm" use:stack>
      <thead class="border-b border-zinc-300 dark:border-zinc-700">
        <tr>
          <th scope="col" class="py-2 pr-4">名称</th>
          <th scope="col" class="py-2 pr-4">操作</th>
          <th scope="col" class="py-2 pr-4">查找方式</th>
          <th scope="col" class="py-2 pr-4">执行身份</th>
          <th scope="col" class="py-2 pr-4">上次使用</th>
          <th scope="col" class="py-2"><span class="sr-only">操作</span></th>
        </tr>
      </thead>
      <tbody>
        {#each incoming as h (h.id)}
          <tr class="border-b border-zinc-200 dark:border-zinc-800">
            <td class="py-2 pr-4">
              <span class="font-medium">{h.name}</span>
              {#if !h.enabled}<span class="block text-xs text-zinc-600 dark:text-zinc-400">已停用</span>{/if}
              {#if !h.has_secret}<span class="block text-xs text-amber-700 dark:text-amber-400">没有密钥：请为其设置新密钥</span>{/if}
              <code class="block text-xs break-all text-zinc-600 dark:text-zinc-400">{h.url}</code>
            </td>
            <td class="py-2 pr-4">{what(h)}<span class="block text-xs text-zinc-600 dark:text-zinc-400">{h.auth === 'hmac' ? '已签名' : '持有者密钥'}，每分钟 {h.rate_limit} 次</span></td>
            <td class="py-2 pr-4">{found(h.asset)}</td>
            <td class="py-2 pr-4">{h.roles.map(described).join('、') || '无'}</td>
            <td class="py-2 pr-4 whitespace-nowrap">{when(h.last_used_at) || '从未'}</td>
            <td class="py-2 text-right whitespace-nowrap">
              <button type="button" class="btn-secondary" onclick={() => startEdit(h)}>编辑</button>
              <ConfirmButton label="新密钥" question="为 {h.name} 生成新密钥？旧密钥将立即失效。" onconfirm={() => newSecret(h)} />
              <ConfirmButton label="删除" question="删除 {h.name}？其 URL 将立即失效。" onconfirm={() => remove(h)} />
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
