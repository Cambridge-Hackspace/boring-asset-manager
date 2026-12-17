<script lang="ts">
  // Search terms (docs/data-model.md#related-terms): what things are
  // called, which search expands through. A term has a preferred label
  // and other names, and links to broader, narrower and related terms.
  import { onMount } from 'svelte';
  import { request } from '../lib/api';
  import { messageOf } from '../lib/errors';
  import type { Term, TermExpansion, TermImport, TermLink, WordNetStatus } from '../lib/models';
  import { session } from '../lib/session.svelte';
  import { neighborsOf, parseImport, sourceOf, splitNames, termMatches } from '../lib/terms';
  import ConfirmButton from '../components/ConfirmButton.svelte';
  import ErrorMessage from '../components/ErrorMessage.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  type Relation = 'broader' | 'narrower' | 'related';
  const relations: { key: Relation; label: string; hint: string }[] = [
    { key: 'broader', label: '上位词', hint: '搜索其中任一上位词时，也会找到这个词。' },
    { key: 'narrower', label: '下位词', hint: '搜索这个词时，也会找到它的下位词。' },
    { key: 'related', label: '相关词', hint: '会在搜索框旁作为建议显示，但不会用于搜索。' },
  ];

  let terms = $state<Term[]>([]);
  let links = $state<TermLink[]>([]);
  let imports = $state<TermImport[]>([]);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');
  let filter = $state('');
  // The term being edited: null for none, '' for a new one.
  let editing = $state<string | null>(null);
  let draft = $state({ label: '', alt_labels: '', note: '' });
  let adding = $state<Record<Relation, string>>({ broader: '', narrower: '', related: '' });

  let trial = $state('');
  let tried = $state<{ search: string; expansion: TermExpansion[]; related: string[] } | null>(null);

  let importName = $state('');
  let importFile = $state<File | null>(null);

  // Seeding from WordNet (docs/data-model.md#seeding-from-wordnet).
  let wordnet = $state<WordNetStatus | null>(null);
  let wordnetError = $state('');
  // Every meaning of a common word is a lot: WordNet has 33 of head.
  let senses = $state('3');
  let seeding = $state(false);
  let sourceDraft = $state('');
  let wordnetFile = $state<File | null>(null);
  const canSetSource = session.can('settings.manage');

  const byId = $derived(new Map(terms.map((t) => [t.id, t])));
  const shown = $derived(terms.filter((t) => termMatches(t, filter)));
  const current = $derived(editing ? byId.get(editing) : undefined);
  const near = $derived(editing ? neighborsOf(editing, links) : { broader: [], narrower: [], related: [] });

  async function load() {
    try {
      const out = await request<{ terms: Term[]; links: TermLink[]; imports: TermImport[] }>('GET', '/terms');
      terms = out.terms ?? [];
      links = out.links ?? [];
      imports = out.imports ?? [];
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);
  onMount(loadWordNet);

  async function loadWordNet() {
    try {
      wordnet = await request<WordNetStatus>('GET', '/terms/wordnet');
      sourceDraft = wordnet.source_url === wordnet.default_source_url ? '' : wordnet.source_url;
      wordnetError = '';
    } catch (err) {
      wordnetError = messageOf(err);
    }
  }

  async function seed() {
    error = status = '';
    seeding = true;
    try {
      const out = await request<{ import: TermImport | null; message?: string }>('POST', '/terms/wordnet/seed', { senses: Number(senses) });
      status = out.import ? `已从 ${out.import.name} 导入 ${counted(out.import.terms, 'terms')}和 ${counted(out.import.links, 'links')}。` : (out.message ?? '没有新内容');
      await Promise.all([load(), loadWordNet()]);
    } catch (err) {
      error = messageOf(err);
    } finally {
      seeding = false;
    }
  }

  async function saveSource(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    try {
      wordnet = await request<WordNetStatus>('PUT', '/terms/wordnet', { source_url: sourceDraft.trim() });
      sourceDraft = wordnet.source_url === wordnet.default_source_url ? '' : wordnet.source_url;
      status = `WordNet 的下载地址为 ${wordnet.source_url}。`;
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function uploadWordNet(event: SubmitEvent) {
    event.preventDefault();
    if (!wordnetFile) return;
    error = status = '';
    try {
      wordnet = await request<WordNetStatus>('PUT', '/terms/wordnet/file', wordnetFile);
      wordnetFile = null;
      status = `${wordnet.name} 已保存在此服务器上。`;
    } catch (err) {
      error = messageOf(err);
    }
  }

  function megabytes(n: number): string {
    return `${Math.round(n / 1e6)} MB`;
  }

  function labelOf(id: string): string {
    return byId.get(id)?.label ?? '已移除的术语';
  }

  function start(t?: Term) {
    error = status = '';
    editing = t?.id ?? '';
    draft = t ? { label: t.label, alt_labels: t.alt_labels.join('\n'), note: t.note } : { label: '', alt_labels: '', note: '' };
    adding = { broader: '', narrower: '', related: '' };
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    const body = { label: draft.label, alt_labels: splitNames(draft.alt_labels), note: draft.note };
    try {
      if (editing) {
        await request('PUT', `/terms/${encodeURIComponent(editing)}`, body);
        status = `已保存 ${draft.label.trim()}。`;
        editing = null;
      } else {
        // A new term stays open, so that its links can be added.
        const made = await request<{ term: Term }>('POST', '/terms', body);
        status = `已添加 ${made.term.label}。请在下方将其与其他术语关联。`;
        editing = made.term.id;
      }
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function remove(t: Term) {
    error = status = '';
    try {
      await request('DELETE', `/terms/${encodeURIComponent(t.id)}`);
      status = `已移除 ${t.label}。`;
      if (editing === t.id) editing = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function link(relation: Relation) {
    const other = adding[relation];
    if (!editing || !other) return;
    error = status = '';
    try {
      await request('PUT', `/terms/${encodeURIComponent(editing)}/links/${relation}/${encodeURIComponent(other)}`);
      adding[relation] = '';
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function unlink(relation: Relation, other: string) {
    if (!editing) return;
    error = status = '';
    try {
      await request('DELETE', `/terms/${encodeURIComponent(editing)}/links/${relation}/${encodeURIComponent(other)}`);
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function tryIt(event: SubmitEvent) {
    event.preventDefault();
    if (!trial.trim()) return;
    error = '';
    try {
      tried = await request('GET', `/terms/expand?q=${encodeURIComponent(trial.trim())}`);
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function importTerms(event: SubmitEvent) {
    event.preventDefault();
    if (!importFile) return;
    error = status = '';
    try {
      const fallback = importName.trim() || importFile.name.replace(/\.json$/i, '');
      const parsed = parseImport(await importFile.text(), fallback);
      if (importName.trim()) parsed.name = importName.trim();
      const made = await request<{ import: TermImport }>('POST', '/terms/imports', parsed);
      status = `已导入 ${made.import.name}：${counted(made.import.terms, 'terms')}和 ${counted(made.import.links, 'links')}。`;
      importName = '';
      importFile = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function removeImport(imp: TermImport) {
    error = status = '';
    try {
      await request('DELETE', `/terms/imports/${encodeURIComponent(imp.id)}`);
      status = `已移除导入项 ${imp.name}。`;
      editing = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  function counted(n: number, kind: 'terms' | 'links'): string {
    return kind === 'terms' ? `${n} 个术语` : `${n} 条关联`;
  }

  function linkable(relation: Relation): Term[] {
    const taken = new Set([editing, ...near[relation]]);
    return terms.filter((t) => !taken.has(t.id));
  }

  function summary(t: Term): string {
    const n = neighborsOf(t.id, links);
    const parts: string[] = [];
    if (n.broader.length) parts.push(`是 ${n.broader.map(labelOf).join('、')} 的下位词。`);
    if (n.narrower.length) parts.push(`搜索它会找到 ${n.narrower.map(labelOf).join('、')}。`);
    if (n.related.length) parts.push(`与 ${n.related.map(labelOf).join('、')} 相关。`);
    return parts.join(' ');
  }
</script>

<div class="mb-4 flex flex-wrap items-center justify-between gap-2">
  <h1 class="text-2xl font-bold">搜索词</h1>
  {#if editing === null}<button type="button" class="btn-primary" onclick={() => start()}>新建术语</button>{/if}
</div>
<p class="mb-4 max-w-2xl text-sm text-zinc-600 dark:text-zinc-400">
  这是物品的名称，让人们能按物品本身来找到它们：搜索一个术语时，也会找到它的其他名称以及所有下位词。你自己的助理可以通过
  BAM! 的 MCP 服务器帮你填写这些内容。
</p>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if editing !== null}
  <section class="card mb-6 max-w-2xl space-y-4" aria-labelledby="term-form-heading">
    <form class="space-y-4" onsubmit={save}>
      <h2 id="term-form-heading" class="text-lg font-semibold">{editing ? `编辑 ${current?.label ?? '术语'}` : '新建术语'}</h2>
      <div>
        <label class="label" for="term-label">首选名称</label>
        <input id="term-label" class="input" required maxlength="255" placeholder="TPU" bind:value={draft.label} />
      </div>
      <div>
        <label class="label" for="term-alts">其他名称，每行一个</label>
        <textarea id="term-alts" class="input" rows="3" placeholder="热塑性聚氨酯" bind:value={draft.alt_labels}></textarea>
      </div>
      <div>
        <label class="label" for="term-note">它的含义</label>
        <input id="term-note" class="input" maxlength="4000" bind:value={draft.note} />
      </div>
      {#if current && sourceOf(current, imports)}<p class="text-xs text-zinc-600 dark:text-zinc-400">{sourceOf(current, imports)}.</p>{/if}
      <div class="flex gap-2">
        <button type="submit" class="btn-primary">{editing ? '保存术语' : '添加术语'}</button>
        <button type="button" class="btn-secondary" onclick={() => (editing = null)}>{editing ? '完成' : '取消'}</button>
      </div>
    </form>
    {#if editing}
      {#each relations as r (r.key)}
        <div class="space-y-2">
          <h3 class="font-semibold">{r.label}</h3>
          <p class="text-xs text-zinc-600 dark:text-zinc-400">{r.hint}</p>
          {#if near[r.key].length}
            <ul class="flex flex-wrap gap-2">
              {#each near[r.key] as other (other)}
                <li class="inline-flex items-center gap-1 rounded border border-zinc-300 px-2 py-1 text-sm dark:border-zinc-600">
                  {labelOf(other)}
                  <button type="button" class="btn-secondary" aria-label="从{r.label}中移除 {labelOf(other)}" onclick={() => unlink(r.key, other)}>解除关联</button>
                </li>
              {/each}
            </ul>
          {/if}
          <div class="flex flex-wrap items-end gap-2">
            <select class="input w-auto" aria-label="添加一项{r.label}" bind:value={adding[r.key]}>
              <option value="">选择一个术语</option>
              {#each linkable(r.key) as t (t.id)}
                <option value={t.id}>{t.label}</option>
              {/each}
            </select>
            <button type="button" class="btn-secondary" disabled={!adding[r.key]} onclick={() => link(r.key)}>关联</button>
          </div>
        </div>
      {/each}
    {/if}
  </section>
{/if}

<section class="card mb-6 max-w-2xl space-y-2" aria-labelledby="try-heading">
  <h2 id="try-heading" class="text-lg font-semibold">试试搜索</h2>
  <form class="flex flex-wrap items-end gap-2" onsubmit={tryIt}>
    <div class="grow">
      <label class="label" for="term-try">词语</label>
      <input id="term-try" class="input" placeholder="柔性耗材" bind:value={trial} />
    </div>
    <button type="submit" class="btn-secondary">查看搜索结果</button>
  </form>
  {#if tried}
    <div aria-live="polite">
      {#if tried.expansion.length}
        <p class="text-sm">搜索“{tried.search}”时还会查找：</p>
        <ul class="list-disc pl-5 text-sm" data-testid="expansion">
          {#each tried.expansion as x (x.label)}<li>{x.why}</li>{/each}
        </ul>
      {:else}
        <p class="text-sm">搜索“{tried.search}”时只会查找所输入的内容。</p>
      {/if}
      {#if tried.related.length}<p class="text-sm">建议：{tried.related.join('、')}。</p>{/if}
    </div>
  {/if}
</section>

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载术语…</p>
{:else}
  <div class="mb-3 max-w-sm">
    <label class="label" for="term-filter">查找术语</label>
    <input id="term-filter" class="input" type="search" bind:value={filter} />
  </div>
  {#if terms.length === 0}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有术语。</p>
  {:else}
    <ul class="mb-6 space-y-3" aria-label="术语">
      {#each shown as t (t.id)}
        <li class="card flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 class="font-semibold">{t.label}</h2>
            {#if t.alt_labels.length}<p class="text-sm">又称 {t.alt_labels.join('、')}。</p>{/if}
            {#if t.note}<p class="text-sm text-zinc-600 dark:text-zinc-400">{t.note}</p>{/if}
            {#if summary(t)}<p class="text-sm">{summary(t)}</p>{/if}
            {#if sourceOf(t, imports)}<p class="text-xs text-zinc-600 dark:text-zinc-400">{sourceOf(t, imports)}.</p>{/if}
          </div>
          <span class="inline-flex flex-wrap gap-2">
            <button type="button" class="btn-secondary" aria-label="编辑 {t.label}" onclick={() => start(t)}>编辑</button>
            <ConfirmButton label="移除" question="移除 {t.label} 及其关联？" onconfirm={() => remove(t)} />
          </span>
        </li>
      {/each}
    </ul>
  {/if}

  <section class="card max-w-2xl space-y-3" aria-labelledby="imports-heading">
    <h2 id="imports-heading" class="text-lg font-semibold">导入项</h2>
    <p class="text-sm text-zinc-600 dark:text-zinc-400">
      一次从文件或通过助理添加的多个术语，会作为一个整体保存，便于一起查看和移除。文件采用 JSON 格式：包含一个术语列表，每个术语有一个名称，以及按名称指定比它更宽泛和与它相关的术语。
    </p>
    {#if imports.length}
      <ul class="space-y-2">
        {#each imports as imp (imp.id)}
          <li class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-sm"><strong>{imp.name}</strong>：{counted(imp.terms, 'terms')}，{counted(imp.links, 'links')}。{sourceOf({ ...imp, source: imp.via ? 'agent' : 'person' })}。</span>
            <ConfirmButton label="移除导入项" question="移除 {imp.name} 及其术语和关联？" onconfirm={() => removeImport(imp)} />
          </li>
        {/each}
      </ul>
    {/if}
    <form class="flex flex-wrap items-end gap-2" onsubmit={importTerms}>
      <div>
        <label class="label" for="import-file">文件</label>
        <input id="import-file" class="input" type="file" accept=".json,application/json" onchange={(e) => (importFile = e.currentTarget.files?.[0] ?? null)} />
      </div>
      <div>
        <label class="label" for="import-name">批次名称</label>
        <input id="import-name" class="input" placeholder="耗材词语" bind:value={importName} />
      </div>
      <button type="submit" class="btn-secondary" disabled={!importFile}>导入</button>
    </form>
  </section>

  {#if wordnet}
    <section class="card mt-6 max-w-2xl space-y-3" aria-labelledby="wordnet-heading">
      <h2 id="wordnet-heading" class="text-lg font-semibold">从 WordNet 初始化</h2>
      <p class="text-sm text-zinc-600 dark:text-zinc-400">
        {wordnet.name} 是普林斯顿大学的一部英语词典。初始化会为你的资产和分类名称中用到的名词添加各个词义，
        连同这些词的其他说法以及比它所指事物更具体的下位词，并归入一个可以移除的导入项。再次初始化时，只会添加后来新增名称带来的内容。
      </p>
      <p class="text-sm" data-testid="wordnet-kept">
        {#if wordnet.cached}
          已保存在此服务器上。
        {:else}
          尚未保存在此服务器上：初始化时会从 {wordnet.source_url} 下载一次（{megabytes(wordnet.size)}）。
        {/if}
      </p>
      <div class="flex flex-wrap items-end gap-2">
        <div>
          <label class="label" for="wordnet-senses">每个词的词义数量</label>
          <select id="wordnet-senses" class="input w-auto" bind:value={senses}>
            <option value="1">最常用的一个</option>
            <option value="2">最常用的两个</option>
            <option value="3">最常用的三个</option>
            <option value="0">全部</option>
          </select>
        </div>
        <button type="button" class="btn-secondary" disabled={seeding} onclick={seed}>{seeding ? '正在初始化…' : '从 WordNet 初始化'}</button>
      </div>
      {#if canSetSource}
        <form class="flex flex-wrap items-end gap-2" onsubmit={saveSource}>
          <div class="min-w-0 flex-1">
            <label class="label" for="wordnet-source">下载地址</label>
            <input id="wordnet-source" class="input w-full" type="url" placeholder={wordnet.default_source_url} bind:value={sourceDraft} aria-describedby="wordnet-source-hint" />
            <p id="wordnet-source-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">留空则使用普林斯顿大学的地址。镜像必须提供相同的文件：系统会通过 SHA-256 校验它。</p>
          </div>
          <button type="submit" class="btn-secondary">保存地址</button>
        </form>
      {/if}
      {#if !wordnet.cached}
        <form class="flex flex-wrap items-end gap-2" onsubmit={uploadWordNet}>
          <div>
            <label class="label" for="wordnet-file">或者上传文件</label>
            <input id="wordnet-file" class="input" type="file" accept=".gz,application/gzip" onchange={(e) => (wordnetFile = e.currentTarget.files?.[0] ?? null)} />
          </div>
          <button type="submit" class="btn-secondary" disabled={!wordnetFile}>上传 WordNet</button>
        </form>
      {/if}
      <details>
        <summary class="cursor-pointer text-sm">WordNet 的许可证</summary>
        <pre class="mt-2 text-xs whitespace-pre-wrap">{wordnet.notice}</pre>
      </details>
    </section>
  {:else if wordnetError}
    <p class="mt-6 max-w-2xl text-sm text-red-700 dark:text-red-400">无法从 WordNet 初始化：{wordnetError}</p>
  {/if}
{/if}
