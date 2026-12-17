<script lang="ts">
  // The changes made offline that are not yet recorded
  // (docs/installing.md#offline): those waiting for a connection, and those
  // held for the person to decide, with what the server said. A restock
  // someone else's restock may have counted already is shown, never added
  // to theirs unasked.
  import { ago } from '../lib/offline/copy';
  import { offline } from '../lib/offline/offline.svelte';
  import { describeChange, type QueuedChange } from '../lib/offline/queue';

  let busy = $state(false);

  async function decide(change: QueuedChange, decision: 'anyway' | 'retry' | 'drop') {
    busy = true;
    try {
      await offline.resolve(change.id, decision);
    } finally {
      busy = false;
    }
  }

  function when(at: string): string {
    return new Date(at).toLocaleString();
  }
</script>

{#if offline.queue.length}
  <section id="waiting" class="card space-y-3" aria-labelledby="waiting-heading">
    <h2 id="waiting-heading" class="text-lg font-semibold">尚未记录</h2>
    <ul class="space-y-3">
      {#each offline.queue as change (change.id)}
        <li class="space-y-2 border-t border-zinc-200 pt-3 first:border-t-0 first:pt-0 dark:border-zinc-800">
          <p>
            <span class="font-medium">{describeChange(change)}</span>
            <span class="text-sm text-zinc-600 dark:text-zinc-400">· 创建于 {ago(change.at)}</span>
          </p>
          {#if change.state === 'waiting'}
            <p class="text-sm text-zinc-600 dark:text-zinc-400">等待发送。连接恢复后会立即发送。</p>
          {:else if change.state === 'conflict' && change.restocked?.length}
            <div role="alert" class="space-y-2 text-sm">
              <p>
                在你的副本（{when(change.since)}）生成之后，该物品已被补货，因此这可能是同一次采购：
              </p>
              <ul class="list-disc pl-5">
                {#each change.restocked as r (r.at + r.change)}
                  <li>于 {when(r.at)} 添加了 {r.change}{change.unit ? ` ${change.unit}` : ''}{r.by ? `，操作人 ${r.by}` : ''}</li>
                {/each}
              </ul>
              {#if change.now !== undefined}<p>现在有 {change.now}{change.unit ? ` ${change.unit}` : ''}。</p>{/if}
              <div class="flex flex-wrap gap-2">
                <button type="button" class="btn-secondary" disabled={busy} onclick={() => decide(change, 'anyway')}>也记录我这一笔</button>
                <button type="button" class="btn-secondary" disabled={busy} onclick={() => decide(change, 'drop')}>丢弃我这一笔</button>
              </div>
            </div>
          {:else}
            <div role="alert" class="space-y-2 text-sm">
              <p class="error-text">未记录：{change.message}</p>
              <div class="flex flex-wrap gap-2">
                <button type="button" class="btn-secondary" disabled={busy} onclick={() => decide(change, 'retry')}>重试</button>
                <button type="button" class="btn-secondary" disabled={busy} onclick={() => decide(change, 'drop')}>丢弃</button>
              </div>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}
