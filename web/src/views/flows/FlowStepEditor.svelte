<script lang="ts">
  // The settings of one step of a flow (docs/flows.md), as its card in the
  // editor shows them.
  import { untrack } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { AssetWithDetails, Category, Field, GeneratorInfo, RelationType } from '../../lib/models';
  import type { Change, ChangeKind, FieldValue, Flow, LinkFind, Option, Question, Step } from '../../lib/flows';
  import { optionLabel, questionTypes } from '../../lib/flows';
  import { codeSeriesProblem, kindLabels, setsOn, setsOnText, stepsUsing, valuesBefore, type AvailableValue } from '../../lib/flowEditor';
  import { keyFrom, valueFrom } from '../../lib/keys';
  import CategoryPicker from '../../components/CategoryPicker.svelte';
  import DerivedKey from '../../components/DerivedKey.svelte';
  import LocationPicker from '../../components/LocationPicker.svelte';
  import TemplateInput from '../../components/TemplateInput.svelte';

  let {
    prefix,
    step = $bindable(),
    steps = [],
    at = 0,
    categories,
    categoryIDs,
    fields,
    byCategory = [],
    fieldsKnown = true,
    flows,
    destinations,
    templates,
    hooks,
    allCategories = [],
    allFields = [],
    relationTypes = [],
  }: {
    /** Unique on the page, for the ids of its controls. */
    prefix: string;
    step: Step;
    /** The flow's steps, this one among them at at: those after it may use its questions. */
    steps?: Step[];
    at?: number;
    /** The flow's categories. */
    categories: Category[];
    /** The flow's categories, by ID, as its definition lists them (those of categories when not given). */
    categoryIDs?: string[];
    /** The fields an asset in any of the flow's categories records. */
    fields: Field[];
    /** The fields each of the flow's categories records, and the keys of those it requires, for Set fields to choose from. */
    byCategory?: { category: Category; fields: Field[]; required?: string[] }[];
    /** Whether byCategory has come for every category, so that none means none. */
    fieldsKnown?: boolean;
    flows: Flow[];
    destinations: { value: string; label: string }[];
    templates: { id: string; name: string }[];
    hooks: { key: string; label: string }[];
    /** Every category and field, and the relation types, for a Link step, which may link to anything. */
    allCategories?: Category[];
    allFields?: Field[];
    relationTypes?: RelationType[];
  } = $props();

  const p = $derived(prefix);
  const changeKinds: [ChangeKind, string][] = [
    ['archive', '归档'],
    ['condition', '设置其状态'],
    ['borrow', '借给运行此流程的人'],
    ['return', '归还'],
    ['place', '移到某个位置'],
    ['category', '移到其他分类'],
    ['hook', '触发钩子'],
    ['confirm', '确认（已启用审核状态时）'],
  ];

  // Create: the code it gives what it files (#409). The types of code that
  // run in series are asked for once a step gives one, and what the next
  // of its series would be now, as the example is typed: the server's
  // word, since it alone knows which codes are taken. Asking takes none.
  let codeKinds = $state<GeneratorInfo[] | null>(null);
  let codeNext = $state('');
  let codeRefused = $state('');
  $effect(() => {
    if (!step.code || untrack(() => codeKinds)) return;
    void request<{ generators: GeneratorInfo[] }>('GET', '/generators').then(
      (r) => (codeKinds = (r.generators ?? []).filter((g) => g.printable)),
      () => (codeKinds = []),
    );
  });
  $effect(() => {
    const code = step.code;
    codeNext = '';
    codeRefused = '';
    if (!code || codeSeriesProblem(code)) return;
    const { type, like } = code;
    // What was asked last is what is shown: an answer for an example
    // since changed is dropped.
    const asked = setTimeout(() => {
      void request<{ code: string }>('GET', `/generators/${encodeURIComponent(type)}/next-code?like=${encodeURIComponent(like.trim())}`).then(
        (r) => {
          if (step.code?.type === type && step.code.like === like) codeNext = r.code;
        },
        (e) => {
          if (step.code?.type === type && step.code.like === like) codeRefused = messageOf(e);
        },
      );
    }, 300);
    return () => clearTimeout(asked);
  });
  const codeHint = $derived.by(() => {
    if (!step.code) return '';
    const p = codeSeriesProblem(step.code);
    if (p) return step.code.like.trim() ? `${p}。` : '序列示例，例如 WM-0001。会保留其中的字母与补零格式，每归档一项就分配下一个编号。';
    if (codeRefused) return codeRefused;
    return codeNext ? `下一项归档的编号将是 ${codeNext}。` : '';
  });

  // Form: each question, by a number of its own, so that removing or moving
  // one leaves the others' keys as they were: those it came with are not
  // made from their text, as later steps may use them; those added here
  // are, until changed. Its choices are numbered the same way.
  const came = untrack(() => (step.questions ?? []).map((q) => q.key));
  const qids = $state(came.map((_, i) => i));
  let nextQ = came.length;
  const oids = $state<Record<number, number[]>>({});
  let nextO = 0;
  const cameOptions = new Set<number>();
  untrack(() =>
    (step.questions ?? []).forEach((q, i) => {
      oids[i] = (q.options ?? []).map(() => {
        cameOptions.add(nextO);
        return nextO++;
      });
    }),
  );

  function setQuestion(i: number, change: Partial<Question>) {
    const list = [...(step.questions ?? [])];
    list[i] = { ...list[i]!, ...change };
    step.questions = list;
  }
  function addQuestion() {
    qids.push(nextQ);
    oids[nextQ++] = [];
    step.questions = [...(step.questions ?? []), { key: '', label: '', type: 'text' }];
  }
  function removeQuestion(i: number) {
    qids.splice(i, 1);
    step.questions = (step.questions ?? []).filter((_, j) => j !== i);
  }
  function moveQuestion(i: number, by: -1 | 1) {
    const j = i + by;
    const list = [...(step.questions ?? [])];
    if (j < 0 || j >= list.length) return;
    [list[i], list[j]] = [list[j]!, list[i]!];
    [qids[i], qids[j]] = [qids[j]!, qids[i]!];
    step.questions = list;
  }
  function setType(i: number, type: Question['type']) {
    const q = step.questions![i]!;
    const change: Partial<Question> = { type };
    if (type === 'choice' && !q.options?.length) {
      change.options = [{ value: '', label: '' }];
      oids[qids[i]!] = [nextO++];
    }
    if (type !== 'choice') change.options = undefined;
    // A default that suited the old type may not suit the new.
    if (type === 'yes_no' || type === 'choice' || type === 'person' || type === 'photo') change.default = '';
    setQuestion(i, change);
  }
  function setOption(i: number, j: number, change: Partial<Option>) {
    const options = [...(step.questions![i]!.options ?? [])];
    options[j] = { ...options[j]!, ...change };
    setQuestion(i, { options });
  }
  function addOption(i: number) {
    (oids[qids[i]!] ??= []).push(nextO++);
    setQuestion(i, { options: [...(step.questions![i]!.options ?? []), { value: '', label: '' }] });
  }
  function removeOption(i: number, j: number) {
    oids[qids[i]!]?.splice(j, 1);
    setQuestion(i, { options: (step.questions![i]!.options ?? []).filter((_, k) => k !== j) });
  }

  const asValue = (key: string) => `{${key}}`;
  // What renaming a question's key breaks: the later steps that use it.
  function renameWarning(key: string): string {
    const later = steps.slice(at + 1);
    const using = stepsUsing(later, key);
    if (!using.length) return '';
    const named = using.map((s) => `第 ${at + 2 + later.indexOf(s)} 步（${kindLabels[s.kind]}${s.title ? `：${s.title}` : ''}）`);
    const list = named.length > 1 ? `${named.slice(0, -1).join('、')}和${named.at(-1)}` : named[0]!;
    return `${list}使用了 {${key}}：请在那里一并修改，否则将无法引用该值。`;
  }

  // Set fields: its rows, the fields to choose from by category, and the
  // photo questions asked before it.
  const fieldOf = (key: string) => fields.find((f) => f.key === key);
  function setRow(i: number, change: Partial<FieldValue>) {
    const list = [...(step.fields ?? [])];
    list[i] = { ...list[i]!, ...change };
    step.fields = list;
  }
  function moveRow(i: number, by: -1 | 1) {
    const j = i + by;
    const list = [...(step.fields ?? [])];
    if (j < 0 || j >= list.length) return;
    [list[i], list[j]] = [list[j]!, list[i]!];
    step.fields = list;
  }
  // A choice field offers its choices as fixed values.
  function fixedValues(key: string): { value: string; label: string }[] {
    const f = fieldOf(key);
    if (f?.validation_type === 'select') return (f.options?.choices ?? []).map((c) => ({ value: c.value, label: c.label }));
    return [];
  }
  const photoQuestions = $derived(
    steps
      .slice(0, at)
      .flatMap((s) => (s.kind === 'form' ? (s.questions ?? []) : []))
      .filter((q) => q.type === 'photo'),
  );
  const placement = $derived(step.kind === 'set_fields' ? setsOnText[setsOn(steps, at)] : '');

  function setChange(i: number, change: Partial<Change>) {
    const list = [...(step.changes ?? [])];
    list[i] = { ...list[i]!, ...change };
    step.changes = list;
  }

  function toggleFindBy(by: 'scan' | 'search' | 'list', on: boolean) {
    const list = new Set(step.find_by ?? []);
    if (on) list.add(by);
    else list.delete(by);
    step.find_by = (['scan', 'search', 'list'] as const).filter((b) => list.has(b));
  }

  // Link (#264): how it links, each type read either way round, as the
  // asset's page reads a link ("contained in", "contains"); a type that
  // reads the same both ways, once.
  const relationChoices = $derived(
    relationTypes.flatMap((t) =>
      t.is_symmetric
        ? [{ value: `${t.id}:out`, label: `${t.name}…` }]
        : [
            { value: `${t.id}:in`, label: `${t.inverse_name}…` },
            { value: `${t.id}:out`, label: `${t.name}…` },
          ],
    ),
  );
  const linkType = $derived(relationTypes.find((t) => t.id === step.relation_type));
  const relationValue = $derived(step.relation_type ? `${step.relation_type}:${step.outgoing || linkType?.is_symmetric ? 'out' : 'in'}` : '');
  function setRelation(value: string) {
    const [id, way] = value.split(':');
    step.relation_type = id || undefined;
    step.outgoing = way === 'out' || undefined;
  }
  function setSource(found: boolean) {
    if (found) {
      step.assets = undefined;
      step.find = { find_by: ['scan', 'search', 'list'] };
    } else {
      step.find = undefined;
      step.repeat = step.required = step.allow_create = undefined;
      step.create_category = undefined;
      step.assets = [];
    }
  }
  function setFind(change: Partial<LinkFind>) {
    step.find = { ...(step.find ?? { find_by: [] }), ...change };
  }
  function toggleLinkFindBy(by: 'scan' | 'search' | 'list', on: boolean) {
    const list = new Set(step.find?.find_by ?? []);
    if (on) list.add(by);
    else list.delete(by);
    setFind({ find_by: (['scan', 'search', 'list'] as const).filter((b) => list.has(b)) });
  }
  // The assets a Link step names, by name once read, and finding more.
  let assetNames = $state<Record<string, string>>({});
  let assetSearch = $state('');
  let assetsFound = $state<{ id: string; name: string; where: string }[] | null>(null);
  let assetError = $state('');
  $effect(() => {
    for (const id of step.assets ?? []) {
      if (id in untrack(() => assetNames)) continue;
      assetNames[id] = '';
      void request<{ asset: AssetWithDetails }>('GET', `/assets/${encodeURIComponent(id)}`).then(
        (r) => (assetNames[id] = r.asset.asset.name),
        () => (assetNames[id] = '已不存在的资产'),
      );
    }
  });
  async function findAssets() {
    assetError = '';
    const q = assetSearch.trim();
    if (!q) return;
    try {
      const list = (await request<{ assets: AssetWithDetails[] }>('GET', `/assets?search=${encodeURIComponent(q)}`)).assets ?? [];
      assetsFound = list
        .filter((a) => !(step.assets ?? []).includes(a.asset.id))
        .slice(0, 20)
        .map((a) => ({ id: a.asset.id, name: a.asset.name, where: a.categories.map((c) => c.name).join(', ') }));
    } catch (err) {
      assetError = messageOf(err);
    }
  }
  function addAsset(a: { id: string; name: string }) {
    assetNames[a.id] = a.name;
    step.assets = [...(step.assets ?? []), a.id];
    assetsFound = (assetsFound ?? []).filter((x) => x.id !== a.id);
  }

  // Choose category's Offer: every category the flow has, which is saved
  // as no list, or some, ticked. Some is never none, which would be saved
  // as every.
  const offersSome = $derived(!!step.categories?.length);
  let offerNote = $state('');
  function offerEvery(every: boolean) {
    offerNote = '';
    step.categories = every ? undefined : categories.map((c) => c.id);
  }
  function toggleOffered(box: HTMLInputElement, id: string) {
    const list = new Set(step.categories ?? []);
    if (box.checked) list.add(id);
    else list.delete(id);
    const some = categories.map((c) => c.id).filter((c) => list.has(c));
    if (!some.length) {
      box.checked = true;
      offerNote = '至少提供一个分类，或选择全部分类。';
      return;
    }
    offerNote = '';
    step.categories = some;
  }

  // Set fields: which of the flow's categories require each field, as
  // Create needs them, and whether there are any fields to set at all.
  const requiredBy = $derived.by(() => {
    const out: Record<string, string[]> = {};
    for (const g of byCategory) for (const key of g.required ?? []) (out[key] ??= []).push(g.category.name);
    return out;
  });
  const andList = (names: string[]) => (names.length > 1 ? `${names.slice(0, -1).join('、')}和${names.at(-1)}` : (names[0] ?? ''));
  const noFields = $derived(fieldsKnown && !byCategory.some((g) => g.fields.length));
  // What its categories require that no row here sets, when it fills the
  // new asset.
  const requiredLeft = $derived(
    step.kind === 'set_fields' && setsOn(steps, at) === 'new'
      ? Object.keys(requiredBy).filter((key) => !(step.fields ?? []).some((r) => r.field === key))
      : [],
  );

  // The values this step can name, in its templates and its Only when: those
  // every run has, and those the steps before it set (#169).
  const categoryNames = $derived(Object.fromEntries(categories.map((c) => [c.id, c.name])));
  const available = $derived(valuesBefore({ category_ids: categoryIDs ?? categories.map((c) => c.id), steps }, at, fields, categoryNames));

  // Only when: a condition on a value set before it, compared with what
  // suits that value.
  const depends = $derived(step.when ? available.find((v) => v.key === step.when!.value) : undefined);
  function firstTo(v: AvailableValue | undefined): string {
    switch (v?.input.kind) {
      case 'category':
        return (v.key === 'category' ? categories[0]?.name : categories[0]?.id) ?? '';
      case 'choices':
        return v.input.options[0]?.value ?? '';
    }
    return '';
  }
  function setWhen(on: boolean) {
    if (!on) {
      step.when = null;
      return;
    }
    // The category, if chosen before it; else the latest value a step sets.
    const v = available.find((a) => a.key === 'category_id') ?? [...available].reverse().find((a) => a.from !== '每次运行') ?? available[0];
    step.when = { value: v?.key ?? 'category_id', op: 'is', to: firstTo(v) };
  }
  function setWhenValue(key: string) {
    step.when = { ...step.when!, value: key, to: firstTo(available.find((a) => a.key === key)) };
  }
  // What the value is compared with, as a list: its choices, and what it
  // is now when that is not among them.
  const comparedOptions = $derived.by((): { value: string; label: string }[] => {
    const v = depends;
    const list =
      v?.input.kind === 'category'
        ? categories.map((c) => ({ value: v.key === 'category' ? c.name : c.id, label: c.name }))
        : v?.input.kind === 'choices'
          ? v.input.options
          : [];
    const to = step.when?.to ?? '';
    return to && !list.some((o) => o.value === to) ? [{ value: to, label: to }, ...list] : list;
  });
