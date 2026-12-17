<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { renderMarkdown } from '../../lib/markdown';
  import type { AssetWithDetails, Category, Contract, PurchaseOrder, Scope, Vendor, VendorContact } from '../../lib/models';
  import { contractEnded, coverageText, kindLabel } from '../../lib/contracts';
  import { moneyText, stateLabel } from '../../lib/orders';
  import { priceText } from '../../lib/purchases';
  import { actorName } from '../../lib/people';
  import { DEFAULT_SCOPE } from '../../lib/permissions';
  import { navigate, router } from '../../lib/router.svelte';
  import { session } from '../../lib/session.svelte';
  import { currentTab } from '../../lib/tabs';
  import { describeVendorChange, describeVendorEvent, telHref, websiteHref, type VendorEvent } from '../../lib/vendors';
  import AttachmentsPanel from '../../components/AttachmentsPanel.svelte';
  import CatalogPanel from '../../components/CatalogPanel.svelte';
  import CategoryBadge from '../../components/CategoryBadge.svelte';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import TabLinks from '../../components/TabLinks.svelte';

  // /vendors/new and /vendors/:id (docs/vendors.md)
  let { params }: { params: Record<string, string> } = $props();

  // The app remounts the page when the path changes, so these never change.
  const id = untrack(() => params.id ?? '');
  const isNew = !id;

  let vendor = $state<Vendor | null>(null);
  // Whether the requester may change this vendor: vendors.manage in its scopes.
  let canManage = $state(false);
  // The categories that name it among the vendors they are bought from.
  let usedBy = $state<Category[]>([]);
  // The assets bought from it that the requester may read (#218).
  let bought = $state<AssetWithDetails[]>([]);
  // The contracts with it that the requester may see (#221).
  let contracts = $state<Contract[]>([]);
  // The purchase orders to it (#222).
  let orders = $state<PurchaseOrder[]>([]);
  // Scopes (docs/access.md): those who manage users, categories or vendors
  // see them; changing them takes vendors.manage in the scopes it ends up in.
  const canSeeScopes = $derived(session.canAny('users.manage', 'categories.manage', 'vendors.manage'));
  let scopes = $state<Scope[]>([]);
  let scopeIds = $state<string[]>([]);
  let history = $state<VendorEvent[]>([]);
  let olderHistory = $state(false);
  let loading = $state(true);
  let error = $state('');
  let saved = $state('');
  let busy = $state(false);
  // Whether its details show as a form, to change them.
  let editing = $state(isNew);

  // The form. Each contact has a key of its own while on the page, since
  // those not saved yet have no ID.
  type DraftContact = VendorContact & { key: string };
  let name = $state('');
  let website = $state('');
  let accountNumber = $state('');
  let address = $state('');
  let notes = $state('');
  let contacts = $state<DraftContact[]>([]);
  let nextKey = 0;
  const draft = (c: VendorContact): DraftContact => ({ ...c, key: c.id ?? `new-${nextKey++}` });

  onMount(() => {
    void load();
    window.addEventListener('beforeunload', warnUnsaved);
    return () => window.removeEventListener('beforeunload', warnUnsaved);
  });

  // The page saves in two places; what each held when loaded or last saved,
  // to say which have changes not saved, and warn before leaving.
  const sectionNames: Record<string, string> = { details: '详情', scopes: '谁可以查看' };
  const formState = () => JSON.stringify([name, website, accountNumber, address, notes, contacts.map(({ key: _key, ...c }) => c)]);
  let savedAs = $state<Record<string, string>>({});
  const sectionState = $derived<Record<string, string>>({
    // Its details count only while they show as a form.
    details: editing ? formState() : (savedAs.details ?? ''),
    scopes: JSON.stringify([...scopeIds].sort()),
  });
  const unsaved = $derived(isNew ? [] : Object.keys(savedAs).filter((k) => savedAs[k] !== sectionState[k]));

  // The page in tabs (#161), kept in the address. All stay on the page,
  // hidden but for one, so changes not saved in one survive looking at
  // another.
  const tabOf: Record<string, string> = { details: 'details', scopes: 'scopes' };
  const tabs = $derived.by(() => {
    const all = [
      { key: 'details', label: '详情', on: true },
      { key: 'catalog', label: '采购目录', on: !isNew },
      { key: 'assets', label: '资产', on: !isNew },
      { key: 'contracts', label: '合同', on: !isNew },
      { key: 'orders', label: '订单', on: !isNew },
      { key: 'attachments', label: '附件', on: true },
      { key: 'history', label: '历史记录', on: true },
      { key: 'scopes', label: '谁可以查看', on: canSeeScopes && scopes.length > 0 },
    ];
    const changed = new Set(unsaved.map((k) => tabOf[k]));
    return all.filter((t) => t.on).map((t) => ({ key: t.key, label: changed.has(t.key) ? `${t.label}（未保存）` : t.label }));
  });
  const tab = $derived(currentTab(router.search, tabs.map((t) => t.key)));

  function warnUnsaved(event: BeforeUnloadEvent) {
    if (unsaved.length) event.preventDefault();
  }

  // Fills the form from the vendor as saved.
  function fill(v: Vendor) {
    name = v.name;
    website = v.website;
    accountNumber = v.account_number;
    address = v.address;
    notes = v.notes;
    contacts = (v.contacts ?? []).map(draft);
    scopeIds = [...(v.scope_ids ?? [])];
  }

  function markSaved(...keys: string[]) {
    for (const k of keys) savedAs[k] = sectionState[k]!;
  }

  async function load() {
    error = '';
    try {
      if (canSeeScopes) {
        // Public goes on vendors; default cannot.
        scopes = await request<{ scopes: Scope[] }>('GET', '/scopes')
          .then((r) => (r.scopes ?? []).filter((s) => s.name !== DEFAULT_SCOPE))
          .catch(() => []);
      }
      if (isNew) return;
      const r = await request<{ vendor: Vendor; can_manage: boolean }>('GET', `/vendors/${encodeURIComponent(id)}`);
      vendor = r.vendor;
      canManage = r.can_manage;
      fill(r.vendor);
      usedBy = await request<{ categories: Category[] }>('GET', '/categories')
        .then((c) => (c.categories ?? []).filter((x) => x.vendor_ids?.includes(id)).sort((a, b) => a.name.localeCompare(b.name)))
        .catch(() => []);
      bought = await request<{ assets: AssetWithDetails[] }>('GET', `/assets?vendor_id=${encodeURIComponent(id)}`)
        .then((a) => (a.assets ?? []).sort((x, y) => x.asset.name.localeCompare(y.asset.name)))
        .catch(() => []);
      contracts = await request<{ contracts: Contract[] }>('GET', `/contracts?vendor_id=${encodeURIComponent(id)}`)
        .then((c) => c.contracts ?? [])
        .catch(() => []);
      orders = await request<{ orders: PurchaseOrder[] }>('GET', `/purchase-orders?vendor_id=${encodeURIComponent(id)}`)
        .then((o) => o.orders ?? [])
        .catch(() => []);
      await loadHistory();
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
      // As loaded, each part is as saved.
      if (!isNew) {
        savedAs.details = formState();
        markSaved('scopes');
      }
    }
  }

  // Loads the newest page of history, or with before, the page older than it.
  async function loadHistory(before?: string) {
    const query = before ? `?before=${encodeURIComponent(before)}` : '';
    const page = await request<{ events: VendorEvent[]; more: boolean }>('GET', `/vendors/${encodeURIComponent(id)}/history${query}`);
    history = before ? [...history, ...(page.events ?? [])] : (page.events ?? []);
    olderHistory = page.more;
  }

  async function showOlder() {
    error = '';
    try {
      await loadHistory(history[history.length - 1]?.id);
    } catch (err) {
      error = messageOf(err);
    }
  }

  // The vendor as the API takes it: everything, since saving replaces it.
  function body(from: { details: boolean; scopes: boolean }) {
    const v = vendor;
    const details = from.details || !v
      ? { name: name.trim(), website: website.trim(), account_number: accountNumber.trim(), address, notes, contacts: contacts.map(({ key: _key, ...c }) => c) }
      : { name: v.name, website: v.website, account_number: v.account_number, address: v.address, notes: v.notes, contacts: v.contacts };
    // Those who do not see scopes leave them as they are.
    return canSeeScopes ? { ...details, scope_ids: from.scopes || !v ? scopeIds : v.scope_ids } : details;
  }

  async function saveDetails(event: SubmitEvent) {
    event.preventDefault();
    error = saved = '';
    busy = true;
    try {
      if (isNew) {
        const res = await request<{ vendor: Vendor }>('POST', '/vendors', body({ details: true, scopes: true }));
        navigate(`/vendors/${encodeURIComponent(res.vendor.id)}`, true);
        return;
      }
      const res = await request<{ vendor: Vendor }>('PUT', `/vendors/${encodeURIComponent(id)}`, body({ details: true, scopes: false }));
      vendor = res.vendor;
      const keptScopes = scopeIds;
      fill(res.vendor);
      // Scopes ticked but not saved stay ticked.
      scopeIds = keptScopes;
      editing = false;
      savedAs.details = formState();
      saved = '已保存。';
      await loadHistory().catch(() => {});
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  async function saveScopes(event: SubmitEvent) {
    event.preventDefault();
    error = saved = '';
    try {
      vendor = (await request<{ vendor: Vendor }>('PUT', `/vendors/${encodeURIComponent(id)}`, body({ details: false, scopes: true }))).vendor;
      scopeIds = [...(vendor.scope_ids ?? [])];
      markSaved('scopes');
      saved = '权限范围已保存。';
      await loadHistory().catch(() => {});
    } catch (err) {
      error = messageOf(err);
    }
  }

  function edit() {
    if (vendor) {
      const keptScopes = scopeIds;
      fill(vendor);
      scopeIds = keptScopes;
    }
    editing = true;
    savedAs.details = formState();
  }

  function cancel() {
    editing = false;
  }

  function addContact() {
    contacts = [...contacts, draft({ name: '', role: '', email: '', phone: '' })];
  }

  function moveContact(i: number, by: number) {
    const next = [...contacts];
    [next[i], next[i + by]] = [next[i + by]!, next[i]!];
    contacts = next;
  }

  // After its attachments change: what was done, and its history as it is now.
  function attachmentsChanged(done: string) {
    saved = done;
    void loadHistory().catch(() => {});
  }

  async function remove() {
    try {
      await request('DELETE', `/vendors/${encodeURIComponent(id)}`);
      navigate('/vendors');
    } catch (err) {
      error = messageOf(err);
    }
  }

  // Its catalog as CSV (docs/csv.md#vendor-catalogs): checked first, then
  // imported, all or none. The panel is remade after an import, to show it.
  let catalogFile = $state<File | null>(null);
  let catalogPlan = $state<CatalogPlan | null>(null);
  let catalogRound = $state(0);
  interface CatalogPlan {
    rows: number;
    create: number;
    update: number;
    unchanged: number;
    problem_count: number;
    problems: { row: number; column?: string; message: string }[];
  }

  async function sendCatalog(check: boolean) {
    if (!catalogFile) return;
    error = saved = '';
    const form = new FormData();
    form.append('file', catalogFile);
    if (check) form.append('check', 'true');
    try {
      const plan = await request<CatalogPlan>('POST', `/vendors/${encodeURIComponent(id)}/catalog.csv`, form);
      if (check) {
        catalogPlan = plan;
        return;
      }
      catalogPlan = null;
      catalogFile = null;
      catalogRound++;
      saved = `采购目录已导入：新增 ${plan.create} 条，修改 ${plan.update} 条。`;
      await loadHistory().catch(() => {});
    } catch (err) {
      error = messageOf(err);
    }
  }

  const when = (iso: string) => new Date(iso).toLocaleString();
  const contactName = (c: VendorContact, i: number) => c.name.trim() || `联系人 ${i + 1}`;
</script>

<nav aria-label="面包屑导航" class="mb-2 text-sm">
  <a class="underline" href="/vendors">供应商</a>
</nav>

<div class="mb-4">
  <h1 class="text-3xl font-bold">{isNew ? '新建供应商' : (vendor?.name ?? '供应商')}</h1>
  {#if vendor && usedBy.length}
    <p class="mt-1 text-sm text-zinc-600 dark:text-zinc-400">是 {usedBy.length} 个分类的优先供应商。</p>
  {/if}
</div>
<ErrorMessage {error} />
{#if saved}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{saved}</p>{/if}
{#if unsaved.length}
  <p class="mb-2 text-sm text-amber-900 dark:text-amber-200">
    <span aria-hidden="true">⚠ </span>尚未保存：{unsaved.map((k) => sectionNames[k]).join('、')}。此页面各部分使用各自的按钮保存。
  </p>
{/if}

{#snippet scopeBoxes(disabled: boolean)}
  {#each scopes as s (s.id)}
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" value={s.id} bind:group={scopeIds} {disabled} /> <span class="font-mono">{s.name}</span>{#if s.name === 'public'}<span class="text-zinc-600 dark:text-zinc-400">：所有已登录用户</span>{/if}
    </label>
  {/each}
{/snippet}

{#snippet detailForm()}
  <form class="card max-w-2xl space-y-4" aria-label="其详情" onsubmit={saveDetails}>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="vendor-name">名称</label>
        <input id="vendor-name" class="input" required maxlength="255" bind:value={name} />
      </div>
      <div>
        <label class="label" for="vendor-website">网站（可选）</label>
        <input id="vendor-website" class="input" type="url" maxlength="2048" placeholder="https://" bind:value={website} />
      </div>
      <div>
        <label class="label" for="vendor-account">账户编号（可选）</label>
        <input id="vendor-account" class="input font-mono" maxlength="255" bind:value={accountNumber} />
      </div>
      <div>
        <label class="label" for="vendor-address">地址（可选）</label>
        <textarea id="vendor-address" class="input" rows="3" bind:value={address}></textarea>
      </div>
    </div>
    <div>
      <label class="label" for="vendor-notes">备注（可选）</label>
      <textarea id="vendor-notes" class="input" rows="5" aria-describedby="notes-help" bind:value={notes}></textarea>
      <p id="notes-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">Markdown：**粗体**、*斜体*、列表和 [链接](https://example.org)。</p>
    </div>
    <fieldset class="space-y-3">
      <legend class="label">联系人</legend>
      {#if contacts.length === 0}
        <p class="text-sm text-zinc-600 dark:text-zinc-400">暂无联系人。</p>
      {/if}
      <ol class="space-y-3">
        {#each contacts as c, i (c.key)}
          <li class="rounded border border-zinc-300 p-3 dark:border-zinc-700">
            <div class="grid gap-3 sm:grid-cols-2">
              <div>
                <label class="label" for="contact-{c.key}-name">名称</label>
                <input id="contact-{c.key}-name" class="input" maxlength="255" bind:value={c.name} />
              </div>
              <div>
                <label class="label" for="contact-{c.key}-role">角色（可选）</label>
                <input id="contact-{c.key}-role" class="input" maxlength="255" placeholder="例如销售或售后支持" bind:value={c.role} />
              </div>
              <div>
                <label class="label" for="contact-{c.key}-email">邮箱（可选）</label>
                <input id="contact-{c.key}-email" class="input" type="email" maxlength="255" bind:value={c.email} />
              </div>
              <div>
                <label class="label" for="contact-{c.key}-phone">电话（可选）</label>
                <input id="contact-{c.key}-phone" class="input" type="tel" maxlength="64" bind:value={c.phone} />
              </div>
            </div>
            <div class="mt-2 flex flex-wrap gap-2">
              <button type="button" class="btn-secondary" aria-label="上移 {contactName(c, i)}" disabled={i === 0} onclick={() => moveContact(i, -1)}>↑</button>
              <button type="button" class="btn-secondary" aria-label="下移 {contactName(c, i)}" disabled={i === contacts.length - 1} onclick={() => moveContact(i, 1)}>↓</button>
              <button type="button" class="btn-secondary" aria-label="移除 {contactName(c, i)}" onclick={() => (contacts = contacts.filter((x) => x.key !== c.key))}>移除</button>
            </div>
          </li>
        {/each}
      </ol>
      <button type="button" class="btn-secondary" onclick={addContact}>添加联系人</button>
      <p class="text-xs text-zinc-600 dark:text-zinc-400">供应商列表只显示第一位联系人。</p>
    </fieldset>
    {#if isNew && canSeeScopes && scopes.length}
      <fieldset class="space-y-2">
        <legend class="label">谁可以查看</legend>
        <p class="text-xs text-zinc-600 dark:text-zinc-400">
          在勾选的权限范围内可读取资产的人可以看到它。若未勾选任何范围，所有可读取资产的人都可以看到它，且只有能在所有范围内管理供应商的人才能这样设置。
        </p>
        {@render scopeBoxes(false)}
      </fieldset>
    {/if}
    <div class="flex flex-wrap gap-2">
      <button type="submit" class="btn-primary" disabled={busy}>{isNew ? '创建供应商' : '保存'}</button>
      {#if !isNew}<button type="button" class="btn-secondary" onclick={cancel}>取消</button>{/if}
    </div>
  </form>
{/snippet}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载…</p>
{:else if isNew}
  {#if session.can('vendors.manage')}{@render detailForm()}{/if}
{:else if vendor}
  <TabLinks label="供应商页面分区" {tabs} />

  <div class="mt-6 max-w-2xl space-y-6" id="tab-details" hidden={tab !== 'details'}>
    {#if editing && canManage}
      {@render detailForm()}
    {:else}
      {@const site = websiteHref(vendor.website)}
      <dl class="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-[max-content_1fr]">
        <dt class="font-semibold">网站</dt>
        <dd>{#if site}<a class="inline-flex min-h-11 items-center underline" href={site} rel="noopener noreferrer" target="_blank">{vendor.website}</a>{:else}<span class="text-zinc-600 dark:text-zinc-400">无</span>{/if}</dd>
        <dt class="font-semibold">账户编号</dt>
        <dd>{#if vendor.account_number}<span class="font-mono">{vendor.account_number}</span>{:else}<span class="text-zinc-600 dark:text-zinc-400">无</span>{/if}</dd>
        <dt class="font-semibold">地址</dt>
        <dd class="whitespace-pre-line">{#if vendor.address}{vendor.address}{:else}<span class="text-zinc-600 dark:text-zinc-400">无</span>{/if}</dd>
      </dl>

      {#if vendor.notes.trim()}
        <section aria-labelledby="notes-heading">
          <h2 id="notes-heading" class="mb-1 text-lg font-semibold">备注</h2>
          <!-- Written by people, so rendered with everything escaped, and links only to the app, https or email (lib/markdown.ts). -->
          <div class="notes">
            <!-- eslint-disable-next-line svelte/no-at-html-tags -->
            {@html renderMarkdown(vendor.notes)}
          </div>
        </section>
      {/if}

      <section aria-labelledby="contacts-heading">
        <h2 id="contacts-heading" class="mb-1 text-lg font-semibold">联系人</h2>
        {#if vendor.contacts.length === 0}
          <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有联系人。</p>
        {:else}
          <ul class="divide-y divide-zinc-300 text-sm dark:divide-zinc-700">
            {#each vendor.contacts as c, i (c.id ?? i)}
              <li class="flex flex-wrap items-center gap-x-4 py-2">
                <span><span class="font-medium">{c.name || '某人'}</span>{#if c.role}<span class="text-zinc-600 dark:text-zinc-400"> · {c.role}</span>{/if}</span>
                {#if c.email}<a class="inline-flex min-h-11 items-center underline" href="mailto:{c.email}">{c.email}</a>{/if}
                {#if c.phone}<a class="inline-flex min-h-11 items-center underline" href={telHref(c.phone)}>{c.phone}</a>{/if}
              </li>
            {/each}
          </ul>
        {/if}
      </section>

      {#if canManage}
        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn-primary" onclick={edit}>编辑</button>
          <ConfirmButton label="删除" question="删除此供应商？分类将不再将其列为供应商。若供应商有合同或采购订单，则无法删除。" onconfirm={remove} />
        </div>
      {/if}
    {/if}

    <section aria-labelledby="used-by-heading">
      <h2 id="used-by-heading" class="mb-1 text-lg font-semibold">优先用于</h2>
      {#if usedBy.length}
        <ul class="flex flex-wrap gap-2">
          {#each usedBy as c (c.id)}<li><CategoryBadge category={c} href="/categories/{encodeURIComponent(c.id)}" /></li>{/each}
        </ul>
      {:else}
        <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有分类将其列为供应商。分类的“供应商”标签页用于选择采购来源。</p>
      {/if}
    </section>
  </div>

  <div class="mt-6 max-w-3xl space-y-6" id="tab-catalog" hidden={tab !== 'catalog'}>
    {#key catalogRound}
      <CatalogPanel {vendor} canAdd={canManage} onchange={attachmentsChanged} />
    {/key}
    <section aria-labelledby="catalog-csv-heading" class="space-y-2">
      <h2 id="catalog-csv-heading" class="text-lg font-semibold">作为电子表格</h2>
      <p class="text-sm text-zinc-600 dark:text-zinc-400">
        其采购目录以 CSV 格式导出，每行一个条目，可保存、编辑后再次导入。带有 id 的行会修改对应条目，不带 id 的行会新增条目。
      </p>
      <a class="btn-secondary inline-flex min-h-11 items-center" href="/api/v1/vendors/{encodeURIComponent(id)}/catalog.csv" download>导出 CSV</a>
      {#if canManage}
        <div class="flex flex-wrap items-end gap-2">
          <div>
            <label class="label" for="catalog-file">导入 CSV 或 Excel 文件</label>
            <input id="catalog-file" class="input" type="file" accept=".csv,text/csv,.xlsx"
              onchange={(ev) => { catalogFile = ev.currentTarget.files?.[0] ?? null; catalogPlan = null; }} />
          </div>
          <button type="button" class="btn-secondary" disabled={!catalogFile} onclick={() => sendCatalog(true)}>检查文件</button>
        </div>
        {#if catalogPlan}
          <div class="card space-y-2 text-sm" role="region" aria-label="导入结果预览">
            <p>导入将新增 {catalogPlan.create} 条、修改 {catalogPlan.update} 条、保留 {catalogPlan.unchanged} 条不变。</p>
            {#if catalogPlan.problem_count}
              <p class="font-semibold text-red-700 dark:text-red-400">有 {catalogPlan.problem_count} 个问题；修复前无法导入任何内容：</p>
              <ul class="list-disc pl-5">
                {#each catalogPlan.problems as p, i (i)}<li>第 {p.row} 行{p.column ? `，${p.column}` : ''}：{p.message}</li>{/each}
              </ul>
            {:else}
              <button type="button" class="btn-primary" onclick={() => sendCatalog(false)}>导入</button>
            {/if}
          </div>
        {/if}
      {/if}
    </section>
  </div>

  <section class="mt-6 max-w-3xl" id="tab-assets" aria-labelledby="bought-heading" hidden={tab !== 'assets'}>
    <h2 id="bought-heading" class="section-title mb-3">从其采购的资产</h2>
    {#if bought.length === 0}
      <p class="text-sm text-zinc-600 dark:text-zinc-400">你可见的资产中没有从此供应商采购的。资产表单中的“采购”部分会注明其供应商。</p>
    {:else}
      <table class="w-full text-left text-sm">
        <thead>
          <tr class="border-b border-zinc-300 dark:border-zinc-700">
            <th scope="col" class="py-2 pr-4 font-semibold">资产</th>
            <th scope="col" class="py-2 pr-4 font-semibold">订购日期</th>
            <th scope="col" class="py-2 pr-4 font-semibold">价格</th>
            <th scope="col" class="py-2 font-semibold">保修截止日期</th>
          </tr>
        </thead>
        <tbody>
          {#each bought as a (a.asset.id)}
            <tr class="border-b border-zinc-200 dark:border-zinc-800">
              <td class="pr-4"><a class="inline-flex min-h-11 items-center underline" href="/assets/{encodeURIComponent(a.asset.id)}">{a.asset.name}</a></td>
              <td class="pr-4">{a.purchase?.order_date || a.purchase?.received_date || ''}</td>
              <td class="pr-4">{priceText(a.purchase)}</td>
              <td>{a.purchase?.warranty_end ?? ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>

  <section class="mt-6 max-w-3xl" id="tab-contracts" aria-labelledby="contracts-heading" hidden={tab !== 'contracts'}>
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <h2 id="contracts-heading" class="section-title">与此供应商的合同</h2>
      {#if canManage}<a class="btn-secondary" href="/contracts/new?vendor_id={encodeURIComponent(id)}">新建合同</a>{/if}
    </div>
    {#if contracts.length === 0}
      <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有与此供应商的合同：保修、服务或维护协议、租赁或许可。</p>
    {:else}
      <table class="w-full text-left text-sm">
        <thead>
          <tr class="border-b border-zinc-300 dark:border-zinc-700">
            <th scope="col" class="py-2 pr-4 font-semibold">合同</th>
            <th scope="col" class="py-2 pr-4 font-semibold">类型</th>
            <th scope="col" class="py-2 pr-4 font-semibold">结束日期</th>
            <th scope="col" class="py-2 font-semibold">覆盖范围</th>
          </tr>
        </thead>
        <tbody>
          {#each contracts as c (c.id)}
            <tr class="border-b border-zinc-200 dark:border-zinc-800">
              <td class="pr-4"><a class="inline-flex min-h-11 items-center underline" href="/contracts/{encodeURIComponent(c.id)}">{c.name}</a></td>
              <td class="pr-4">{kindLabel(c.kind)}</td>
              <td class="pr-4">{c.end_date ? `${c.end_date}${contractEnded(c) ? '（已结束）' : ''}` : '无结束日期'}</td>
              <td>{coverageText(c)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>

  <section class="mt-6 max-w-3xl" id="tab-orders" aria-labelledby="orders-heading" hidden={tab !== 'orders'}>
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <h2 id="orders-heading" class="section-title">给此供应商的订单</h2>
      {#if canManage}<a class="btn-secondary" href="/orders/new?vendor_id={encodeURIComponent(id)}">新建订单</a>{/if}
    </div>
    {#if orders.length === 0}
      <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有给此供应商的采购订单。</p>
    {:else}
      <table class="w-full text-left text-sm" aria-label="给此供应商的订单">
        <thead>
          <tr class="border-b border-zinc-300 dark:border-zinc-700">
            <th scope="col" class="py-2 pr-4 font-semibold">订单</th>
            <th scope="col" class="py-2 pr-4 font-semibold">状态</th>
            <th scope="col" class="py-2 pr-4 font-semibold">订购日期</th>
            <th scope="col" class="py-2 font-semibold">合计</th>
          </tr>
        </thead>
        <tbody>
          {#each orders as o (o.id)}
            <tr class="border-b border-zinc-200 dark:border-zinc-800">
              <td class="pr-4"><a class="inline-flex min-h-11 items-center font-mono underline" href="/orders/{encodeURIComponent(o.id)}">{o.reference}</a></td>
              <td class="pr-4">{stateLabel(o.state)}</td>
              <td class="pr-4">{o.ordered_on}</td>
              <td>{moneyText(o.total, o.currency)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>

  <div class="mt-6 max-w-2xl" id="tab-attachments" hidden={tab !== 'attachments'}>
    <AttachmentsPanel owner="vendor" ownerId={id} ownerName={vendor.name} canEdit={canManage} onchange={attachmentsChanged} />
  </div>

  <section class="mt-6 max-w-2xl" id="tab-history" aria-labelledby="history-heading" hidden={tab !== 'history'}>
    <h2 id="history-heading" class="section-title mb-3">历史记录</h2>
    {#if history.length === 0}
      <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有历史记录。</p>
    {:else}
      <ul class="space-y-2 text-sm">
        {#each history as e (e.id)}
          <li>
            <span class="font-medium">{describeVendorEvent(e)}</span>
            {#if e.payload.changes?.length}
              <ul class="list-disc pl-5">
                {#each e.payload.changes as c, i (i)}<li>{describeVendorChange(c)}</li>{/each}
              </ul>
            {/if}
            <span class="block text-xs text-zinc-600 dark:text-zinc-400">
              {when(e.created_at)}{e.payload.actor ? ` · ${actorName(e.payload.actor, session.user?.id)}` : ''}
            </span>
          </li>
        {/each}
      </ul>
      {#if olderHistory}
        <button type="button" class="btn-secondary mt-3" onclick={showOlder}>显示更早的记录</button>
      {/if}
    {/if}
  </section>

  {#if canSeeScopes && scopes.length}
    <section class="mt-6 max-w-2xl" id="tab-scopes" aria-labelledby="scopes-heading" hidden={tab !== 'scopes'}>
      <h2 id="scopes-heading" class="mb-1 text-lg font-semibold">谁可以查看</h2>
      <p class="mb-2 text-sm text-zinc-600 dark:text-zinc-400">
        在勾选的权限范围内可读取资产的人可以看到它，而在该范围内可管理供应商的人可以修改它。若未勾选任何范围，所有可读取资产的人都可以看到它，且只有能在所有范围内管理供应商的人才能修改它。勾选 <strong>public</strong> 后，所有已登录用户都可以看到它。
      </p>
      <form class="space-y-2" onsubmit={saveScopes}>
        {@render scopeBoxes(!canManage)}
        {#if canManage}<button type="submit" class="btn-secondary">保存权限范围</button>{/if}
      </form>
    </section>
  {/if}
{/if}

<style>
  .notes :global(h2),
  .notes :global(h3),
  .notes :global(h4) {
    margin: 1rem 0 0.5rem;
    font-weight: 600;
  }
  .notes :global(p),
  .notes :global(ul),
  .notes :global(ol) {
    margin-bottom: 0.75rem;
    font-size: 0.875rem;
    line-height: 1.5;
  }
  .notes :global(ul) {
    list-style: disc;
    padding-left: 1.25rem;
  }
  .notes :global(ol) {
    list-style: decimal;
    padding-left: 1.25rem;
  }
  .notes :global(code) {
    font-family: ui-monospace, monospace;
    font-size: 0.8125rem;
  }
</style>
