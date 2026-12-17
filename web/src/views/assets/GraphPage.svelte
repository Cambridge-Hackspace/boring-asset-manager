<!--
  The map of a category or a search (docs/data-model.md#following-links):
  every asset in it, with the followed links among them, drawn and listed.
  It takes the asset list's filters, ?category= and ?search=.
-->
<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { request } from '../../lib/api';
  import type { Category } from '../../lib/models';
  import { router } from '../../lib/router.svelte';
  import GraphView from '../../components/GraphView.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  const categoryId = untrack(() => router.query.get('category') ?? '');
  const search = untrack(() => router.query.get('search') ?? '');
  let category = $state<Category | null>(null);

  onMount(async () => {
    if (!categoryId) return;
    try {
      category = (await request<{ category: Category }>('GET', `/categories/${encodeURIComponent(categoryId)}`)).category;
    } catch {
      // Named as the category it is, once read; the graph says if it is not there.
    }
  });

  const of = $derived(
    [categoryId ? (category?.name ?? '分类') : '所有资产', search ? `匹配“${search}”` : ''].filter(Boolean).join('，'),
  );
  const back = $derived(categoryId ? `/categories/${encodeURIComponent(categoryId)}` : `/assets${search ? `?search=${encodeURIComponent(search)}` : ''}`);
</script>

<nav aria-label="面包屑导航" class="mb-2 text-sm">
  <a class="underline" href={back}>{categoryId ? (category?.name ?? '分类') : '资产'}</a>
</nav>
<h1 class="mb-2 text-2xl font-bold">关系图：{of}</h1>
<p class="mb-4 max-w-2xl text-sm text-zinc-600 dark:text-zinc-400">
  其中包含所有资产，以及它们之间经由多跳追踪到的链接，例如<em>依赖于</em>。打开一个资产即可查看它所需的全部资产，以及需要它的全部资产，无论它们位于何处。
</p>
<GraphView query={{ category_id: categoryId, search }} />
