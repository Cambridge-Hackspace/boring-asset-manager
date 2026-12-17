<script lang="ts">
  // A page that needs the server, opened from the offline copy with no
  // connection (docs/installing.md#offline): what works offline instead.
  import { ago } from '../lib/offline/copy';
  import { offline } from '../lib/offline/offline.svelte';

  const link = 'inline-flex min-h-11 items-center underline';
</script>

<h1 class="mb-4 text-3xl font-bold">你已离线</h1>
<div class="max-w-xl space-y-3">
  <p>此页面需要连接到 BAM! 服务器。恢复连接后即可重新打开。</p>
  {#if offline.copy}
    <p>
      在此之前，你可以使用此应用保存的副本，其中包含你可以查看的内容，生成于 {ago(offline.copy.made_at)}。你可以
      <a class={link} href="/scan">扫描标签</a>、<a class={link} href="/offline">查找物品</a>，或打开
      <a class={link} href="/shopping">购物清单</a>。
    </p>
  {/if}
</div>
