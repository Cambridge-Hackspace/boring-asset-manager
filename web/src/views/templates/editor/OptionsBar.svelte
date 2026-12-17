<script lang="ts">
  import type { GeneratorInfo } from '../../../lib/models';
  import { boundsOf, normalAngle, withProp } from '../../../lib/template';
  import { useEditor } from './editor.svelte';
  import Icon from './Icon.svelte';
  import NumberField from './NumberField.svelte';
  import TextBar from './TextBar.svelte';
  import { anchorAt, anchors, setAtAnchor, type Anchor } from './transform';

  // The tool's options, across the top as in Krita: for the select tool,
  // the selection's place and size in numbers, given at the anchor chosen
  // on the 3 × 3 grid (which Ctrl+click on a handle also sets), with its
  // aspect locked or not; for the others, what they will add.
  let { generators, placeholderList }: { generators: GeneratorInfo[]; placeholderList: string[] } = $props();

  const editor = useEditor();
  const doc = $derived(editor.doc);
  const index = $derived(editor.selected.length === 1 ? editor.selected[0]! : -1);
  const e = $derived(index >= 0 ? doc.elements[index] : undefined);
  const box = $derived(editor.selected.length > 1 ? boundsOf(editor.selected.map((i) => doc.elements[i]!).filter(Boolean)) : null);
  const id = (name: string) => `el-${index}-${name}`;
  const at = $derived(e ? anchorAt(e, editor.anchor) : null);
  const round = (v: number) => Math.round(v * 1e4) / 1e4;

  function set(change: { x?: number; y?: number; width?: number; height?: number }) {
    if (e) editor.update(index, setAtAnchor(doc, e, editor.anchor, change, editor.aspectLocked));
  }
  function setRotation(degrees: number) {
    if (e && Number.isFinite(degrees)) editor.update(index, withProp(e, 'rotation', normalAngle(degrees) || undefined));
  }
  const flippable = $derived(e?.type === 'static_image' || e?.type === 'icon' || (e?.type === 'shape' && e.shape !== 'rectangle' && e.shape !== 'ellipse'));
  const anchorNames: Record<Anchor, string> = {
    nw: '左上', n: '上', ne: '右上', w: '左', c: '中心', e: '右', sw: '左下', s: '下', se: '右下',
  };
  // The Snap menu, as Krita's "Snap to" popup.
  let snapOpen = $state(false);
  const snapItems = [
    ['grid', '网格'],
    ['guides', '参考线'],
    ['elements', '其他元素：边缘和中心'],
    ['label', '标签：边缘和中心'],
  ] as const;

  const names: Record<string, string> = {
    text: '文本', code: '码', image: '图片', rectangle: '矩形', ellipse: '椭圆', line: '直线', polygon: '多边形', pen: '钢笔', measure: '测量',
  };
</script>

<svelte:window onpointerdown={(e) => snapOpen && !(e.target as Element).closest('[data-snap-menu]') && (snapOpen = false)} />

