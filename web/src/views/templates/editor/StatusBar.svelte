<script lang="ts">
  import type { LiveState } from '../../../lib/live/client';
  import { calibrate, forget } from '../../../lib/screen';
  import { useEditor } from './editor.svelte';
  import { parseZoom } from './view';

  // Along the bottom, as in Krita: where the pointer is on the label, what
  // can be done now (the modifiers, mostly), how the label is drawn, and the
  // zoom: a percentage to type, a slider, and print size, the label at its
  // real size on this screen.
  let { liveState }: { liveState: LiveState } = $props();
  const editor = useEditor();
  const fmt = (v: number) => (editor.doc.units === 'in' ? v.toFixed(3) : v.toFixed(1));

  const percent = $derived(editor.zoom >= 10 ? Math.round(editor.zoom) : Math.round(editor.zoom * 10) / 10);
  let typed = $state<string | null>(null);

  function enterZoom() {
    const p = typed === null ? null : parseZoom(typed);
    typed = null;
    if (p !== null && p > 0) editor.setZoom(p);
  }

  // The slider runs on a logarithmic scale, 5% to 6400%.
  const slider = $derived(Math.log(editor.zoom));

  // Calibrating print size on this screen: a bar of known CSS pixels, measured.
  let dialog = $state<HTMLDialogElement | null>(null);
  const BAR = 300;
  let measured = $state('');
  function saveCalibration(event: SubmitEvent) {
    event.preventDefault();
    const mm = Number(measured);
    if (!(mm > 0)) return;
    calibrate(editor.screen, BAR, mm);
    editor.calibration++;
    dialog?.close();
  }
</script>

<div class="flex min-h-7 flex-wrap items-center gap-x-4 gap-y-1 border-t border-zinc-200 bg-zinc-100 px-3 py-0.5 text-xs text-zinc-700 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-300">
  <span class="w-32 shrink-0 tabular-nums">
    {#if editor.pointer}{fmt(editor.pointer.x)}, {fmt(editor.pointer.y)} {editor.doc.units}{/if}
  </span>
  <span class="min-w-0 flex-1 truncate" title={editor.hint}>{editor.hint}</span>
  <span role="status" class="flex shrink-0 items-center gap-1.5">
    {#if liveState === 'loading'}
      <span aria-hidden="true" class="h-3 w-3 animate-spin rounded-full border-2 border-zinc-400 border-t-transparent"></span>
      正在加载实时预览
    {:else if liveState === 'failed'}
      <span title="此浏览器无法运行实时预览：服务器会在每次更改后稍后绘制标签">实时预览不可用</span>
    {/if}
  </span>
  <div class="flex shrink-0 items-center gap-1.5" role="group" aria-label="缩放">
    <button
      type="button"
      class="btn-sm"
      aria-pressed={editor.printSize}
      title={editor.printSize ? '打印尺寸：100% 表示标签在此屏幕上按实际大小显示' : '像素尺寸：100% 时一个打印点对应一个屏幕像素。切换到打印尺寸可按实际大小显示。'}
      onclick={() => editor.setPrintSize(!editor.printSize)}>打印尺寸</button
    >
    {#if editor.printSize}
      <button type="button" class="underline" onclick={() => dialog?.showModal()}>{editor.calibrated ? '已校准' : '近似值：校准'}</button>
    {/if}
    <label class="sr-only" for="zoom-slider">缩放滑块</label>
    <input
      id="zoom-slider"
      type="range"
      class="h-8 w-24"
      min={Math.log(5)}
      max={Math.log(6400)}
      step="0.01"
      value={slider}
      oninput={(e) => editor.setZoom(Math.exp(Number(e.currentTarget.value)))}
    />
    <label class="sr-only" for="zoom-level">缩放级别</label>
    <input
      id="zoom-level"
      class="input-sm w-16 text-right"
      value={typed ?? `${percent}%`}
      oninput={(e) => (typed = e.currentTarget.value)}
      onkeydown={(e) => {
        if (e.key === 'Enter') enterZoom();
        if (e.key === 'Escape') typed = null;
      }}
      onblur={enterZoom}
    />
  </div>
</div>

<dialog bind:this={dialog} class="m-auto rounded-lg border border-zinc-300 bg-white p-4 text-sm text-zinc-900 backdrop:bg-black/40 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-100" aria-labelledby="calibrate-heading">
  <form class="space-y-3" onsubmit={saveCalibration}>
    <h2 id="calibrate-heading" class="font-semibold">校准此屏幕上的打印尺寸</h2>
    <p class="max-w-sm text-xs text-zinc-600 dark:text-zinc-400">
      浏览器不会告知屏幕的实际大小，因此请用尺子贴近屏幕测量此条。每个屏幕只需校准一次，并会在此浏览器中记住。
    </p>
    <div class="h-4 bg-zinc-900 dark:bg-zinc-100" style="width:{BAR}px"></div>
    <label class="flex items-center gap-2 text-xs" for="calibrate-mm">
      此条的实际长度为
      <input id="calibrate-mm" class="input-sm w-20" type="number" min="1" step="0.5" bind:value={measured} required />
      mm
    </label>
    <div class="flex gap-2">
      <button type="submit" class="btn-sm">保存</button>
      {#if editor.calibrated}
        <button
          type="button"
          class="btn-sm"
          onclick={() => {
            forget(editor.screen);
            editor.calibration++;
            dialog?.close();
          }}>忘记校准</button
        >
      {/if}
      <button type="button" class="btn-sm" onclick={() => dialog?.close()}>取消</button>
    </div>
  </form>
</dialog>
