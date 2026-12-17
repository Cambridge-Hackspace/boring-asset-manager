<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../lib/api';
  import { messageOf } from '../lib/errors';
  import type { APIToken } from '../lib/models';
  import { assistantSetup } from '../lib/assistants';
  import ConfirmButton from '../components/ConfirmButton.svelte';
  import ErrorMessage from '../components/ErrorMessage.svelte';

  // Personal tokens, for assistants such as Claude (docs/access.md, docs/mcp.md): each
  // acts as you, with whatever you may do at the time.

  let tokens = $state<APIToken[]>([]);
  let mcp = $state(false);
  let baseURL = $state('');
  let loading = $state(true);
  let error = $state('');
  let status = $state('');

  let creating = $state(false);
  let name = $state('');
  let lifetime = $state('90');
  let made = $state<{ name: string; secret: string } | null>(null);
  let copied = $state('');

  const lifetimes: [string, string][] = [
    ['30', '30 天'],
    ['90', '90 天'],
    ['365', '1 年'],
    ['', '永不过期'],
  ];
  const when = (iso: string | null) => (iso ? new Date(iso).toLocaleDateString() : '');
  // A grant from signing in renews while used, until its refresh expires.
  const until = (t: APIToken) => t.refresh_expires_at ?? t.expires_at;
  const active = $derived(tokens.filter((t) => !t.revoked_at && !(until(t) && new Date(until(t)!) <= new Date())));
  const setup = $derived(made ? assistantSetup(baseURL, made.secret) : []);

  async function load() {
    try {
      const [own, info] = await Promise.all([
        request<{ tokens: APIToken[] }>('GET', '/auth/tokens').then((r) => r.tokens ?? []),
        request<{ mcp?: boolean; base_url?: string }>('GET', '/info'),
      ]);
      tokens = own;
      mcp = info.mcp !== false;
      baseURL = info.base_url || window.location.origin;
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function create(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    const expires_at = lifetime ? new Date(Date.now() + Number(lifetime) * 86_400_000).toISOString() : null;
    try {
      const res = await request<{ token: APIToken; secret: string }>('POST', '/auth/tokens', { name, expires_at });
      made = { name: res.token.name, secret: res.secret };
      copied = '';
      creating = false;
      name = '';
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function copy(label: string, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = label;
    } catch {
      error = '复制失败；请选中文本后手动复制。';
    }
  }

  async function revoke(t: APIToken) {
    error = status = '';
    try {
      await request('DELETE', `/auth/tokens/${encodeURIComponent(t.id)}`);
      status = `已撤销 ${t.name}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<section class="card space-y-3" aria-labelledby="assistants-heading">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <h2 id="assistants-heading" class="text-lg font-semibold">助理</h2>
    {#if !creating && mcp}<button type="button" class="btn-secondary" onclick={() => ((creating = true), (made = null))}>新建助理</button>{/if}
  </div>
  <p class="text-sm">
    诸如 Claude 之类的助理可以代你使用 BAM!：查找物品、添加物品、借出物品、打印标签。它会在当时以你的身份、
    按你当时拥有的权限行事，它所做的更改会记在你名下。它不能更改你的密码或创建令牌。你可以随时在此撤销它。
  </p>
  {#if !loading && !mcp}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">此服务器已关闭助理功能。</p>
  {/if}
  <ErrorMessage {error} />
  {#if status}<p class="text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

  {#if made}
    <div class="space-y-3 rounded border border-amber-400 p-3" aria-labelledby="made-assistant-heading">
      <h3 id="made-assistant-heading" class="font-semibold">连接 {made.name}</h3>
      <p class="text-sm">请立即复制你的助理需要的内容：它的令牌不会再次显示。任何持有它的人都可以以你的身份行事。</p>
      {#each setup as s (s.label)}
        <div>
          <p class="label">{s.label}</p>
          <p class="mb-1 text-xs text-zinc-600 dark:text-zinc-400">{s.hint}</p>
          <!-- Focusable, so the keyboard can scroll a long line. -->
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <pre class="overflow-x-auto rounded bg-zinc-100 p-2 text-xs dark:bg-zinc-800" aria-label={s.label} tabindex="0">{s.text}</pre>
          <button type="button" class="btn-secondary mt-1" onclick={() => copy(s.label, s.text)}>{copied === s.label ? '已复制' : '复制'}</button>
        </div>
      {/each}
      <button type="button" class="btn-secondary" onclick={() => (made = null)}>完成</button>
    </div>
  {/if}

  {#if creating}
    <form class="space-y-3" onsubmit={create}>
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="assistant-name">名称</label>
          <input id="assistant-name" class="input" required maxlength="255" placeholder="我笔记本电脑上的 Claude" bind:value={name} />
        </div>
        <div>
          <label class="label" for="assistant-lifetime">有效期</label>
          <select id="assistant-lifetime" class="input" bind:value={lifetime}>
            {#each lifetimes as [value, label] (value)}<option {value}>{label}</option>{/each}
          </select>
        </div>
      </div>
      <div class="flex gap-2">
        <button type="submit" class="btn-primary">创建助理</button>
        <button type="button" class="btn-secondary" onclick={() => (creating = false)}>取消</button>
      </div>
    </form>
  {/if}

  {#if loading}
    <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载助理…</p>
  {:else if active.length === 0}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有连接助理。</p>
  {:else}
    <ul class="divide-y divide-zinc-200 text-sm dark:divide-zinc-800">
      {#each active as t (t.id)}
        <li class="flex flex-wrap items-center justify-between gap-2 py-2">
          <span>
            <strong>{t.name}</strong>
            <span class="block text-xs text-zinc-600 dark:text-zinc-400">
              {t.oauth_client ? '已登录' : '创建于'} {when(t.created_at)}；{t.last_used_at ? `上次使用 ${when(t.last_used_at)}` : '从未使用'}；
              {t.oauth_client ? `使用期间会续期，最晚至 ${when(until(t))}` : t.expires_at ? `到期时间 ${when(t.expires_at)}` : '永不过期'}
            </span>
          </span>
          <ConfirmButton label="撤销" question="撤销 {t.name}？它将立即停止工作。" onconfirm={() => revoke(t)} />
        </li>
      {/each}
    </ul>
  {/if}
</section>