<div class="flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 border-b border-zinc-200 bg-zinc-50 px-2 py-1 text-xs dark:border-zinc-800 dark:bg-zinc-900" role="group" aria-label="工具选项">
  {#if editor.editingText !== null}
    <TextBar index={editor.editingText} {placeholderList} />
  {:else if editor.tool === 'select'}
    {#if e && at}
      <div class="grid grid-cols-3 gap-px" role="radiogroup" aria-label="数值基准点">
        {#each anchors as a (a)}
          <button
            type="button"
            role="radio"
            aria-checked={editor.anchor === a}
            aria-label={anchorNames[a]}
            title="数值以{anchorNames[a]}为基准"
            class="h-2 w-2 rounded-[1px] border border-zinc-400 aria-checked:border-blue-600 aria-checked:bg-blue-600 dark:border-zinc-500"
            onclick={() => (editor.anchor = a)}
          ></button>
        {/each}
      </div>
      <fieldset class="flex items-center gap-2">
        <legend class="sr-only">位置和尺寸（{doc.units}）{#if e.rotation}，旋转前{/if}</legend>
        <div class="w-24"><NumberField id={id('x')} label="X" value={round(at[0])} length={doc.units} onchange={(n) => set({ x: n })} /></div>
        <div class="w-24"><NumberField id={id('y')} label="Y" value={round(at[1])} length={doc.units} onchange={(n) => set({ y: n })} /></div>
        <div class="w-24"><NumberField id={id('width')} label="W" title="宽度" value={e.width} min={0} length={doc.units} onchange={(n) => set({ width: n })} /></div>
        <button
          type="button"
          class="icon-btn h-6 w-6"
          aria-pressed={editor.aspectLocked}
          aria-label="保持比例"
          title="宽度和高度按比例同步更改"
          onclick={() => (editor.aspectLocked = !editor.aspectLocked)}><Icon name={editor.aspectLocked ? 'lock' : 'unlock'} size={14} /></button
        >
        <div class="w-24"><NumberField id={id('height')} label="H" title="高度" value={e.height} min={0} length={doc.units} onchange={(n) => set({ height: n })} /></div>
        <span class="text-zinc-600 dark:text-zinc-400">{doc.units}</span>
      </fieldset>
      <div class="flex items-center gap-0.5">
        <div class="w-24"><NumberField id={id('rotation')} label="∠" title="旋转角度（顺时针，单位：度）" value={e.rotation ?? 0} step={15} unit="°" onchange={setRotation} /></div>
        <button type="button" class="icon-btn" aria-label="向左旋转 90°" title="向左旋转 90°" onclick={() => setRotation((e.rotation ?? 0) - 90)}><Icon name="turnLeft" size={16} /></button>
        <button type="button" class="icon-btn" aria-label="向右旋转 90°" title="向右旋转 90°" onclick={() => setRotation((e.rotation ?? 0) + 90)}><Icon name="turnRight" size={16} /></button>
        {#if flippable}
          <button type="button" class="icon-btn" aria-label="水平翻转" title="水平翻转" onclick={() => editor.flip(true)}><Icon name="flipAcross" size={16} /></button>
          <button type="button" class="icon-btn" aria-label="垂直翻转" title="垂直翻转" onclick={() => editor.flip(false)}><Icon name="flipDown" size={16} /></button>
        {/if}
      </div>
    {:else if box}
      <span>已选择 {editor.selected.length} 个，{box.width.toFixed(2)} × {box.height.toFixed(2)} {doc.units}</span>
    {:else}
      <span class="text-zinc-600 dark:text-zinc-400">选择和移动</span>
    {/if}
    <div class="relative ml-auto" data-snap-menu>
      <button
        type="button"
        class="btn-sm"
        aria-haspopup="menu"
        aria-expanded={snapOpen}
        title="拖动时的吸附目标；按住 Shift 可暂时关闭吸附"
        onclick={() => (snapOpen = !snapOpen)}>吸附到 ▾</button
      >
      {#if snapOpen}
        <div
          role="menu"
          aria-label="吸附到"
          tabindex="-1"
          class="absolute top-full right-0 z-40 mt-1 min-w-56 rounded-md border border-zinc-300 bg-white py-1 shadow-lg dark:border-zinc-700 dark:bg-zinc-900"
          onkeydown={(e) => e.key === 'Escape' && (snapOpen = false)}
        >
          {#each snapItems as [key, label] (key)}
            <button
              type="button"
              role="menuitemcheckbox"
              aria-checked={editor.snapTo[key]}
              class="flex w-full items-center gap-2 px-3 py-1 text-left hover:bg-zinc-100 dark:hover:bg-zinc-800"
              onclick={() => editor.setSnap(key, !editor.snapTo[key])}
            >
              <span class="w-3" aria-hidden="true">{editor.snapTo[key] ? '✓' : ''}</span>{label}
            </button>
          {/each}
          <div role="separator" class="my-1 border-t border-zinc-200 dark:border-zinc-700"></div>
          <button
            type="button"
            role="menuitemcheckbox"
            aria-checked={editor.snapAngles}
            class="flex w-full items-center gap-2 px-3 py-1 text-left hover:bg-zinc-100 dark:hover:bg-zinc-800"
            onclick={() => editor.setSnapAngles(!editor.snapAngles)}
          >
            <span class="w-3" aria-hidden="true">{editor.snapAngles ? '✓' : ''}</span>旋转，吸附到 45°
          </button>
        </div>
      {/if}
    </div>
  {:else}
    <span class="font-medium">{names[editor.tool]}</span>
    {#if editor.tool === 'code'}
      <label class="flex items-center gap-1" for="tool-code-type">
        <span class="text-zinc-600 dark:text-zinc-400">类型</span>
        <select id="tool-code-type" class="input-sm w-auto" bind:value={editor.codeType}>
          {#each generators as g (g.type)}<option value={g.type}>{g.name}</option>{/each}
        </select>
      </label>
    {/if}
  {/if}
</div>
