<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { PurchaseOrder } from '../../lib/models';
  import { moneyText, orderOverdue, orderStates, stateLabel } from '../../lib/orders';
  import { navigate, router } from '../../lib/router.svelte';
  import { session } from '../../lib/session.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  // /orders: the purchase orders someone may see (docs/purchase-orders.md),
  // newest first, by state, and a search through them.
  let { params: _params }: { params: Record<string, string> } = $props();

  let orders = $state<PurchaseOrder[]>([]);
  let loading = $state(true);
  let error = $state('');
  let search = $state(router.query.get('q') ?? '');
  let stateFilter = $state(router.query.get('state') ?? '');
  // The search and state the list shows.
  let applied = $state('');

  onMount(() => void load());

  // Each load is numbered, so a slow answer to an older one cannot replace
  // the list a newer one asked for.
  let loads = 0;

  function query(): string {
    const q = search.trim();
    const parts = [stateFilter ? `state=${encodeURIComponent(stateFilter)}` : '', q ? `q=${encodeURIComponent(q)}` : ''].filter(Boolean);
    return parts.length ? `?${parts.join('&')}` : '';
  }

  async function load() {
    const mine = ++loads;
    loading = true;
    error = '';
    const qs = query();
    applied = qs;
    try {
      const found = (await request<{ orders: PurchaseOrder[] }>('GET', `/purchase-orders${qs}`)).orders ?? [];
      if (mine !== loads) return;
      orders = found;
    } catch (err) {
      if (mine === loads) error = messageOf(err);
    } finally {
      if (mine === loads) loading = false;
    }
  }

  // Keep the search and state in the address, so they survive reloads and links.
  function apply(event?: SubmitEvent) {
    event?.preventDefault();
    navigate('/orders' + query(), true);
    void load();
  }
</script>

<div class="mb-4 flex flex-wrap items-center justify-between gap-2">
  <div>
    <h1 class="text-2xl font-bold">采购单</h1>
    <p class="text-sm text-zinc-600 dark:text-zinc-400">发给供应商的采购单，最新的在前。</p>
  </div>
  {#if session.can('vendors.manage')}
    <div class="flex flex-wrap gap-2">
      <a class="btn-secondary" href="/orders/new?from=running-low">从库存偏低的物品开始采购</a>
      <a class="btn-primary" href="/orders/new">新建采购单</a>
    </div>
  {/if}
</div>

<form class="mb-4 flex flex-wrap items-end gap-3" role="search" onsubmit={apply}>
  <div>
    <label class="label" for="order-state">状态</label>
    <select
      id="order-state"
      class="input"
      value={stateFilter}
      onchange={(e) => {
        stateFilter = e.currentTarget.value;
        apply();
      }}
    >
      <option value="">全部</option>
      <option value="open">未完成</option>
      {#each orderStates as s (s.key)}<option value={s.key}>{s.label}</option>{/each}
    </select>
  </div>
  <div class="min-w-48 flex-1">
    <label class="label" for="order-search">搜索</label>
    <input id="order-search" class="input" type="search" placeholder="编号、参考号、供应商或明细" bind:value={search} />
  </div>
  <button type="submit" class="btn-secondary">搜索</button>
</form>

<ErrorMessage {error} />

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载采购单…</p>
{:else if orders.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">{applied ? '没有符合条件的采购单。' : '还没有采购单。'}</p>
{:else}
  <div class="overflow-x-auto">
    <table class="w-full text-left text-sm" aria-label="采购单">
      <thead>
        <tr class="border-b border-zinc-300 dark:border-zinc-700">
          <th scope="col" class="py-2 pr-4 font-semibold">采购单</th>
          <th scope="col" class="py-2 pr-4 font-semibold">供应商</th>
          <th scope="col" class="py-2 pr-4 font-semibold">状态</th>
          <th scope="col" class="py-2 pr-4 font-semibold">下单日期</th>
          <th scope="col" class="py-2 pr-4 font-semibold">预计到货</th>
          <th scope="col" class="py-2 font-semibold">合计</th>
        </tr>
      </thead>
      <tbody>
        {#each orders as o (o.id)}
          <tr class="border-b border-zinc-200 dark:border-zinc-800">
            <td class="pr-4"><a class="inline-flex min-h-11 min-w-11 items-center font-mono font-medium underline" href="/orders/{encodeURIComponent(o.id)}">{o.reference}</a></td>
            <td class="pr-4">{o.vendor_name}</td>
            <td class="pr-4">{stateLabel(o.state)}</td>
            <td class="pr-4">{o.ordered_on}</td>
            <td class="pr-4">
              {o.expected_on}{#if orderOverdue(o)}<span class="ml-1 font-medium text-amber-900 dark:text-amber-200">（已逾期）</span>{/if}
            </td>
            <td>{#if o.prices_hidden}<span class="text-zinc-600 dark:text-zinc-400">已隐藏</span>{:else}{moneyText(o.total, o.currency)}{/if}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
