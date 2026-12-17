<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../../lib/api';
  import { messageOf } from '../../../lib/errors';
  import type { DriverInfo, Printer } from '../../../lib/models';
  import { session } from '../../../lib/session.svelte';
  import { bounds, describeElement, fromMM, resizeLabel, toMM, type Corner, type Feed, type PrintArea, type TemplateDoc } from '../../../lib/template';
  import { inkName, paletteInks, templateInks } from '../../../lib/inks';
  import ErrorMessage from '../../../components/ErrorMessage.svelte';
  import FitWarnings from '../../../components/FitWarnings.svelte';
  import { useEditor } from './editor.svelte';

  // A printer to design for: the template checked against it as it
  // changes (docs/printing.md), against the printer last used with it or the
  // first that takes it; its label size taken from it; a test label printed
  // there; and which way labels go through it.
  // A laser (docs/printing.md#lasers) is not test printed: the saved
  // template is engraved from the Lasers page.
  let { assetId, templateId = '', onfit }: { assetId?: string; templateId?: string; onfit: (area: PrintArea | null) => void } = $props();

  const editor = useEditor();
  const doc = $derived(editor.doc);

  interface FitAnswer {
    fits: boolean;
    message?: string;
    warnings?: string[];
    printable?: { x: number; y: number; width: number; height: number };
    edge_mm?: number;
    outside?: number[];
    near_edge?: number[];
    feed?: 'across' | 'along';
  }

  let printers = $state<Printer[]>([]);
  let drivers = $state<DriverInfo[]>([]);
  let printerId = $state('');
  let fit = $state<FitAnswer | null>(null);
  let fitError = $state('');
  let testing = $state(false);
  let testStatus = $state('');
  let testWarnings = $state<string[]>([]);
  let testError = $state('');
  let shade = $state(remembered());

  function remembered(): boolean {
    try {
      return localStorage.getItem('bam.editor-printer-limits') !== 'off';
    } catch {
      return true;
    }
  }

  const rememberKey = () => `bam.editor-printer.${doc.id || 'new'}`;

  onMount(async () => {
    try {
      printers = (await request<{ printers: Printer[] }>('GET', '/printers')).printers ?? [];
      drivers = (await request<{ drivers: DriverInfo[] }>('GET', '/printers/drivers')).drivers ?? [];
    } catch {
      // Without access to printers, sizes are entered by hand.
      return;
    }
    const chosen = await choosePrinter();
    // Someone who chose while it was looking keeps their choice.
    if (!choseOwn) printerId = chosen;
  });

  /** The printer last used with this template, or else the first that takes it, or else the first. */
  async function choosePrinter(): Promise<string> {
    try {
      const last = localStorage.getItem(rememberKey());
      if (last !== null && (last === '' || printers.some((p) => p.id === last))) return last;
    } catch {
      // Storage unavailable: choose afresh.
    }
    const answers = await Promise.all(printers.map((p) => check(p.id).catch(() => null)));
    const i = answers.findIndex((a) => a?.fits);
    return printers[i >= 0 ? i : 0]?.id ?? '';
  }

  let choseOwn = false;

  function choose(id: string) {
    choseOwn = true;
    printerId = id;
    testStatus = testError = '';
    testWarnings = [];
    try {
      localStorage.setItem(rememberKey(), id);
    } catch {
      // Storage unavailable: it is chosen afresh next time.
    }
  }

  /** The printer's fit check: a fixed template as it is, an adaptive one as laid out for its roll. */
  async function check(id: string): Promise<FitAnswer> {
    const snapshot = JSON.parse(JSON.stringify(doc)) as TemplateDoc;
    if (snapshot.sizing === 'adaptive') {
      const r = await request<{ fits: boolean; template?: TemplateDoc; notices?: string[]; problem?: { message: string } }>('POST', '/templates/adapt', {
        template: { ...snapshot, id: snapshot.id || 'preview' },
        printer_id: id,
      });
      return r.fits
        ? { fits: true, warnings: [`在此打印机上按 ${r.template!.width} × ${r.template!.height} ${r.template!.units} 布局。`, ...(r.notices ?? [])] }
        : { fits: false, message: r.problem?.message };
    }
    const mm = (v: number) => toMM(v, snapshot.units);
    return request<FitAnswer>('POST', `/printers/${encodeURIComponent(id)}/fit`, {
      width_mm: mm(snapshot.width),
      height_mm: mm(snapshot.height),
      dpi: snapshot.dpi,
      ...(snapshot.feed ? { feed: snapshot.feed } : {}),
      inks: templateInks(snapshot),
      content: snapshot.elements.map(bounds).map((b) => ({ x: mm(b.x), y: mm(b.y), width: mm(b.width), height: mm(b.height) })),
    });
  }

  async function testPrint() {
    testing = true;
    testStatus = testError = '';
    testWarnings = [];
    try {
      const template = JSON.parse(JSON.stringify(doc)) as TemplateDoc;
      const res = await request<{ labels: number; warnings?: string[] }>('POST', `/printers/${encodeURIComponent(printerId)}/test-print`, {
        template,
        ...(assetId ? { asset_id: assetId } : {}),
      });
      testStatus = `已向 ${chosenPrinter?.name ?? '打印机'} 发送测试标签。`;
      testWarnings = res.warnings ?? [];
    } catch (err) {
      testError = messageOf(err);
    } finally {
      testing = false;
    }
  }

  const chosenPrinter = $derived(printers.find((p) => p.id === printerId));
  const chosenLaser = $derived(!!chosenPrinter && !!drivers.find((d) => d.driver === chosenPrinter.driver)?.one_shot);

  // The label is drawn in the inks the printer chosen prints in, and its
  // elements offered them; with none chosen, in the template's own.
  $effect(() => {
    editor.palette = chosenPrinter ? (chosenPrinter.loaded?.palette ?? 'bw') : null;
  });
  const canTest = $derived(session.can('labels.print'));

  /** The chosen printer's media and resolution. */
  const printerMedia = $derived.by(() => {
    const p = printers.find((p) => p.id === printerId);
    if (!p) return null;
    const d = drivers.find((d) => d.driver === p.driver);
    const media = p.loaded ?? d?.media.find((m) => m.id === p.media);
    return media ? { media, dpi: d?.model_dpi?.[p.model] } : null;
  });

  // The label size from the printer: the longer side across, so labels
  // read along the tape, or upright; continuous rolls keep the current
  // length. The elements scale with it, so they stay on the label.
  function sizeFromPrinter(upright = false) {
    if (!printerMedia) return;
    const { media, dpi } = printerMedia;
    const across = fromMM(media.width_mm, doc.units);
    const along = media.die_cut && media.length_mm ? fromMM(media.length_mm, doc.units) : Math.max(doc.width, doc.height, across);
    const [long, short] = [Math.max(across, along), Math.min(across, along)];
    editor.apply({ ...(upright ? resizeLabel(doc, short, long) : resizeLabel(doc, long, short)), ...(dpi ? { dpi } : {}) });
  }

  /** Where a laser puts the label on its workpiece: centered (the default, so absent) or in a corner. */
  function setAnchor(corner: Corner, inset: number) {
    const next = { ...$state.snapshot(editor.doc) } as TemplateDoc;
    if (corner === 'center') delete next.workpiece_anchor;
    else next.workpiece_anchor = { corner, ...(inset > 0 ? { inset_mm: inset } : {}) };
    editor.apply(next);
  }

  function setFeed(feed: Feed) {
    const next = { ...$state.snapshot(editor.doc), feed: feed === 'auto' ? undefined : feed } as TemplateDoc;
    if (!next.feed) delete next.feed;
    editor.apply(next);
  }

  // The fit check, re-run (debounced) as the template changes; an answer
  // for an earlier printer or template, arriving late, is dropped.
  let checking = 0;
  $effect(() => {
    const id = printerId;
    JSON.stringify(doc);
    const mine = ++checking;
    fit = null;
    fitError = '';
    if (!id) return;
    const timer = setTimeout(async () => {
      try {
        const answer = await check(id);
        if (mine === checking) fit = answer;
      } catch (err) {
        if (mine === checking) fitError = messageOf(err);
      }
    }, 300);
    return () => clearTimeout(timer);
  });

  // Where it prints, in the template's units, for the canvas to shade the rest.
  $effect(() => {
    const f = fit;
    const units = doc.units;
    if (!shade || !f?.fits || !f.printable) {
      onfit(null);
      return;
    }
    const u = (v: number) => fromMM(v, units);
    onfit({
      printable: { x: u(f.printable.x), y: u(f.printable.y), width: u(f.printable.width), height: u(f.printable.height) },
      edge: u(f.edge_mm ?? 0),
      outside: f.outside ?? [],
      nearEdge: f.near_edge ?? [],
    });
  });

  const named = (indices: number[] | undefined) =>
    (indices ?? []).filter((i) => doc.elements[i]).map((i) => describeElement(doc.elements[i]!, i)).join(', ');
  const inkLabels: Record<string, string> = {
    black: '黑色', white: '白色', red: '红色', yellow: '黄色', green: '绿色', blue: '蓝色', orange: '橙色',
  };
  const inkLabel = (ink: string) => inkLabels[ink] ?? inkName(ink);

  /** The inks a palette has, in words: "黑色和白色", "黑色、白色和红色". */
  const inksText = (palette: string | null) => {
    const names = paletteInks(palette).map(inkLabel);
    return names.length > 1 ? `${names.slice(0, -1).join('、')}和${names.at(-1)}` : (names[0] ?? '');
  };
  const fedText = (f: FitAnswer) => (f.feed && doc.sizing !== 'adaptive' ? (f.feed === 'across' ? ' 宽度横向穿过卷纸。' : ' 宽度沿卷纸方向。') : '');
