<script lang="ts">
  import { request, requestDownload } from '../lib/api';
  import { printFromBrowser, webBluetooth } from '../lib/browserprint';
  import { messageOf } from '../lib/errors';
  import { printersFor, sizeText, type LabelOptions } from '../lib/labels';
  import { session } from '../lib/session.svelte';
  import AddToSpool from './AddToSpool.svelte';
  import AppliedLabel from './AppliedLabel.svelte';
  import ErrorMessage from './ErrorMessage.svelte';
  import FitWarnings from './FitWarnings.svelte';

  // Export or print labels for one or more assets. With a single asset it
  // also previews the label and offers direct downloads. Only the printers
  // a template suits are offered, and a template that cannot label an
  // asset says why before anything is tried (docs/printing.md). A printer
  // printed to from a browser is offered only where this one has Web
  // Bluetooth, and printed to through it.
  let {
    assetIds,
    templateId: fixedTemplate,
    spool = false,
  }: { assetIds: string[]; templateId?: string; spool?: boolean } = $props();

  let options = $state<LabelOptions | null>(null);
  let templateId = $state('');
  let printerId = $state('');
  let copies = $state(1);
  /** Mirrored this time, in place of the template's: empty is as the template prints. */
  let mirror = $state<'' | 'across' | 'down' | 'both' | 'none'>('');
  let applied = $state(false);
  let format = $state<'pdf' | 'zip'>('pdf');
  let error = $state('');
  let status = $state('');
  /** What printing over the browser's Bluetooth is waiting on. */
  let progress = $state('');
  let printedWarnings = $state<string[]>([]);
  let busy = $state(false);

  const canPrint = $derived(session.can('labels.print'));
  const single = $derived(assetIds.length === 1 ? assetIds[0]! : null);
  const labelURL = (fmt: string) =>
    single ? `/api/v1/assets/${encodeURIComponent(single)}/label?template_id=${encodeURIComponent(templateId)}&format=${fmt}` : '';

  const templates = $derived((options?.templates ?? []).filter((t) => !fixedTemplate || t.id === fixedTemplate));
  const template = $derived(templates.find((t) => t.id === templateId));
  const preferred = $derived(templates.filter((t) => t.preferred));
  const others = $derived(templates.filter((t) => !t.preferred));
  const problems = $derived(template?.problems ?? []);
  const bluetooth = webBluetooth() !== null;
  const choices = $derived((options && templateId ? printersFor(options, templateId) : []).filter((c) => !c.browser || bluetooth));
  const fitting = $derived(choices.filter((c) => c.fit.fits));
  const chosen = $derived(choices.find((c) => c.id === printerId && c.fit.fits));

  $effect(() => {
    const ids = [...assetIds];
    void (async () => {
      try {
        const opts = await request<LabelOptions>('POST', '/labels/options', { asset_ids: ids });
        options = opts;
        templateId = fixedTemplate ?? opts.template_id;
      } catch (err) {
        error = messageOf(err);
      }
    })();
  });

  // Keep a printer the template suits chosen, if any does.
  $effect(() => {
    if (!fitting.some((c) => c.id === printerId)) printerId = fitting[0]?.id ?? '';
  });

  function saveBlob(blob: Blob, name: string) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name;
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  }

  async function exportLabels() {
    error = status = '';
    printedWarnings = [];
    busy = true;
    try {
      const { blob, filename } = await requestDownload('POST', '/labels/export', { template_id: templateId, asset_ids: assetIds, format }, `labels.${format}`);
      saveBlob(blob, filename);
      status = `已导出 ${assetIds.length} 个标签。`;
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  async function print() {
    error = status = '';
    printedWarnings = [];
    busy = true;
    const job = { template_id: templateId, asset_ids: assetIds, copies, ...(mirror ? { mirror } : {}) };
    try {
      if (chosen?.browser) {
        const res = await printFromBrowser(printerId, chosen.browser, job, { onstatus: (s) => (progress = s) });
        status = `已在 ${chosen.name} 上打印 ${res.labels} 个标签。`;
        printedWarnings = res.warnings;
      } else {
        const res = await request<{ labels: number; warnings?: string[] }>('POST', `/printers/${encodeURIComponent(printerId)}/print`, job);
        status = `已将 ${res.labels} 个标签发送到 ${chosen?.name ?? '打印机'}。`;
        printedWarnings = res.warnings ?? [];
      }
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
      progress = '';
    }
  }
</script>

{#snippet option(t: LabelOptions['templates'][number])}
  <option value={t.id}>{t.name} ({sizeText(t)})</option>
{/snippet}

<section class="card space-y-4" aria-labelledby="labels-heading">
  <h2 id="labels-heading" class="text-lg font-semibold">标签</h2>
  {#if !options}
    {#if !error}<p class="text-sm text-zinc-600 dark:text-zinc-400" role="status">正在加载模板…</p>{/if}
  {:else if templates.length === 0}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有标签模板。</p>
  {:else}
    <div class="max-w-sm" hidden={Boolean(fixedTemplate)}>
      <label class="label" for="label-template">模板</label>
      <select id="label-template" class="input" bind:value={templateId}>
        {#if preferred.length && others.length}
          <optgroup label="所属分类的">{#each preferred as t (t.id)}{@render option(t)}{/each}</optgroup>
          <optgroup label="其他">{#each others as t (t.id)}{@render option(t)}{/each}</optgroup>
        {:else}
          {#each templates as t (t.id)}{@render option(t)}{/each}
        {/if}
      </select>
    </div>

    {#if problems.length}
      <ul class="space-y-1 rounded border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-700 dark:bg-amber-950 dark:text-amber-200" aria-label="无法为这些资产生成标签的原因">
        {#each problems as p (p.asset_id)}<li>{p.message}</li>{/each}
        <li>请选择其他模板{assetIds.length > 1 ? '，或排除这些资产' : ''}。</li>
      </ul>
    {:else if single && templateId}
      <figure class="space-y-2">
        {#if template?.print_mirror || template?.print_rotation}
          <!-- A label that prints mirrored or turned, shown as it prints or as it is once on. -->
          <div class="flex w-fit rounded border border-zinc-300 dark:border-zinc-700" role="radiogroup" aria-label="显示标签">
            {#each [[false, '打印时'], [true, '贴附后']] as const as [value, text] (text)}
              <button
                type="button"
                role="radio"
                aria-checked={applied === value}
                class="px-2 py-0.5 text-sm aria-checked:bg-zinc-800 aria-checked:text-white dark:aria-checked:bg-zinc-200 dark:aria-checked:text-zinc-900"
                onclick={() => (applied = value)}>{text}</button
              >
            {/each}
          </div>
          <div class="p-2">
            <AppliedLabel width={template.width} height={template.height} mirror={template.print_mirror} rotation={template.print_rotation} {applied} content="printed" maxHeight={16}>
              <img src={labelURL('svg')} alt="此资产的标签预览，{applied ? '贴附后' : '打印时'}" class="block h-full w-full" />
            </AppliedLabel>
          </div>
        {:else}
          <img
            src={labelURL('svg')}
            alt="此资产的标签预览"
            class="max-h-64 max-w-full border border-zinc-300 bg-white dark:border-zinc-700"
          />
        {/if}
        <figcaption class="flex flex-wrap gap-2 text-sm">
          <a class="btn-secondary" href={labelURL('png')} download>下载 PNG</a>
          <a class="btn-secondary" href={labelURL('pdf')} download>下载 PDF</a>
        </figcaption>
      </figure>
    {:else if !single}
      <div class="flex flex-wrap items-end gap-3">
        <div>
          <label class="label" for="label-format">格式</label>
          <select id="label-format" class="input" bind:value={format}>
            <option value="pdf">PDF，每页一个标签</option>
            <option value="zip">PNG 图片 ZIP 包</option>
          </select>
        </div>
        <button type="button" class="btn-secondary" onclick={exportLabels} disabled={busy || !templateId}>
          导出 {assetIds.length} 个标签
        </button>
      </div>
    {/if}

    {#if canPrint}
      {#if choices.length === 0}
        <p class="text-sm text-zinc-600 dark:text-zinc-400">
          还没有设置打印机。{#if session.can('settings.manage')} <a class="underline" href="/printers">添加打印机</a>{/if}
        </p>
      {:else if fitting.length === 0}
        <p class="text-sm text-amber-900 dark:text-amber-200">
          没有打印机装有适合此模板的标签。{#if session.can('settings.manage')} <a class="underline" href="/printers">打印机</a>{/if}
        </p>
      {:else}
        <form class="flex flex-wrap items-end gap-3" onsubmit={(e) => { e.preventDefault(); void print(); }}>
          <div>
            <label class="label" for="label-printer">打印机</label>
            <select id="label-printer" class="input" bind:value={printerId}>
              {#each choices as c (c.id)}
                <option value={c.id} disabled={!c.fit.fits}>{c.name}{c.browser ? '，通过此浏览器的蓝牙' : ''}{c.fit.fits ? '' : '（不支持此标签）'}</option>
              {/each}
            </select>
          </div>
          <div class="w-24">
            <label class="label" for="label-copies">份数</label>
            <input id="label-copies" class="input" type="number" min="1" max="20" bind:value={copies} />
          </div>
          <div>
            <label class="label" for="label-mirror">镜像</label>
            <select id="label-mirror" class="input" bind:value={mirror} title="仅本次生效：不会更改模板">
              <option value="">{template?.print_mirror ? '按模板镜像打印' : '按模板原样打印'}</option>
              {#if template?.print_mirror}<option value="none">本次正向打印</option>{/if}
              <option value="across">本次左右镜像</option>
              <option value="down">本次上下镜像</option>
              <option value="both">本次双向镜像</option>
            </select>
          </div>
          <button type="submit" class="btn-primary" disabled={busy || !templateId || !chosen || problems.length > 0}>打印</button>
        </form>
        {#if chosen && !status}<FitWarnings warnings={chosen.fit.warnings} />{/if}
      {/if}
      {#if choices.length > fitting.length}
        <details class="text-sm text-zinc-600 dark:text-zinc-400">
          <summary>为什么不用 {choices.filter((c) => !c.fit.fits).map((c) => c.name).join(', ')}？</summary>
          <ul class="mt-1 space-y-1">
            {#each choices.filter((c) => !c.fit.fits) as c (c.id)}<li>{c.fit.reason}</li>{/each}
          </ul>
        </details>
      {/if}
      {#if single && (options?.lasers ?? []).length > 0}
        <p class="text-sm">
          <a class="btn-secondary" href="/lasers?asset={encodeURIComponent(single)}&template={encodeURIComponent(templateId)}&printer={encodeURIComponent(options?.lasers?.[0]?.id ?? '')}">雕刻</a>
          <span class="text-xs text-zinc-600 dark:text-zinc-400">用激光机，每次一件</span>
        </p>
      {/if}
      {#if spool}
        <p class="flex flex-wrap items-center gap-2">
          <AddToSpool what={() => ({ asset_ids: assetIds, ...(templateId !== options?.template_id ? { template_id: templateId } : {}) })} label="加入队列" />
          <span class="text-xs text-zinc-600 dark:text-zinc-400">之后与其他标签一起从打印队列打印</span>
        </p>
      {/if}
    {/if}
  {/if}
  {#if progress}<p class="text-sm text-zinc-600 dark:text-zinc-400" role="status">{progress}</p>{/if}
  <ErrorMessage {error} />
  {#if status}
    <p class="text-sm text-green-700 dark:text-green-400" role="status">{status}</p>
    <FitWarnings warnings={printedWarnings} label="已打印，但有警告" />
  {/if}
</section>
