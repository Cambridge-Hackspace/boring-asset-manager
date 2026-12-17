<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { request } from '../../lib/api';
  import { amount, relationLabel } from '../../lib/assets';
  import { messageOf } from '../../lib/errors';
  import { UNCATEGORIZED, type Category, type EffectiveField, type Field, type RelationType, type Report, type Scope, type TemplateSummary, type AssetHook, type CategoryHook, type Contract, type Vendor, type LinkWarning } from '../../lib/models';
  import { navigate, router } from '../../lib/router.svelte';
  import { DEFAULT_SCOPE } from '../../lib/permissions';
  import { session } from '../../lib/session.svelte';
  import { ancestry, flattenTree, subtree } from '../../lib/tree';
  import CategoryBadge from '../../components/CategoryBadge.svelte';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import AddToSpool from '../../components/AddToSpool.svelte';
  import TabLinks from '../../components/TabLinks.svelte';
  import { currentTab } from '../../lib/tabs';
  import CategoryIconSection from './CategoryIconSection.svelte';
  import AttachmentsPanel from '../../components/AttachmentsPanel.svelte';
  import CommentsPanel from '../../components/CommentsPanel.svelte';
  import FavoriteStar from '../../components/FavoriteStar.svelte';
  import { reorderHref, siteName } from '../../lib/vendors';
  import { contractEnded, coverSentence, kindLabel } from '../../lib/contracts';
  import CatalogPanel from '../../components/CatalogPanel.svelte';
  import CategoryReviewSection from '../../components/CategoryReviewSection.svelte';
  import { categoryPath, linkChoices } from '../../lib/pools';
  import { panel } from '../../lib/assistant.svelte';

  // /categories/new and /categories/:id
  let { params }: { params: Record<string, string> } = $props();

  // The app remounts the page when the path changes, so these never change.
  const id = untrack(() => params.id ?? '');
  const isNew = !id;
  const canManage = $derived(session.can('categories.manage'));

  let categories = $state<Category[]>([]);
  let effective = $state<EffectiveField[]>([]);
  let allFields = $state<Field[]>([]);
  let relationTypes = $state<RelationType[]>([]);
  let suggested = $state<string[]>([]);
  // Scopes (docs/access.md): category managers see them; only user managers
  // change them, since they decide who reaches the assets.
  const canSeeScopes = $derived(session.canAny('categories.manage', 'users.manage'));
  const canScope = $derived(session.can('users.manage'));
  let scopes = $state<Scope[]>([]);
  let scopeIds = $state<string[]>([]);
  // Scan templates (docs/scanning.md): the one its assets show, and the ties
  // between categories that choose them.
  let scanTemplates = $state<Report[]>([]);
  let scanTemplate = $state('');
  let savedScanTemplate = $state('');
  let conflicts = $state<Record<string, number>>({});
  let afterSaving = $state<Record<string, number> | null>(null);
  const newTies = $derived(
    afterSaving && scanTemplate !== savedScanTemplate
      ? Object.keys(afterSaving).filter((c) => (afterSaving![c] ?? 0) > (conflicts[c] ?? 0))
      : [],
  );
  // Label templates (docs/printing.md): those its assets join the print queue with, in
  // order of preference, and the ties between categories that choose them.
  let labelTemplates = $state<TemplateSummary[]>([]);
  let labelList = $state<string[]>([]);
  let savedLabelList = $state<string[]>([]);
  let adding = $state('');
  let labelConflicts = $state<Record<string, number>>({});
  let labelAfterSaving = $state<Record<string, number> | null>(null);
  const labelsChanged = $derived(labelList.join(',') !== savedLabelList.join(','));
  const newLabelTies = $derived(
    labelAfterSaving && labelsChanged
      ? Object.keys(labelAfterSaving).filter((c) => (labelAfterSaving![c] ?? 0) > (labelConflicts[c] ?? 0))
      : [],
  );
  const templateName = (tid: string) => labelTemplates.find((t) => t.id === tid)?.name ?? '已删除的模板';
  const canSpool = $derived(session.can('labels.print'));
  // Vendors (docs/vendors.md): those it is bought from, in order of
  // preference, as the running-low list offers them.
  let vendors = $state<Vendor[]>([]);
  // The contracts naming it (docs/contracts.md), which cover its assets and those below it.
  let contracts = $state<Contract[]>([]);
  let vendorList = $state<string[]>([]);
  // Links (docs/stock-and-lending.md#pools): the categories its members also
  // count in, and those whose members count in it; both edit the same links.
  let impliesList = $state<string[]>([]);
  let includedList = $state<string[]>([]);
  let addingImplied = $state('');
  let addingIncluded = $state('');
  let linkWarnings = $state<LinkWarning[]>([]);
  const pathOf = (cid: string) => categoryPath(categories, cid, '已删除的分类');
  const impliedChoices = $derived(linkChoices(categories, id, impliesList, id ? subtree(categories, id) : new Set(), UNCATEGORIZED));
  const includedChoices = $derived(linkChoices(categories, id, includedList, new Set(id ? ancestry(categories, id).map((a) => a.id) : []), UNCATEGORIZED));
  let addingVendor = $state('');
  const vendorOf = (vid: string) => vendors.find((v) => v.id === vid);
  const vendorName = (vid: string) => vendorOf(vid)?.name ?? '某个供应商';
  // Hooks (docs/hooks.md): which it offers on its assets, and whether its
  // subcategories' too.
  let hooks = $state<AssetHook[]>([]);
  let offered = $state<Record<string, { on: boolean; cascades: boolean }>>({});
  let withSubcategories = $state(true);
  const categoryName = (cid: string) => categories.find((c) => c.id === cid)?.name ?? '另一个分类';
  let loading = $state(true);
  let error = $state('');
  let saved = $state('');

  // The form.
  let name = $state('');
  let parentId = $state('');
  let color = $state('#2563eb');
  let consumable = $state(false);
  let lendable = $state(false);
  let runningLow = $state(false);
  let threshold = $state<number | null>(null);
  let unit = $state('');
  let busy = $state(false);

  // Stock, for consumable categories.
  let activeCount = $state<number | null>(null);
  // For a category with a unit, the total of its stock in it.
  let total = $state<number | null>(null);
  let flagging = $state(false);

  // Assigning a field.
  let newFieldId = $state('');
  let newRequired = $state(false);

  const category = $derived(categories.find((c) => c.id === id));
  // The assistant beside the page is told which category this is, by name.
  $effect(() => {
    if (category) panel.setPage({ kind: 'category', id: category.id, label: category.name });
  });
  const isSystem = id === UNCATEGORIZED;
  // Counts files attached while commenting, which the Attachments tab shows anew.
  let attachedByComments = $state(0);
  const parentChoices = $derived(
    flattenTree(categories.filter((c) => c.id !== UNCATEGORIZED && !(id && subtree(categories, id).has(c.id)))),
  );
  const byId = $derived(new Map(categories.map((c) => [c.id, c])));
  const direct = $derived(effective.filter((e) => e.source_category_id === id));
  const unassigned = $derived(allFields.filter((f) => !direct.some((d) => d.field.id === f.id)));

  onMount(() => {
    void load();
    window.addEventListener('beforeunload', warnUnsaved);
    return () => window.removeEventListener('beforeunload', warnUnsaved);
  });

  // The page saves in several places; what each held when loaded or last
  // saved, to say which have changes not saved, and warn before leaving.
  const sectionNames: Record<string, string> = {
    details: '基本信息',
    stock: '库存与借出',
    suggestions: '关联建议',
    scan: '扫码模板',
    labels: '标签模板',
    vendors: '供应商',
    links: '计入关系',
    hooks: '钩子',
    scopes: '可见范围',
    icon: '图标',
  };
  let savedAs = $state<Record<string, string>>({});
  const sectionState = $derived<Record<string, string>>({
    details: JSON.stringify([name, parentId, color]),
    stock: JSON.stringify([consumable, lendable, runningLow, threshold, unit]),
    suggestions: JSON.stringify([...suggested].sort()),
    scan: scanTemplate,
    labels: JSON.stringify(labelList),
    vendors: JSON.stringify(vendorList),
    links: JSON.stringify([impliesList, includedList]),
    hooks: JSON.stringify(offered),
    scopes: JSON.stringify([...scopeIds].sort()),
  });
  // The icon section keeps its own: whether its source differs from what is saved.
  let iconUnsaved = $state(false);
  const unsaved = $derived(
    isNew ? [] : [...Object.keys(savedAs).filter((k) => savedAs[k] !== sectionState[k]), ...(iconUnsaved ? ['icon'] : [])],
  );
  // The page in tabs (#161), each a part of it, kept in the address. All
  // stay on the page, hidden but for one, so changes not saved in one
  // survive looking at another; a tab with any says so.
  const tabOf: Record<string, string> = { details: 'about', stock: 'stock', suggestions: 'links', scan: 'links', hooks: 'links', labels: 'labels', vendors: 'vendors', links: 'counts', scopes: 'scopes', icon: 'icon' };
  const tabs = $derived.by(() => {
    const all = [
      { key: 'about', label: '关于', on: true },
      { key: 'fields', label: '字段', on: true },
      { key: 'stock', label: '库存与借出', on: !!category?.is_consumable || (canManage && !isSystem) },
      { key: 'labels', label: '标签', on: (canManage && labelTemplates.length > 0) || canSpool || (labelConflicts[id] ?? 0) > 0 },
      { key: 'icon', label: '图标', on: !isSystem },
      { key: 'links', label: '关联与钩子', on: (canManage && (relationTypes.length > 0 || scanTemplates.length > 0 || hooks.length > 0)) || (conflicts[id] ?? 0) > 0 },
      { key: 'counts', label: '计入', on: !isSystem && (canManage || impliesList.length > 0 || includedList.length > 0) },
      { key: 'review', label: '审核', on: canManage || !!category?.effective_review?.enabled },
      { key: 'vendors', label: '供应商', on: !isSystem && ((canManage && vendors.length > 0) || vendorList.length > 0) },
      { key: 'catalog', label: '采购目录', on: !isSystem },
      { key: 'contracts', label: '合同', on: !isSystem && contracts.length > 0 },
      { key: 'attachments', label: '附件', on: !isSystem },
      { key: 'comments', label: '评论', on: !isSystem },
      { key: 'scopes', label: '谁可以看到', on: canSeeScopes && scopes.length > 0 },
    ];
    const changed = new Set(unsaved.map((k) => tabOf[k]));
    return all.filter((t) => t.on).map((t) => ({ key: t.key, label: changed.has(t.key) ? `${t.label}（未保存）` : t.label }));
  });
  const tab = $derived(currentTab(router.search, tabs.map((t) => t.key)));

  function markSaved(...keys: string[]) {
    for (const k of keys) savedAs[k] = sectionState[k]!;
  }
  function warnUnsaved(event: BeforeUnloadEvent) {
    if (unsaved.length) event.preventDefault();
  }

  // How many assets are in it, for a way to them.
  let assetCount = $state<number | null>(null);

  async function load() {
    error = '';
    try {
      categories = (await request<{ categories: Category[] }>('GET', '/categories')).categories ?? [];
      if (isNew) {
        parentId = router.query.get('parent') ?? '';
      } else {
        const c = categories.find((c) => c.id === id);
        if (!c) {
          error = '分类不存在。';
          return;
        }
        name = c.name;
        parentId = c.parent_id ?? '';
        color = c.color_hex;
        consumable = c.is_consumable;
        lendable = c.is_lendable;
        runningLow = c.is_running_low;
        threshold = c.low_stock_threshold ?? null;
        unit = c.unit;
        assetCount = await request<{ assets: unknown[] }>('GET', `/assets?category_id=${encodeURIComponent(id)}`)
          .then((r) => (r.assets ?? []).length)
          .catch(() => null);
        const level = await request<{ active_count: number; total?: number; link_warnings?: LinkWarning[] }>('GET', `/categories/${encodeURIComponent(id)}`);
        activeCount = level.active_count;
        total = level.total ?? null;
        linkWarnings = level.link_warnings ?? [];
        impliesList = [...(c.implies ?? [])];
        includedList = [...(c.included_by ?? [])];
        effective = (await request<{ fields: EffectiveField[] }>('GET', `/categories/${encodeURIComponent(id)}/fields`)).fields ?? [];
        vendorList = [...(c.vendor_ids ?? [])];
        if (!isSystem) {
          contracts = await request<{ contracts: Contract[] }>('GET', `/contracts?category_id=${encodeURIComponent(id)}`)
            .then((r) => r.contracts ?? [])
            .catch(() => []);
        }
        if (canManage || vendorList.length) {
          vendors = await request<{ vendors: Vendor[] }>('GET', '/vendors')
            .then((r) => r.vendors ?? [])
            .catch(() => []);
        }
        if (canManage) {
          allFields = (await request<{ fields: Field[] }>('GET', '/fields')).fields ?? [];
          relationTypes = (await request<{ relation_types: RelationType[] }>('GET', '/relation-types')).relation_types ?? [];
          suggested = (await request<{ relation_type_ids: string[] }>('GET', `/categories/${encodeURIComponent(id)}/relation-types`)).relation_type_ids ?? [];
        }
        if (canManage) {
          scanTemplates = (await request<{ reports: Report[] }>('GET', '/reports?kind=scan')).reports ?? [];
          scanTemplate = savedScanTemplate = c.scan_template_id ?? '';
          labelTemplates = (await request<{ templates: TemplateSummary[] }>('GET', '/templates')).templates ?? [];
          labelList = [...(c.label_template_ids ?? [])];
          savedLabelList = [...labelList];
          hooks = (await request<{ hooks: AssetHook[] }>('GET', '/hooks')).hooks ?? [];
          const own = (await request<{ hooks: CategoryHook[] }>('GET', `/categories/${encodeURIComponent(id)}/hooks`)).hooks ?? [];
          offered = Object.fromEntries(hooks.map((a) => {
            const o = own.find((x) => x.hook_id === a.id);
            return [a.id, { on: !!o, cascades: o?.cascades ?? true }];
          }));
        }
        if (canManage || canSpool) {
          labelConflicts = await request<{ categories: Record<string, number> }>('GET', '/categories/label-conflicts')
            .then((r) => r.categories ?? {})
            .catch(() => ({}));
        }
        // A warning, not the page: it may fail without stopping the rest.
        conflicts = await request<{ categories: Record<string, number> }>('GET', '/categories/scan-conflicts')
          .then((r) => r.categories ?? {})
          .catch(() => ({}));
        if (canSeeScopes) {
          scopes = ((await request<{ scopes: Scope[] }>('GET', '/scopes')).scopes ?? []).filter((s) => s.name !== DEFAULT_SCOPE); // public goes on categories; default cannot
          scopeIds = (await request<{ scope_ids: string[] }>('GET', `/categories/${encodeURIComponent(id)}/scopes`)).scope_ids ?? [];
        }
      }
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
      // As loaded, each part is as saved.
      if (!isNew) markSaved(...Object.keys(sectionNames));
    }
  }

  async function saveSuggestions(event: SubmitEvent) {
    event.preventDefault();
    error = saved = '';
    try {
      suggested = (await request<{ relation_type_ids: string[] }>('PUT', `/categories/${encodeURIComponent(id)}/relation-types`, { relation_type_ids: suggested })).relation_type_ids ?? [];
      markSaved('suggestions');
      saved = '关联建议已保存。';
    } catch (err) {
      error = messageOf(err);
    }
  }

  // What saving the chosen template would do, to warn before it ties.
  async function checkScanTemplate() {
    afterSaving = null;
    if (scanTemplate === savedScanTemplate) return;
    try {
      const q = `category_id=${encodeURIComponent(id)}&scan_template_id=${encodeURIComponent(scanTemplate)}`;
      afterSaving = (await request<{ categories: Record<string, number> }>('GET', `/categories/scan-conflicts?${q}`)).categories ?? {};
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function saveScanTemplate(event: SubmitEvent) {
    event.preventDefault();
    error = saved = '';
    try {
      await request('PUT', `/categories/${encodeURIComponent(id)}/scan-template`, { scan_template_id: scanTemplate || null });
      savedScanTemplate = scanTemplate;
      markSaved('scan');
      afterSaving = null;
      conflicts = (await request<{ categories: Record<string, number> }>('GET', '/categories/scan-conflicts')).categories ?? {};
      saved = '扫码模板已保存。';
    } catch (err) {
      error = messageOf(err);
    }
  }

  // What saving the label templates as listed would do, to warn before
  // they tie.
  async function checkLabelTemplates() {
    labelAfterSaving = null;
    if (!labelsChanged) return;
    try {
      const q = `category_id=${encodeURIComponent(id)}&label_template_ids=${encodeURIComponent(labelList.join(','))}`;
      labelAfterSaving = (await request<{ categories: Record<string, number> }>('GET', `/categories/label-conflicts?${q}`)).categories ?? {};
    } catch (err) {
      error = messageOf(err);
    }
  }

  function changeLabels(next: string[]) {
    labelList = next;
    void checkLabelTemplates();
  }

  function moveLabel(i: number, by: number) {
    const next = [...labelList];
    [next[i], next[i + by]] = [next[i + by]!, next[i]!];
    changeLabels(next);
  }

  async function saveLabelTemplates(event: SubmitEvent) {
    event.preventDefault();
    error = saved = '';
    try {
      await request('PUT', `/categories/${encodeURIComponent(id)}/label-template`, { label_template_ids: labelList });
      savedLabelList = [...labelList];
      markSaved('labels');
      labelAfterSaving = null;
      labelConflicts = (await request<{ categories: Record<string, number> }>('GET', '/categories/label-conflicts')).categories ?? {};
      saved = '标签模板已保存。';
    } catch (err) {
      error = messageOf(err);
    }
  }

  function moveVendor(i: number, by: number) {
    const next = [...vendorList];
    [next[i], next[i + by]] = [next[i + by]!, next[i]!];
    vendorList = next;
  }

  async function saveVendors(event: SubmitEvent) {
    event.preventDefault();
    error = saved = '';
    try {
      const res = await request<{ category: Category }>('PUT', `/categories/${encodeURIComponent(id)}/vendors`, { vendor_ids: vendorList });
      vendorList = [...(res.category.vendor_ids ?? [])];
      markSaved('vendors');
      saved = '供应商已保存。';
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function saveLinks(event: SubmitEvent) {
    event.preventDefault();
    error = saved = '';
    try {
      const res = await request<{ category: Category; link_warnings?: LinkWarning[] }>('PUT', `/categories/${encodeURIComponent(id)}/links`, {
        implies: impliesList,
        included_by: includedList,
      });
      impliesList = [...(res.category.implies ?? [])];
      includedList = [...(res.category.included_by ?? [])];
      linkWarnings = res.link_warnings ?? [];
      markSaved('links');
      saved = '关联已保存。';
      // The totals they make, and the flags, may have moved.
      categories = (await request<{ categories: Category[] }>('GET', '/categories')).categories ?? [];
      const level = await request<{ active_count: number; total?: number }>('GET', `/categories/${encodeURIComponent(id)}`);
      activeCount = level.active_count;
      total = level.total ?? null;
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function saveHooks(event: SubmitEvent) {
    event.preventDefault();
    error = saved = '';
    const chosen = hooks.filter((a) => offered[a.id]?.on).map((a) => ({ hook_id: a.id, cascades: offered[a.id]!.cascades }));
    try {
      await request('PUT', `/categories/${encodeURIComponent(id)}/hooks`, { hooks: chosen });
      markSaved('hooks');
      saved = '钩子已保存。';
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function saveScopes(event: SubmitEvent) {
    event.preventDefault();
    error = saved = '';
    try {
      scopeIds = (await request<{ scope_ids: string[] }>('PUT', `/categories/${encodeURIComponent(id)}/scopes`, { scope_ids: scopeIds })).scope_ids ?? [];
      markSaved('scopes');
      saved = '权限范围已保存。';
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    saved = '';
    busy = true;
    // The API reads a missing parent as "move to the top", so always send it.
    const body = {
      name,
      parent_id: parentId || null,
      color_hex: color,
      is_consumable: consumable,
      is_lendable: lendable,
      is_running_low: consumable && runningLow,
      unit: consumable ? unit.trim() : '',
      low_stock_threshold: consumable && threshold ? threshold : null,
    };
    try {
      if (isNew) {
        const res = await request<{ category: Category }>('POST', '/categories', body);
        navigate(`/categories/${encodeURIComponent(res.category.id)}`, true);
      } else {
        await request('PUT', `/categories/${encodeURIComponent(id)}`, body);
        saved = '已保存。';
        await load();
      }
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  // Flags or clears the category by hand, which needs only assets.write.
  async function setRunningLow(low: boolean) {
    error = '';
    saved = '';
    flagging = true;
    try {
      await request('PUT', `/categories/${encodeURIComponent(id)}/running-low`, { running_low: low });
      saved = low ? '已标记为库存偏低。' : '已标记为已补货。';
      await load();
    } catch (err) {
      error = messageOf(err);
    } finally {
      flagging = false;
    }
  }

  // A copy beside it, as saved: settings, fields, suggestions, hooks,
  // scopes and templates, but not its subcategories or assets.
  let duplicating = $state(false);
  async function duplicate() {
    error = '';
    duplicating = true;
    try {
      const res = await request<{ category: Category }>('POST', `/categories/${encodeURIComponent(id)}/clone`);
      navigate(`/categories/${encodeURIComponent(res.category.id)}`);
    } catch (err) {
      error = messageOf(err);
    } finally {
      duplicating = false;
    }
  }

  async function remove() {
    try {
      await request('DELETE', `/categories/${encodeURIComponent(id)}`);
      navigate('/categories');
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function assign(event: SubmitEvent) {
    event.preventDefault();
    if (!newFieldId) return;
    error = '';
    try {
      await request('POST', `/categories/${encodeURIComponent(id)}/fields`, { field_id: newFieldId, is_required: newRequired });
      newFieldId = '';
      newRequired = false;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function unassign(fieldId: string) {
    error = '';
    try {
      await request('DELETE', `/categories/${encodeURIComponent(id)}/fields/${encodeURIComponent(fieldId)}`);
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<nav aria-label="面包屑导航" class="mb-2 text-sm">
  <a class="underline" href="/categories">分类</a>
  {#each category ? ancestry(categories, id).slice(0, -1) : [] as a (a.id)}
    <span aria-hidden="true" class="mx-1 text-zinc-400">/</span><a class="underline" href="/categories/{encodeURIComponent(a.id)}">{a.name}</a>
  {/each}
</nav>

<div class="mb-4 flex flex-wrap items-end justify-between gap-4">
  <div>
    <div class="flex items-center gap-1">
      <h1 class="flex items-center gap-3 text-3xl font-bold">
        {#if isNew}新建分类{:else if category}<span aria-hidden="true" class="inline-block h-6 w-6 shrink-0 rounded-full border-2 border-zinc-900 dark:border-zinc-300" style="background-color: {category.color_hex}"></span>{category.name}{:else}分类{/if}
      </h1>
      {#if category && !isNew}<FavoriteStar kind="category" id={category.id} name={category.name} />{/if}
    </div>
    {#if category && assetCount !== null}
      <p class="mt-1 text-sm text-zinc-600 dark:text-zinc-400">{assetCount === 0 ? '此分类中还没有资产。' : `此处有 ${assetCount} 个资产。`}</p>
    {/if}
  </div>
  {#if category && assetCount !== null}
    <div class="flex flex-wrap gap-2">
      {#if assetCount > 0}<a class="btn-secondary" href="/assets?category={encodeURIComponent(id)}">查看其 {assetCount} 个资产</a>{/if}
      {#if assetCount > 0}<a class="btn-secondary" href="/assets/graph?category={encodeURIComponent(id)}">图谱</a>{/if}
      {#if session.can('assets.write') && !isSystem}<a class="btn-secondary" href="/assets/new?category={encodeURIComponent(id)}">添加资产</a>{/if}
    </div>
  {/if}
</div>
<ErrorMessage {error} />
{#if saved}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{saved}</p>{/if}
{#if unsaved.length}
  <p class="mb-2 text-sm text-amber-900 dark:text-amber-200">
    <span aria-hidden="true">⚠ </span>尚未保存：{unsaved.map((k) => sectionNames[k]).join('、')}。页面每个部分都有自己的保存按钮。
  </p>
{/if}

{#snippet stockFields()}
  <fieldset class="space-y-2">
    <legend class="label">库存</legend>
    <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={consumable} /> 可计数（消耗品）</label>
    <label class="flex items-center gap-2 text-sm" class:opacity-50={!consumable}>
      <input type="checkbox" bind:checked={runningLow} disabled={!consumable} aria-describedby="low-help" /> 库存偏低
    </label>
    <p id="low-help" class="text-xs text-zinc-600 dark:text-zinc-400">只有可计数分类可以标记库存偏低。</p>
    <div>
      <label class="label" for="cat-unit" class:opacity-50={!consumable}>单位（可选）</label>
      <input id="cat-unit" class="input w-32" maxlength="32" placeholder="g" disabled={!consumable} aria-describedby="unit-help" bind:value={unit} />
      <p id="unit-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        按重量而非件数计量：汇总其资产以该单位记录的数量，例如以 g 计的耗材；阈值也使用该单位。留空则按件计数。
      </p>
    </div>
    <div>
      <label class="label" for="cat-threshold" class:opacity-50={!consumable}>低库存阈值（可选）</label>
      <input id="cat-threshold" class="input w-32" type="number" min="1" step="1" disabled={!consumable} aria-describedby="threshold-help" bind:value={threshold} />
      <p id="threshold-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        当此处及其子分类中的活跃资产少于该数量时自动标记，足够后自动取消标记。
      </p>
    </div>
  </fieldset>
  <fieldset class="space-y-1">
    <legend class="label">借出</legend>
    <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={lendable} aria-describedby="lend-help" /> 可借出</label>
    <p id="lend-help" class="text-xs text-zinc-600 dark:text-zinc-400">该分类及其子分类中的资产可以借给成员。</p>
  </fieldset>
{/snippet}

{#snippet detailFields()}
  <div>
    <label class="label" for="cat-name">名称</label>
    <input id="cat-name" class="input" required bind:value={name} />
  </div>
  <div>
    <label class="label" for="cat-parent">上级分类</label>
    <select id="cat-parent" class="input" bind:value={parentId}>
      <option value="">无（顶级分类）</option>
      {#each parentChoices as row (row.category.id)}
        <option value={row.category.id}>{' '.repeat(row.depth * 3)}{row.category.name}</option>
      {/each}
    </select>
  </div>
  <div>
    <label class="label" for="cat-color">颜色</label>
    <div class="flex items-center gap-2">
      <input id="cat-color" type="color" class="h-11 w-14 rounded border-2 border-zinc-900 dark:border-zinc-400" bind:value={color} />
      <CategoryBadge category={{ id: 'preview', name: name || '预览', color_hex: color }} />
    </div>
  </div>
{/snippet}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">加载中…</p>
{:else if isNew}
  {#if canManage}
    <form class="card max-w-2xl space-y-4" onsubmit={save}>
      <div class="grid gap-4 sm:grid-cols-2">
        {@render detailFields()}
        {@render stockFields()}
      </div>
      <button type="submit" class="btn-primary" disabled={busy}>创建分类</button>
    </form>
  {/if}
{:else if category}
  <TabLinks label="分类页面分区" {tabs} />

  <div class="mt-6" id="tab-about" hidden={tab !== 'about'}>
    {#if canManage && !isSystem}
      <form class="card max-w-2xl space-y-4" aria-label="基本信息" onsubmit={save}>
        <div class="grid gap-4 sm:grid-cols-2">{@render detailFields()}</div>
        <div class="flex flex-wrap gap-2">
          <button type="submit" class="btn-primary" disabled={busy}>保存</button>
          <a class="btn-secondary" href="/categories/new?parent={encodeURIComponent(id)}">新建子分类</a>
          <button
            type="button"
            class="btn-secondary"
            disabled={duplicating || unsaved.length > 0}
            title={unsaved.length ? '请先保存更改：复制的是已保存的分类。' : '创建同级副本，不包含其子分类和资产'}
            onclick={duplicate}>复制</button
          >
          <ConfirmButton label="删除" question="删除此分类？其子分类将移到顶级分类。" onconfirm={remove} />
        </div>
      </form>
    {:else if isSystem}
      <p class="text-sm text-zinc-600 dark:text-zinc-400">未归入其他分类的资产使用的系统分类，不能重命名、移动或删除。</p>
    {:else}
      <p class="text-sm text-zinc-600 dark:text-zinc-400">{category.parent_id ? `位于 ${categoryName(category.parent_id)} 下。` : '位于顶级。'}</p>
    {/if}
  </div>

  <section class="mt-6" id="tab-fields" aria-labelledby="fields-heading" hidden={tab !== 'fields'}>
    <h2 id="fields-heading" class="mb-2 text-lg font-semibold">字段</h2>
    {#if effective.length === 0}
      <p class="text-sm text-zinc-600 dark:text-zinc-400">
        此分类中的资产尚未记录任何字段。{#if canManage && !allFields.length}{' '}请先在 <a class="underline" href="/fields">字段</a> 页面创建字段（例如序列号）。{/if}
      </p>
    {:else}
      <div class="data-table mb-4 max-w-3xl">
        <table>
          <thead>
            <tr>
              <th scope="col">字段</th>
              <th scope="col">必填</th>
              <th scope="col">来源</th>
              <th scope="col"><span class="sr-only">操作</span></th>
            </tr>
          </thead>
          <tbody>
            {#each effective as e (e.field.id)}
              {@const source = e.source_category_id ? byId.get(e.source_category_id) : undefined}
              <tr>
                <td><span class="font-semibold">{e.field.label}</span> <span class="font-mono text-xs text-zinc-600 dark:text-zinc-400">{e.field.key}</span></td>
                <td>{e.is_required ? '必填' : '可选'}</td>
                <td>
                  {#if e.source_category_id === id}此分类{:else if source}继承自 <CategoryBadge category={source} />{/if}
                </td>
                <td class="text-right">
                  {#if canManage && e.source_category_id === id}
                    <ConfirmButton label="移除" question="不再要求填写“{e.field.label}”？" onconfirm={() => unassign(e.field.id)} />
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}

    {#if canManage && unassigned.length}
      <form class="mt-4 flex flex-wrap items-end gap-3" onsubmit={assign}>
        <div>
          <label class="label" for="assign-field">添加字段</label>
          <select id="assign-field" class="input" bind:value={newFieldId}>
            <option value="">选择字段…</option>
            {#each unassigned as f (f.id)}
              <option value={f.id}>{f.label}</option>
            {/each}
          </select>
        </div>
        <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={newRequired} /> 必填</label>
        <button type="submit" class="btn-secondary" disabled={!newFieldId}>添加字段</button>
      </form>
      <p class="mt-2 text-xs text-zinc-600 dark:text-zinc-400">添加其他分类已提供给此分类的字段，会使其成为此分类自有字段；只要任一位置设为必填，即为必填。</p>
    {/if}
  </section>

  <div class="mt-6 max-w-2xl space-y-6" id="tab-stock" hidden={tab !== 'stock'}>
    {#if category.is_consumable}
      <section class="card" aria-labelledby="stock-heading">
        <h2 id="stock-heading" class="mb-1 text-lg font-semibold">库存</h2>
        <p class="text-sm">
          <strong>{category.is_running_low ? '库存偏低。' : '有库存。'}</strong>
          {#if category.unit}
            此处及其子分类{category.included_by?.length ? '以及其计入的分类' : ''}中合计 {amount(total ?? 0, category.unit)}，涉及 {activeCount === 1 ? '1 个活跃资产' : `${activeCount ?? 0} 个活跃资产`}{category.low_stock_threshold ? `；低于 ${amount(category.low_stock_threshold, category.unit)} 时自动标记` : ''}。
          {:else}
            此处及其子分类{category.included_by?.length ? '以及其计入的分类' : ''}中有 {activeCount === 1 ? '1 个活跃资产' : `${activeCount ?? 0} 个活跃资产`}{category.low_stock_threshold ? `；低于 ${category.low_stock_threshold} 时自动标记` : ''}。
          {/if}
        </p>
        {#if session.can('stock.record')}
          <div class="mt-3">
            {#if category.is_running_low}
              <button type="button" class="btn-secondary" disabled={flagging} onclick={() => setRunningLow(false)}>标记为已补货</button>
            {:else}
              <button type="button" class="btn-secondary" disabled={flagging} onclick={() => setRunningLow(true)}>标记为库存偏低</button>
            {/if}
          </div>
        {/if}
      </section>
    {/if}
    {#if canManage && !isSystem}
      <form class="card space-y-4" aria-label="库存与借出" onsubmit={save}>
        <div class="grid gap-4 sm:grid-cols-2">{@render stockFields()}</div>
        <button type="submit" class="btn-secondary" disabled={busy}>保存库存与借出设置</button>
      </form>
    {/if}
  </div>

  <div class="mt-6 max-w-2xl space-y-6" id="tab-labels" hidden={tab !== 'labels'}>
    {#if (labelConflicts[id] ?? 0) > 0}
      <p class="rounded border border-amber-400 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-600 dark:bg-amber-950 dark:text-amber-100" role="note">
        <span aria-hidden="true">⚠</span>
        此处有 {labelConflicts[id] === 1 ? '1 个资产' : `${labelConflicts[id]} 个资产`}使用的标签模板由距离相同的分类并列选中。<a class="underline" href="/assets?conflict=label_template">查看是哪些</a>，并在其中一个分类上指定模板以确定。
      </p>
    {/if}
    {#if (canManage && labelTemplates.length) || canSpool}
      <section aria-labelledby="labels-heading">
        <h2 id="labels-heading" class="mb-1 text-lg font-semibold">标签</h2>
        {#if canManage && labelTemplates.length}
          <p class="mb-2 text-sm text-zinc-600 dark:text-zinc-400">
            其资产及其子分类中的资产加入打印队列时使用的模板，除非资产自行选择。标签会选用第一个适配目标打印机的模板，因此同一标签可以有多种尺寸。
          </p>
          <form class="mb-4 space-y-2" aria-label="标签模板" onsubmit={saveLabelTemplates}>
            {#if labelList.length}
              <ol class="space-y-1 text-sm">
                {#each labelList as tid, i (tid)}
                  <li class="flex flex-wrap items-center gap-2">
                    <span class="min-w-48">{i + 1}. {templateName(tid)}</span>
                    <button type="button" class="btn-secondary" aria-label="上移 {templateName(tid)}" disabled={i === 0} onclick={() => moveLabel(i, -1)}>↑</button>
                    <button type="button" class="btn-secondary" aria-label="下移 {templateName(tid)}" disabled={i === labelList.length - 1} onclick={() => moveLabel(i, 1)}>↓</button>
                    <button type="button" class="btn-secondary" aria-label="移除 {templateName(tid)}" onclick={() => changeLabels(labelList.filter((x) => x !== tid))}>移除</button>
                  </li>
                {/each}
              </ol>
            {:else}
              <p class="text-sm text-zinc-600 dark:text-zinc-400">无：若上级分类指定了模板，则沿用上级。</p>
            {/if}
            <div class="flex flex-wrap items-end gap-2">
              <div>
                <label class="label" for="label-template-add">添加模板</label>
                <select id="label-template-add" class="input" bind:value={adding}>
                  <option value="">请选择</option>
                  {#each labelTemplates.filter((t) => !labelList.includes(t.id)) as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
                </select>
              </div>
              <button type="button" class="btn-secondary" disabled={!adding} onclick={() => { changeLabels([...labelList, adding]); adding = ''; }}>添加</button>
              <button type="submit" class="btn-secondary" disabled={!labelsChanged}>保存标签模板</button>
            </div>
          </form>
          {#if newLabelTies.length}
            <p class="mb-4 text-sm text-amber-800 dark:text-amber-300" role="alert">
              <span aria-hidden="true">⚠</span>
              保存后会使 {newLabelTies.filter((c) => c !== id).map(categoryName).join('、') || '此分类'} 与此分类在某些资产上并列：这些资产将按分类深度、大小或创建时间选择模板。
            </p>
          {/if}
        {/if}
        {#if canSpool}
          <div class="flex flex-wrap items-center gap-3">
            <AddToSpool what={() => ({ category_id: id, subcategories: withSubcategories })} label="把其资产加入打印队列" />
            <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={withSubcategories} /> 包含其子分类的资产</label>
          </div>
        {/if}
      </section>
    {/if}
  </div>

  {#if !isSystem}
    <div class="mt-6" id="tab-icon" hidden={tab !== 'icon'}>
      <CategoryIconSection {category} {categories} bind:unsaved={iconUnsaved} />
    </div>
  {/if}

  <div class="mt-6 max-w-2xl space-y-8" id="tab-links" hidden={tab !== 'links'}>
    {#if canManage && relationTypes.length}
      <section aria-labelledby="relations-heading">
        <h2 id="relations-heading" class="mb-1 text-lg font-semibold">建议关联</h2>
        <p class="mb-2 text-sm text-zinc-600 dark:text-zinc-400">将其资产及其子分类中的资产关联到其他资产时优先提供。</p>
        <form class="space-y-2" onsubmit={saveSuggestions}>
          {#each relationTypes as t (t.id)}
            <label class="flex items-center gap-2 text-sm">
              <input type="checkbox" value={t.id} bind:group={suggested} /> {t.is_symmetric ? relationLabel(t.name) : `${relationLabel(t.name)} / ${relationLabel(t.inverse_name)}`}
            </label>
          {/each}
          <button type="submit" class="btn-secondary">保存建议</button>
        </form>
      </section>
    {/if}
    {#if (conflicts[id] ?? 0) > 0}
      <p class="rounded border border-amber-400 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-600 dark:bg-amber-950 dark:text-amber-100" role="note">
        <span aria-hidden="true">⚠</span>
        此处有 {conflicts[id] === 1 ? '1 个资产' : `${conflicts[id]} 个资产`}显示的扫码模板由距离相同的分类并列选中。<a class="underline" href="/assets?conflict=scan_template">查看是哪些</a>，并在其中一个分类上指定模板以确定。
      </p>
    {/if}
    {#if canManage && scanTemplates.length}
      <section aria-labelledby="scan-template-heading">
        <h2 id="scan-template-heading" class="mb-1 text-lg font-semibold">扫码模板</h2>
        <p class="mb-2 text-sm text-zinc-600 dark:text-zinc-400">扫描其资产及其子分类中的资产时显示的内容，除非资产自行选择。</p>
        <form class="flex flex-wrap items-end gap-2" onsubmit={saveScanTemplate}>
          <div>
            <label class="label" for="scan-template">显示</label>
            <select id="scan-template" class="input" bind:value={scanTemplate} onchange={checkScanTemplate}>
              <option value="">沿用上级分类或默认</option>
              {#each scanTemplates as t (t.id)}<option value={t.id}>{t.name}{t.default ? '（默认）' : ''}</option>{/each}
            </select>
          </div>
          <button type="submit" class="btn-secondary" disabled={scanTemplate === savedScanTemplate}>保存扫码模板</button>
        </form>
        {#if newTies.length}
          <p class="mt-2 text-sm text-amber-800 dark:text-amber-300" role="alert">
            <span aria-hidden="true">⚠</span>
            保存后会使 {newTies.filter((c) => c !== id).map(categoryName).join('、') || '此分类'} 与此分类在某些资产上并列：这些资产将按分类深度、大小或创建时间选择模板。
          </p>
        {/if}
      </section>
    {/if}
    {#if canManage && hooks.length}
      <section aria-labelledby="hooks-heading">
        <h2 id="hooks-heading" class="mb-1 text-lg font-semibold">钩子</h2>
        <p class="mb-2 text-sm text-zinc-600 dark:text-zinc-400">其资产上提供的按钮，例如“识别”。<a class="underline" href="/hooks">定义钩子</a>。</p>
        <form class="space-y-2" onsubmit={saveHooks}>
          {#each hooks as a (a.id)}
            <div class="flex flex-wrap items-center gap-4 text-sm">
              <label class="flex min-w-48 items-center gap-2"><input type="checkbox" bind:checked={offered[a.id]!.on} /> {a.label}</label>
              {#if offered[a.id]?.on}
                <label class="flex items-center gap-2"><input type="checkbox" bind:checked={offered[a.id]!.cascades} /> 也应用到其子分类的资产</label>
              {/if}
            </div>
          {/each}
          <button type="submit" class="btn-secondary">保存钩子</button>
        </form>
      </section>
    {/if}
  </div>

  {#if !isSystem && ((canManage && vendors.length) || vendorList.length)}
    <section class="mt-6 max-w-2xl" id="tab-vendors" aria-labelledby="vendors-heading" hidden={tab !== 'vendors'}>
      <h2 id="vendors-heading" class="mb-1 text-lg font-semibold">供应商</h2>
      <p class="mb-2 text-sm text-zinc-600 dark:text-zinc-400">
        从哪些供应商采购，按优先顺序排列。库存偏低时，首页会提供向他们重新订购的入口。
      </p>
      {#if canManage}
        <form class="space-y-2" aria-label="优先供应商" onsubmit={saveVendors}>
          {#if vendorList.length}
            <ol class="space-y-1 text-sm">
              {#each vendorList as vid, i (vid)}
                <li class="flex flex-wrap items-center gap-2">
                  <span class="min-w-48">{i + 1}. <a class="underline" href="/vendors/{encodeURIComponent(vid)}">{vendorName(vid)}</a></span>
                  <button type="button" class="btn-secondary" aria-label="上移 {vendorName(vid)}" disabled={i === 0} onclick={() => moveVendor(i, -1)}>↑</button>
                  <button type="button" class="btn-secondary" aria-label="下移 {vendorName(vid)}" disabled={i === vendorList.length - 1} onclick={() => moveVendor(i, 1)}>↓</button>
                  <button type="button" class="btn-secondary" aria-label="移除 {vendorName(vid)}" onclick={() => (vendorList = vendorList.filter((x) => x !== vid))}>移除</button>
                </li>
              {/each}
            </ol>
          {:else}
            <p class="text-sm text-zinc-600 dark:text-zinc-400">暂无。</p>
          {/if}
          <div class="flex flex-wrap items-end gap-2">
            <div>
              <label class="label" for="vendor-add">添加供应商</label>
              <select id="vendor-add" class="input" bind:value={addingVendor}>
                <option value="">请选择</option>
                {#each vendors.filter((v) => !vendorList.includes(v.id)) as v (v.id)}<option value={v.id}>{v.name}</option>{/each}
              </select>
            </div>
            <button type="button" class="btn-secondary" disabled={!addingVendor} onclick={() => { vendorList = [...vendorList, addingVendor]; addingVendor = ''; }}>添加供应商</button>
            <button type="submit" class="btn-secondary" disabled={!unsaved.includes('vendors')}>保存供应商</button>
          </div>
        </form>
      {:else}
        <ol class="space-y-1 text-sm">
          {#each vendorList as vid, i (vid)}
            {@const v = vendorOf(vid)}
            <li class="flex flex-wrap items-center gap-x-3">
              <span>{i + 1}. <a class="inline-flex min-h-11 items-center underline" href="/vendors/{encodeURIComponent(vid)}">{vendorName(vid)}</a></span>
              {#if v?.website}{@const r = reorderHref(v)}<a class="inline-flex min-h-11 items-center underline" href={r.href} rel="noopener noreferrer" target="_blank">{siteName(v.website)}</a>{/if}
            </li>
          {/each}
        </ol>
      {/if}
    </section>
  {/if}

  {#if !isSystem && (canManage || impliesList.length || includedList.length)}
    <section class="mt-6 max-w-2xl space-y-4" id="tab-counts" aria-labelledby="counts-heading" hidden={tab !== 'counts'}>
      <div>
        <h2 id="counts-heading" class="mb-1 text-lg font-semibold">计入</h2>
        <p class="text-sm text-zinc-600 dark:text-zinc-400">
          其资产及其子分类中的资产也可以计入任意位置的其他分类，用于合计、阈值、筛选和报表：多个位置存放的库存作为一个池计算。其他属性不会随之继承：不包含权限范围、字段或模板。<a class="underline" href="/help/stock">了解池的工作方式</a>。
        </p>
      </div>
      {#each linkWarnings as w (w.category_id + w.implied_id)}
        <p class="rounded border border-amber-400 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-600 dark:bg-amber-950 dark:text-amber-100" role="note">
          <span aria-hidden="true">⚠ </span>{w.message}
        </p>
      {/each}
      {#snippet linkList(label: string, list: string[], remove: (cid: string) => void)}
        {#if list.length}
          <ul class="space-y-1 text-sm" aria-label={label}>
            {#each list as cid (cid)}
              <li class="flex flex-wrap items-center gap-2">
                <a class="inline-flex min-h-11 min-w-48 items-center underline" href="/categories/{encodeURIComponent(cid)}">{pathOf(cid)}</a>
                {#if canManage}<button type="button" class="btn-secondary" aria-label="从「{label}」中移除 {pathOf(cid)}" onclick={() => remove(cid)}>移除</button>{/if}
              </li>
            {/each}
          </ul>
        {:else}
          <p class="text-sm text-zinc-600 dark:text-zinc-400">无。</p>
        {/if}
      {/snippet}
      <form class="space-y-4" aria-label="计入范围" onsubmit={saveLinks}>
        <fieldset class="space-y-2">
          <legend class="label">还计入…</legend>
          <p class="text-xs text-zinc-600 dark:text-zinc-400">其资产还会计入的分类，例如“M5 螺栓”池。</p>
          {@render linkList('还计入', impliesList, (cid) => (impliesList = impliesList.filter((x) => x !== cid)))}
          {#if canManage}
            <div class="flex flex-wrap items-end gap-2">
              <div>
                <label class="label" for="implies-add">添加它计入的分类</label>
                <select id="implies-add" class="input" bind:value={addingImplied}>
                  <option value="">请选择</option>
                  {#each impliedChoices as c (c.id)}<option value={c.id}>{pathOf(c.id)}</option>{/each}
                </select>
              </div>
              <button type="button" class="btn-secondary" disabled={!addingImplied} onclick={() => { impliesList = [...impliesList, addingImplied]; addingImplied = ''; }}>添加</button>
            </div>
          {/if}
        </fieldset>
        <fieldset class="space-y-2">
          <legend class="label">还包含…</legend>
          <p class="text-xs text-zinc-600 dark:text-zinc-400">其资产也会计入此分类的分类，例如库存所在的每个位置。</p>
          {@render linkList('还包含', includedList, (cid) => (includedList = includedList.filter((x) => x !== cid)))}
          {#if canManage}
            <div class="flex flex-wrap items-end gap-2">
              <div>
                <label class="label" for="includes-add">添加它包含的分类</label>
                <select id="includes-add" class="input" bind:value={addingIncluded}>
                  <option value="">请选择</option>
                  {#each includedChoices as c (c.id)}<option value={c.id}>{pathOf(c.id)}</option>{/each}
                </select>
              </div>
              <button type="button" class="btn-secondary" disabled={!addingIncluded} onclick={() => { includedList = [...includedList, addingIncluded]; addingIncluded = ''; }}>添加</button>
            </div>
          {/if}
        </fieldset>
        {#if canManage}<button type="submit" class="btn-secondary" disabled={!unsaved.includes('links')}>保存关联</button>{/if}
      </form>
    </section>
  {/if}

  {#if canManage || category.effective_review?.enabled}
    <div id="tab-review" hidden={tab !== 'review'}>
      <CategoryReviewSection
        {category}
        {categories}
        {canManage}
        onsaved={(c) => {
          categories = categories.map((x) => (x.id === c.id ? c : x));
          saved = '审核设置已保存。';
        }}
      />
    </div>
  {/if}

  {#if !isSystem && contracts.length}
    <section class="mt-6 max-w-2xl" id="tab-contracts" aria-labelledby="contracts-heading" hidden={tab !== 'contracts'}>
      <h2 id="contracts-heading" class="mb-1 text-lg font-semibold">合同</h2>
      <p class="mb-2 text-sm text-zinc-600 dark:text-zinc-400">提及此分类的合同，覆盖其资产以及下级分类的资产。</p>
      <ul class="space-y-1 text-sm" aria-label="提及此分类的合同">
        {#each contracts as c (c.id)}
          <li class="flex flex-wrap items-center gap-x-3">
            <a class="inline-flex min-h-11 items-center underline" href="/contracts/{encodeURIComponent(c.id)}">{c.name}</a>
            <span class={contractEnded(c) ? 'text-zinc-600 dark:text-zinc-400' : ''}>{kindLabel(c.kind)}: {coverSentence(c)}</span>
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  {#if !isSystem}
    <!-- What vendors sell of it, one preferred for the running-low list (docs/vendors.md#catalogs). -->
    <div class="mt-6 max-w-2xl" id="tab-catalog" hidden={tab !== 'catalog'}>
      <CatalogPanel category={{ id, name: category.name }} canAdd={session.can('vendors.manage')} onchange={(done) => (saved = done)} />
    </div>
    <div class="mt-6 max-w-2xl" id="tab-attachments" hidden={tab !== 'attachments'}>
      {#key attachedByComments}<AttachmentsPanel owner="category" ownerId={id} ownerName={category.name} canEdit={canManage} onchange={(done) => (saved = done)} />{/key}
    </div>
    <div class="mt-6 max-w-2xl" id="tab-comments" hidden={tab !== 'comments'}>
      <!-- Its own, then its ancestors', nearest first (docs/comments.md); writing is checked in its scopes. -->
      <CommentsPanel
        id="comments"
        path="/categories/{encodeURIComponent(id)}/comments"
        uploadPath={session.can('comments.write') ? `/categories/${encodeURIComponent(id)}/comments/attachments` : undefined}
        canWrite={session.can('comments.write')}
        own="此分类的"
        onchange={(done) => (saved = done)}
        onattached={() => attachedByComments++}
      />
    </div>
  {/if}

  {#if canSeeScopes && scopes.length}
    <section class="mt-6 max-w-2xl" id="tab-scopes" aria-labelledby="scopes-heading" hidden={tab !== 'scopes'}>
      <h2 id="scopes-heading" class="mb-1 text-lg font-semibold">谁可以看到其资产</h2>
      <p class="mb-2 text-sm text-zinc-600 dark:text-zinc-400">
        其资产及其子分类中的资产属于勾选的权限范围，在这些范围内拥有权限的角色可操作这些资产。勾选 <strong>public</strong> 后任何人都可以看到，即使未登录，例如扫描标签时。未属于任何范围的资产属于 <span class="font-mono">default</span>。
      </p>
      <form class="space-y-2" onsubmit={saveScopes}>
        {#each scopes as s (s.id)}
          <label class="flex items-center gap-2 text-sm">
            <input type="checkbox" value={s.id} bind:group={scopeIds} disabled={!canScope} /> <span class="font-mono">{s.name}</span>{#if s.name === 'public'}<span class="text-zinc-600 dark:text-zinc-400">：任何人，即使未登录</span>{/if}
          </label>
        {/each}
        {#if canScope}<button type="submit" class="btn-secondary">保存权限范围</button>{/if}
      </form>
    </section>
  {/if}
{/if}
