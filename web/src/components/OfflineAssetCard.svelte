<script lang="ts">
  // An asset as the offline copy has it (docs/installing.md#offline): what
  // scanning it shows with no connection, marked as possibly out of date,
  // with using and restocking it recorded to send later.
  import { ago, categoryPaths, type OfflineAsset } from '../lib/offline/copy';
  import { offline } from '../lib/offline/offline.svelte';
  import { pendingFor } from '../lib/offline/queue';
  import { session } from '../lib/session.svelte';
  import QueuedChanges from './QueuedChanges.svelte';

  let { asset }: { asset: OfflineAsset } = $props();

  // Cleared while it is shown, as on signing out: what was shown goes too.
  const copy = $derived(offline.copy);
  const paths = $derived(copy ? categoryPaths(copy, asset) : []);
  const pending = $derived(pendingFor(offline.queue, asset.id));
  const unit = $derived(asset.stock?.unit ? ` ${asset.stock.unit}` : '');
  const conditions: Record<string, string> = { needs_maintenance: '需维修', out_of_service: '已停用', problem: '已报告问题' };
  const reviews: Record<string, string> = { draft: '草稿', confirmed: '已确认', verified: '已验证' };

  let thumb = $state<string | null>(null);
  $effect(() => {
    const photo = asset.photo;
    thumb = null;
    if (photo) void offline.thumb(asset.id, photo).then((url) => (thumb = url));
  });

  let amount = $state<number | null>(1);
  let status = $state('');

  async function record(kind: 'use' | 'restock') {
    if (!amount || amount < 1 || !session.user || !copy) return;
    const n = amount;
    const held = await offline.enqueue({ owner: session.user.id, kind, asset_id: asset.id, name: asset.name, unit: asset.stock?.unit, amount: n, since: copy.made_at });
    status = !held ? (kind === 'use' ? `已使用 ${n}${unit}。` : `已补货 ${n}${unit}。`) : held.state === 'waiting' ? '已记录在此设备上；有网络连接时会发送。' : '未记录；请参看下方。';
  }
</script>

{#if copy}
<p role="status" class="mb-4 rounded border-2 border-zinc-900 bg-highlight px-3 py-2 text-sm text-zinc-900 dark:border-zinc-600">
  来自保存在此设备上的副本，生成于 {ago(copy.made_at)}（{new Date(copy.made_at).toLocaleString()}）。内容可能已过时。
</p>
<h1 class="mb-4 text-3xl font-bold">{asset.name}</h1>
<div class="flex flex-wrap items-start gap-6">
  {#if thumb}<img src={thumb} alt="" width="160" height="160" class="h-40 w-40 rounded border-2 border-zinc-900 object-cover dark:border-zinc-600" />{/if}
  <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
    {#if asset.codes?.length}<dt class="font-medium">编码</dt><dd class="font-mono">{asset.codes.join(', ')}</dd>{/if}
    {#if paths.length}<dt class="font-medium">分类</dt><dd>{paths.join('; ')}</dd>{/if}
    {#if asset.where}<dt class="font-medium">位置</dt><dd>{asset.where}</dd>{/if}
    {#if asset.stock}
      <dt class="font-medium">库存</dt>
      <dd>
        {asset.stock.quantity}{unit}{#if asset.stock.threshold}，低于 {asset.stock.threshold} 时库存偏低{/if}{#if asset.stock.low}<strong> · 库存偏低</strong>{/if}
        {#if pending}<span class="text-sm text-zinc-600 dark:text-zinc-400">（{pending > 0 ? '+' : ''}{pending} 等待发送）</span>{/if}
      </dd>
    {/if}
    {#if asset.condition}<dt class="font-medium">状态</dt><dd>{conditions[asset.condition] ?? asset.condition}</dd>{/if}
    {#if asset.loan}
      <dt class="font-medium">借出</dt>
      <dd>{asset.loan.borrower ? `借给 ${asset.loan.borrower}` : '已借出'}{asset.loan.due ? `，应于 ${new Date(asset.loan.due).toLocaleDateString()} 归还` : ''}</dd>
    {/if}
    {#if asset.review}<dt class="font-medium">审核</dt><dd class="capitalize">{reviews[asset.review] ?? asset.review}</dd>{/if}
  </dl>
</div>

{#if asset.record && asset.stock && session.user}
  <form class="mt-6 flex flex-wrap items-end gap-2" onsubmit={(e) => e.preventDefault()}>
    <div>
      <label class="label" for="offline-amount">数量{unit ? `（${unit.trim()}）` : ''}</label>
      <input id="offline-amount" class="input w-24" type="number" min="1" step="1" required bind:value={amount} />
    </div>
    <button type="button" class="btn-secondary" onclick={() => record('use')}>使用</button>
    <button type="button" class="btn-secondary" onclick={() => record('restock')}>补货</button>
  </form>
{/if}
{#if status}<p class="mt-3 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}
<p class="mt-4 text-sm text-zinc-600 dark:text-zinc-400">借用和归还需要网络连接，以避免同一物品被借出两次。</p>
<div class="mt-6"><QueuedChanges /></div>
{/if}
