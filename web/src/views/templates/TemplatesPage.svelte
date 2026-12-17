<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { navigate } from '../../lib/router.svelte';
  import { messageOf } from '../../lib/errors';
  import type { TemplateSummary } from '../../lib/models';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';

  // A side to a hundredth of a unit: a display's screen is an odd number
  // of millimeters, its pixels at its resolution.
  const size = (v: number) => String(Math.round(v * 100) / 100);

  let { params: _params }: { params: Record<string, string> } = $props();

  let templates = $state<TemplateSummary[]>([]);
  // The printers each template suits as they are loaded now; absent for
  // those who may not see printers.
  let suits = $state<Record<string, { id: string; name: string }[]> | undefined>();
  let loading = $state(true);
  let error = $state('');

  async function load() {
    try {
      const r = await request<{ templates: TemplateSummary[]; suits?: Record<string, { id: string; name: string }[]> }>('GET', '/templates');
      templates = r.templates ?? [];
      suits = r.suits;
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  // A copy, as saved, opened in the editor.
  let duplicating = $state('');
  async function duplicate(t: TemplateSummary) {
    error = '';
    duplicating = t.id;
    try {
      const r = await request<{ template: TemplateSummary }>('POST', `/templates/${encodeURIComponent(t.id)}/clone`);
      navigate(`/templates/${encodeURIComponent(r.template.id)}/edit`);
    } catch (err) {
      error = messageOf(err);
    } finally {
      duplicating = '';
    }
  }

  async function remove(t: TemplateSummary) {
    error = '';
    try {
      await request('DELETE', `/templates/${encodeURIComponent(t.id)}`);
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<PageHeader title="标签模板" lede="标签的外观：尺寸，以及为每个资产打印的内容。">
  {#snippet actions()}
    <a class="btn-primary" href="/templates/new">新建模板</a>
  {/snippet}
</PageHeader>
<ErrorMessage {error} />

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载模板…</p>
{:else if templates.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有模板。</p>
{:else}
  <table class="w-full text-left text-sm">
    <thead class="border-b border-zinc-300 dark:border-zinc-700">
      <tr>
        <th scope="col" class="py-2 pr-4">名称</th>
        <th scope="col" class="hidden py-2 pr-4 sm:table-cell">尺寸</th>
        {#if suits}<th scope="col" class="py-2 pr-4">适用打印机</th>{/if}
        <th scope="col" class="py-2"><span class="sr-only">操作</span></th>
      </tr>
    </thead>
    <tbody>
      {#each templates as t (t.id)}
        <tr class="border-b border-zinc-200 dark:border-zinc-800">
          <td class="py-2 pr-4 font-medium">
            <a class="inline-flex min-h-11 items-center [overflow-wrap:anywhere] hover:underline" href="/templates/{encodeURIComponent(t.id)}/edit">{t.name}</a>
            <!-- On a phone, the size goes under the name, leaving room for the buttons. -->
            <span class="block text-xs font-normal text-zinc-600 sm:hidden dark:text-zinc-400">{size(t.width)} × {size(t.height)} {t.units}, {t.dpi} DPI</span>
          </td>
          <td class="hidden py-2 pr-4 sm:table-cell">{size(t.width)} × {size(t.height)} {t.units}, {t.dpi} DPI</td>
          {#if suits}
            <td class="py-2 pr-4">
              {#if suits[t.id]?.length}
                {suits[t.id]!.map((p) => p.name).join(', ')}
              {:else}
                <span class="text-zinc-600 dark:text-zinc-400">当前装纸状态下没有适用的打印机</span>
              {/if}
            </td>
          {/if}
          <td class="py-2">
            <div class="flex flex-wrap justify-end gap-2">
              <button type="button" class="btn-secondary" disabled={duplicating !== ''} aria-label="复制 {t.name}" onclick={() => duplicate(t)}>复制</button>
              <ConfirmButton label="删除" question="删除“{t.name}”模板？" onconfirm={() => remove(t)} />
            </div>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}
