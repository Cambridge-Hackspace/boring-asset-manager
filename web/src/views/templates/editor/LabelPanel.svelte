<script lang="ts">
  import AppliedLabel from '../../../components/AppliedLabel.svelte';
  import type { Frame } from '../../../lib/live/client';
  import {
    convertUnits,
    makeAdaptive,
    makeFixed,
    orientation,
    printWarnings,
    turnTemplate,
    type Adapt,
    type Mirror,
    type TemplateDoc,
    type Units,
  } from '../../../lib/template';
  import AngleDial from './AngleDial.svelte';
  import { useEditor } from './editor.svelte';
  import Icon from './Icon.svelte';
  import NumberField from './NumberField.svelte';

  // The template's own settings: its name, units, size and resolution, which
  // way up it is, whether it is laid out again for other sizes, and how it
  // prints: mirrored, for a clear label read through glass, and turned, for
  // one put on turned. Those it shows as printed, or as applied.
  let { problems, frame, previewURL }: { problems: Record<string, string>; frame: Frame | null; previewURL: string } = $props();

  const editor = useEditor();
  const doc = $derived(editor.doc);

  function change(next: TemplateDoc) {
    editor.apply(next);
  }
  function update(patch: Partial<TemplateDoc>) {
    change({ ...$state.snapshot(editor.doc), ...patch } as TemplateDoc);
  }
  function setSize(key: 'width' | 'height' | 'dpi', n: number) {
    if (n > 0) update({ [key]: key === 'dpi' ? Math.round(n) : n });
  }
  function setRange(key: 'min_width' | 'max_width' | 'min_height' | 'max_height', n: number) {
    if (doc.adapt && n > 0) update({ adapt: { ...doc.adapt, [key]: n } });
  }
  function setOrientation(to: 'portrait' | 'landscape') {
    if (orientation(doc) !== to) change(turnTemplate(doc, to === 'portrait'));
  }
  const field = 'mb-0.5 block text-xs text-zinc-600 dark:text-zinc-400';

  function setPrintMirror(m: Mirror | '') {
    const next = { ...$state.snapshot(editor.doc), print_mirror: m || undefined } as TemplateDoc;
    if (!next.print_mirror) delete next.print_mirror;
    change(next);
  }
  /** Sets the turn as it prints, without a step in the history: a drag of the dial begins one. */
  function turnTo(degrees: number) {
    if (degrees) editor.doc.print_rotation = degrees;
    else delete editor.doc.print_rotation;
  }
  function setPrintRotation(degrees: number) {
    const d = ((degrees % 360) + 360) % 360;
    const next = { ...$state.snapshot(editor.doc), print_rotation: Math.round(d * 100) / 100 || undefined } as TemplateDoc;
    if (!next.print_rotation) delete next.print_rotation;
    change(next);
  }
  const prints = $derived(Boolean(doc.print_mirror || doc.print_rotation));
  const warnings = $derived(printWarnings(doc));
  let applied = $state(false);
  let thumb = $state<HTMLCanvasElement | null>(null);
  $effect(() => {
    const f = frame;
    if (!f || !thumb) return;
    thumb.getContext('2d')?.putImageData(new ImageData(new Uint8ClampedArray(f.pixels), f.width, f.height), 0, 0);
  });
</script>

