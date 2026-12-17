<script lang="ts">
  // /flows/new and /flows/:slug/edit: a flow's steps in order, one open at a
  // time with its settings, beside a preview of that step as a phone shows
  // it (docs/flows.md), laid out as form builders lay out questions.
  import { onMount } from 'svelte';
  import { ApiError, request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { navigate } from '../../lib/router.svelte';
  import type { AssetHook, Category, EffectiveField, Field, Printer, PrinterPool, RelationType, TemplateSummary } from '../../lib/models';
  import { defaultResetAfter, definitionVersion, searchStepOf, type Definition, type Flow, type FlowProblem, type Starter, type Step, type StepKind } from '../../lib/flows';
  import {
    addStep,
    addableKinds,
    checkFlow,
    kindHelp,
    kindLabels,
    moveStep,
    previewProgress,
    problemsOf,
    slugFrom,
    withStepIDs,
    type FlowCatalog,
  } from '../../lib/flowEditor';
  import CategoryPicker from '../../components/CategoryPicker.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import MenuButton from '../../components/MenuButton.svelte';
  import FlowStepEditor from './FlowStepEditor.svelte';
  import FlowPreview from './FlowPreview.svelte';
  import FlowSearchSettings from './FlowSearchSettings.svelte';

  let { params }: { params: Record<string, string> } = $props();
  const editing = $derived(params.slug ?? '');

  let loading = $state(true);
  let error = $state('');
  let saved = $state('');
  // What saving said to look at, such as a public flow the public role finds nothing with.
  let warnings = $state<string[]>([]);
  let problems = $state<FlowProblem[]>([]);

  let name = $state('');
  let slug = $state('');
  let slugTouched = $state(false);
  let enabled = $state(true);
  let def = $state<Definition>({ version: definitionVersion, category_ids: [], steps: [{ id: 'done', kind: 'done', title: '完成' }] });
  let selected = $state(0);
  // A flow that only searches (#397) has one Search step and its own
  // settings; its steps, if it had any, wait in case it goes back.
  const searching = $derived(!!searchStepOf(def));
  let stashed: Step[] | null = null;

  function setMode(search: boolean) {
    if (search === searching) return;
    if (search) {
      stashed = def.steps;
      def.steps = [{ id: 'search', kind: 'search', title: '查找物品', columns: ['where', 'categories'], reset_after: defaultResetAfter }];
    } else {
      def.steps = stashed ?? [{ id: 'done', kind: 'done', title: '完成' }];
      def.public = false;
    }
    selected = 0;
  }

  // A new flow starts from a starter, over the categories chosen.
  let starters = $state<Starter[]>([]);
  let starterKey = $state('leave');

  let allCategories = $state<Category[]>([]);
  let flows = $state<Flow[]>([]);
  let templates = $state<{ id: string; name: string }[]>([]);
  let destinations = $state<{ value: string; label: string }[]>([]);
  let hooks = $state<{ key: string; label: string }[]>([]);
  // A Link step may link to anything: every field to match by, and the
  // kinds of link.
  let allFields = $state<Field[]>([]);
  let relationTypes = $state<RelationType[]>([]);
  let fields = $state<Field[]>([]);
  // The fields each category records, own and inherited, and those it
  // requires, for Set fields to choose from and to check.
  let fieldsOf = $state<Record<string, EffectiveField[]>>({});

  const flowCategories = $derived(def.category_ids.map((id) => allCategories.find((c) => c.id === id)).filter((c): c is Category => !!c));
  const byCategory = $derived(
    flowCategories.map((category) => {
      const list = fieldsOf[category.id] ?? [];
      return { category, fields: list.map((ef) => ef.field), required: list.filter((ef) => ef.is_required).map((ef) => ef.field.key) };
    }),
  );
  // Whether the fields of each of the flow's categories have come, so Set
  // fields can say there are none only once it knows.
  const fieldsKnown = $derived(def.category_ids.every((id) => id in fieldsOf));
  const catalog = $derived<FlowCatalog>({
    fields,
    required: Object.fromEntries(Object.entries(fieldsOf).map(([id, list]) => [id, list.filter((ef) => ef.is_required).map((ef) => ef.field.key)])),
    names: Object.fromEntries(flowCategories.map((c) => [c.id, c.name])),
  });

  onMount(async () => {
    try {
      const [cats, list] = await Promise.all([
        request<{ categories: Category[] }>('GET', '/categories').then((r) => r.categories ?? []),
        request<{ flows: Flow[] }>('GET', '/flows').then((r) => r.flows ?? []),
      ]);
      allCategories = cats;
      flows = list;
      // Extras: the editor works without them, offering less.
      const [tpls, printers, pools, hooked, everyField, types] = await Promise.all([
        request<{ templates: TemplateSummary[] }>('GET', '/templates').then((r) => r.templates ?? [], () => []),
        request<{ printers: Printer[] }>('GET', '/printers').then((r) => r.printers ?? [], () => []),
        request<{ pools: PrinterPool[] }>('GET', '/printer-pools').then((r) => r.pools ?? [], () => []),
        request<{ hooks: AssetHook[] }>('GET', '/hooks').then((r) => r.hooks ?? [], () => []),
        request<{ fields: Field[] }>('GET', '/fields').then((r) => r.fields ?? [], () => []),
        request<{ relation_types: RelationType[] }>('GET', '/relation-types').then((r) => r.relation_types ?? [], () => []),
      ]);
      allFields = everyField;
      relationTypes = types;
      templates = tpls.map((t) => ({ id: t.id, name: t.name }));
      destinations = [...printers.map((p) => ({ value: `printer:${p.id}`, label: p.name })), ...pools.map((p) => ({ value: `pool:${p.id}`, label: `${p.name}（打印机池）` }))];
      hooks = hooked.map((a) => ({ key: a.key, label: a.label }));
      if (editing) {
        const f = (await request<{ flow: Flow }>('GET', `/flows/${encodeURIComponent(editing)}`)).flow;
        name = f.name;
        slug = f.slug;
        slugTouched = true;
        enabled = f.enabled;
        def = { ...f.definition, steps: withStepIDs(f.definition.steps ?? []) };
        flows = flows.filter((x) => x.id !== f.id).concat(f);
        if (new URLSearchParams(location.search).has('saved')) {
          saved = `${f.name} 已保存。`;
          history.replaceState(history.state, '', location.pathname);
        }
      }
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  });

  // The fields an asset in any of the flow's categories records.
  $effect(() => {
    const ids = [...def.category_ids];
    void Promise.all(ids.map((id) => request<{ fields: EffectiveField[] }>('GET', `/categories/${encodeURIComponent(id)}/fields`).then((r) => r.fields ?? [], () => []))).then(
      (lists) => {
        const seen = new Map<string, Field>();
        for (const list of lists) for (const ef of list) if (!seen.has(ef.field.key)) seen.set(ef.field.key, ef.field);
        fields = [...seen.values()];
        fieldsOf = Object.fromEntries(ids.map((id, i) => [id, lists[i] ?? []]));
      },
    );
  });

  $effect(() => {
    if (!slugTouched) slug = slugFrom(name);
  });

  async function useStarter() {
    error = '';
    try {
      starters = (await request<{ starters: Starter[] }>('GET', `/flow-starters?category_ids=${def.category_ids.map(encodeURIComponent).join(',')}`)).starters ?? [];
      const s = starters.find((x) => x.key === starterKey);
      if (!s) return;
      def = { ...s.definition, category_ids: [...def.category_ids], steps: withStepIDs(s.definition.steps) };
      if (!name) name = s.name;
      selected = 0;
    } catch (err) {
      error = messageOf(err);
    }
  }

  function add(kind: StepKind) {
    def.steps = addStep(def.steps, kind);
    selected = Math.max(0, def.steps.length - 2);
  }

  function remove(i: number) {
    def.steps = def.steps.filter((_, j) => j !== i);
    selected = Math.min(selected, def.steps.length - 1);
  }

  function move(i: number, by: -1 | 1) {
    const before = def.steps;
    def.steps = moveStep(def.steps, i, by);
    // The open step stays open, wherever it goes.
    if (def.steps === before) return;
    if (selected === i) selected = i + by;
    else if (selected === i + by) selected = i;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    saved = error = '';
    warnings = [];
    problems = checkFlow(def, catalog);
    if (problems.length) {
      error = '流程暂时无法保存：请查看各步骤旁的提示。';
      return;
    }
    const body = { slug, name, enabled, definition: def };
    try {
      const res = editing
        ? await request<{ flow: Flow; warnings?: string[] }>('PUT', `/flows/${encodeURIComponent(editing)}`, body)
        : await request<{ flow: Flow; warnings?: string[] }>('POST', '/flows', body);
      saved = `${res.flow.name} 已保存。`;
      warnings = res.warnings ?? [];
      // A new flow, or a new address, opens at its address; it says so there.
      if (res.flow.slug !== editing) navigate(`/flows/${encodeURIComponent(res.flow.slug)}/edit?saved=1`);
    } catch (err) {
      const found = err instanceof ApiError ? (err.body as { problems?: FlowProblem[] } | undefined)?.problems : undefined;
      problems = found ?? [];
      error = found?.length ? '流程暂时无法保存：请查看各步骤旁的提示。' : messageOf(err);
    }
  }

  const flowProblems = $derived(problemsOf(problems));
  // Counted as a run counts them, before any answer (#166).
  const shownProgress = $derived(previewProgress(def.steps, selected));
</script>

<div class="mb-4 flex flex-wrap items-center justify-between gap-2">
  <h1 class="text-2xl font-bold">{editing ? `编辑 ${name || '流程'}` : '新建流程'}</h1>
  {#if editing}
    <span class="flex gap-2">
      <a class="btn-secondary" href="/flows/{encodeURIComponent(editing)}/poster">海报</a>
      <a class="btn-secondary" href="/f/{encodeURIComponent(editing)}">试一试</a>
    </span>
  {/if}
</div>
<ErrorMessage {error} />
{#if saved}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{saved}</p>{/if}
{#each warnings as w, i (i)}<p class="notice mb-2 text-sm" role="status">{w}</p>{/each}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">加载中…</p>
{:else}
  <form class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_24rem]" onsubmit={save}>
    <div class="space-y-4">
      <section class="card space-y-3" aria-labelledby="flow-about">
        <h2 id="flow-about" class="text-lg font-semibold">流程设置</h2>
        <div class="grid gap-3 sm:grid-cols-2">
          <div>
            <label class="label" for="flow-name-input">名称</label>
            <input id="flow-name-input" class="input" required maxlength="255" bind:value={name} />
          </div>
          <div>
            <label class="label" for="flow-slug">地址</label>
            <div class="flex items-center gap-1 text-sm">
              <span class="shrink-0 whitespace-nowrap text-zinc-600 dark:text-zinc-400">/f/</span>
              <input id="flow-slug" class="input min-w-0 font-mono" required maxlength="64" bind:value={slug} oninput={() => (slugTouched = true)} />
            </div>
          </div>
        </div>
        <div>
          <label class="label" for="flow-description">海报上的一句话</label>
          <input id="flow-description" class="input" maxlength="255" placeholder="扫码在这里存放一件物品，并留下你的名字。" bind:value={def.description} />
        </div>
        <div>
          <CategoryPicker id="flow-categories" label="存入或取出的分类" categories={allCategories} bind:value={def.category_ids} />
          <p class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">“选择分类”步骤会将这些分类显示为按钮。点击 › 展开分类，可选择其下的子分类。</p>
        </div>
        <fieldset>
          <legend class="label">用途</legend>
          <div class="flex flex-wrap gap-x-4">
            <label class="inline-flex min-h-11 items-center gap-2 text-sm"><input type="radio" name="flow-mode" checked={!searching} onchange={() => setMode(false)} /> 分步操作，一次一屏</label>
            <label class="inline-flex min-h-11 items-center gap-2 text-sm"><input type="radio" name="flow-mode" checked={searching} onchange={() => setMode(true)} /> 搜索页面，用于自助终端或店内平板</label>
          </div>
        </fieldset>
        {#if !searching}
        <div>
          <label class="label" for="flow-until">取回截止日期</label>
          <select id="flow-until" class="input" bind:value={def.leave_until} aria-describedby="flow-until-help">
            <option value="">无</option>
            {#each fields.filter((f) => f.validation_type === 'date') as f (f.key)}<option value={f.key}>{f.label}</option>{/each}
          </select>
          <p id="flow-until-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
            它归档的内容在此日期次日即视为逾期，会列在这里，并通知关注它的频道一次。
          </p>
        </div>
        {/if}
        <label class="inline-flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={enabled} /> 已启用：会列出且可运行</label>
        {#each flowProblems as m, i (i)}<p class="error-text">{m}</p>{/each}
        {#if !editing && !searching}
          <div class="flex flex-wrap items-end gap-2 border-t border-zinc-200 pt-3 dark:border-zinc-800">
            <div>
              <label class="label" for="flow-starter">从起点开始</label>
              <select id="flow-starter" class="input" bind:value={starterKey}>
                <option value="leave">存放物品</option>
                <option value="collect">取走物品</option>
                <option value="kit">添加到套件</option>
              </select>
            </div>
            <button type="button" class="btn-secondary" disabled={!def.category_ids.length} onclick={useStarter}>使用此起点</button>
          </div>
        {/if}
      </section>

      {#if searching}
        <FlowSearchSettings bind:step={() => def.steps[0]!, (v) => (def.steps[0] = v)} bind:public={() => def.public ?? false, (v) => (def.public = v)} />
        {#each problemsOf(problems, def.steps[0]?.id) as m, j (j)}<p class="error-text" role="alert">{m}</p>{/each}
      {:else}
      <section aria-labelledby="flow-steps" class="space-y-2">
        <h2 id="flow-steps" class="text-lg font-semibold">步骤</h2>
        <p class="text-sm text-zinc-600 dark:text-zinc-400">用户一次看到一屏。选择步骤即可编辑并在预览中查看。</p>
        <ol class="space-y-2" aria-label="步骤">
          {#each def.steps as step, i (i)}
            {@const own = problemsOf(problems, step.id)}
            {@const open = selected === i}
            <li class="rounded border-2 {open ? 'border-zinc-900 dark:border-zinc-300' : step.kind === 'done' ? 'border-dashed border-zinc-400 dark:border-zinc-600' : 'border-zinc-300 dark:border-zinc-700'} bg-white dark:bg-zinc-900">
              <div class="flex items-center gap-3 px-3 py-2 {open ? 'bg-highlight/40 dark:bg-zinc-800' : ''}">
                <span class="w-6 shrink-0 text-center font-mono text-sm text-zinc-600 dark:text-zinc-400" aria-hidden="true">{i + 1}</span>
                <div class="min-w-0 flex-1">
                  <h3 class="font-semibold">
                    <button
                      type="button"
                      class="inline-flex min-h-11 w-full cursor-pointer items-center text-left"
                      aria-expanded={open}
                      aria-controls="step-{i}-body"
                      onclick={() => (selected = i)}
                    >
                      <span class="sr-only">{i + 1}.</span>{' '}{kindLabels[step.kind]}{#if step.title}：{step.title}{/if}
                    </button>
                  </h3>
                  <p class="text-xs text-zinc-600 dark:text-zinc-400">{kindHelp[step.kind]}</p>
                </div>
                {#if step.kind !== 'done'}
                  <span class="flex shrink-0 gap-1">
                    <button type="button" class="btn-secondary px-0" aria-label="上移步骤 {i + 1}" disabled={i === 0} onclick={() => move(i, -1)}>↑</button>
                    <button type="button" class="btn-secondary px-0" aria-label="下移步骤 {i + 1}" disabled={def.steps[i + 1]?.kind === 'done'} onclick={() => move(i, 1)}>↓</button>
                  </span>
                {/if}
              </div>
              {#each own as m, j (j)}<p class="error-text px-3 pb-2" role="alert">{m}</p>{/each}
              {#if open}
                <div id="step-{i}-body" class="space-y-3 border-t-2 border-zinc-900 p-4 dark:border-zinc-300">
                  <!-- A starter used while a step is open starts its editor afresh. -->
                  {#key def}
                    <FlowStepEditor
                      prefix="step-{i}"
                      bind:step={() => def.steps[i]!, (v) => (def.steps[i] = v)}
                      steps={def.steps}
                      at={i}
                      categories={flowCategories}
                      categoryIDs={def.category_ids}
                      {fields}
                      {byCategory}
                      {fieldsKnown}
                      flows={flows.filter((f) => f.slug !== editing)}
                      {destinations}
                      {templates}
                      {hooks}
                      {allCategories}
                      {allFields}
                      {relationTypes}
                    />
                  {/key}
                  {#if step.kind !== 'done'}
                    <div class="flex justify-end border-t border-zinc-200 pt-3 dark:border-zinc-800">
                      <button type="button" class="btn-secondary text-red-700 dark:text-red-400" onclick={() => remove(i)}>移除此步骤</button>
                    </div>
                  {/if}
                </div>
              {/if}
            </li>
          {/each}
        </ol>
      </section>

      <div class="flex flex-wrap items-center gap-2">
        <MenuButton id="flow-add" label="添加步骤" items={addableKinds.map((k) => ({ label: kindLabels[k], description: kindHelp[k], run: () => add(k) }))} />
        <p class="text-xs text-zinc-600 dark:text-zinc-400">新步骤会加在“完成”之前。</p>
      </div>
      {/if}

      <div class="flex flex-wrap items-center justify-between gap-2 border-t-2 border-zinc-900 pt-4 dark:border-zinc-400">
        <a class="inline-flex min-h-11 items-center underline underline-offset-4" href="/flows">返回流程列表</a>
        <button type="submit" class="btn-primary">保存流程</button>
      </div>
    </div>

    <aside class="space-y-2 lg:sticky lg:top-4 lg:self-start" aria-label="预览">
      {#if searching}
        <p class="font-mono text-xs tracking-wide text-zinc-600 uppercase dark:text-zinc-400">预览</p>
        <div class="card space-y-2 text-sm">
          <p class="text-2xl font-bold">{def.steps[0]?.title || name || '查找物品'}</p>
          {#if def.steps[0]?.text}<p>{def.steps[0].text}</p>{/if}
          <p class="text-zinc-600 dark:text-zinc-400">一个搜索框，查找结果按资产列表的样式显示。点击“试一试”可实际搜索。</p>
        </div>
      {:else}
      <p class="font-mono text-xs tracking-wide text-zinc-600 uppercase dark:text-zinc-400">
        预览 ·
        {#if shownProgress}第 {shownProgress.step} 步，共 {shownProgress.of} 步{:else if def.steps[selected]?.kind === 'done'}结束{:else}无需询问，运行时自动执行并继续{/if}
      </p>
      <FlowPreview step={def.steps[selected] ?? null} flowName={name} categories={flowCategories} progress={shownProgress} {allCategories} {relationTypes} />
      {/if}
    </aside>
  </form>
{/if}
