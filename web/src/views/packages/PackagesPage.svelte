<script lang="ts">
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { session } from '../../lib/session.svelte';
  import type { Flow } from '../../lib/flows';
  import type { AssetHook, Category, Field, RelationType, Report, Scope, TemplateSummary, Vendor } from '../../lib/models';
  import {
    anyChosen,
    base64Of,
    categoryTree,
    createExport,
    groups,
    kindNames,
    needed,
    neededBySaid,
    planPackage,
    planSummary,
    toggleSubtree,
    treeState,
    type ItemKind,
    type Plan,
    type Selection,
    type TreeNode,
  } from '../../lib/packages';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';
  import ImportSection from './ImportSection.svelte';
  import DocumentSettings from './DocumentSettings.svelte';
  import OrderNumbering from './OrderNumbering.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  // Packaging part of the instance to share (docs/backups.md): what may be
  // chosen is what you may read, and what it needs comes with it.
  const seesFlows = $derived(session.can('flows.manage') || session.can('flows.run'));
  const seesScopes = $derived(session.can('users.manage') || session.can('categories.manage'));

  let loading = $state(true);
  let tree = $state<TreeNode[]>([]);
  let options = $state<Partial<Record<ItemKind, { id: string; name: string }[]>>>({});

  let categories = $state<string[]>([]);
  let chosen = $state<Record<string, string[]>>({});
  let icons = $state(false);
  let assets = $state<'none' | 'chosen' | 'all'>('none');
  let photos = $state(false);
  let noDocuments = $state(false);
  // The categories' comments (docs/comments.md), without who wrote them.
  let comments = $state(false);
  let links = $state(false);
  let history = $state(false);

  let name = $state('');
  let description = $state('');
  let author = $state('');
  let license = $state('');
  let version = $state('');
  let preview = $state('');
  let previewName = $state('');

  let plan = $state<Plan | null>(null);
  let planning = $state(false);
  let exporting = $state(false);
  let saved = $state('');
  let error = $state('');

  const selection = $derived<Selection>({
    categories,
    ...Object.fromEntries(groups.map((g) => [g.key, chosen[g.kind] ?? []])),
    icons,
    assets: assets === 'none' ? undefined : { all: assets === 'all', photos, links, history },
    ...(noDocuments ? { no_documents: true } : {}),
    ...(comments ? { comments: true } : {}),
  });
  const needs = $derived(needed(plan));
  const canExport = $derived(anyChosen(selection) && name.trim() !== '' && !exporting && !planning);
  const shown = $derived(
    groups.filter((g) => (g.kind !== 'flow' || seesFlows) && (g.kind !== 'scope' || seesScopes) && (options[g.kind]?.length ?? 0) > 0),
  );

  async function load() {
    try {
      const [cats, fields, hooks, types, templates, reports, flows, scopes, vendors] = await Promise.all([
        request<{ categories: Category[] }>('GET', '/categories').then((r) => r.categories ?? []),
        request<{ fields: Field[] }>('GET', '/fields').then((r) => r.fields ?? []),
        request<{ hooks: AssetHook[] }>('GET', '/hooks').then((r) => r.hooks ?? []),
        request<{ relation_types: RelationType[] }>('GET', '/relation-types').then((r) => r.relation_types ?? []),
        request<{ templates: TemplateSummary[] }>('GET', '/templates').then((r) => r.templates ?? []),
        request<{ reports: Report[] }>('GET', '/reports').then((r) => r.reports ?? []),
        seesFlows ? request<{ flows: Flow[] }>('GET', '/flows').then((r) => r.flows ?? []) : Promise.resolve([] as Flow[]),
        seesScopes ? request<{ scopes: Scope[] }>('GET', '/scopes').then((r) => r.scopes ?? []) : Promise.resolve([] as Scope[]),
        request<{ vendors: Vendor[] }>('GET', '/vendors').then((r) => r.vendors ?? []),
      ]);
      tree = categoryTree(cats);
      const byName = (list: { id: string; name: string }[]) => [...list].sort((a, b) => a.name.localeCompare(b.name));
      options = {
        field: byName(fields.map((f) => ({ id: f.id, name: f.label }))),
        hook: byName(hooks.map((a) => ({ id: a.id, name: a.label }))),
        relation_type: byName(types),
        label_template: byName(templates),
        scan_template: byName(reports.filter((r) => r.kind === 'scan')),
        report: byName(reports.filter((r) => r.kind !== 'scan')),
        flow: byName(flows),
        vendor: byName(vendors),
        scope: byName(scopes.filter((s) => !s.reserved)),
      };
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  void load();

  // What the selection holds, worked out again as it changes, the latest
  // answer kept.
  let asked = 0;
  $effect(() => {
    const sel = $state.snapshot(selection) as Selection;
    if (!anyChosen(sel)) {
      plan = null;
      return;
    }
    const n = ++asked;
    planning = true;
    const timer = setTimeout(async () => {
      try {
        const got = await planPackage(sel);
        if (n === asked) {
          plan = got;
          error = '';
        }
      } catch (err) {
        if (n === asked) error = messageOf(err);
      } finally {
        if (n === asked) planning = false;
      }
    }, 250);
    return () => clearTimeout(timer);
  });

  function toggle(kind: ItemKind, id: string, on: boolean) {
    const list = chosen[kind] ?? [];
    chosen[kind] = on ? [...list, id] : list.filter((x) => x !== id);
  }

  function toggleGroup(kind: ItemKind, on: boolean) {
    chosen[kind] = on ? (options[kind] ?? []).map((o) => o.id) : [];
  }

  async function choosePreview(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    preview = '';
    previewName = '';
    if (!file) return;
    if (file.size > 1 << 20) {
      error = '预览图片最大为 1 MiB。';
      input.value = '';
      return;
    }
    preview = await base64Of(file);
    previewName = file.name;
  }

  async function exportPackage() {
    error = '';
    saved = '';
    exporting = true;
    try {
      const made = await createExport($state.snapshot(selection) as Selection, { name, description, author, license, version, preview });
      plan = made.plan;
      // The browser saves it as the server writes it, however large.
      const a = document.createElement('a');
      a.href = made.download;
      a.download = '';
      document.body.append(a);
      a.click();
      a.remove();
      saved = `你的浏览器正在保存 ${name.trim()}。`;
    } catch (err) {
      error = messageOf(err);
    } finally {
      exporting = false;
    }
  }

  // tri-state checkboxes: the DOM's indeterminate has no attribute
  function indeterminate(node: HTMLInputElement, on: boolean) {
    node.indeterminate = on;
    return { update: (v: boolean) => (node.indeterminate = v) };
  }

  function groupState(kind: ItemKind): 'all' | 'some' | 'none' {
    const n = (chosen[kind] ?? []).length;
    return n === 0 ? 'none' : n === (options[kind]?.length ?? 0) ? 'all' : 'some';
  }
</script>

{#snippet neededNote(kind: ItemKind, id: string)}
  {@const by = needs.get(`${kind}:${id}`)}
  {#if by}
    <span id={`needed-${kind}-${id}`} class="text-xs text-zinc-600 dark:text-zinc-400" data-testid="needed">{neededBySaid(by)}</span>
  {/if}
{/snippet}

{#snippet item(kind: ItemKind, id: string, label: string, on: boolean, ontoggle: (on: boolean) => void)}
  {@const by = needs.get(`${kind}:${id}`)}
  <div class="flex flex-wrap items-baseline gap-x-2 text-sm">
    <label class="flex gap-2">
      <input
        type="checkbox"
        checked={on || !!by}
        disabled={!on && !!by}
        aria-describedby={by ? `needed-${kind}-${id}` : undefined}
        onchange={(e) => ontoggle(e.currentTarget.checked)}
      />
      {label}
    </label>
    {@render neededNote(kind, id)}
  </div>
{/snippet}

{#snippet branch(node: TreeNode)}
  {@const state = treeState(categories, node)}
  {@const by = needs.get(`category:${node.id}`)}
  <li>
    <div class="flex flex-wrap items-baseline gap-x-2 text-sm">
      <label class="flex gap-2">
        <input
          type="checkbox"
          checked={state === 'all' || (state === 'none' && !!by)}
          disabled={state === 'none' && !!by}
          use:indeterminate={state === 'some'}
          aria-describedby={by ? `needed-category-${node.id}` : undefined}
          onchange={(e) => (categories = toggleSubtree(categories, node, e.currentTarget.checked))}
        />
        {node.name}
      </label>
      {@render neededNote('category', node.id)}
    </div>
    {#if node.children.length > 0}
      <ul class="ml-6 space-y-1 border-l border-zinc-200 pl-2 dark:border-zinc-700">
        {#each node.children as child (child.id)}{@render branch(child)}{/each}
      </ul>
    {/if}
  </li>
{/snippet}

<PageHeader title="导入与导出" lede="将分类、字段、模板等打包：可以与另一个实例分享，或导入到本实例。" />

<ImportSection {tree} onimported={() => void load()} />

<DocumentSettings />

<OrderNumbering />

<section class="card mb-6 max-w-3xl space-y-4" aria-labelledby="export-heading">
  <h2 id="export-heading" class="text-lg font-semibold">导出包</h2>
  <p class="text-sm">
    选择此实例中要分享给另一个实例的部分：分类、它们使用的内容，以及你愿意包含的资产。某项内容所依赖的内容会自动包含，被勾选并标记，且在依赖它的内容取消勾选之前保持勾选。包中绝不包含人员、密码、会话、令牌、通知渠道的机密或打印机，并且只包含你能看到的内容。
  </p>

  {#if loading}
    <p class="text-sm" role="status">正在加载可打包的内容…</p>
  {:else}
    <fieldset class="space-y-1">
      <legend class="text-sm font-medium">分类</legend>
      <p class="text-xs text-zinc-600 dark:text-zinc-400">
        分类会附带其字段、钩子、链接类型、标签模板和扫码模板、图标、采购来源供应商，以及归档到该分类的流程。
      </p>
      {#if tree.length === 0}
        <p class="text-sm">没有分类。</p>
      {:else}
        <ul class="space-y-1" data-testid="category-tree">
          {#each tree as node (node.id)}{@render branch(node)}{/each}
        </ul>
      {/if}
    </fieldset>

    {#each shown as g (g.kind)}
      {@const state = groupState(g.kind)}
      <fieldset class="space-y-1" data-testid={`group-${g.kind}`}>
        <legend class="sr-only">{g.label}</legend>
        <label class="flex gap-2 text-sm font-medium">
          <input
            type="checkbox"
            checked={state === 'all'}
            use:indeterminate={state === 'some'}
            onchange={(e) => toggleGroup(g.kind, e.currentTarget.checked)}
          />
          {g.label}
        </label>
        <div class="ml-6 space-y-1">
          {#each options[g.kind] ?? [] as o (o.id)}
            {@render item(g.kind, o.id, o.name, (chosen[g.kind] ?? []).includes(o.id), (on) => toggle(g.kind, o.id, on))}
          {/each}
        </div>
      </fieldset>
    {/each}

    <fieldset class="space-y-1">
      <legend class="text-sm font-medium">图标</legend>
      {@render item('icons', 'icons', '图标图库、调色板和图标设置', icons, (on) => (icons = on))}
      <p class="text-xs text-zinc-600 dark:text-zinc-400">
        分类的图标会随分类一起包含，并附带它使用的图库文件。单独选择图标时，会下载为 zip 压缩的 isolex 图库文件夹，isolex studio 可以直接打开。
      </p>
    </fieldset>

    <fieldset class="space-y-1">
      <legend class="text-sm font-medium">资产</legend>
      <label class="flex gap-2 text-sm"><input type="radio" value="none" bind:group={assets} /> 无</label>
      <label class="flex gap-2 text-sm"><input type="radio" value="chosen" bind:group={assets} /> 所选分类中的资产</label>
      <label class="flex gap-2 text-sm"><input type="radio" value="all" bind:group={assets} /> 所有资产及其分类</label>
      <div class="ml-6 flex flex-wrap gap-x-4">
        <label class="flex gap-2 text-sm"><input type="checkbox" bind:checked={photos} disabled={assets === 'none'} /> 附件（包括照片）</label>
        <label class="flex gap-2 text-sm"><input type="checkbox" bind:checked={links} disabled={assets === 'none'} /> 它们之间的链接</label>
        <label class="flex gap-2 text-sm"><input type="checkbox" bind:checked={history} disabled={assets === 'none'} /> 历史记录（不包含操作者）</label>
      </div>
      <label class="flex gap-2 pt-2 text-sm">
        <input type="checkbox" bind:checked={noDocuments} />
        不包含文档：分类和资产的附件中只保留图片
      </label>
      <label class="flex gap-2 text-sm">
        <input type="checkbox" bind:checked={comments} />
        包含分类的评论，但不包含作者
      </label>
    </fieldset>

    {#if plan}
      <div class="space-y-1 text-sm" role="status" data-testid="plan">
        <p>{planSummary(plan, photos)}</p>
        {#if plan.left_out.length > 0}
          <p class="font-medium">未包含的内容：</p>
          <ul class="list-disc pl-5" data-testid="left-out">
            {#each plan.left_out as l (`${l.kind}:${l.id}`)}
              <li>{kindNames[l.kind]} {l.name}，被 {l.needed_by.map((b) => b.name).join('、')} 引用：{l.reason}。</li>
            {/each}
          </ul>
        {/if}
      </div>
    {/if}

    <fieldset class="grid gap-3 sm:grid-cols-2">
      <legend class="mb-2 text-sm font-medium">关于此包</legend>
      <label class="block text-sm sm:col-span-2">名称 <input class="input mt-1" bind:value={name} required maxlength="200" /></label>
      <label class="block text-sm sm:col-span-2">
        描述 <textarea class="input mt-1" rows="2" bind:value={description} maxlength="4000"></textarea>
      </label>
      <label class="block text-sm">作者 <input class="input mt-1" bind:value={author} maxlength="200" /></label>
      <label class="block text-sm">许可证 <input class="input mt-1" bind:value={license} maxlength="200" placeholder="CC-BY-4.0" /></label>
      <label class="block text-sm">版本 <input class="input mt-1" bind:value={version} maxlength="64" placeholder="1.0" /></label>
      <label class="block text-sm">
        预览图片 <input class="mt-1 block min-h-11 py-2 text-sm" type="file" accept="image/png,image/jpeg,image/webp" onchange={choosePreview} />
        {#if previewName}<span class="text-xs">{previewName}</span>{/if}
      </label>
    </fieldset>

    <button type="button" class="btn-primary" disabled={!canExport} onclick={exportPackage} data-testid="export">
      {exporting ? '正在导出…' : '导出'}
    </button>
    {#if saved}<p class="text-sm" role="status">{saved}</p>{/if}
  {/if}
  <ErrorMessage {error} />
</section>
