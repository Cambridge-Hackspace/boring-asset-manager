<!--
  Going straight to a search's one result (docs/data-model.md#search): the
  instance's setting, which each person may override on their account.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { SearchSettings } from '../../lib/models';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  let direct = $state(false);
  let error = $state('');
  let status = $state('');
  let busy = $state(false);
  // Nothing can be changed until the setting is read, so a change is not
  // overwritten as it arrives.
  let loaded = $state(false);

  onMount(async () => {
    try {
      direct = (await request<SearchSettings>('GET', '/settings/search')).direct;
      loaded = true;
    } catch (err) {
      error = messageOf(err);
    }
  });

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    busy = true;
    try {
      direct = (await request<SearchSettings>('PUT', '/settings/search', { direct })).direct;
      status = '已保存。';
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }
</script>

<section class="card mt-8 max-w-3xl space-y-3" aria-labelledby="search-settings-heading">
  <h2 id="search-settings-heading" class="text-lg font-semibold">搜索</h2>
  <p class="text-sm text-zinc-600 dark:text-zinc-400">
    当搜索仅找到一个资产时，可以直接打开其扫码页；如果没有适用的扫码模板，则打开资产自己的页面，而不是列出结果。
    每个人都可以在自己的账户中选择不同的行为。
  </p>
  <ErrorMessage {error} />
  <form class="flex flex-wrap items-end gap-3" onsubmit={save}>
    <label class="flex min-h-11 items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={direct} disabled={!loaded} />
      <span>搜索仅有一个结果时直接打开</span>
    </label>
    <button type="submit" class="btn-secondary" disabled={busy || !loaded}>保存搜索设置</button>
    {#if status}<p role="status" class="text-sm text-green-700 dark:text-green-400">{status}</p>{/if}
  </form>
</section>
