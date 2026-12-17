<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { IMPORT_ACCEPT, MAX_FILES, fileKind, importForm, targetOptions } from '../../lib/importing';
  import { ImportEntry } from '../../lib/importset.svelte';
  import type { Field, GeneratorInfo } from '../../lib/models';
  import { session } from '../../lib/session.svelte';
  import { addedMessage, addToSpool, queueNewLabels, rememberQueueNewLabels } from '../../lib/spool';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import ImportFile from './ImportFile.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let fields = $state<Field[]>([]);
  let generators = $state<GeneratorInfo[]>([]);
  let entries = $state<ImportEntry[]>([]);
  let running = $state(false);
  let error = $state('');
  // What the last run did, in a sentence, when there were several files.
  let outcome = $state('');
  let dragging = $state(false);
  const userId = $derived(session.user?.id ?? '');
  // New assets' labels join the print queue (docs/printing.md), as each person last chose.
  const canSpool = session.can('labels.print');
  let queueLabels = $state(canSpool && queueNewLabels(session.user?.id ?? ''));
  let spooled = $state('');

  const options = $derived(targetOptions(fields, generators));
  // The files still to import, in order.
  const pending = $derived(entries.filter((e) => !e.result));
  const busy = $derived(running || entries.some((e) => e.busy));
  // The first file must be ready; a later one may wait on assets an earlier one creates.
  const ready = $derived(pending.length > 0 && pending.every((e, i) => e.ready || (i > 0 && e.waiting)));
  const creates = $derived(pending.reduce((n, e) => n + (e.plan?.create ?? 0), 0));
  const label = $derived.by(() => {
    if (pending.length > 1) return `按顺序导入 ${pending.length} 个文件`;
    const p = pending[0]?.plan;
    if (!p) return '导入';
    return p.create + p.update ? `导入 ${p.create + p.update} 个资产` : '导入链接';
  });

  onMount(async () => {
    try {
      const [f, g] = await Promise.all([
        request<{ fields: Field[] }>('GET', '/fields'),
        request<{ generators: GeneratorInfo[] }>('GET', '/generators'),
      ]);
      fields = f.fields ?? [];
      generators = g.generators ?? [];
    } catch (err) {
      error = messageOf(err);
    }
  });

  // A workbook is an import per sheet; other spreadsheets are not taken.
  async function entriesOf(files: File[]): Promise<{ entries: ImportEntry[]; problems: string[] }> {
    const out: ImportEntry[] = [];
    const problems: string[] = [];
    for (const f of files) {
      const kind = fileKind(f.name);
      if (kind === 'other') {
        problems.push(`${f.name} 无法导入：请保存为 Excel 工作簿（.xlsx）或 CSV 文件。`);
      } else if (kind === 'xlsx') {
        try {
          const { sheets } = await request<{ sheets: string[] }>('POST', '/assets/import/preview', importForm(f));
          for (const sheet of sheets ?? []) out.push(new ImportEntry(f, sheet));
        } catch (err) {
          problems.push(`${f.name}：${messageOf(err)}`);
        }
      } else {
        out.push(new ImportEntry(f));
      }
    }
    return { entries: out, problems };
  }

  async function add(files: File[]) {
    error = '';
    outcome = '';
    spooled = '';
    // A finished run's files make way for the next.
    if (entries.length && !pending.length) entries = [];
    const read = await entriesOf(files);
    const room = MAX_FILES - entries.length;
    const left = read.entries.length - room;
    if (left > 0) read.problems.push(`同时最多导入 ${MAX_FILES} 个文件或工作表；已排除 ${left} 个。`);
    error = read.problems.join(' ');
    const added = read.entries.slice(0, Math.max(room, 0));
    entries = [...entries, ...added];
    // One at a time, in order, so a file can start from the mapping of the one before.
    for (const e of added) await e.start(userId);
  }

  async function choose(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const files = [...(input.files ?? [])];
    input.value = '';
    await add(files);
  }

  async function drop(event: DragEvent) {
    event.preventDefault();
    dragging = false;
    if (busy) return;
    await add([...(event.dataTransfer?.files ?? [])].filter((f) => f.name.toLowerCase().endsWith('.csv') || f.type === 'text/csv' || fileKind(f.name) !== 'csv'));
  }

  function move(entry: ImportEntry, by: number) {
    const from = entries.indexOf(entry);
    const to = from + by;
    if (to < 0 || to >= entries.length) return;
    const next = [...entries];
    next.splice(from, 1);
    next.splice(to, 0, entry);
    entries = next;
  }

  function remove(entry: ImportEntry) {
    entries = entries.filter((e) => e !== entry);
  }

  const names = (list: ImportEntry[]) => list.map((e) => e.name).join(', ');

  async function runImport() {
    if (!ready || busy) return;
    running = true;
    error = '';
    outcome = '';
    spooled = '';
    const queue = [...pending];
    for (const e of queue) e.skipped = false;
    const done: ImportEntry[] = [];
    let failed: ImportEntry | null = null;
    try {
      for (const e of queue) {
        if (!(await e.run(userId))) {
          failed = e;
          break;
        }
        done.push(e);
      }
      const rest = failed ? queue.slice(queue.indexOf(failed) + 1) : [];
      for (const e of rest) e.skipped = true;
      if (queue.length > 1) {
        outcome = failed
          ? `${done.length ? `已导入 ${names(done)}。` : '未导入任何内容。'}${failed.name} 被拒绝${rest.length ? `，因此 ${names(rest)} 未导入` : ''}。`
          : `已导入全部 ${done.length} 个文件。`;
      }
      if (canSpool) {
        rememberQueueNewLabels(userId, queueLabels);
        // The import is done either way; a spool that cannot take the labels
        // says so here, and they can be added from the asset list.
        const created = done.flatMap((e) => e.result?.created_ids ?? []);
        if (queueLabels && created.length) {
          spooled = await addToSpool({ asset_ids: created }).then(addedMessage, (err) => `标签未加入打印队列：${messageOf(err)}`);
        }
      }
      // What was imported may resolve what the files after the refused one name.
      if (done.length) for (const e of rest) await e.preview(true, userId);
    } finally {
      running = false;
    }
  }
