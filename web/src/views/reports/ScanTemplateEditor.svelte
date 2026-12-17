<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { scanActions, type AssetWithDetails, type Field, type GeneratorInfo, type Report, type ReportResult, type ReportSection, type ReportSpec } from '../../lib/models';
  import { navigate } from '../../lib/router.svelte';
  import { cleanedScanSpec, newScanSection, newScanSpec, scanActionLabel } from '../../lib/scan';
  import { placeholders } from '../../lib/template';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import ScanResult from '../../components/ScanResult.svelte';

  // /scan-templates/new and /scan-templates/:id/edit: what scanning an
  // asset's code shows (docs/scanning.md).
  let { params }: { params: Record<string, string> } = $props();
  const id = untrack(() => params.id ?? '');

  let name = $state('');
  let spec = $state<ReportSpec>(newScanSpec());
  let fields = $state<Field[]>([]);
  let generators = $state<GeneratorInfo[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');

  // Previewing with an asset found by searching.
  let search = $state('');
  let found = $state<AssetWithDetails[]>([]);
  let assetId = $state('');
  let preview = $state<ReportResult | null>(null);

  const bindingChoices = $derived(placeholders(fields.map((f) => f.key), generators.map((g) => g.type)));
  const sectionName = (s: ReportSection) => (s.type === 'details' ? '详情' : s.type === 'table' ? '内容' : '操作');

  onMount(async () => {
    try {
      [fields, generators] = await Promise.all([
        request<{ fields: Field[] }>('GET', '/fields').then((r) => r.fields ?? []),
        request<{ generators: GeneratorInfo[] }>('GET', '/generators').then((r) => r.generators ?? []),
      ]);
      if (id) {
        const r = (await request<{ report: Report }>('GET', `/reports/${encodeURIComponent(id)}`)).report;
        name = r.name;
        spec = {
          filter: {},
          sections: r.spec.sections.map((s) => ({ ...newScanSection(s.type as 'details' | 'table' | 'actions'), ...s, columns: (s.columns ?? []).map((c) => ({ ...c })), actions: [...(s.actions ?? [])] })),
        };
      }
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  });

  async function find() {
    error = '';
    try {
      found = ((await request<{ assets: AssetWithDetails[] }>('GET', `/assets?search=${encodeURIComponent(search.trim())}`)).assets ?? []).slice(0, 20);
      assetId = found[0]?.asset.id ?? '';
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function runPreview() {
    error = '';
    busy = true;
    try {
      preview = (await request<{ result: ReportResult }>('POST', '/reports/preview', { kind: 'scan', asset_id: assetId, spec: cleanedScanSpec(spec) })).result;
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    busy = true;
    try {
      const body = { name, kind: 'scan', spec: cleanedScanSpec(spec) };
      if (id) await request<{ report: Report }>('PUT', `/reports/${encodeURIComponent(id)}`, body);
      else await request<{ report: Report }>('POST', '/reports', body);
      navigate('/reports');
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  function toggleAction(s: ReportSection, action: (typeof scanActions)[number], on: boolean) {
    const now = s.actions ?? [];
    // Kept in the order the scan page shows them.
    s.actions = scanActions.filter((a) => (a === action ? on : now.includes(a)));
  }

  function removeColumn(s: ReportSection, i: number) {
    s.columns.splice(i, 1);
    if ((s.sort_by ?? 0) >= s.columns.length) s.sort_by = 0;
  }
</script>

<nav aria-label="面包屑导航" class="mb-2 text-sm"><a class="underline" href="/reports">报表</a></nav>
<h1 class="mb-1 text-2xl font-bold">{id ? '编辑扫码模板' : '新建扫码模板'}</h1>
<p class="mb-4 max-w-prose text-sm text-zinc-600 dark:text-zinc-400">
  扫码查看资产时显示的内容：资产详情、资产所含内容以及快捷操作。类别可为各自的资产选择显示的模板。
</p>
<ErrorMessage {error} />

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">加载中…</p>
{:else}
  <datalist id="scan-bindings">
    {#each bindingChoices as b (b)}<option value={b}></option>{/each}
  </datalist>
  <form class="space-y-6" onsubmit={save}>
    <div class="max-w-md">
      <label class="label" for="scan-name">名称</label>
      <input id="scan-name" class="input" required maxlength="255" bind:value={name} />
    </div>

    {#each spec.sections as section, s (s)}
      <fieldset class="card max-w-3xl space-y-3">
        <legend class="px-1 text-lg font-semibold">{sectionName(section)} {s + 1}</legend>
        {#if section.type === 'actions'}
          <div class="flex flex-wrap gap-x-6 gap-y-1">
            {#each scanActions as action (action)}
              <label class="flex items-center gap-2 text-sm">
                <input type="checkbox" checked={section.actions?.includes(action)} onchange={(e) => toggleAction(section, action, e.currentTarget.checked)} />
                {scanActionLabel(action)}
              </label>
            {/each}
          </div>
          <p class="text-xs text-zinc-600 dark:text-zinc-400">每项操作仅对有权执行者显示，且仅在适用时显示。</p>
        {:else}
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="label" for="scan-{s}-title">标题（可选）</label>
              <input id="scan-{s}-title" class="input" maxlength="255" bind:value={section.title} />
            </div>
            {#if section.type === 'table'}
              <div>
                <label class="label" for="scan-{s}-sort">排序依据</label>
                <select id="scan-{s}-sort" class="input" bind:value={section.sort_by}>
                  {#each section.columns as c, i (i)}<option value={i}>{c.heading || `第 ${i + 1} 列`}</option>{/each}
                </select>
              </div>
            {/if}
          </div>
          {#if section.type === 'table'}<p class="text-sm">列出所扫码资产包含的内容。</p>{/if}
          <table class="w-full text-left text-sm">
            <thead>
              <tr>
                <th scope="col" class="pr-2">{section.type === 'details' ? '标签' : '表头'}</th>
                <th scope="col" class="pr-2">显示内容</th>
                <th scope="col"><span class="sr-only">操作</span></th>
              </tr>
            </thead>
            <tbody>
              {#each section.columns as column, i (i)}
                <tr>
                  <td class="py-1 pr-2">
                    <label class="sr-only" for="scan-{s}-col-{i}-heading">{sectionName(section)} {s + 1} 的标签 {i + 1}</label>
                    <input id="scan-{s}-col-{i}-heading" class="input" required maxlength="255" bind:value={column.heading} />
                  </td>
                  <td class="py-1 pr-2">
                    <label class="sr-only" for="scan-{s}-col-{i}-binding">{column.heading || `第 ${i + 1} 行`}的显示内容</label>
                    <input id="scan-{s}-col-{i}-binding" class="input font-mono" list="scan-bindings" placeholder={'{{asset.name}}'} bind:value={column.binding} />
                  </td>
                  <td class="py-1">
                    <button type="button" class="btn-secondary px-2" aria-label="移除{column.heading || `第 ${i + 1} 行`}" disabled={section.columns.length === 1} onclick={() => removeColumn(section, i)}>✕</button>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
          <button type="button" class="btn-secondary" onclick={() => section.columns.push({ heading: '', binding: '' })}>添加一行</button>
        {/if}
        {#if spec.sections.length > 1}
          <button type="button" class="btn-secondary" onclick={() => spec.sections.splice(s, 1)}>移除{sectionName(section)} {s + 1}</button>
        {/if}
      </fieldset>
    {/each}

    <div class="flex flex-wrap gap-2">
      <button type="button" class="btn-secondary" onclick={() => spec.sections.push(newScanSection('details'))}>添加详情</button>
      <button type="button" class="btn-secondary" onclick={() => spec.sections.push(newScanSection('table'))}>添加内容</button>
      <button type="button" class="btn-secondary" onclick={() => spec.sections.push(newScanSection('actions'))}>添加操作</button>
      <button type="submit" class="btn-primary" disabled={busy}>保存扫码模板</button>
    </div>
  </form>

  <section class="mt-8 max-w-3xl" aria-labelledby="preview-heading">
    <h2 id="preview-heading" class="mb-2 text-xl font-semibold">预览</h2>
    <form class="mb-4 flex flex-wrap items-end gap-2" onsubmit={(e) => (e.preventDefault(), find())}>
      <div>
        <label class="label" for="scan-preview-search">预览资产</label>
        <input id="scan-preview-search" class="input" type="search" placeholder="名称或编号" bind:value={search} />
      </div>
      <button type="submit" class="btn-secondary">查找</button>
      {#if found.length}
        <div>
          <label class="label" for="scan-preview-asset">资产</label>
          <select id="scan-preview-asset" class="input" bind:value={assetId}>
            {#each found as a (a.asset.id)}<option value={a.asset.id}>{a.asset.name}</option>{/each}
          </select>
        </div>
        <button type="button" class="btn-secondary" disabled={busy || !assetId} onclick={runPreview}>预览</button>
      {/if}
    </form>
    {#if preview}<div class="card"><ScanResult result={preview} /></div>{/if}
  </section>
{/if}