</script>

<div class="space-y-3 text-sm">
  {#if step.kind !== 'label' && step.kind !== 'change' && step.kind !== 'set_fields'}
    <div class="sm:max-w-[50%]">
      <label class="label" for="{p}-title">标题</label>
      <TemplateInput id="{p}-title" name="标题" labelled values={available} bind:value={step.title} />
    </div>
  {/if}
  {#if step.kind === 'confirm' || step.kind === 'done' || step.kind === 'form' || step.kind === 'find' || (step.kind === 'link' && step.find)}
    <div>
      <label class="label" for="{p}-text">文本</label>
      <TemplateInput
        id="{p}-text"
        name="文本"
        labelled
        values={available}
        placeholder={step.kind === 'done' ? '{asset} 已归档。' : ''}
        describedby="{p}-text-help"
        bind:value={step.text}
      />
      <p id="{p}-text-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        可以引用前面设置的值，例如 {'{owner}'} 或 {'{asset}'}：输入 {'{'} 或点击 {'{ }'} 按钮选择。
      </p>
    </div>
  {/if}

  {#if step.kind === 'choose_category'}
    <fieldset>
      <legend class="label">提供分类</legend>
      <label class="flex items-center gap-2">
        <input type="radio" name="{p}-offer" checked={!offersSome} onchange={() => offerEvery(true)} />
        流程中的所有分类，包括之后新增的
      </label>
      <label class="flex items-center gap-2">
        <input type="radio" name="{p}-offer" checked={offersSome} onchange={() => offerEvery(false)} />
        仅其中部分分类
      </label>
      {#if offersSome}
        <fieldset class="pl-6" aria-describedby={offerNote ? `${p}-offer-note` : undefined}>
          <legend class="sr-only">它提供的分类</legend>
          {#each categories as c (c.id)}
            <label class="mr-4 inline-flex items-center gap-2">
              <input type="checkbox" checked={step.categories?.includes(c.id)} onchange={(e) => toggleOffered(e.currentTarget, c.id)} />
              {c.name}
            </label>
          {/each}
        </fieldset>
        {#if offerNote}<p id="{p}-offer-note" class="error-text" role="alert">{offerNote}</p>{/if}
      {/if}
    </fieldset>
    <div>
      <label class="label" for="{p}-fixed">或固定为</label>
      <select id="{p}-fixed" class="input" bind:value={step.fixed}>
        <option value="">— 让用户选择 —</option>
        {#each categories as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
      </select>
    </div>
  {:else if step.kind === 'form'}
    <fieldset class="space-y-2">
      <legend class="label">问题</legend>
      <p class="text-xs text-zinc-600 dark:text-zinc-400">
        每个答案都可以作为后续步骤使用的值，例如 {'{what}'}；设置字段步骤会把它写入字段。
      </p>
      {#each step.questions ?? [] as q, i (qids[i] ?? -1 - i)}
        {@const qid = qids[i] ?? -1}
        {@const n = i + 1}
        <div class="space-y-2 rounded border border-zinc-200 p-2 dark:border-zinc-800" role="group" aria-label="问题 {n}">
          <div class="grid items-start gap-2 sm:grid-cols-[1fr_9rem]">
            <div>
              <input class="input" aria-label="问题 {n}" placeholder="它是什么？" value={q.label} oninput={(e) => setQuestion(i, { label: e.currentTarget.value })} />
              <DerivedKey
                id="{p}-question-{qid}-key"
                bind:value={() => q.key, (key) => setQuestion(i, { key })}
                from={q.label}
                follows={qid >= came.length}
                derive={keyFrom}
                what="问题 {n} 的键"
                lead="用作"
                format={asValue}
                warning={renameWarning(came[qid] ?? '')}
                pattern="[a-z][a-z0-9_]*"
                maxlength={64}
              />
            </div>
            <select class="input" aria-label="问题 {n} 的类型" value={q.type || 'text'} onchange={(e) => setType(i, e.currentTarget.value as Question['type'])}>
              {#each questionTypes as [t, name] (t)}<option value={t}>{name}</option>{/each}
            </select>
          </div>
          {#if q.type === 'choice'}
            <fieldset class="space-y-2 pl-2">
              <legend class="text-xs font-semibold">选项</legend>
              {#each q.options ?? [] as o, j (oids[qid]?.[j] ?? -1 - j)}
                {@const oid = oids[qid]?.[j] ?? -1}
                <div class="flex flex-wrap items-start gap-2">
                  <div class="flex-1">
                    <input class="input" aria-label="问题 {n} 的选项 {j + 1}" placeholder="例如：橡木" value={o.label ?? ''} oninput={(e) => setOption(i, j, { label: e.currentTarget.value })} />
                    <DerivedKey
                      id="{p}-question-{qid}-choice-{oid}"
                      bind:value={() => o.value, (value) => setOption(i, j, { value })}
                      from={o.label ?? ''}
                      follows={!cameOptions.has(oid)}
                      derive={valueFrom}
                      what="问题 {n} 的选项 {j + 1} 的值"
                      lead="答案值"
                      maxlength={255}
                    />
                  </div>
                  <button type="button" class="btn-secondary" aria-label="移除问题 {n} 的选项 {j + 1}" onclick={() => removeOption(i, j)}>移除</button>
                </div>
              {/each}
              <button type="button" class="btn-secondary" onclick={() => addOption(i)}>添加选项</button>
            </fieldset>
          {/if}
          <div class="grid gap-2 sm:grid-cols-2">
            <input class="input" aria-label="问题 {n} 的帮助文本" placeholder="帮助文本" value={q.help ?? ''} oninput={(e) => setQuestion(i, { help: e.currentTarget.value })} />
            {#if q.type === 'yes_no' || q.type === 'choice'}
              <select class="input" aria-label="问题 {n} 的默认值" value={q.default ?? ''} onchange={(e) => setQuestion(i, { default: e.currentTarget.value })}>
                <option value="">无默认值</option>
                {#if q.type === 'yes_no'}
                  <option value="yes">是</option>
                  <option value="no">否</option>
                {:else}
                  {#each (q.options ?? []).filter((o) => o.value) as o (o.value)}<option value={o.value}>{optionLabel(o)}</option>{/each}
                {/if}
              </select>
            {:else if q.type !== 'photo' && q.type !== 'person'}
              <TemplateInput
                id="{p}-question-{qid}-default"
                name="问题 {n} 的默认值"
                values={available}
                placeholder="默认值，例如 {'{user}'}"
                bind:value={() => q.default ?? '', (v) => setQuestion(i, { default: v })}
              />
            {/if}
          </div>
          <div class="flex flex-wrap items-center justify-between gap-2">
            <label class="inline-flex min-h-11 items-center gap-2"><input type="checkbox" checked={!!q.required} onchange={(e) => setQuestion(i, { required: e.currentTarget.checked })} /> 必填</label>
            <span class="flex gap-1">
              <button type="button" class="btn-secondary px-0" aria-label="上移问题 {n}" disabled={i === 0} onclick={() => moveQuestion(i, -1)}>↑</button>
              <button type="button" class="btn-secondary px-0" aria-label="下移问题 {n}" disabled={i === (step.questions ?? []).length - 1} onclick={() => moveQuestion(i, 1)}>↓</button>
              <button type="button" class="btn-secondary" aria-label="移除问题 {n}" onclick={() => removeQuestion(i)}>移除</button>
            </span>
          </div>
        </div>
      {/each}
      <button type="button" class="btn-secondary" onclick={addQuestion}>添加问题</button>
    </fieldset>
  {:else if step.kind === 'set_fields'}
    <p class="font-semibold" id="{p}-placement">{placement}</p>
    <fieldset class="space-y-2" aria-describedby="{p}-placement">
      <legend class="label">字段</legend>
      {#if noFields}
        <p class="text-sm">
          {#if !categories.length}
            此流程还没有分类，因此没有可设置的字段：请在 <a class="underline" href="#flow-categories-label">存入或取出的分类</a> 下选择分类。
          {:else}
            此流程的分类未记录任何字段；请到分类的“字段”页签中添加：
            {#each categories as c, i (c.id)}{i ? ', ' : ''}<a class="underline" href="/categories/{encodeURIComponent(c.id)}?tab=fields">{c.name}</a>{/each}.
          {/if}
        </p>
      {:else}
        <p class="text-xs text-zinc-600 dark:text-zinc-400">
          每个值可以是答案（例如 {'{until}'}）、每次运行都有的值（例如 {'{today}'} 或 {'{user}'}）、从今天起算的日期（例如 {'{today+3m}'}）、固定文本，或它们的组合。
        </p>
      {/if}
      {#each step.fields ?? [] as row, i (i)}
        {@const n = i + 1}
        {@const fixed = fixedValues(row.field)}
        <div class="grid items-start gap-2 rounded border border-zinc-200 p-2 sm:grid-cols-[1fr_1fr_auto] dark:border-zinc-800" role="group" aria-label="字段 {n}">
          <div>
            <select
              class="input"
              aria-label="字段 {n}"
              aria-describedby={requiredBy[row.field] ? `${p}-row-${i}-required` : undefined}
              value={row.field}
              onchange={(e) => setRow(i, { field: e.currentTarget.value })}
            >
              <option value="">选择字段…</option>
              {#if row.field && !fieldOf(row.field)}<option value={row.field}>{row.field}</option>{/if}
              {#each byCategory as g (g.category.id)}
                <optgroup label={g.category.name}>
                  {#each g.fields as f (f.key)}<option value={f.key}>{f.label}{g.required?.includes(f.key) ? '（必填）' : ''}</option>{/each}
                </optgroup>
              {/each}
            </select>
            {#if requiredBy[row.field]}
              <p id="{p}-row-{i}-required" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">{andList(requiredBy[row.field]!)} 要求必填</p>
            {/if}
          </div>
          <div>
            <TemplateInput
              id="{p}-row-{i}-value"
              name="字段 {n} 的值"
              values={available}
              placeholder={fieldOf(row.field)?.validation_type === 'date' ? '{today}' : '{user}'}
              list={fixed.length ? `${p}-row-${i}-fixed` : undefined}
              bind:value={() => row.value, (v) => setRow(i, { value: v ?? '' })}
            />
            {#if fixed.length}
              <datalist id="{p}-row-{i}-fixed">
                {#each fixed as v (v.value)}<option value={v.value} label={v.label}></option>{/each}
              </datalist>
              <p class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">可选值：{fixed.map((v) => v.value).join(', ')}</p>
            {/if}
          </div>
          <span class="flex gap-1">
            <button type="button" class="btn-secondary px-0" aria-label="上移字段 {n}" disabled={i === 0} onclick={() => moveRow(i, -1)}>↑</button>
            <button type="button" class="btn-secondary px-0" aria-label="下移字段 {n}" disabled={i === (step.fields ?? []).length - 1} onclick={() => moveRow(i, 1)}>↓</button>
            <button type="button" class="btn-secondary" aria-label="移除字段 {n}" onclick={() => (step.fields = (step.fields ?? []).filter((_, j) => j !== i))}>移除</button>
          </span>
        </div>
      {/each}
      {#if !noFields}
        <button type="button" class="btn-secondary" onclick={() => (step.fields = [...(step.fields ?? []), { field: '', value: '' }])}>添加字段</button>
      {/if}
      {#if requiredLeft.length}
        <p class="text-xs text-zinc-600 dark:text-zinc-400">
          创建步骤还需要以下字段，除非此前另一个设置字段步骤已经设置它们：
          {requiredLeft.map((key) => `${fieldOf(key)?.label ?? key}（${andList(requiredBy[key]!)} 要求必填）`).join('；')}。
        </p>
      {/if}
    </fieldset>
    <div class="sm:max-w-[50%]">
      <label class="label" for="{p}-photo">它的照片</label>
      <select id="{p}-photo" class="input" value={step.photo ?? ''} onchange={(e) => (step.photo = e.currentTarget.value || undefined)}>
        <option value="">无</option>
        {#each photoQuestions as q (q.key)}<option value={`{${q.key}}`}>{q.label || q.key}</option>{/each}
      </select>
    </div>
  {:else if step.kind === 'find'}
    <fieldset>
      <legend class="label">查找方式</legend>
      {#each [['scan', '扫描它的编号'], ['search', '搜索'], ['list', '从列表中选择']] as [by, label] (by)}
        <label class="mr-4 inline-flex items-center gap-2">
          <input type="checkbox" checked={step.find_by?.includes(by as 'scan')} onchange={(e) => toggleFindBy(by as 'scan', e.currentTarget.checked)} />
          {label}
        </label>
      {/each}
    </fieldset>
    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="{p}-filed">仅限某个流程归档的内容</label>
        <select id="{p}-filed" class="input" bind:value={step.filed_by}>
          <option value="">— 其分类中的任何内容 —</option>
          {#each flows as f (f.id)}<option value={f.id}>{f.name}</option>{/each}
        </select>
      </div>
      <div>
        <label class="label" for="{p}-match">仅在某个字段满足条件时</label>
        <div class="flex flex-wrap gap-2">
          <select
            id="{p}-match"
            class="input"
            value={step.match?.field ?? ''}
            onchange={(e) => (step.match = e.currentTarget.value ? { field: e.currentTarget.value, value: step.match?.value ?? '{user}' } : null)}
          >
            <option value="">—</option>
            {#each fields as f (f.key)}<option value={f.key}>{f.label}</option>{/each}
          </select>
          {#if step.match}
            <TemplateInput
              id="{p}-match-value"
              name="匹配的值"
              class="min-w-48 flex-1"
              values={available}
              placeholder={'{user}'}
              bind:value={() => step.match?.value ?? '', (v) => (step.match = { field: step.match!.field, value: v ?? '' })}
            />
          {/if}
        </div>
      </div>
    </div>
  {:else if step.kind === 'link'}
    <div class="sm:max-w-[50%]">
      <label class="label" for="{p}-relation">关联方式</label>
      <select id="{p}-relation" class="input" value={relationValue} aria-describedby="{p}-relation-help" onchange={(e) => setRelation(e.currentTarget.value)}>
        <option value="">请选择…</option>
        {#each relationChoices as c (c.value)}<option value={c.value}>{c.label}</option>{/each}
      </select>
      <p id="{p}-relation-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        {#if linkType}
          它的页面会显示“{relationValue.endsWith(':out') ? linkType.name : linkType.inverse_name}”和另一方的名称。
          {#if linkType.is_single}每个物品按这种方式只能关联到一个其他物品，因此再次关联会移动已有关系，确认步骤也会说明这一点。{/if}
        {:else}
          从找到或归档的资产读取，与资产页面的关联显示方式一致。关联类型在 <a class="underline" href="/relations">关联类型</a> 中设置。
        {/if}
      </p>
    </div>
    <fieldset>
      <legend class="label">关联到</legend>
      <label class="flex min-h-11 items-center gap-2">
        <input type="radio" name="{p}-source" checked={!!step.find} onchange={() => setSource(true)} />
        用户找到的内容
      </label>
      <label class="flex min-h-11 items-center gap-2">
        <input type="radio" name="{p}-source" checked={!step.find} onchange={() => setSource(false)} />
        你固定的资产：每次直接关联，无需询问
      </label>
    </fieldset>
    {#if step.find}
      <fieldset>
        <legend class="label">查找方式</legend>
        {#each [['scan', '扫描它的编号'], ['search', '搜索'], ['list', '从列表中选择']] as [by, label] (by)}
          <label class="mr-4 inline-flex items-center gap-2">
            <input type="checkbox" checked={step.find.find_by.includes(by as 'scan')} onchange={(e) => toggleLinkFindBy(by as 'scan', e.currentTarget.checked)} />
            {label}
          </label>
        {/each}
      </fieldset>
      <div>
        <CategoryPicker
          id="{p}-link-categories"
          label="范围"
          categories={allCategories}
          value={step.find.categories ?? []}
          onchange={(v) => setFind({ categories: v.length ? v : undefined })}
        />
        <p class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">不选时，范围为所有他们可以改动的资产。所选分类下的子分类也包括在内。</p>
      </div>
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="{p}-link-filed">仅限某个流程归档的内容</label>
          <select id="{p}-link-filed" class="input" value={step.find.filed_by ?? ''} onchange={(e) => setFind({ filed_by: e.currentTarget.value || undefined })}>
            <option value="">— 其中的任何内容 —</option>
            {#each flows as f (f.id)}<option value={f.id}>{f.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="{p}-link-match">仅在某个字段满足条件时</label>
          <div class="flex flex-wrap gap-2">
            <select
              id="{p}-link-match"
              class="input"
              value={step.find.match?.field ?? ''}
              onchange={(e) => setFind({ match: e.currentTarget.value ? { field: e.currentTarget.value, value: step.find?.match?.value ?? '' } : null })}
            >
              <option value="">—</option>
              {#each allFields as f (f.key)}<option value={f.key}>{f.label}</option>{/each}
            </select>
            {#if step.find.match}
              <TemplateInput
                id="{p}-link-match-value"
                name="匹配的值"
                class="min-w-48 flex-1"
                values={available}
                placeholder={'{owner}'}
                bind:value={() => step.find?.match?.value ?? '', (v) => setFind({ match: { field: step.find!.match!.field, value: v ?? '' } })}
              />
            {/if}
          </div>
        </div>
      </div>
      <fieldset>
        <legend class="label">数量</legend>
        <label class="flex min-h-11 items-center gap-2">
          <input type="radio" name="{p}-repeat" checked={!step.repeat} onchange={() => (step.repeat = undefined)} />
          一个
        </label>
        <label class="flex min-h-11 items-center gap-2">
          <input type="radio" name="{p}-repeat" checked={!!step.repeat} onchange={() => (step.repeat = true)} />
          任意数量，可“再添加一个”或“完成”
        </label>
      </fieldset>
      <label class="flex min-h-11 items-center gap-2">
        <input type="checkbox" checked={!!step.required} onchange={(e) => (step.required = e.currentTarget.checked || undefined)} />
        必填：用户不能跳过
      </label>
      <div class="space-y-2">
        <label class="flex min-h-11 items-center gap-2">
          <input
            type="checkbox"
            checked={!!step.allow_create}
            aria-describedby="{p}-create-help"
            onchange={(e) => {
              step.allow_create = e.currentTarget.checked || undefined;
              if (!step.allow_create) step.create_category = undefined;
            }}
          />
          不在列表中？允许用户添加
        </label>
        {#if step.allow_create}
          <div class="pl-6 sm:max-w-[50%]">
            <label class="label" for="{p}-create-category">所属分类</label>
            <select id="{p}-create-category" class="input" value={step.create_category ?? ''} onchange={(e) => (step.create_category = e.currentTarget.value || undefined)}>
              <option value="">请选择…</option>
              {#each allCategories as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
            </select>
          </div>
        {/if}
        <p id="{p}-create-help" class="text-xs text-zinc-600 dark:text-zinc-400">
          仅需填写名称，因此该分类不能有必填字段。
        </p>
      </div>
    {:else}
      <div class="space-y-2">
        {#if step.assets?.length}
          <ul class="space-y-1" aria-label="它关联到的资产">
            {#each step.assets as id, i (id)}
              <li class="flex flex-wrap items-center gap-2">
                <span>{assetNames[id] || '…'}</span>
                <button type="button" class="btn-sm" aria-label="移除 {assetNames[id] || '此资产'}" onclick={() => (step.assets = (step.assets ?? []).filter((_, j) => j !== i))}>移除</button>
              </li>
            {/each}
          </ul>
        {:else}
          <p class="text-sm">暂无。</p>
        {/if}
        <div class="flex flex-wrap items-end gap-2">
          <div class="grow">
            <label class="label" for="{p}-asset-search">添加资产</label>
            <input
              id="{p}-asset-search"
              class="input"
              type="search"
              placeholder="按名称或编号"
              bind:value={assetSearch}
              onkeydown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  void findAssets();
                }
              }}
            />
          </div>
          <button type="button" class="btn-secondary" onclick={findAssets}>查找</button>
        </div>
        {#if assetError}<p class="error-text" role="alert">{assetError}</p>{/if}
        {#if assetsFound}
          {#if assetsFound.length}
            <ul class="space-y-1" aria-label="查找结果">
              {#each assetsFound as a (a.id)}
                <li>
                  <button type="button" class="inline-flex min-h-11 items-center gap-2 text-left underline" onclick={() => addAsset(a)}>
                    添加 {a.name}{#if a.where}<span class="text-xs text-zinc-600 no-underline dark:text-zinc-400">{a.where}</span>{/if}
                  </button>
                </li>
              {/each}
            </ul>
          {:else}
            <p class="text-sm">未找到内容。</p>
          {/if}
        {/if}
      </div>
    {/if}
  {:else if step.kind === 'create'}
    <div>
      <label class="label" for="{p}-name">名称</label>
      <TemplateInput id="{p}-name" name="名称" labelled values={available} placeholder={'{owner}: {what}'} bind:value={step.name} />
    </div>
    <div>
      <label class="label" for="{p}-where">存放位置</label>
      <select
        id="{p}-where"
        class="input"
        value={step.location?.mode ?? ''}
        onchange={(e) => (step.location = e.currentTarget.value ? { mode: e.currentTarget.value as 'fixed' | 'scan' } : null)}
      >
        <option value="">不指定位置</option>
        <option value="fixed">放在固定位置</option>
        <option value="scan">用户扫描的位置</option>
      </select>
    </div>
    {#if step.location?.mode === 'fixed'}
      <LocationPicker id="{p}-place" value={step.location.asset_id ? { id: step.location.asset_id, name: '已选位置' } : null} onchange={(place) => (step.location = { mode: 'fixed', asset_id: place?.id })} />
    {/if}
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" checked={!!step.code} onchange={(e) => (step.code = e.currentTarget.checked ? { type: 'code128', like: '' } : undefined)} /> 分配编号：取序列中的下一个
    </label>
    {#if step.code}
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="{p}-code-type">编号类型</label>
          <select id="{p}-code-type" class="input" value={step.code.type} onchange={(e) => (step.code = { type: e.currentTarget.value, like: step.code?.like ?? '' })}>
            {#each codeKinds?.length ? codeKinds : [{ type: step.code.type, name: step.code.type }] as g (g.type)}<option value={g.type}>{g.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="{p}-code-like">所属序列</label>
          <input
            id="{p}-code-like"
            class="input font-mono"
            maxlength="80"
            placeholder="WM-0001"
            autocomplete="off"
            spellcheck="false"
            value={step.code.like}
            aria-describedby="{p}-code-next"
            oninput={(e) => (step.code = { type: step.code?.type ?? 'code128', like: e.currentTarget.value })}
          />
        </div>
      </div>
      <p id="{p}-code-next" class="text-xs text-zinc-600 dark:text-zinc-400" aria-live="polite">{codeHint}</p>
    {/if}
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" checked={!!step.confirm} onchange={(e) => (step.confirm = e.currentTarget.checked || undefined)} /> 按已确认状态归档（分类启用审核状态时）
    </label>
  {:else if step.kind === 'label'}
    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label class="label" for="{p}-mode">标签处理方式</label>
        <select id="{p}-mode" class="input" value={step.label?.mode ?? 'show'} onchange={(e) => (step.label = { ...(step.label ?? {}), mode: e.currentTarget.value as 'show' })}>
          <option value="show">在屏幕上显示</option>
          <option value="queue">加入打印队列</option>
          <option value="print">打印</option>
        </select>
      </div>
      {#if step.label?.mode !== 'show'}
        <div>
          <label class="label" for="{p}-dest">输出设备</label>
          <select id="{p}-dest" class="input" value={step.label?.destination ?? ''} onchange={(e) => (step.label = { mode: 'show', ...step.label, destination: e.currentTarget.value })}>
            <option value="">{step.label?.mode === 'queue' ? '模板适用的位置' : '请选择…'}</option>
            {#each destinations as d (d.value)}<option value={d.value}>{d.label}</option>{/each}
          </select>
        </div>
      {/if}
      <div>
        <label class="label" for="{p}-template">模板</label>
        <select id="{p}-template" class="input" value={step.label?.template_id ?? ''} onchange={(e) => (step.label = { mode: 'show', ...step.label, template_id: e.currentTarget.value })}>
          <option value="">使用其分类的模板</option>
          {#each templates as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
        </select>
      </div>
    </div>
  {:else if step.kind === 'change'}
    <fieldset class="space-y-2">
      <legend class="label">按顺序</legend>
      {#each step.changes ?? [] as c, i (i)}
        <div class="flex flex-wrap items-center gap-2" role="group" aria-label="更改 {i + 1}">
          <select class="input w-auto" aria-label="更改 {i + 1}" value={c.kind} onchange={(e) => setChange(i, { kind: e.currentTarget.value as ChangeKind })}>
            {#each changeKinds as [kind, label] (kind)}<option value={kind}>{label}</option>{/each}
          </select>
          {#if c.kind === 'condition'}
            <select class="input w-auto" aria-label="更改 {i + 1} 的状态" value={c.condition ?? ''} onchange={(e) => setChange(i, { condition: e.currentTarget.value })}>
              <option value="">请选择…</option>
              <option value="ok">正常</option>
              <option value="needs_maintenance">需要维护</option>
              <option value="out_of_service">停用</option>
            </select>
            <TemplateInput
              id="{p}-change-{i}-note"
              name="更改 {i + 1} 的备注"
              class="min-w-48 flex-1"
              values={available}
              placeholder="备注"
              bind:value={() => c.note ?? '', (v) => setChange(i, { note: v })}
            />
          {:else if c.kind === 'category'}
            <select class="input w-auto" aria-label="更改 {i + 1} 的分类" value={c.category_id ?? ''} onchange={(e) => setChange(i, { category_id: e.currentTarget.value })}>
              <option value="">请选择…</option>
              {#each categories as cat (cat.id)}<option value={cat.id}>{cat.name}</option>{/each}
            </select>
          {:else if c.kind === 'hook'}
            <select class="input w-auto" aria-label="更改 {i + 1} 的钩子" value={c.hook ?? ''} onchange={(e) => setChange(i, { hook: e.currentTarget.value })}>
              <option value="">请选择…</option>
              {#each hooks as a (a.key)}<option value={a.key}>{a.label}</option>{/each}
            </select>
          {/if}
          <button type="button" class="btn-sm" aria-label="移除更改 {i + 1}" onclick={() => (step.changes = (step.changes ?? []).filter((_, j) => j !== i))}>移除</button>
          {#if c.kind === 'place'}
            <div class="w-full">
              <LocationPicker id="{p}-change-{i}" value={c.asset_id ? { id: c.asset_id, name: '已选位置' } : null} onchange={(place) => setChange(i, { asset_id: place?.id })} />
            </div>
          {/if}
        </div>
      {/each}
      <button type="button" class="btn-secondary" onclick={() => (step.changes = [...(step.changes ?? []), { kind: 'archive' }])}>添加更改</button>
      <p class="text-xs text-zinc-600 dark:text-zinc-400">如需设置其字段，请在查找或归档它的步骤之后添加一个设置字段步骤。</p>
    </fieldset>
  {/if}

  {#if step.kind !== 'done'}
    <div class="flex flex-wrap items-center gap-2">
      <label class="inline-flex items-center gap-2"><input type="checkbox" checked={!!step.when} onchange={(e) => setWhen(e.currentTarget.checked)} /> 仅当</label>
      {#if step.when}
        <select
          class="input w-auto"
          aria-label="所依赖的值"
          aria-invalid={depends ? undefined : true}
          aria-describedby={depends ? undefined : `${p}-when-unknown`}
          value={step.when.value}
          onchange={(e) => setWhenValue(e.currentTarget.value)}
        >
          {#if !depends}<option value={step.when.value}>{`{${step.when.value}}`}</option>{/if}
          {#each available as v (v.key)}<option value={v.key}>{v.label} {`{${v.key}}`}</option>{/each}
        </select>
        <select class="input w-auto" aria-label="比较方式" value={step.when.op} onchange={(e) => (step.when = { ...step.when!, op: e.currentTarget.value as 'is' })}>
          <option value="is">等于</option>
          <option value="is_not">不等于</option>
          <option value="set">已填写</option>
          <option value="unset">未填写</option>
        </select>
        {#if step.when.op === 'is' || step.when.op === 'is_not'}
          {#if depends?.input.kind === 'category'}
            <select class="input w-auto" aria-label="所选分类" value={step.when.to ?? ''} onchange={(e) => (step.when = { ...step.when!, to: e.currentTarget.value })}>
              {#each comparedOptions as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
            </select>
          {:else if depends?.input.kind === 'choices'}
            <select class="input w-auto" aria-label="所选选项" value={step.when.to ?? ''} onchange={(e) => (step.when = { ...step.when!, to: e.currentTarget.value })}>
              {#each comparedOptions as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
            </select>
          {:else if depends?.input.kind === 'date'}
            <input type="date" class="input w-auto" aria-label="日期" value={step.when.to ?? ''} oninput={(e) => (step.when = { ...step.when!, to: e.currentTarget.value })} />
          {:else}
            <input class="input w-36" aria-label="值" value={step.when.to ?? ''} oninput={(e) => (step.when = { ...step.when!, to: e.currentTarget.value })} />
          {/if}
        {/if}
      {/if}
    </div>
    {#if step.when && !depends}
      <p id="{p}-when-unknown" class="error-text">{`{${step.when.value}}`} 未在此步骤之前设置：请选择前面步骤设置的值。</p>
    {/if}
    {#if depends?.note}<p class="text-xs text-zinc-600 dark:text-zinc-400">{depends.note}</p>{/if}
  {/if}
</div>
