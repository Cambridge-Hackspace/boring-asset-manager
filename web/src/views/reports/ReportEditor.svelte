<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { UNCATEGORIZED, type Category, type Field, type GeneratorInfo, type Report, type ReportResult, type ReportSection, type ReportSpec, type Contract, type Vendor } from '../../lib/models';
  import { navigate } from '../../lib/router.svelte';
  import { placeholders } from '../../lib/template';
  import CategoryPicker from '../../components/CategoryPicker.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import ReportTables from '../../components/ReportTables.svelte';

  // /reports/new and /reports/:id/edit
  let { params }: { params: Record<string, string> } = $props();
  const id = untrack(() => params.id ?? '');

  let name = $state('');
  let spec = $state<ReportSpec>({ filter: {}, sections: [newTable()] });
  let categoryIds = $state<string[]>([]);
  let categories = $state<Category[]>([]);
  let fields = $state<Field[]>([]);
  let generators = $state<GeneratorInfo[]>([]);
  let vendors = $state<Vendor[]>([]);
  let contracts = $state<Contract[]>([]);
  // Bought between, apart from the filter so either end may be empty.
  let boughtFrom = $state('');
  let boughtTo = $state('');
  // Whom its person fields name (docs/data-model.md#person-fields): '' for
  // anyone, 'me' for whoever runs it in any person field, or 'me:' and a
  // field's key.
  let assigned = $state('');
  const personFields = $derived(fields.filter((f) => f.validation_type === 'person'));
  let preview = $state<ReportResult | null>(null);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');

  const categoryChoices = $derived(categories.filter((c) => c.id !== UNCATEGORIZED));
  const bindingChoices = $derived(placeholders(fields.map((f) => f.key), generators.map((g) => g.type)));

  function newTable(): ReportSection {
    return { type: 'table', title: '', columns: [{ heading: '资产', binding: '{{asset.name}}' }], sort_by: 0, descending: false, group_by: '' };
  }

  onMount(async () => {
    try {
      [categories, fields, generators] = await Promise.all([
        request<{ categories: Category[] }>('GET', '/categories').then((r) => r.categories ?? []),
        request<{ fields: Field[] }>('GET', '/fields').then((r) => r.fields ?? []),
        request<{ generators: GeneratorInfo[] }>('GET', '/generators').then((r) => r.generators ?? []),
      ]);
      vendors = await request<{ vendors: Vendor[] }>('GET', '/vendors').then((r) => r.vendors ?? [], () => []);
      contracts = await request<{ contracts: Contract[] }>('GET', '/contracts').then((r) => r.contracts ?? [], () => []);
      if (id) {
        const r = (await request<{ report: Report }>('GET', `/reports/${encodeURIComponent(id)}`)).report;
        name = r.name;
        categoryIds = [...(r.spec.filter.category_ids ?? [])];
        boughtFrom = r.spec.filter.purchased_between?.from ?? '';
        boughtTo = r.spec.filter.purchased_between?.to ?? '';
        assigned = r.spec.filter.person === 'me' ? (r.spec.filter.person_field ? `me:${r.spec.filter.person_field}` : 'me') : '';
        spec = {
          filter: { ...r.spec.filter },
          sections: r.spec.sections.map((s) =>
            s.type === 'chart' ? { ...newChart(), ...s, columns: [] } : { ...newTable(), ...s, columns: s.columns.map((c) => ({ ...c })) },
          ),
        };
      }
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  });

  // The spec as the API takes it: empty filters left out.
  function cleaned(): ReportSpec {
    const f = spec.filter;
    const filter: ReportSpec['filter'] = {};
    if (categoryIds.length) filter.category_ids = [...categoryIds];
    if (f.search?.trim()) filter.search = f.search.trim();
    if (f.archived) filter.archived = true;
    if (f.running_low) filter.running_low = true;
    if (f.loan) filter.loan = f.loan;
    if (f.condition) filter.condition = f.condition;
    if (f.vendor) filter.vendor = f.vendor;
    if (boughtFrom || boughtTo) filter.purchased_between = { ...(boughtFrom ? { from: boughtFrom } : {}), ...(boughtTo ? { to: boughtTo } : {}) };
    if (f.warranty_ends_before) filter.warranty_ends_before = f.warranty_ends_before;
    if (f.contract) filter.contract = f.contract;
    if (assigned) {
      filter.person = 'me';
      if (assigned.startsWith('me:')) filter.person_field = assigned.slice(3);
    } else if (f.person) {
      // Someone else, set over the API, is kept.
      filter.person = f.person;
      if (f.person_field) filter.person_field = f.person_field;
    }
    const sections = spec.sections.map((s) => {
      if (s.type === 'chart') {
        const chart: ReportSection = { type: 'chart', columns: [], chart: s.chart, measure: s.measure };
        if (s.title?.trim()) chart.title = s.title.trim();
        if (s.chart === 'line') chart.period = s.period;
        else chart.group_by = s.group_by;
        // A chart has no columns; the API takes none.
        const { columns: _none, ...rest } = chart;
        return rest as ReportSection;
      }
      const out: ReportSection = { type: 'table', columns: s.columns.map((c) => ({ heading: c.heading, binding: c.binding })) };
      if (s.title?.trim()) out.title = s.title.trim();
      if (s.sort_by) out.sort_by = s.sort_by;
      if (s.descending) out.descending = true;
      if (s.group_by) out.group_by = s.group_by;
      return out;
    });
    return { filter, sections };
  }

  async function runPreview() {
    error = '';
    busy = true;
    try {
      preview = (await request<{ result: ReportResult }>('POST', '/reports/preview', { spec: cleaned() })).result;
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    busy = true;
    try {
      const body = { name, spec: cleaned() };
      const saved = id
        ? await request<{ report: Report }>('PUT', `/reports/${encodeURIComponent(id)}`, body)
        : await request<{ report: Report }>('POST', '/reports', body);
      navigate(`/reports/${encodeURIComponent(saved.report.id)}`);
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  function newChart(): ReportSection {
    return { type: 'chart', title: '', columns: [], chart: 'bar', group_by: 'category', measure: 'assets', period: '' };
  }

  // Bars and donuts group and count; lines count history over time.
  function chartKindChanged(s: ReportSection) {
    if (s.chart === 'line') {
      if (!['used', 'restocked', 'loans'].includes(s.measure ?? '')) s.measure = 'used';
      s.period ||= 'month';
    } else {
      if (!['assets', 'quantity', 'loans'].includes(s.measure ?? '')) s.measure = 'assets';
      s.group_by ||= 'category';
    }
  }

  function addColumn(s: ReportSection) {
    s.columns.push({ heading: '', binding: '' });
  }

  function removeColumn(s: ReportSection, i: number) {
    s.columns.splice(i, 1);
    if ((s.sort_by ?? 0) >= s.columns.length) s.sort_by = 0;
  }

  function moveColumn(s: ReportSection, i: number, by: number) {
    const [c] = s.columns.splice(i, 1);
    s.columns.splice(i + by, 0, c!);
  }
</script>

<nav aria-label="面包屑导航" class="mb-2 text-sm"><a class="underline" href="/reports">报表</a></nav>
<h1 class="mb-4 text-2xl font-bold">{id ? '编辑报表' : '新建报表'}</h1>
<ErrorMessage {error} />

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">加载中…</p>
{:else}
  <datalist id="report-bindings">
    {#each bindingChoices as b (b)}<option value={b}></option>{/each}
  </datalist>
  <form class="space-y-6" onsubmit={save}>
    <div class="max-w-md">
      <label class="label" for="report-name">名称</label>
      <input id="report-name" class="input" required maxlength="255" bind:value={name} />
    </div>

    <fieldset class="card max-w-3xl space-y-3">
      <legend class="px-1 text-lg font-semibold">要包含哪些资产</legend>
      <div class="grid gap-4 sm:grid-cols-3">
        <div>
          <label class="label" for="report-search">搜索</label>
          <input id="report-search" class="input" type="search" placeholder="名称或编号" bind:value={spec.filter.search} />
        </div>
        <div>
          <label class="label" for="report-loan">借出</label>
          <select id="report-loan" class="input" bind:value={spec.filter.loan}>
            <option value="">任意</option>
            <option value="open">借出中</option>
            <option value="overdue">已逾期</option>
          </select>
        </div>
        <div>
          <label class="label" for="report-condition">状态</label>
          <select id="report-condition" class="input" bind:value={spec.filter.condition}>
            <option value="">任意</option>
            <option value="problem">需要关注</option>
            <option value="needs_maintenance">需要维护</option>
            <option value="out_of_service">停用</option>
            <option value="ok">正常</option>
          </select>
        </div>
      </div>
      <div class="grid gap-4 sm:grid-cols-4">
        <div>
          <label class="label" for="report-vendor">购自</label>
          <select id="report-vendor" class="input" bind:value={spec.filter.vendor}>
            <option value="">任意供应商</option>
            {#each vendors as v (v.id)}<option value={v.id}>{v.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="report-bought-from">购买日期不早于</label>
          <input id="report-bought-from" class="input" type="date" bind:value={boughtFrom} />
        </div>
        <div>
          <label class="label" for="report-bought-to">购买日期不晚于</label>
          <input id="report-bought-to" class="input" type="date" bind:value={boughtTo} />
        </div>
        <div>
          <label class="label" for="report-warranty">保修截止早于</label>
          <input id="report-warranty" class="input" type="date" bind:value={spec.filter.warranty_ends_before} />
        </div>
      </div>
      <div class="max-w-md">
        <label class="label" for="report-contract">受合同保障</label>
        <select id="report-contract" class="input" aria-describedby="report-contract-help" bind:value={spec.filter.contract}>
          <option value="">任意或不限</option>
          {#each contracts as c (c.id)}<option value={c.id}>{c.name} ({c.vendor_name})</option>{/each}
        </select>
        <p id="report-contract-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">其字段随后会填充 {'{{asset.contract.*}}'}。</p>
      </div>
      {#if personFields.length}
        <div class="max-w-md">
          <label class="label" for="report-assigned">分配给</label>
          <select id="report-assigned" class="input" bind:value={assigned} onchange={() => (spec.filter.person = undefined)}>
            <option value="">任何人</option>
            <option value="me">运行报表的人</option>
            {#if personFields.length > 1}
              {#each personFields as f (f.key)}<option value="me:{f.key}">运行报表的人，作为 {f.label}</option>{/each}
            {/if}
          </select>
        </div>
      {/if}
      <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={spec.filter.running_low} /> 仅显示库存不足的资产，或属于库存不足类别的资产</label>
      <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={spec.filter.archived} /> 显示已归档资产，而非在用资产</label>
      <CategoryPicker id="report-categories" label="这些类别或其子类别中（不选则显示全部）" categories={categoryChoices} bind:value={categoryIds} />
    </fieldset>

    {#each spec.sections as section, s (s)}
      <fieldset class="card max-w-3xl space-y-3">
        <legend class="px-1 text-lg font-semibold">{section.type === 'chart' ? '图表' : '表格'} {s + 1}</legend>
        {#if section.type === 'chart'}
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="label" for="section-{s}-title">标题（可选）</label>
              <input id="section-{s}-title" class="input" maxlength="255" bind:value={section.title} />
            </div>
            <div>
              <label class="label" for="section-{s}-chart">图表</label>
              <select id="section-{s}-chart" class="input" bind:value={section.chart} onchange={() => chartKindChanged(section)}>
                <option value="bar">柱状图</option>
                <option value="donut">环形图</option>
                <option value="line">随时间变化的折线图</option>
              </select>
            </div>
            {#if section.chart === 'line'}
              <div>
                <label class="label" for="section-{s}-measure">显示内容</label>
                <select id="section-{s}-measure" class="input" bind:value={section.measure}>
                  <option value="used">已用库存</option>
                  <option value="restocked">已补充库存</option>
                  <option value="loans">借出次数</option>
                </select>
              </div>
              <div>
                <label class="label" for="section-{s}-period">统计周期</label>
                <select id="section-{s}-period" class="input" bind:value={section.period}>
                  <option value="week">按周，最近 12 周</option>
                  <option value="month">按月，最近 12 个月</option>
                </select>
              </div>
            {:else}
              <div>
                <label class="label" for="section-{s}-groups">分组依据</label>
                <select id="section-{s}-groups" class="input" bind:value={section.group_by}>
                  <option value="category">类别</option>
                  <option value="condition">状态</option>
                  <option value="borrower">持有人</option>
                  <option value="location">存放位置</option>
                  <option value="unit">单位</option>
                  {#each fields as f (f.id)}<option value="field:{f.key}">{f.label}</option>{/each}
                </select>
              </div>
              <div>
                <label class="label" for="section-{s}-measure">计数方式</label>
                <select id="section-{s}-measure" class="input" bind:value={section.measure}>
                  <option value="assets">资产数</option>
                  <option value="quantity">库存数量（按单位）</option>
                  <option value="loans">在借资产数</option>
                </select>
              </div>
            {/if}
          </div>
          <p class="text-xs text-zinc-600 dark:text-zinc-400">随时间变化的图表会读取报表所匹配资产的历史记录，按当时的记录显示。</p>
        {:else}
        <div class="grid gap-4 sm:grid-cols-3">
          <div>
            <label class="label" for="section-{s}-title">标题（可选）</label>
            <input id="section-{s}-title" class="input" maxlength="255" bind:value={section.title} />
          </div>
          <div>
            <label class="label" for="section-{s}-sort">排序依据</label>
            <select id="section-{s}-sort" class="input" bind:value={section.sort_by}>
              {#each section.columns as c, i (i)}<option value={i}>{c.heading || `第 ${i + 1} 列`}</option>{/each}
            </select>
            <label class="mt-1 flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={section.descending} /> 最大值或最新项排在前</label>
          </div>
          <div>
            <label class="label" for="section-{s}-group">分组</label>
            <select id="section-{s}-group" class="input" bind:value={section.group_by}>
              <option value="">不分组（按存放位置）</option>
              <option value="category">按类别</option>
              <option value="pool">按池分组，显示合计与阈值</option>
            </select>
          </div>
        </div>
        <table class="w-full text-left text-sm">
          <thead>
            <tr>
              <th scope="col" class="pr-2">表头</th>
              <th scope="col" class="pr-2">显示内容</th>
              <th scope="col"><span class="sr-only">操作</span></th>
            </tr>
          </thead>
          <tbody>
            {#each section.columns as column, i (i)}
              <tr>
                <td class="py-1 pr-2">
                  <label class="sr-only" for="section-{s}-col-{i}-heading">第 {i + 1} 列的表头</label>
                  <input id="section-{s}-col-{i}-heading" class="input" required maxlength="255" bind:value={column.heading} />
                </td>
                <td class="py-1 pr-2">
                  <label class="sr-only" for="section-{s}-col-{i}-binding">第 {i + 1} 列的显示内容</label>
                  <input id="section-{s}-col-{i}-binding" class="input font-mono" list="report-bindings" placeholder={'{{asset.name}}'} bind:value={column.binding} />
                </td>
                <td class="py-1 whitespace-nowrap">
                  <button type="button" class="btn-secondary px-2" aria-label="将第 {i + 1} 列左移" disabled={i === 0} onclick={() => moveColumn(section, i, -1)}>←</button>
                  <button type="button" class="btn-secondary px-2" aria-label="将第 {i + 1} 列右移" disabled={i === section.columns.length - 1} onclick={() => moveColumn(section, i, 1)}>→</button>
                  <button type="button" class="btn-secondary px-2" aria-label="移除第 {i + 1} 列" disabled={section.columns.length === 1} onclick={() => removeColumn(section, i)}>✕</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        <p class="text-xs text-zinc-600 dark:text-zinc-400">
          列与标签一样，通过占位符显示文本：<code>{'{{asset.name}}'}</code>、<code>{'{{stock.quantity}} {{stock.unit}}'}</code>、
          <code>{'{{field.serial}}'}</code>。输入时会给出建议。
        </p>
        {/if}
        <div class="flex flex-wrap gap-2">
          {#if section.type === 'table'}<button type="button" class="btn-secondary" onclick={() => addColumn(section)}>添加列</button>{/if}
          {#if spec.sections.length > 1}
            <button type="button" class="btn-secondary" onclick={() => spec.sections.splice(s, 1)}>移除{section.type === 'chart' ? '图表' : '表格'} {s + 1}</button>
          {/if}
        </div>
      </fieldset>
    {/each}

    <div class="flex flex-wrap gap-2">
      <button type="button" class="btn-secondary" onclick={() => spec.sections.push(newTable())}>添加表格</button>
      <button type="button" class="btn-secondary" onclick={() => spec.sections.push(newChart())}>添加图表</button>
      <button type="button" class="btn-secondary" disabled={busy} onclick={runPreview}>预览</button>
      <button type="submit" class="btn-primary" disabled={busy}>保存报表</button>
    </div>
  </form>

  {#if preview}
    <section class="mt-8" aria-labelledby="preview-heading">
      <h2 id="preview-heading" class="mb-2 text-xl font-semibold">预览</h2>
      <ReportTables result={preview} />
    </section>
  {/if}
{/if}