<div class="space-y-3">
  <div>
    <label class={field} for="tpl-name">名称</label>
    <!-- The name is not an undo step: typing it is not editing the label. -->
    <input id="tpl-name" class="input-sm" required value={doc.name} oninput={(e) => (editor.doc.name = e.currentTarget.value)} aria-invalid={Boolean(problems.name)} />
    {#if problems.name}<p class="error-text text-xs">{problems.name}</p>{/if}
  </div>

  <div class="grid grid-cols-2 gap-x-2 gap-y-1">
    <NumberField id="tpl-width" label="宽度" value={doc.width} min={0} unit={doc.units} onchange={(n) => setSize('width', n)} />
    <NumberField id="tpl-height" label="高度" value={doc.height} min={0} unit={doc.units} onchange={(n) => setSize('height', n)} />
    <NumberField id="tpl-dpi" label="DPI" title="每英寸点数：打印机的分辨率" value={doc.dpi} min={72} max={600} step={1} onchange={(n) => setSize('dpi', n)} />
    <label class="flex items-center gap-1 text-xs" for="tpl-units">
      <span class="text-zinc-600 dark:text-zinc-400">单位</span>
      <select id="tpl-units" class="input-sm" value={doc.units} onchange={(e) => change(convertUnits(doc, e.currentTarget.value as Units))}>
        <option value="mm">毫米</option>
        <option value="in">英寸</option>
      </select>
    </label>
  </div>
  {#each ['width', 'height', 'dpi', 'units'] as key (key)}
    {#if problems[key]}<p class="error-text text-xs">{problems[key]}</p>{/if}
  {/each}

  <div class="flex items-center gap-1">
    <div class="flex rounded border border-zinc-300 dark:border-zinc-700" role="radiogroup" aria-label="方向">
      {#each [['landscape', '横向'], ['portrait', '纵向']] as const as [value, label] (value)}
        <button
          type="button"
          role="radio"
          aria-checked={orientation(doc) === value}
          class="min-h-8 px-2 py-0.5 text-xs aria-checked:bg-zinc-800 aria-checked:text-white dark:aria-checked:bg-zinc-200 dark:aria-checked:text-zinc-900"
          onclick={() => setOrientation(value)}>{label}</button
        >
      {/each}
    </div>
    <button type="button" class="icon-btn" aria-label="向左旋转标签" title="向左旋转标签及其中的所有内容" onclick={() => change(turnTemplate(doc, false))}><Icon name="turnLeft" size={16} /></button>
    <button type="button" class="icon-btn" aria-label="向右旋转标签" title="向右旋转标签及其中的所有内容" onclick={() => change(turnTemplate(doc, true))}><Icon name="turnRight" size={16} /></button>
  </div>

  <fieldset class="space-y-1">
    <legend class={field}>打印效果</legend>
    <label class="flex items-center gap-1 text-xs" for="tpl-print-mirror">
      <span class="shrink-0 text-zinc-600 dark:text-zinc-400">镜像</span>
      <select id="tpl-print-mirror" class="input-sm" value={doc.print_mirror ?? ''} onchange={(e) => setPrintMirror(e.currentTarget.value as Mirror | '')}>
        <option value="">正常方向</option>
        <option value="across">左右镜像，便于透过玻璃阅读</option>
        <option value="down">上下镜像</option>
        <option value="both">双向镜像</option>
      </select>
    </label>
    <div class="flex items-end gap-2">
      <AngleDial
        label="打印时旋转"
        value={doc.print_rotation ?? 0}
        snapAngles={editor.snapAngles}
        onbegin={() => editor.begin('旋转标签的打印角度')}
        oninput={turnTo}
        onchange={setPrintRotation}
      />
      <div class="w-28"><NumberField id="tpl-print-rotation" label="旋转角度" title="打印时标签上所有内容顺时针旋转的角度，适用于不同朝向的标签" value={doc.print_rotation ?? 0} min={-360} max={360} unit="°" onchange={setPrintRotation} /></div>
    </div>
    {#if problems.print_mirror}<p class="error-text text-xs">{problems.print_mirror}</p>{/if}
    {#if problems.print_rotation}<p class="error-text text-xs">{problems.print_rotation}</p>{/if}
    {#if prints}
      <div class="flex rounded border border-zinc-300 dark:border-zinc-700" role="radiogroup" aria-label="显示标签">
        {#each [[false, '打印效果'], [true, '应用效果']] as const as [value, text] (text)}
          <button
            type="button"
            role="radio"
            aria-checked={applied === value}
            class="flex-1 px-2 py-0.5 text-xs aria-checked:bg-zinc-800 aria-checked:text-white dark:aria-checked:bg-zinc-200 dark:aria-checked:text-zinc-900"
            onclick={() => (applied = value)}>{text}</button
          >
        {/each}
      </div>
      <div class="flex justify-center p-2">
        <AppliedLabel width={doc.width} height={doc.height} mirror={doc.print_mirror} rotation={doc.print_rotation} {applied} content="design" maxHeight={10}>
          {#if frame}
            <div class="h-full w-full" role="img" aria-label="标签（{applied ? '应用效果' : '打印效果'}）">
              <canvas bind:this={thumb} class="block h-full w-full" width={frame.width} height={frame.height}></canvas>
            </div>
          {:else if previewURL}
            <img src={previewURL} alt="标签（{applied ? '应用效果' : '打印效果'}）" class="block h-full w-full" draggable="false" />
          {/if}
        </AppliedLabel>
      </div>
    {/if}
    {#if warnings.length}
      <ul class="space-y-1" aria-label="打印警告">
        {#each warnings as w (w.message)}<li class="text-xs text-amber-900 dark:text-amber-200">{w.message}</li>{/each}
      </ul>
    {/if}
  </fieldset>

  <fieldset class="space-y-1">
    <legend class={field}>尺寸设置</legend>
    <label class="flex items-center gap-1 text-xs">
      <input type="radio" name="tpl-sizing" checked={doc.sizing !== 'adaptive'} onchange={() => change(makeFixed(doc))} />
      单一标签尺寸
    </label>
    <label class="flex items-center gap-1 text-xs">
      <input type="radio" name="tpl-sizing" checked={doc.sizing === 'adaptive'} onchange={() => change(makeAdaptive(doc))} />
      适应多种尺寸，按每种尺寸重新布局
    </label>
    {#if doc.sizing === 'adaptive' && doc.adapt}
      <div class="grid grid-cols-2 gap-x-2 gap-y-1 pt-1">
        {#each [['min_width', '最窄'], ['max_width', '最宽'], ['min_height', '最短'], ['max_height', '最高']] as const as [key, label] (key)}
          <NumberField id="tpl-{key}" {label} value={doc.adapt[key]} min={0} unit={doc.units} onchange={(n) => setRange(key, n)} />
        {/each}
      </div>
      <label class="flex items-center gap-1 text-xs">
        <input type="checkbox" checked={doc.turnable ?? false} onchange={(e) => update({ turnable: e.currentTarget.checked || undefined })} />
        也支持旋转 90° 的标签
      </label>
      <label class="flex items-center gap-1 text-xs" for="tpl-length">
        <span class="shrink-0 text-zinc-600 dark:text-zinc-400">卷纸上的长度</span>
        <select id="tpl-length" class="input-sm" value={doc.adapt.continuous_length} onchange={(e) => update({ adapt: { ...doc.adapt!, continuous_length: e.currentTarget.value as Adapt['continuous_length'] } })}>
          <option value="proportional">长度与宽度成比例</option>
          <option value="fixed">按设计长度</option>
        </select>
      </label>
      {#each Object.entries(problems).filter(([k]) => k.startsWith('adapt') || k === 'sizing') as [k, message] (k)}
        <p class="error-text text-xs">{message}</p>
      {/each}
    {/if}
  </fieldset>
</div>
