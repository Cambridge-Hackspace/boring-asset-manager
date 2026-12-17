<script lang="ts">
  import { request } from '../../../lib/api';
  import { messageOf } from '../../../lib/errors';
  import type { AssetWithDetails } from '../../../lib/models';
  import ErrorMessage from '../../../components/ErrorMessage.svelte';
  import LabelActions from '../../../components/LabelActions.svelte';
  import AdaptivePreview from '../AdaptivePreview.svelte';
  import { useEditor } from './editor.svelte';

  // What the label is drawn with: placeholders, or an asset's own values;
  // and, for a saved template, that asset's label to download or print.
  let {
    asset = $bindable(),
    isNew,
    dirty,
  }: { asset: { id: string; name: string } | null; isNew: boolean; dirty: boolean } = $props();

  const editor = useEditor();
  let query = $state('');
  let results = $state<AssetWithDetails[]>([]);
  let error = $state('');

  async function search(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    try {
      const q = new URLSearchParams({ search: query });
      results = ((await request<{ assets: AssetWithDetails[] }>('GET', `/assets?${q}`)).assets ?? []).slice(0, 8);
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<div class="space-y-2">
  {#if asset}
    <p class="text-xs">
      正在显示 <strong>{asset.name}</strong>。
      <button type="button" class="underline" onclick={() => (asset = null)}>使用占位符</button>
    </p>
  {:else}
    <p class="text-xs text-zinc-600 dark:text-zinc-400">正在显示占位符。查找资产以查看其值。</p>
  {/if}
  <form class="flex gap-1" role="search" onsubmit={search}>
    <label class="sr-only" for="preview-search">查找资产</label>
    <input id="preview-search" class="input-sm" type="search" placeholder="名称或代码" bind:value={query} />
    <button type="submit" class="btn-sm">查找</button>
  </form>
  <ErrorMessage {error} />
  {#if results.length}
    <ul class="text-xs">
      {#each results as a (a.asset.id)}
        <li>
          <button
            type="button"
            class="w-full truncate py-0.5 text-left hover:underline"
            onclick={() => {
              asset = { id: a.asset.id, name: a.asset.name };
              results = [];
            }}>{a.asset.name}</button
          >
        </li>
      {/each}
    </ul>
  {/if}
  {#if asset && !isNew && !dirty}
    {#key asset.id}
      <LabelActions assetIds={[asset.id]} templateId={editor.doc.id} />
    {/key}
  {:else if asset}
    <p class="text-xs text-zinc-600 dark:text-zinc-400">保存模板后即可导出或打印此资产的标签；“测试打印”可直接使用。</p>
  {/if}
  {#if editor.doc.sizing === 'adaptive'}
    <AdaptivePreview doc={editor.doc} />
  {/if}
</div>
