<script lang="ts">
  // /offline: the copy of what you can see that this device keeps, to use
  // with no signal (docs/installing.md#offline): finding things in it,
  // whether it is kept here, with thumbnails or not, and when it was made.
  import { onMount } from 'svelte';
  import { ago, categoryPaths, searchCopy, size } from '../lib/offline/copy';
  import { offline } from '../lib/offline/offline.svelte';
  import { session } from '../lib/session.svelte';
  import ErrorMessage from '../components/ErrorMessage.svelte';
  import PageHeader from '../components/PageHeader.svelte';
  import QueuedChanges from '../components/QueuedChanges.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  const link = 'inline-flex min-h-11 items-center underline';
  let query = $state('');
  let status = $state('');
  const copy = $derived(offline.copy);
  const found = $derived(copy ? searchCopy(copy, query) : []);

  onMount(() => void offline.load());

  async function setKeep(keep: boolean) {
    status = '';
    offline.setPrefs({ keep });
    if (!keep) {
      await offline.clear(false);
      status = '已从此设备移除副本。';
    } else if (!session.offline) {
      await offline.refresh(session.me);
      if (offline.copy) status = '已在此设备上保留副本。';
    }
  }

  async function setThumbnails(thumbnails: boolean) {
    status = '';
    offline.setPrefs({ thumbnails });
    if (offline.keepsHere && !session.offline) await offline.refresh(session.me);
  }

  async function refresh() {
    status = '';
    await offline.refresh(session.me);
    if (offline.copy && !offline.error) status = '已刷新。';
  }
</script>

<PageHeader title="离线副本" lede="保存在此设备上、你可以查看的内容，让扫描、查找和购物清单在无网络信号时也能使用。" />

<div class="max-w-3xl space-y-6">
  {#if copy}
    <section class="space-y-3" aria-labelledby="find-heading">
      <h2 id="find-heading" class="text-lg font-semibold">查找物品</h2>
      <div>
        <label class="label" for="offline-search">名称、编码、分类或位置</label>
        <input id="offline-search" class="input w-full" type="search" autocomplete="off" bind:value={query} />
      </div>
      {#if query.trim()}
        {#if found.length}
          <ul class="divide-y divide-zinc-200 dark:divide-zinc-800">
            {#each found as a (a.id)}
              <li class="py-1">
                <a class={link} href="/scan/{encodeURIComponent(a.codes?.[0] ?? a.id)}">{a.name}</a>
                <span class="text-sm text-zinc-600 dark:text-zinc-400">
                  {[categoryPaths(copy, a).join('; '), a.where, a.stock ? `${a.stock.quantity}${a.stock.unit ? ` ${a.stock.unit}` : ''}` : ''].filter(Boolean).join(' · ')}
                </span>
              </li>
            {/each}
          </ul>
        {:else}
          <p role="status">副本中没有匹配项。</p>
        {/if}
      {/if}
    </section>
  {/if}

  <QueuedChanges />

  <section class="card space-y-3" aria-labelledby="kept-heading">
    <h2 id="kept-heading" class="text-lg font-semibold">在此设备上</h2>
    {#if copy}
      <p role="status">
        {copy.assets.length} 件资产，生成于 {ago(copy.made_at)}（{new Date(copy.made_at).toLocaleString()}），占用 {size(offline.kept!.bytes)}。
        {#if offline.settings}应用打开且在线时，每 {offline.settings.refresh_minutes} 分钟刷新一次。{/if}
      </p>
    {:else if offline.settings?.enabled === false}
      <p>此实例不保留离线副本。</p>
    {:else}
      <p>此设备没有保留副本。</p>
    {/if}
    <ErrorMessage error={offline.error} />
    {#if offline.settings?.enabled !== false && !session.offline}
      <label class="flex min-h-11 items-center gap-2">
        <input type="checkbox" checked={offline.keepsHere} onchange={(e) => setKeep(e.currentTarget.checked)} />
        在此设备上保留副本
      </label>
      <p class="text-xs text-zinc-600 dark:text-zinc-400">
        安装后的应用默认保留副本，除非你关闭此选项；浏览器只有在开启后才会保留。副本仅包含你可以查看的内容，并会在你退出登录时删除。
      </p>
      {#if offline.settings?.thumbnails !== false}
        <label class="flex min-h-11 items-center gap-2">
          <input type="checkbox" checked={offline.keepsThumbnails} onchange={(e) => setThumbnails(e.currentTarget.checked)} />
          同时保留照片缩略图
        </label>
      {/if}
      <div class="flex flex-wrap gap-2">
        {#if offline.keepsHere}<button type="button" class="btn-secondary" disabled={offline.refreshing} onclick={refresh}>立即刷新</button>{/if}
      </div>
    {/if}
    {#if status}<p role="status" class="text-sm text-green-700 dark:text-green-400">{status}</p>{/if}
  </section>
</div>
