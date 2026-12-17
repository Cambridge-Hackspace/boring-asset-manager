<!--
  A category's icon (docs/icons.md): what it shows, its own or inherited;
  and, for those who manage categories, its isolex source to write, checked
  as it is typed, previewed in light and dark beside its subcategories,
  published or kept as a draft with its problems, with its history. A tab
  for each rendition: its icon on screen, and on labels, previewed as it
  prints.
-->
<script lang="ts">
  import { iconset } from '../../lib/iconset.svelte';
  import { onMount } from 'svelte';
  import { ApiError, request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Category, CategoryIcon, IconCheck, IconDiag, IconLibraryFile, IconRevision, IconSave, Rendition } from '../../lib/models';
  import { session } from '../../lib/session.svelte';
  import { outline, type Problem } from '../../lib/isolex/syntax';
  import type { Vocabulary } from '../../lib/isolex/complete';
  import { iconNamed, type IrDocument } from '../../lib/isolex/ir';
  import type { IconColor } from '../../lib/isolex/palette';
  import { boxSource, copiedSource, extendingSource, iconFile, iconGroup, shownIcon, splitDiags, suggestIconName, validIconName } from '../../lib/icons';
  import IconSourceEditor from '../../components/IconSourceEditor.svelte';
  import IsoIcon from '../../components/IsoIcon.svelte';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import IconParams from './IconParams.svelte';
  import IconPaletteStyle from '../../components/IconPaletteStyle.svelte';
  import LabelIconPreview from './LabelIconPreview.svelte';

  interface Props {
    category: Category;
    categories: Category[];
    /** Whether the source in the editor differs from what is saved. */
    unsaved?: boolean;
  }

  let { category, categories, unsaved = $bindable(false) }: Props = $props();

  const id = $derived(category.id);
  let loading = $state(true);
  let error = $state('');
  let message = $state('');
  let available = $state(false);
  let build = $state<IrDocument | null>(null);
  let palette = $state<IconColor[]>([]);
  let icons = $state<CategoryIcon[]>([]);
  let library = $state<IconLibraryFile[]>([]);

  let editing = $state(false);
  let text = $state('');
  let name = $state('');
  let problems = $state<Problem[]>([]);
  let elsewhere = $state<(IconDiag & { severity: 'error' | 'warning' })[]>([]);
  let preview = $state<IrDocument | null>(null);
  let checking = $state(false);
  let saving = $state(false);
  let copyFrom = $state('');
  let renameTo = $state('');
  let revisions = $state<IconRevision[] | null>(null);
  let refusal = $state<IconDiag[]>([]);

  /** Which of its icons the section shows: on screen, or on labels. */
  let rendition = $state<Rendition>('screen');
  const renditions: { value: Rendition; label: string }[] = [
    { value: 'screen', label: '屏幕上' },
    { value: 'label', label: '标签上' },
  ];
  /** A category icon route, for the rendition shown. */
  const route = (rest = '') => `/categories/${encodeURIComponent(id)}/icon${rest}${rendition === 'screen' ? '' : `?rendition=${rendition}`}`;
  const renditionOf = (i: CategoryIcon) => i.rendition ?? 'screen';

  const own = $derived(icons.find((i) => i.category_id === id && renditionOf(i) === rendition) ?? null);
  const screenOwn = $derived(icons.find((i) => i.category_id === id && renditionOf(i) === 'screen') ?? null);
  const savedText = $derived(own?.draft ?? own?.source ?? '');
  const canEdit = $derived(session.can('categories.manage') && available);
  const shown = $derived(shownIcon(categories, icons, id, rendition));
  const parentShown = $derived(category.parent_id ? shownIcon(categories, icons, category.parent_id, rendition) : null);
  const nameOf = (catId: string) => categories.find((c) => c.id === catId)?.name ?? '另一个分类';
  const file = $derived(iconFile(name));
  const doc = $derived(preview ?? build);
  const children = $derived(categories.filter((c) => c.parent_id === id));
  const withIcons = $derived(icons.filter((i) => i.source !== null && !(i.category_id === id && renditionOf(i) === rendition)));
  const iconKey = (i: CategoryIcon) => `${i.category_id}/${renditionOf(i)}`;
  const errorCount = $derived(problems.filter((p) => p.severity === 'error').length + elsewhere.filter((d) => d.severity === 'error').length);

  $effect(() => {
    unsaved = editing && text !== savedText;
  });

  /** What completion knows: the palette, and what every other source defines. */
  const vocabulary = $derived<Vocabulary>({
    tokens: [...palette.map((c) => c.token), 'category'],
    definitions: [
      ...icons.filter((i) => !(i.category_id === id && renditionOf(i) === rendition) && i.source).flatMap((i) => outline(i.source!)),
      ...library.filter((f) => f.source).flatMap((f) => outline(f.source!)),
    ],
    icons: build?.icons.map((i) => i.name) ?? [],
  });

  /** Variants and other icons this source draws besides the category's. */
  const alsoDrawn = $derived.by(() => {
    if (!doc) return [];
    const definedElsewhere = new Set(vocabulary.definitions.map((d) => d.name));
    return doc.icons.filter((i) => i.name !== name && i.name.startsWith(name + '-') && !definedElsewhere.has(i.name));
  });

  onMount(() => {
    void load();
  });

  async function load() {
    error = '';
    try {
      const [status, ir, pal, list, lib] = await Promise.all([
        request<{ available: boolean }>('GET', '/icons'),
        request<IrDocument>('GET', '/icons/ir'),
        request<{ palette: IconColor[] }>('GET', '/icons/palette'),
        request<{ icons: CategoryIcon[] }>('GET', '/category-icons'),
        request<{ files: IconLibraryFile[] }>('GET', '/icon-library'),
      ]);
      available = status.available;
      build = ir;
      palette = pal.palette ?? [];
      icons = list.icons ?? [];
      library = lib.files ?? [];
      if (!editing) reset();
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }

  /** The editor as saved: the draft and its errors, or what is published. */
  function reset() {
    text = savedText;
    // a label icon is named for the screen icon, by convention
    const base = rendition === 'label' ? `${screenOwn?.icon_name ?? category.name}-label` : category.name;
    name = own?.icon_name ?? suggestIconName(base, icons.map((i) => i.icon_name));
    renameTo = name;
    const split = splitDiags(iconFile(name), own?.draft ? own.draft_errors : [], []);
    problems = split.here;
    elsewhere = split.elsewhere;
    preview = null;
  }

  /** Shows another rendition's icon, leaving the one being edited. */
  function show(next: Rendition) {
    if (next === rendition) return;
    rendition = next;
    editing = false;
    revisions = null;
    refusal = [];
    copyFrom = '';
    error = message = '';
    reset();
  }

  /** Arrow keys move between the tabs, as a tab list's do. */
  function tabKey(event: KeyboardEvent) {
    const at = renditions.findIndex((r) => r.value === rendition);
    const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const next = renditions[(at + step + renditions.length) % renditions.length]!;
    show(next.value);
    document.getElementById(`icon-tab-${next.value}`)?.focus();
  }

  function start(source: string) {
    text = source;
    editing = true;
    message = '';
  }

  // Checked as it is typed, a moment after the typing stops.
  let timer: ReturnType<typeof setTimeout> | undefined;
  let asked = 0;
  $effect(() => {
    const [t, n, on] = [text, name, editing && canEdit];
    clearTimeout(timer);
    if (!on || !t.trim() || !validIconName(n)) return;
    timer = setTimeout(() => void check(t, n), 500);
    return () => clearTimeout(timer);
  });

  async function check(source: string, iconName: string) {
    const seq = ++asked;
    checking = true;
    try {
      const { check } = await request<{ check: IconCheck }>('POST', route('/check'), { icon_name: iconName, source });
      if (seq !== asked) return;
      const split = splitDiags(iconFile(iconName), check.errors, check.warnings);
      problems = split.here;
      elsewhere = split.elsewhere;
      preview = check.ir ?? null;
    } catch (err) {
      if (seq === asked) error = messageOf(err);
    } finally {
      if (seq === asked) checking = false;
    }
  }

  async function save() {
    if (!validIconName(name)) {
      error = '图标名称长度为 1–64 个字符，只能使用字母、数字、-、_ 和 .，且不能以 . 或 bam- 开头。';
      return;
    }
    saving = true;
    error = message = '';
    try {
      const out = await request<{ icon: CategoryIcon; save: IconSave }>('PUT', route(), { icon_name: name, source: text });
      icons = [...icons.filter((i) => !(i.category_id === id && renditionOf(i) === rendition)), out.icon];
      const split = splitDiags(file, out.save.errors, out.save.warnings);
      problems = split.here;
      elsewhere = split.elsewhere;
      if (out.save.published) {
        message = '已发布。';
        build = await request<IrDocument>('GET', '/icons/ir');
        preview = null;
      } else {
        const n = out.save.errors.length;
        message = `已保存为草稿：发布前还需修复 ${n} 个问题。${own?.source ? '当前显示的仍是已发布的图标。' : ''}`.trim();
      }
    } catch (err) {
      error = messageOf(err);
    } finally {
      saving = false;
    }
  }

  async function discard() {
    error = message = '';
    try {
      await request('DELETE', route('/draft'));
      editing = false;
      await load();
      void iconset.refresh();
      reset();
      message = own ? '草稿已丢弃。' : '草稿已丢弃；该分类没有自己的图标。';
    } catch (err) {
      error = messageOf(err);
    }
  }

  function cancel() {
    editing = false;
    reset();
  }

  /** A refusal's errors, which say what still uses what was to go. */
  function refused(err: unknown) {
    error = messageOf(err);
    const details = err instanceof ApiError ? (err.body as { details?: IconDiag[] } | undefined)?.details : undefined;
    refusal = Array.isArray(details) ? details : [];
  }

  async function rename(event: SubmitEvent) {
    event.preventDefault();
    error = message = '';
    refusal = [];
    try {
      await request('POST', route('/rename'), { icon_name: renameTo });
      await load();
      void iconset.refresh();
      reset();
      message = `已重命名为 ${renameTo}。`;
    } catch (err) {
      refused(err);
    }
  }

  async function remove() {
    error = message = '';
    refusal = [];
    try {
      await request('DELETE', route());
      editing = false;
      await load();
      void iconset.refresh();
      reset();
      message = '图标已删除。';
    } catch (err) {
      refused(err);
    }
  }

  async function history(event: Event) {
    if (!(event.currentTarget as HTMLDetailsElement).open || revisions) return;
    try {
      revisions = (await request<{ revisions: IconRevision[] }>('GET', route('/revisions'))).revisions ?? [];
    } catch (err) {
      error = messageOf(err);
    }
  }

  /** Which category a build's file is, for a link to it. */
  function fileCategory(f: string): Category | undefined {
    const icon = icons.find((i) => iconFile(i.icon_name) === f);
    return icon ? categories.find((c) => c.id === icon.category_id) : undefined;
  }

</script>

<IconPaletteStyle {palette} />

{#snippet tile(iconName: string, height: number, theme: 'light' | 'dark' | 'page', label: string, color: string)}
  {@const icon = iconNamed(doc, iconName)}
  <!-- light or dark whatever the page is, to show both; or as the page is -->
  <div
    class="grid place-items-center rounded border {theme === 'dark'
      ? 'iso-dark border-zinc-700 bg-zinc-950'
      : theme === 'light'
        ? 'iso-light border-zinc-200 bg-white'
        : 'border-zinc-200 bg-white dark:border-zinc-700 dark:bg-zinc-950'}"
    style="min-width: {height + 16}px; min-height: {height + 16}px"
  >
    {#if icon}<IsoIcon {icon} {height} {label} categoryColor={color} />{:else}<span class="p-2 text-xs text-zinc-500">无</span>{/if}
  </div>
{/snippet}

<section class="mt-6" aria-labelledby="icon-heading">
  <h2 id="icon-heading" class="mb-1 text-lg font-semibold">图标</h2>
  <div role="tablist" aria-label="图标显示位置" class="mb-3 flex gap-1 border-b border-zinc-200 dark:border-zinc-700">
    {#each renditions as r (r.value)}
      <button
        type="button"
        role="tab"
        id="icon-tab-{r.value}"
        aria-selected={rendition === r.value}
        aria-controls="icon-panel"
        tabindex={rendition === r.value ? 0 : -1}
        class="-mb-px min-h-11 border-b-2 px-3 py-1.5 text-sm {rendition === r.value
          ? 'border-zinc-900 font-medium dark:border-zinc-100'
          : 'border-transparent text-zinc-600 hover:text-zinc-900 dark:text-zinc-400 dark:hover:text-zinc-100'}"
        onclick={() => show(r.value)}
        onkeydown={tabKey}>{r.label}</button
      >
    {/each}
  </div>
  <div role="tabpanel" id="icon-panel" aria-labelledby="icon-tab-{rendition}">
  {#if rendition === 'label' && !loading}
    <p class="mb-2 max-w-2xl text-sm text-zinc-600 dark:text-zinc-400">
      标签以黑白方式打印，通常打印在小型热敏胶带上，大面积阴影会变成噪点：标签图标最好使用扁平线条。若未设置，标签将打印屏幕图标。
    </p>
  {/if}
  {#if loading}
    <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载…</p>
  {:else}
    {#if error}
      <div role="alert" class="mb-2 text-sm text-red-700 dark:text-red-400">
        <p>{error}</p>
        {#if refusal.length}
          <ul class="mt-1 list-disc pl-5">
            {#each refusal as d, k (k)}
              {@const owner = fileCategory(d.file)}
              <li>
                {#if owner}<a class="underline" href="/categories/{encodeURIComponent(owner.id)}?tab=icon">{owner.name}</a>{:else}<span class="font-mono">{d.file}</span>{/if}，第 {d.line} 行：{d.message}
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    {/if}
    {#if message}<p role="status" class="mb-2 text-sm text-green-700 dark:text-green-400">{message}</p>{/if}

    {#if !editing}
      <div class="card flex max-w-2xl flex-wrap items-center gap-4">
        {#if shown && iconNamed(build, shown.name)}
          {@render tile(shown.name, 64, 'page', `${category.name} 的图标`, category.color_hex)}
        {/if}
        <div class="min-w-0 flex-1 text-sm">
          {#if own?.source}
            <p>使用自己的{rendition === 'label' ? '标签图标' : '图标'}：<span class="font-mono">{own.icon_name}</span>。</p>
          {:else if shown && rendition === 'label' && shown.rendition === 'screen'}
            <p>
              此处及其上级分类都没有标签图标，因此标签将打印{shown.from === id ? '它自己的' : `${nameOf(shown.from)} 的`}屏幕图标
              <span class="font-mono">{shown.name}</span>.
            </p>
          {:else if shown}
            <p>继承自 <a class="underline" href="/categories/{encodeURIComponent(shown.from)}?tab=icon">{nameOf(shown.from)}</a> 的{rendition === 'label' ? '标签图标' : '图标'}。</p>
          {:else}
            <p>没有图标：此分类及其上级分类都没有设置图标。</p>
          {/if}
          {#if own?.draft}
            <p class="mt-1 text-amber-900 dark:text-amber-200">
              <span aria-hidden="true">⚠ </span>有一个草稿等待处理，包含 {own.draft_errors.length} 个问题。
            </p>
          {/if}
          {#if !available}
            <p class="mt-1 text-zinc-600 dark:text-zinc-400">此服务器无法编译图标，因此无法在此修改。</p>
          {/if}
        </div>
        {#if canEdit && own}
          <button type="button" class="btn-secondary" onclick={() => start(savedText)}>{own.draft ? '编辑草稿' : '编辑图标'}</button>
        {/if}
      </div>

      {#if own?.source}
        {#key rendition}
          <IconParams categoryId={id} {rendition} iconName={own.icon_name} definitions={[...vocabulary.definitions, ...outline(own.source)]} canEdit={session.can('categories.manage') && available} />
        {/key}
      {/if}

      {#if canEdit && !own}
        <div class="mt-3 max-w-2xl">
          <h3 class="text-sm font-medium">绘制{rendition === 'label' ? '标签图标' : '图标'}</h3>
          <div class="mt-2 flex flex-wrap items-center gap-2">
            {#if rendition === 'label' && screenOwn?.source}
              <button type="button" class="btn-secondary" onclick={() => start(extendingSource(name, screenOwn.icon_name))}>扩展其屏幕图标</button>
            {/if}
            {#if parentShown}
              <button type="button" class="btn-secondary" onclick={() => start(extendingSource(name, parentShown.name))}>扩展 {nameOf(parentShown.from)} 的{parentShown.rendition === 'label' ? '标签图标' : '图标'}</button>
            {/if}
            <button type="button" class="btn-secondary" onclick={() => start(boxSource(name, iconGroup(categories, id)))}>从方框开始</button>
            {#if withIcons.length}
              <label class="sr-only" for="icon-copy">复制其他分类的图标</label>
              <select id="icon-copy" class="input w-auto" bind:value={copyFrom}>
                <option value="">复制其他分类的图标…</option>
                {#each withIcons as i (iconKey(i))}<option value={iconKey(i)}>{nameOf(i.category_id)}{renditionOf(i) === 'label' ? '，标签上' : ''}</option>{/each}
              </select>
              <button
                type="button"
                class="btn-secondary"
                disabled={!copyFrom}
                onclick={() => {
                  const from = withIcons.find((i) => iconKey(i) === copyFrom)!;
                  start(copiedSource(from.source!, from.icon_name, name));
                }}>复制</button
              >
            {/if}
          </div>
        </div>
      {/if}
    {:else}
      <div class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <div class="min-w-0">
          {#if own}
            <p class="mb-2 text-sm">图标 <span class="font-mono">{own.icon_name}</span></p>
          {:else}
            <div class="mb-3 max-w-sm">
              <label class="label" for="icon-name">名称</label>
              <input id="icon-name" class="input font-mono" bind:value={name} aria-describedby="icon-name-help" aria-invalid={!validIconName(name)} />
              <p id="icon-name-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">其他图标如何引用它。可使用字母、数字、-、_ 和 .；之后可以重命名。</p>
            </div>
          {/if}
          <IconSourceEditor bind:value={text} {problems} {vocabulary} label="{category.name} 的{rendition === 'label' ? '标签图标' : '图标'}源码" readonly={!canEdit} />
          {#if elsewhere.length}
            <div class="mt-3 text-sm">
              <h3 class="font-medium">由此导致的其他图标问题</h3>
              <ul class="mt-1 list-disc pl-5">
                {#each elsewhere as d, k (k)}
                  {@const owner = fileCategory(d.file)}
                  <li>
                    {#if owner}<a class="underline" href="/categories/{encodeURIComponent(owner.id)}?tab=icon">{owner.name}</a>{:else}<span class="font-mono">{d.file}</span>{/if}，第 {d.line} 行：{d.message}
                  </li>
                {/each}
              </ul>
            </div>
          {/if}
          <div class="mt-4 flex flex-wrap items-center gap-2">
            <button type="button" class="btn-primary" disabled={saving || !text.trim()} onclick={save}>{saving ? '正在保存…' : '保存'}</button>
            <button type="button" class="btn-secondary" onclick={cancel}>关闭</button>
            {#if own?.draft}
              <ConfirmButton label="丢弃草稿" question={own.source ? '回到已发布的图标？' : '丢弃草稿？此分类没有已发布的图标。'} onconfirm={discard} />
            {/if}
            <span class="text-sm text-zinc-600 dark:text-zinc-400" role="status">{checking ? '正在检查…' : errorCount ? `${errorCount} 个问题` : text.trim() ? '没有问题' : ''}</span>
          </div>
        </div>

        <aside aria-label="预览" class="space-y-4">
          <div>
            <h3 class="mb-2 text-sm font-medium">预览</h3>
            {#if iconNamed(doc, name)}
              <div class="flex gap-2">
                {@render tile(name, 96, 'light', `${name}，浅色`, category.color_hex)}
                {@render tile(name, 96, 'dark', `${name}，深色`, category.color_hex)}
              </div>
              <div class="mt-2 flex items-center gap-2 text-xs text-zinc-600 dark:text-zinc-400">
                {@render tile(name, 24, 'light', `${name}，小图，浅色`, category.color_hex)}
                {@render tile(name, 24, 'dark', `${name}，小图，深色`, category.color_hex)}
                <span>列表中的效果</span>
              </div>
              {#if !preview && errorCount}
                <p class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">当前显示已发布的图标：这段源码尚未编译通过。</p>
              {/if}
              {#if rendition === 'label' && doc}
                <div class="mt-3"><LabelIconPreview {doc} {name} {palette} categoryColor={category.color_hex} /></div>
              {/if}
            {:else}
              <p class="text-sm text-zinc-600 dark:text-zinc-400">{errorCount ? '编译通过前没有可显示的内容。' : '尚未绘制任何内容。'}</p>
            {/if}
          </div>
          {#if alsoDrawn.length}
            <div>
              <h3 class="mb-2 text-sm font-medium">它的变体</h3>
              <ul class="flex flex-wrap gap-3">
                {#each alsoDrawn as v (v.name)}
                  <li class="text-center text-xs">
                    {@render tile(v.name, 40, 'page', v.name, category.color_hex)}
                    <span class="font-mono">{v.name.slice(name.length + 1)}</span>
                  </li>
                {/each}
              </ul>
            </div>
          {/if}
          {#if children.length}
            <div>
              <h3 class="mb-2 text-sm font-medium">它的子分类</h3>
              <ul class="flex flex-wrap gap-3">
                {#each children as c (c.id)}
                  {@const shownHere = shownIcon(categories, icons, c.id, rendition)}
                  <li class="text-center text-xs">
                    {#if shownHere}{@render tile(shownHere.name, 40, 'page', `${c.name} 的图标`, c.color_hex)}{/if}
                    <a class="underline" href="/categories/{encodeURIComponent(c.id)}?tab=icon">{c.name}</a>
                    {#if shownHere && shownHere.from !== c.id}<span class="block text-zinc-600 dark:text-zinc-400">继承</span>{/if}
                  </li>
                {/each}
              </ul>
            </div>
          {/if}
        </aside>
      </div>

      {#if own?.source}
        <div class="mt-6 grid max-w-2xl gap-4">
          <details ontoggle={history}>
            <summary class="cursor-pointer text-sm font-medium">历史记录</summary>
            {#if revisions === null}
              <p class="mt-1 text-sm text-zinc-600 dark:text-zinc-400" role="status">正在加载…</p>
            {:else}
              <ul class="mt-2 space-y-1 text-sm">
                {#each revisions as r, k (r.id)}
                  <li class="flex flex-wrap items-center gap-2">
                    <time datetime={r.created_at}>{new Date(r.created_at).toLocaleString()}</time>
                    {#if k === 0}<span class="text-zinc-600 dark:text-zinc-400">当前已发布</span>{/if}
                    <button type="button" class="btn-sm" onclick={() => start(r.source)}>载入编辑器</button>
                  </li>
                {/each}
              </ul>
            {/if}
          </details>
          {#if canEdit}
            <form class="flex flex-wrap items-end gap-2" onsubmit={rename}>
              <div>
                <label class="label" for="icon-rename">重命名</label>
                <input id="icon-rename" class="input font-mono" bind:value={renameTo} aria-describedby="icon-rename-help" />
              </div>
              <button class="btn-secondary" disabled={!validIconName(renameTo) || renameTo === own.icon_name}>重命名</button>
              <p id="icon-rename-help" class="w-full text-xs text-zinc-600 dark:text-zinc-400">源码必须已用新名称绘制它，并且不能再有其他地方使用旧名称。</p>
            </form>
            <div>
              <ConfirmButton label="删除图标" question="删除此分类的{rendition === 'label' ? '标签图标' : '图标'}及其历史记录？" onconfirm={remove} />
            </div>
          {/if}
        </div>
      {/if}
    {/if}
  {/if}
  </div>
</section>
