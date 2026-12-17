<script lang="ts">
  import { onMount } from 'svelte';
  import FavoriteStar from '../../components/FavoriteStar.svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { UNCATEGORIZED, type Category } from '../../lib/models';
  import { session } from '../../lib/session.svelte';
  import { flattenTree } from '../../lib/tree';
  import CategoryBadge from '../../components/CategoryBadge.svelte';
  import ConflictMark from '../../components/ConflictMark.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let categories = $state<Category[]>([]);
  // Categories in scan template ties, with how many assets each (docs/scanning.md).
  let conflicts = $state<Record<string, number>>({});
  // And in label template ties (docs/printing.md).
  let labelConflicts = $state<Record<string, number>>({});
  // How many of the assets one may read each category holds directly.
  let counts = $state<Record<string, number>>({});
  let loading = $state(true);
  let error = $state('');

  onMount(async () => {
    try {
      categories = (await request<{ categories: Category[] }>('GET', '/categories')).categories ?? [];
      conflicts = await request<{ categories: Record<string, number> }>('GET', '/categories/scan-conflicts')
        .then((r) => r.categories ?? {})
        .catch(() => ({}));
      labelConflicts = await request<{ categories: Record<string, number> }>('GET', '/categories/label-conflicts')
        .then((r) => r.categories ?? {})
        .catch(() => ({}));
      const assets = (await request<{ assets: { categories: { id: string }[] }[] }>('GET', '/assets')).assets ?? [];
      const n: Record<string, number> = {};
      for (const a of assets) for (const c of a.categories) n[c.id] = (n[c.id] ?? 0) + 1;
      counts = n;
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  });

  const tree = $derived(flattenTree(categories.filter((c) => c.id !== UNCATEGORIZED)));
  const uncategorized = $derived(categories.find((c) => c.id === UNCATEGORIZED));
</script>

<div class="mb-4 flex flex-wrap items-center justify-between gap-2">
  <div>
    <h1 class="text-2xl font-bold">分类</h1>
    <p class="text-sm text-zinc-600 dark:text-zinc-400">子分类会继承上级分类的字段。</p>
  </div>
  {#if session.can('categories.manage')}
    <a class="btn-primary" href="/categories/new">新建分类</a>
  {/if}
</div>

<ErrorMessage {error} />

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载分类…</p>
{:else}
  <ul class="space-y-1" aria-label="分类树">
    {#each tree as row (row.category.id)}
      <li class="flex flex-wrap items-center gap-2" style="padding-left: {row.depth * 1.5}rem">
        {#if row.depth > 0}<span aria-hidden="true" class="text-zinc-400">└</span>{/if}
        <FavoriteStar kind="category" id={row.category.id} name={row.category.name} />
        <CategoryBadge category={row.category} href="/categories/{encodeURIComponent(row.category.id)}" />
        {#if counts[row.category.id]}
          {@const n = counts[row.category.id]!}
          <a class="inline-flex min-h-11 min-w-11 items-center text-xs text-zinc-600 underline dark:text-zinc-400" href="/assets?category={encodeURIComponent(row.category.id)}">{n} 个资产</a>
        {/if}
        {#if row.category.is_running_low}
          <span class="rounded bg-amber-100 px-1.5 py-0.5 text-xs font-medium text-amber-900 dark:bg-amber-900 dark:text-amber-100">库存偏低</span>
        {:else if row.category.is_consumable}
          <span class="text-xs text-zinc-600 dark:text-zinc-400">可计数</span>
        {/if}
        {#if conflicts[row.category.id]}
          <a href="/assets?conflict=scan_template" class="inline-flex min-h-11 min-w-11 items-center text-xs"><ConflictMark label="与另一个分类在扫描模板上冲突（涉及 {conflicts[row.category.id]} 个资产）" /></a>
        {/if}
        {#if labelConflicts[row.category.id]}
          <a href="/assets?conflict=label_template" class="inline-flex min-h-11 min-w-11 items-center text-xs"><ConflictMark label="与另一个分类在标签模板上冲突（涉及 {labelConflicts[row.category.id]} 个资产）" /></a>
        {/if}
        {#if row.depth > 0}<span class="sr-only">（第 {row.depth + 1} 级）</span>{/if}
      </li>
    {:else}
      <li class="text-sm text-zinc-600 dark:text-zinc-400">还没有分类。</li>
    {/each}
  </ul>
  {#if uncategorized}
    <p class="mt-6 flex items-center gap-2 text-sm text-zinc-600 dark:text-zinc-400">
      <CategoryBadge category={uncategorized} href="/categories/{UNCATEGORIZED}" /> 用于存放没有其他分类的资产。
    </p>
  {/if}
{/if}
