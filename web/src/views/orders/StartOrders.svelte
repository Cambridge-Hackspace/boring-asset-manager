<script lang="ts">
  // Starting orders from what is running low (docs/purchase-orders.md#starting-from-the-running-low-list):
  // each thing low with a preferred catalog entry, by the entry's vendor,
  // with enough packs to bring it back to its threshold, ticked. Creating
  // makes a draft order for each vendor with something ticked.
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { OrderSuggestions, PurchaseOrder, SuggestedLine } from '../../lib/models';
  import { onOrderText } from '../../lib/orders';
  import { navigate } from '../../lib/router.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  type Choice = { line: SuggestedLine; on: boolean; quantity: number };

  let groups = $state<{ vendor_id: string; vendor_name: string; choices: Choice[] }[]>([]);
  let onOrder = $state<SuggestedLine[]>([]);
  let without = $state<SuggestedLine[]>([]);
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);

  const chosen = $derived(groups.reduce((n, g) => n + g.choices.filter((c) => c.on).length, 0));

  onMount(async () => {
    try {
      const s = await request<OrderSuggestions>('GET', '/purchase-orders/suggestions');
      groups = (s.vendors ?? []).map((v) => ({ vendor_id: v.vendor_id, vendor_name: v.vendor_name, choices: v.lines.map((l) => ({ line: l, on: true, quantity: l.quantity })) }));
      onOrder = s.on_order ?? [];
      without = s.without_entry ?? [];
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  });

  const href = (l: SuggestedLine) => (l.asset_id ? `/assets/${encodeURIComponent(l.asset_id)}` : `/categories/${encodeURIComponent(l.category_id ?? '')}`);
  const level = (l: SuggestedLine) => `${l.level}${l.unit ? ` ${l.unit}` : ''}${l.threshold ? `（阈值 ${l.threshold}）` : ''}`;

  async function create(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    busy = true;
    try {
      for (const g of groups) {
        const picked = g.choices.filter((c) => c.on && c.quantity > 0);
        if (!picked.length) continue;
        await request<{ order: PurchaseOrder }>('POST', '/purchase-orders', {
          vendor_id: g.vendor_id,
          lines: picked.map((c) => ({ catalog_entry_id: c.line.catalog_entry_id, quantity: Number(c.quantity) })),
        });
      }
      navigate('/orders?state=draft');
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }
</script>

<nav aria-label="面包屑导航" class="mb-2 text-sm">
  <a class="underline" href="/orders">采购单</a>
</nav>
<h1 class="mb-1 text-3xl font-bold">开始采购</h1>
<p class="mb-4 text-sm text-zinc-600 dark:text-zinc-400">库存偏低的物品，按其优先目录条目的供应商分组，并给出足以恢复到阈值的包数。每个供应商生成一张草稿采购单。</p>
<ErrorMessage {error} />

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载…</p>
{:else}
  {#if groups.length === 0}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">库存偏低的物品中，没有来自你向其下单的供应商的优先目录条目。</p>
  {:else}
    <form class="max-w-3xl space-y-6" aria-label="待创建的采购单" onsubmit={create}>
      {#each groups as g (g.vendor_id)}
        <fieldset class="card space-y-2">
          <legend class="text-lg font-semibold">{g.vendor_name}</legend>
          {#each g.choices as c, i (i)}
            <div class="flex flex-wrap items-center gap-3">
              <label class="flex min-h-11 grow items-center gap-2 text-sm">
                <input type="checkbox" bind:checked={c.on} />
                <span>
                  <span class="font-medium">{c.line.name}</span>：{level(c.line)}。
                  {#if c.line.part_number}<span class="font-mono">{c.line.part_number}</span>{/if}
                  {c.line.description}{c.line.pack_size || c.line.pack_unit ? ` (${[c.line.pack_size ?? '', c.line.pack_unit ?? ''].join(' ').trim()})` : ''}{c.line.unit_price
                    ? `，每包 ${c.line.unit_price} ${c.line.currency ?? ''}`
                    : ''}
                </span>
              </label>
              <div class="w-24">
                <label class="label" for="start-{g.vendor_id}-{i}">包数</label>
                <input id="start-{g.vendor_id}-{i}" class="input" type="number" min="1" max="1000000" disabled={!c.on} bind:value={c.quantity} />
              </div>
            </div>
          {/each}
        </fieldset>
      {/each}
      <button type="submit" class="btn-primary" disabled={busy || chosen === 0}>创建草稿</button>
    </form>
  {/if}

  {#if onOrder.length}
    <section class="mt-6 max-w-3xl" aria-labelledby="on-order-heading">
      <h2 id="on-order-heading" class="section-title mb-2">已列入采购单</h2>
      <ul class="text-sm">
        {#each onOrder as l, i (i)}
          <li class="flex min-h-11 flex-wrap items-center gap-x-2">
            <a class="inline-flex min-h-11 items-center underline" href={href(l)}>{l.name}</a>
            {#if l.order}<a class="inline-flex min-h-11 items-center underline" href="/orders/{encodeURIComponent(l.order.id)}">{onOrderText(l.order)}</a>{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}
  {#if without.length}
    <section class="mt-6 max-w-3xl" aria-labelledby="without-heading">
      <h2 id="without-heading" class="section-title mb-2">没有优先目录条目</h2>
      <p class="mb-1 text-sm text-zinc-600 dark:text-zinc-400">库存偏低，但不是来自你向其下单的供应商：请在其“采购目录”页签中选择一个优先条目。</p>
      <ul class="text-sm">
        {#each without as l, i (i)}
          <li><a class="inline-flex min-h-11 items-center underline" href={href(l)}>{l.name}</a></li>
        {/each}
      </ul>
    </section>
  {/if}
{/if}
