<script lang="ts">
  // /flows: the flows someone may run, as cards; for those who manage
  // flows, every flow, to make, change, turn off and on, and delete
  // (docs/flows.md).
  import { onMount } from 'svelte';
  import FavoriteStar from '../../components/FavoriteStar.svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { session } from '../../lib/session.svelte';
  import type { Flow, Overdue } from '../../lib/flows';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let flows = $state<Flow[]>([]);
  let overdue = $state<Record<string, Overdue[]>>({});
  let loading = $state(true);
  let error = $state('');
  let status = $state('');
  const manages = $derived(session.can('flows.manage'));

  async function load() {
    try {
      const res = await request<{ flows: Flow[]; overdue?: Record<string, Overdue[]> }>('GET', '/flows');
      flows = res.flows ?? [];
      overdue = res.overdue ?? {};
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const runnable = $derived(flows.filter((f) => f.enabled && (!manages || session.can('flows.run'))));

  async function act(action: () => Promise<unknown>, done: string) {
    error = status = '';
    try {
      await action();
      status = done;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  function setEnabled(f: Flow, enabled: boolean) {
    return act(
      () => request('PUT', `/flows/${encodeURIComponent(f.slug)}`, { slug: f.slug, name: f.name, enabled, definition: f.definition }),
      `${f.name} 已${enabled ? '开启' : '关闭'}。`,
    );
  }
</script>

<div class="mb-6 flex flex-wrap items-end justify-between gap-4">
  <div>
    <h1 class="mb-1 text-3xl font-bold">流程</h1>
    <p class="max-w-2xl text-sm text-zinc-600 dark:text-zinc-400">
      面向日常事务的引导页面，例如在这里存放物品或取走物品。每个流程都有一张带二维码的海报，可用手机扫码开始。
    </p>
  </div>
  {#if manages}<a class="btn-primary" href="/flows/new">新建流程</a>{/if}
</div>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}
{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载流程…</p>
{:else if (manages ? flows : runnable).length === 0}
  <div class="empty-state">
    {#if manages}
      <p>还没有流程。<strong>新建流程</strong>可以从<em>存放物品</em>或<em>取走物品</em>开始创建。</p>
    {:else}
      <p>暂无可运行的流程。</p>
    {/if}
  </div>
{:else}
  <!-- One card a flow: those who manage flows see every one, to change. -->
  <ul class="grid gap-6 sm:grid-cols-2 lg:grid-cols-3" aria-label={manages ? '全部流程' : '可运行的流程'}>
    {#each manages ? flows : runnable as f (f.id)}
      <li class="card flex flex-col gap-3 p-6">
        <p class="flex flex-wrap gap-2">
          <span class="chip-muted">/f/{f.slug}</span>
          {#if !f.enabled}<span class="chip">已关闭</span>{/if}
        </p>
        <div class="-my-2 flex items-center justify-between gap-2">
          <h2 class="text-xl font-bold">{f.name}</h2>
          <FavoriteStar kind="flow" id={f.id} name={f.name} />
        </div>
        {#if f.definition.description}<p class="text-sm">{f.definition.description}</p>{/if}
        {#if manages}<p class="text-xs text-zinc-600 dark:text-zinc-400">{f.definition.steps.length} 个步骤</p>{/if}
        {#if manages && overdue[f.id]?.length}
          <details class="text-sm">
            <summary class="text-amber-800 dark:text-amber-400">{overdue[f.id]!.length} 项已逾期</summary>
            <ul class="mt-1 space-y-0.5">
              {#each overdue[f.id]! as o (o.asset_id)}
                <li><a class="underline" href="/assets/{o.asset_id}">{o.name}</a>，截止日期 {o.until}</li>
              {/each}
            </ul>
          </details>
        {/if}
        <span class="mt-auto flex flex-wrap gap-2 pt-1">
          {#if runnable.includes(f)}<a class="btn-secondary" href="/f/{f.slug}" aria-label="运行 {f.name}">运行</a>{/if}
          {#if manages}
            <a class="btn-secondary" href="/flows/{encodeURIComponent(f.slug)}/edit" aria-label="编辑 {f.name}">编辑</a>
            <a class="btn-secondary" href="/flows/{encodeURIComponent(f.slug)}/poster" aria-label="{f.name} 的海报">海报</a>
            <button type="button" class="btn-secondary" aria-label="{f.enabled ? '关闭' : '开启'} {f.name}" onclick={() => setEnabled(f, !f.enabled)}>
              {f.enabled ? '关闭' : '开启'}
            </button>
            <ConfirmButton
              label="删除"
              question="删除 {f.name}？它归档的内容会保留。"
              onconfirm={() => act(() => request('DELETE', `/flows/${encodeURIComponent(f.slug)}`), `${f.name} 已删除。`)}
            />
          {/if}
        </span>
      </li>
    {/each}
  </ul>
{/if}
