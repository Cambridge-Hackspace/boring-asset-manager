<script lang="ts">
  import type { Alignment, Restack } from '../../../lib/template';
  import { useEditor } from './editor.svelte';
  import Icon, { type IconName } from './Icon.svelte';

  // Stacking, lining up and spreading out what is selected, as Krita's
  // arrange docker: one element lines up with the label.
  const editor = useEditor();
  const none = $derived(!editor.selected.length);
  const n = $derived(editor.selected.length);
  // Aligning to the label, rather than to each other.
  let toLabel = $state(false);

  const stacking: [Restack, IconName, string][] = [
    ['front', 'front', '置于顶层'],
    ['forward', 'forward', '上移一层'],
    ['backward', 'backward', '下移一层'],
    ['back', 'back', '置于底层'],
  ];
  const alignments: [Alignment, string][] = [
    ['left', '左边缘'],
    ['center', '水平居中'],
    ['right', '右边缘'],
    ['top', '上边缘'],
    ['middle', '垂直居中'],
    ['bottom', '下边缘'],
  ];
</script>

<div class="space-y-2">
  <div class="flex gap-0.5" role="group" aria-label="堆叠顺序">
    {#each stacking as [how, icon, label] (how)}
      <button type="button" class="icon-btn" aria-label={label} title={label} disabled={none} onclick={() => editor.restack(how)}><Icon name={icon} size={16} /></button>
    {/each}
  </div>
  <div class="space-y-1" role="group" aria-label="对齐">
    <div class="grid grid-cols-3 gap-1">
      {#each alignments as [how, label] (how)}
        <button type="button" class="btn-sm" disabled={none} onclick={() => editor.arrange({ align: how }, toLabel)}>{label}</button>
      {/each}
    </div>
    <label class="flex items-center gap-1 text-xs"><input type="checkbox" bind:checked={toLabel} /> 以标签为基准，而非彼此对齐</label>
  </div>
  <div class="grid grid-cols-2 gap-1" role="group" aria-label="均匀分布">
    <button type="button" class="btn-sm" disabled={n < 3} title="横向等间距分布" onclick={() => editor.arrange({ distribute: 'across' }, false)}>横向等间距</button>
    <button type="button" class="btn-sm" disabled={n < 3} title="纵向等间距分布" onclick={() => editor.arrange({ distribute: 'down' }, false)}>纵向等间距</button>
    <button type="button" class="btn-sm" disabled={n < 3} title="横向均匀分布中心" onclick={() => editor.arrange({ distribute: 'across', spacing: 'centers' }, false)}>横向按中心均匀分布</button>
    <button type="button" class="btn-sm" disabled={n < 3} title="纵向均匀分布中心" onclick={() => editor.arrange({ distribute: 'down', spacing: 'centers' }, false)}>纵向按中心均匀分布</button>
  </div>
</div>
