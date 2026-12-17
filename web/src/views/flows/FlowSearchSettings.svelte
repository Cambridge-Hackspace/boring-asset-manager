<script lang="ts">
  // A Search flow's settings (docs/flows.md#search-search): what its page
  // says, the filter every search keeps to, what its results show, how
  // long it waits unused before clearing, and whether signed-out visitors
  // may open it, as on a kiosk.
  import type { Step } from '../../lib/flows';
  import { maxResetAfter, minResetAfter } from '../../lib/flowEditor';
  import { resultColumns } from '../../components/AssetResults.svelte';

  let { step = $bindable(), public: open = $bindable(false) }: { step: Step; public?: boolean } = $props();

  const columns = $derived(step.columns?.length ? step.columns : ['where', 'categories']);

  function toggle(column: (typeof resultColumns)[number]['value'], on: boolean) {
    const next = resultColumns.map((c) => c.value).filter((c) => (c === column ? on : columns.includes(c)));
    step.columns = next as Step['columns'];
  }
</script>

<section class="card space-y-3" aria-labelledby="flow-search">
  <h2 id="flow-search" class="text-lg font-semibold">搜索设置</h2>
  <div>
    <label class="label" for="search-title">标题</label>
    <input id="search-title" class="input" maxlength="255" placeholder="查找物品" bind:value={step.title} />
  </div>
  <div>
    <label class="label" for="search-text">给用户的提示</label>
    <input id="search-text" class="input" maxlength="1000" placeholder="输入你要查找的内容：名称、编号或物品描述。" bind:value={step.text} />
  </div>
  <div>
    <label class="label" for="search-filter">始终限定条件</label>
    <input id="search-filter" class="input font-mono" maxlength="1000" placeholder="condition = ok" aria-describedby="search-filter-help" bind:value={step.filter} />
    <p id="search-filter-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
      普通词语或查询式，写法与资产列表相同，会与搜索词合并。留空则搜索该流程分类下的所有内容。
      <a class="underline" href="/help/assets">查询写法说明</a>
    </p>
  </div>
  <fieldset>
    <legend class="label">每条名称旁显示的结果</legend>
    <div class="flex flex-wrap gap-x-4">
      {#each resultColumns as c (c.value)}
        <label class="inline-flex min-h-11 items-center gap-2 text-sm"><input type="checkbox" checked={columns.includes(c.value)} onchange={(e) => toggle(c.value, e.currentTarget.checked)} /> {c.label}</label>
      {/each}
    </div>
  </fieldset>
  <div>
    <label class="label" for="search-reset">闲置多少秒后清空</label>
    <input id="search-reset" class="input w-32" type="number" min="0" max={maxResetAfter} aria-describedby="search-reset-help" bind:value={step.reset_after} />
    <p id="search-reset-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
      适用于自助终端：闲置后搜索会清空并重置页面，供下一位使用。可填 {minResetAfter} 至 {maxResetAfter}，填 0 则永不清空。
    </p>
  </div>
  <label class="inline-flex items-start gap-2 text-sm">
    <input type="checkbox" class="mt-1" bind:checked={open} />
    <span>
      对未登录访客开放（自助终端模式）
      <span class="block text-xs text-zinc-600 dark:text-zinc-400">他们以公开角色搜索，只能找到这些分类中公开角色可读取的内容。已登录用户则按自己的权限搜索。</span>
    </span>
  </label>
</section>