</script>

{#if printers.length}
  <div class="space-y-2">
    <label class="flex items-center gap-1 text-xs" for="tpl-printer">
      <span class="text-zinc-600 dark:text-zinc-400">打印机</span>
      <select id="tpl-printer" class="input-sm" value={printerId} onchange={(e) => choose(e.currentTarget.value)}>
        <option value="">无</option>
        {#each printers as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
      </select>
    </label>
    {#if printerMedia}
      <p class="text-xs text-zinc-600 dark:text-zinc-400">已装纸：{printerMedia.media.name}{printerMedia.dpi ? `，${printerMedia.dpi} DPI` : ''}。</p>
      <p class="text-xs text-zinc-600 dark:text-zinc-400">使用{inksText(editor.palette)}打印。</p>
    {/if}
    <div class="flex flex-wrap gap-1">
      <button type="button" class="btn-sm" disabled={!printerMedia} onclick={() => sizeFromPrinter()}>使用此打印机的标签尺寸</button>
      <button type="button" class="btn-sm" disabled={!printerMedia} onclick={() => sizeFromPrinter(true)}>竖向使用此尺寸</button>
      {#if chosenLaser}
        {#if templateId && session.can('labels.print')}
          <a class="btn-sm" href="/lasers?template={encodeURIComponent(templateId)}&printer={encodeURIComponent(printerId)}{assetId ? `&asset=${encodeURIComponent(assetId)}` : ''}" title="按上次保存的模板进行雕刻">雕刻</a>
        {:else if !templateId}
          <span class="text-xs text-zinc-600 dark:text-zinc-400">保存模板后即可雕刻。</span>
        {/if}
      {:else if canTest}
        <button type="button" class="btn-sm" disabled={!printerId || testing || fit?.fits === false} onclick={testPrint} title="按此处当前内容打印一个标签，无论是否保存，{assetId ? '使用正在预览的资产' : '使用占位符数据'}">测试打印</button>
      {/if}
    </div>
    {#if chosenLaser}
      <div class="flex flex-wrap items-center gap-1 text-xs">
        <label class="flex items-center gap-1" for="tpl-anchor">
          <span class="text-zinc-600 dark:text-zinc-400">在工作件上的位置</span>
          <select id="tpl-anchor" class="input-sm" value={doc.workpiece_anchor?.corner ?? 'center'} onchange={(e) => setAnchor(e.currentTarget.value as Corner, doc.workpiece_anchor?.inset_mm ?? 0)}>
            <option value="center">居中</option>
            <option value="top_left">左上角</option>
            <option value="top_right">右上角</option>
            <option value="bottom_left">左下角</option>
            <option value="bottom_right">右下角</option>
          </select>
        </label>
        {#if doc.workpiece_anchor}
          <label class="flex items-center gap-1" for="tpl-anchor-inset">
            <span class="text-zinc-600 dark:text-zinc-400">内缩（mm）</span>
            <input
              id="tpl-anchor-inset"
              class="input-sm w-16"
              type="number"
              min="0"
              step="0.5"
              value={doc.workpiece_anchor.inset_mm ?? 0}
              onchange={(e) => setAnchor(doc.workpiece_anchor?.corner ?? 'center', Math.max(0, Number(e.currentTarget.value) || 0))}
            />
          </label>
        {/if}
      </div>
    {/if}
    <label class="flex items-center gap-1 text-xs" for="tpl-feed">
      <span class="text-zinc-600 dark:text-zinc-400">走纸方向</span>
      <select id="tpl-feed" class="input-sm" value={doc.feed ?? 'auto'} onchange={(e) => setFeed(e.currentTarget.value as Feed)}>
        <option value="auto">自动适应</option>
        <option value="across">宽度横向穿过卷纸</option>
        <option value="along">宽度沿卷纸方向</option>
      </select>
    </label>
    <label class="flex min-h-8 items-center gap-1 text-xs">
      <input
        type="checkbox"
        checked={shade}
        onchange={(e) => {
          shade = e.currentTarget.checked;
          try {
            localStorage.setItem('bam.editor-printer-limits', shade ? 'on' : 'off');
          } catch {
            // Storage unavailable: it lasts as long as the page.
          }
        }}
      /> 用阴影标出不可打印区域
    </label>
    <div aria-live="polite" class="space-y-1 text-xs">
      {#if fit?.fits && fit.warnings?.length && doc.sizing !== 'adaptive'}
        {@const n = fit.warnings.length}
        <p class="text-amber-900 dark:text-amber-200">适合 {chosenPrinter?.name}，有 {n} 条警告。{fedText(fit)}</p>
        <FitWarnings warnings={fit.warnings} />
        {#if named(fit.outside)}<p class="text-amber-900 dark:text-amber-200">位于阴影标出的不可打印区域内：{named(fit.outside)}。</p>{/if}
        {#if named(fit.near_edge)}<p class="text-amber-900 dark:text-amber-200">靠近边缘：{named(fit.near_edge)}。</p>{/if}
      {:else if fit?.fits}
        <p class="text-green-700 dark:text-green-400">适合 {chosenPrinter?.name}。{fedText(fit)}</p>
        <FitWarnings warnings={fit.warnings} label="在此打印机上的布局" />
      {:else if fit}
        <p class="error-text text-xs">{fit.message}</p>
      {:else if fitError}
        <p class="error-text text-xs">{fitError}</p>
      {/if}
      {#if testStatus}<p class="text-green-700 dark:text-green-400" role="status">{testStatus}</p>{/if}
      <FitWarnings warnings={testWarnings} label="已打印，但有警告" />
      <ErrorMessage error={testError} />
    </div>
  </div>
{:else}
  <p class="text-xs text-zinc-600 dark:text-zinc-400">未设置打印机，或你可能无权查看。请手动输入尺寸。</p>
{/if}