</script>

<h1 class="mb-2 text-2xl font-bold">导入资产</h1>
<p class="mb-4 max-w-prose text-sm text-zinc-600 dark:text-zinc-400">
  CSV 文件，或 Excel 工作簿中的一张工作表，每行一个资产。带 ID 的行会更新该资产，空白单元格则保留其原有值；不带 ID 的行会创建新资产。分类是以分号分隔的路径，例如
  <span class="font-mono">工具 &gt; 钻头</span>，并且必须已经存在。从资产列表导出会得到这种格式的文件。在你导入之前不会写入任何内容；导入时，一个文件的每一行要么全部导入，要么一行也不导入。
</p>
<p class="mb-4 max-w-prose text-sm text-zinc-600 dark:text-zinc-400">
  多个文件按所列顺序逐个导入，每个文件各自独立。链接到另一个文件所创建资产的文件，应排在那个文件之后。如果其中一个文件被拒绝，它后面的文件将不会被导入。
</p>

<div
  class="mb-4 rounded border-2 border-dashed p-4 {dragging ? 'border-sky-500 bg-sky-50 dark:bg-sky-950' : 'border-zinc-300 dark:border-zinc-700'}"
  role="group"
  aria-label="要导入的文件"
  ondragover={(e) => {
    e.preventDefault();
    dragging = true;
  }}
  ondragleave={() => (dragging = false)}
  ondrop={drop}
>
  <label class="label" for="import-file">CSV 文件</label>
  <input id="import-file" type="file" accept={IMPORT_ACCEPT} multiple class="block min-h-11 py-2 text-sm" onchange={choose} disabled={busy} />
  <p class="text-xs text-zinc-600 dark:text-zinc-400">最多可选择或拖入 {MAX_FILES} 个文件：CSV，或 Excel 工作簿（.xlsx），每张工作表各作为一次独立导入。</p>
</div>

<ErrorMessage {error} />

{#each entries as entry, i (entry.id)}
  <ImportFile
    {entry}
    position={i + 1}
    count={entries.length}
    earlier={entries.slice(0, i).some((e) => !e.result)}
    {options}
    {userId}
    disabled={busy}
    onmove={(by) => move(entry, by)}
    onremove={() => remove(entry)}
  />
{/each}

{#if outcome}<p class="mb-4 font-medium" role="status">{outcome}</p>{/if}

{#if pending.length && pending.every((e) => e.checked)}
  {#if canSpool && creates > 0}
    <label class="mb-3 flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={queueLabels} /> 将新增资产的标签加入打印队列</label>
  {/if}
  <button type="button" class="btn-primary mb-4" onclick={runImport} disabled={!ready || busy}>
    {running ? '正在导入…' : label}
  </button>
{/if}

{#if spooled}<p class="mt-1 text-sm">{spooled} <a class="underline" href="/spool">打开打印队列</a></p>{/if}
{#if entries.length && !pending.length}
  <p class="mt-1 text-sm"><a class="underline" href="/assets">返回资产列表</a></p>
{/if}
