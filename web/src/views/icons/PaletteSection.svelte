<!--
  The palette (docs/icons.md): the tokens icons may paint with, each with a
  light and a dark color. Taking away a token an icon uses is refused,
  and the refusal says which.
-->
<script lang="ts">
  import { ApiError, request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Category, CategoryIcon, IconDiag } from '../../lib/models';
  import type { IconColor } from '../../lib/isolex/palette';
  import IconDiagList from '../../components/IconDiagList.svelte';

  interface Props {
    palette: IconColor[];
    canManage: boolean;
    categories: Category[];
    icons: CategoryIcon[];
    onsaved: () => void;
  }
  let { palette, canManage, categories, icons, onsaved }: Props = $props();

  let rows = $state<IconColor[]>([]);
  let error = $state('');
  let refusal = $state<IconDiag[]>([]);
  let status = $state('');
  let saving = $state(false);

  $effect(() => {
    rows = palette.map((c) => ({ ...c }));
  });

  const changed = $derived(JSON.stringify(rows) !== JSON.stringify(palette));
  const colorPattern = '#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})';
  const hex = /^#(?:[0-9a-f]{3}|[0-9a-f]{6}|[0-9a-f]{8})$/iu;
  // A color input takes #rrggbb only.
  const six = (c: string) => (/^#[0-9a-f]{6}$/iu.test(c) ? c : /^#[0-9a-f]{3}$/iu.test(c) ? '#' + [...c.slice(1)].map((x) => x + x).join('') : c.slice(0, 7));

  function move(i: number, by: number) {
    const j = i + by;
    if (j < 0 || j >= rows.length) return;
    [rows[i], rows[j]] = [rows[j]!, rows[i]!];
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    refusal = [];
    saving = true;
    try {
      await request('PUT', '/icons/palette', { palette: rows });
      status = '调色板已保存。';
      onsaved();
    } catch (err) {
      error = messageOf(err);
      const details = err instanceof ApiError ? (err.body as { details?: unknown })?.details : undefined;
      if (Array.isArray(details) && details.every((d) => typeof d === 'object' && d && 'file' in d)) refusal = details as IconDiag[];
    } finally {
      saving = false;
    }
  }
</script>

<section class="card max-w-3xl" aria-labelledby="palette-heading">
  <h2 id="palette-heading" class="text-lg font-semibold">调色板</h2>
  <p class="mb-3 text-sm text-zinc-600 dark:text-zinc-400">
    图标按名称使用的颜色，分浅色和深色模式。图标只引用颜色名称，从不自行绘制颜色；<span class="font-mono">category</span> 使用每个分类自己的颜色。
  </p>
  <form onsubmit={save}>
    <!-- Scrolls sideways within itself on a phone, not the page; relative,
         so the hidden column heading is inside what scrolls. -->
    <div class="relative overflow-x-auto">
    <table class="w-full min-w-[44rem] text-sm">
      <thead>
        <tr class="text-left">
          <th scope="col" class="pb-1 font-medium">色标</th>
          <th scope="col" class="pb-1 font-medium">浅色</th>
          <th scope="col" class="pb-1 font-medium">深色</th>
          {#if canManage}<th scope="col" class="pb-1"><span class="sr-only">排序和移除</span></th>{/if}
        </tr>
      </thead>
      <tbody>
        {#each rows as row, i (i)}
          <tr>
            <td class="py-1 pr-2">
              {#if canManage}
                <input class="input font-mono" aria-label="色标 {i + 1}" bind:value={row.token} required pattern="[a-z][a-z0-9\-]*" maxlength="64" />
              {:else}<span class="font-mono">{row.token}</span>{/if}
            </td>
            {#each ['light', 'dark'] as const as mode (mode)}
              <td class="py-1 pr-2">
                <div class="flex items-center gap-1">
                  <span class="inline-block h-6 w-6 shrink-0 rounded border border-zinc-300 dark:border-zinc-600" style="background-color: {hex.test(row[mode]) ? row[mode] : 'transparent'}" aria-hidden="true"></span>
                  {#if canManage}
                    <input type="color" class="h-11 w-11 shrink-0 cursor-pointer rounded border-2 border-zinc-900 bg-transparent dark:border-zinc-400" aria-label="{row.token || '色标 ' + (i + 1)}，{mode === 'light' ? '浅色' : '深色'}，已选择" value={six(row[mode])} oninput={(e) => (row[mode] = (e.currentTarget as HTMLInputElement).value)} />
                    <input class="input w-28 font-mono" aria-label="{row.token || '色标 ' + (i + 1)}，{mode === 'light' ? '浅色' : '深色'}" bind:value={row[mode]} required pattern={colorPattern} />
                  {:else}<span class="font-mono">{row[mode]}</span>{/if}
                </div>
              </td>
            {/each}
            {#if canManage}
              <td class="py-1 whitespace-nowrap">
                <button type="button" class="btn-secondary px-0" aria-label="上移 {row.token}" disabled={i === 0} onclick={() => move(i, -1)}>↑</button>
                <button type="button" class="btn-secondary px-0" aria-label="下移 {row.token}" disabled={i === rows.length - 1} onclick={() => move(i, 1)}>↓</button>
                <button type="button" class="btn-secondary px-0" aria-label="移除 {row.token}" onclick={() => rows.splice(i, 1)}>✕</button>
              </td>
            {/if}
          </tr>
        {/each}
      </tbody>
    </table>
    </div>
    {#if error}
      <div role="alert" class="mt-2 text-sm text-red-700 dark:text-red-400">
        <p>{error}</p>
        {#if refusal.length}<IconDiagList diags={refusal} {categories} {icons} />{/if}
      </div>
    {/if}
    {#if status}<p role="status" class="mt-2 text-sm text-green-700 dark:text-green-400">{status}</p>{/if}
    {#if canManage}
      <div class="mt-3 flex flex-wrap gap-2">
        <button type="button" class="btn-secondary" onclick={() => rows.push({ token: '', light: '#000000', dark: '#ffffff' })}>添加色标</button>
        <button class="btn-primary" disabled={saving || !changed}>{saving ? '正在保存…' : '保存调色板'}</button>
        {#if changed}<button type="button" class="btn-secondary" onclick={() => (rows = palette.map((c) => ({ ...c })))}>撤销更改</button>{/if}
      </div>
    {/if}
  </form>
</section>
