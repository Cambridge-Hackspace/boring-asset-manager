<script lang="ts">
  import { onMount } from 'svelte';
  import FavoriteStar from '../../components/FavoriteStar.svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Report } from '../../lib/models';
  import { navigate } from '../../lib/router.svelte';
  import SearchSettings from './SearchSettings.svelte';
  import { session } from '../../lib/session.svelte';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let all = $state<Report[]>([]);
  const reports = $derived(all.filter((r) => r.kind !== 'scan'));
  // Scan templates (docs/scanning.md): what scanning an asset shows.
  const scanTemplates = $derived(all.filter((r) => r.kind === 'scan'));
  let loading = $state(true);
  let error = $state('');
  let status = $state('');
  const canManage = $derived(session.can('reports.manage'));

  async function load() {
    try {
      all = (await request<{ reports: Report[] }>('GET', '/reports')).reports ?? [];
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  // A copy to change, leaving the original as it is.
  async function duplicate(r: Report) {
    error = status = '';
    try {
      const res = await request<{ report: Report }>('POST', '/reports', { name: `${r.name}（副本）`, spec: r.spec });
      navigate(`/reports/${encodeURIComponent(res.report.id)}/edit`);
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function makeDefault(r: Report) {
    error = status = '';
    try {
      await request('POST', `/reports/${encodeURIComponent(r.id)}/default`);
      status = `${r.name} 现在是默认扫码模板。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function remove(r: Report) {
    error = status = '';
    try {
      await request('DELETE', `/reports/${encodeURIComponent(r.id)}`);
      status = `已删除 ${r.name}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<div class="mb-4 flex flex-wrap items-center justify-between gap-2">
  <h1 class="text-2xl font-bold">报表</h1>
  {#if canManage}<a class="btn-primary" href="/reports/new">新建报表</a>{/if}
</div>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载报表…</p>
{:else if reports.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">暂无报表。</p>
{:else}
  <ul class="space-y-2">
    {#each reports as r (r.id)}
      <li class="card flex flex-wrap items-center justify-between gap-2">
        <span class="flex items-center gap-1">
          <FavoriteStar kind="report" id={r.id} name={r.name} />
          <a class="inline-flex min-h-11 items-center font-medium hover:underline" href="/reports/{encodeURIComponent(r.id)}">{r.name}</a>
        </span>
        {#if canManage}
          <span class="inline-flex flex-wrap gap-2">
            <a class="btn-secondary" href="/reports/{encodeURIComponent(r.id)}/edit" aria-label="编辑 {r.name}">编辑</a>
            <button type="button" class="btn-secondary" aria-label="复制 {r.name}" onclick={() => duplicate(r)}>复制</button>
            <ConfirmButton label="删除" question="删除 {r.name}？" onconfirm={() => remove(r)} />
          </span>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

{#if !loading && canManage}
  <section class="mt-8" aria-labelledby="scan-templates-heading">
    <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
      <h2 id="scan-templates-heading" class="text-xl font-semibold">扫码模板</h2>
      {#if canManage}<a class="btn-secondary" href="/scan-templates/new">新建扫码模板</a>{/if}
    </div>
    <p class="mb-3 max-w-prose text-sm text-zinc-600 dark:text-zinc-400">
      扫码查看资产时显示的内容。每个类别可以为其资产及子类别选择一个模板，其余则显示默认模板。
    </p>
    <ul class="space-y-2">
      {#each scanTemplates as r (r.id)}
        <li class="card flex flex-wrap items-center justify-between gap-2">
          <span class="font-medium">{r.name}{#if r.default}<span class="ml-2 text-sm font-normal text-zinc-600 dark:text-zinc-400">（默认）</span>{/if}</span>
          {#if canManage}
            <span class="inline-flex flex-wrap gap-2">
              <a class="btn-secondary" href="/scan-templates/{encodeURIComponent(r.id)}/edit" aria-label="编辑 {r.name}">编辑</a>
              {#if !r.default}
                <button type="button" class="btn-secondary" aria-label="将 {r.name} 设为默认" onclick={() => makeDefault(r)}>设为默认</button>
                <ConfirmButton label="删除" question="删除 {r.name}？" onconfirm={() => remove(r)} />
              {/if}
            </span>
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

{#if !loading && session.can('settings.manage')}<SearchSettings />{/if}
