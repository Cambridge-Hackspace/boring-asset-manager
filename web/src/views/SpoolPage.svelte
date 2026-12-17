<script lang="ts">
  import { stack } from '../lib/stack';
  import { onDestroy, onMount } from 'svelte';
  import { request, requestDownload } from '../lib/api';
  import { dueDate } from '../lib/assets';
  import { messageOf } from '../lib/errors';
  import type { Spool, SpoolAddResult, SpoolDestination, SpoolEntry, SpoolJob, SpoolPrintResult } from '../lib/models';
  import { actorName } from '../lib/people';
  import { session } from '../lib/session.svelte';
  import { addedMessage, destinationName, entryWarnings, groupEntries, jobActive, jobStateName, poolsFor, printedMessage, printersFor, printing, shared, templateName, templatesFor } from '../lib/spool';
  import ConfirmButton from '../components/ConfirmButton.svelte';
  import SegmentedControl from '../components/SegmentedControl.svelte';
  import ErrorMessage from '../components/ErrorMessage.svelte';
  import PageHeader from '../components/PageHeader.svelte';
  import FitWarnings from '../components/FitWarnings.svelte';

  // The spool (docs/printing.md): labels waiting to print, sorted onto templates
  // and printers in bulk and printed in the background; the jobs printing
  // them; and the Printed list, to print again from.
  let { params: _params }: { params: Record<string, string> } = $props();

  type View = 'waiting' | 'jobs' | 'printed';
  let view = $state<View>('waiting');
  let spool = $state<Spool>({ entries: [], templates: [], printers: [], pools: [], fits: {}, pool_fits: {} });
  let jobs = $state<SpoolJob[]>([]);
  let older = $state(false);
  let mine = $state(false);
  let selected = $state<string[]>([]);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');

  // What the selection is set to, chosen in the bulk bar.
  let setTemplate = $state('');
  let setDestination = $state('');
  let setCopies = $state(1);
  // Where each past job is sent again: '' for where it went.
  let resendTo = $state<Record<string, string>>({});

  const groups = $derived(view === 'waiting' ? groupEntries(spool) : []);
  // Entries a job is printing cannot be selected or changed.
  const selectable = $derived(spool.entries.filter((e) => !e.job));
  const chosen = $derived(spool.entries.filter((e) => selected.includes(e.id)));
  // Choosing a template offers only the printers it suits, and the reverse.
  const destinationChoices = $derived(printersFor(spool, shared(chosen, (e) => e.template_id)));
  const poolChoices = $derived(poolsFor(spool, shared(chosen, (e) => e.template_id)));
  const templateChoices = $derived(templatesFor(spool, shared(chosen, (e) => e.destination)));
  const allSelected = $derived(selectable.length > 0 && selectable.every((e) => selected.includes(e.id)));
  const readyToPrint = $derived(spool.entries.filter((e) => e.ready && printing(e.destination)));
  // While anything is printing, the page checks on it.
  const busy = $derived(spool.entries.some((e) => e.job) || jobs.some((j) => jobActive(j.state)));

  // Each load is numbered, so a slow answer to an older one cannot replace
  // what a newer one asked for.
  let loads = 0;

  async function load() {
    const n = ++loads;
    const q = new URLSearchParams();
    if (view === 'printed') q.set('printed', 'true');
    if (view !== 'waiting' && older) q.set('older', 'true');
    if (mine) q.set('mine', 'true');
    try {
      const [got, gotJobs] = await Promise.all([
        // The jobs view reads the spool too, for the printers to send to.
        request<Spool>('GET', view === 'jobs' ? '/spool' : `/spool?${q}`),
        request<{ jobs: SpoolJob[] }>('GET', `/spool/jobs${view === 'jobs' && older ? '?older=true' : ''}`),
      ]);
      if (n !== loads) return;
      spool = got;
      jobs = gotJobs.jobs ?? [];
      selected = selected.filter((id) => spool.entries.some((e) => e.id === id && !e.job));
    } catch (err) {
      if (n === loads) error = messageOf(err);
    } finally {
      if (n === loads) loading = false;
    }
  }

  let poll: ReturnType<typeof setInterval> | undefined;
  $effect(() => {
    if (!busy) return;
    poll = setInterval(() => void load(), 2000);
    return () => clearInterval(poll);
  });
  onMount(load);
  onDestroy(() => clearInterval(poll));

  function show(next: View) {
    if (view === next) return;
    view = next;
    selected = [];
    error = status = '';
    void load();
  }

  function toggleGroup(entries: SpoolEntry[]) {
    const ids = entries.filter((e) => !e.job).map((e) => e.id);
    const all = ids.every((id) => selected.includes(id));
    selected = all ? selected.filter((id) => !ids.includes(id)) : [...new Set([...selected, ...ids])];
  }

  function toggleAll() {
    selected = allSelected ? [] : selectable.map((e) => e.id);
  }

  async function act(done: string, work: () => Promise<unknown>) {
    error = status = '';
    try {
      await work();
      status = done;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  const count = (n: number) => `${n} 个标签`;

  function update(body: Record<string, unknown>, done: string) {
    return act(done, () => request('PATCH', '/spool', { entry_ids: selected, ...body }));
  }

  function remove() {
    const n = selected.length;
    return act(`已从打印队列移除 ${count(n)}。`, async () => {
      await request('POST', '/spool/remove', { entry_ids: selected });
      selected = [];
    });
  }

  // Printing makes jobs the server sends in the background, each printer
  // one at a time and printers side by side.
  async function print(entryIds?: string[]) {
    error = status = '';
    try {
      const r = await request<SpoolPrintResult>('POST', '/spool/print', entryIds ? { entry_ids: entryIds } : {});
      status = printedMessage(r);
      selected = [];
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function printAgain() {
    error = status = '';
    try {
      const r = await request<SpoolAddResult>('POST', '/spool/requeue', { entry_ids: selected });
      status = addedMessage(r);
      selected = [];
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  function cancel(j: SpoolJob) {
    return act(`已取消；其 ${count(j.labels)}重新在打印队列中等待。`, () => request('POST', `/spool/jobs/${encodeURIComponent(j.id)}/cancel`));
  }

  async function resend(j: SpoolJob) {
    error = status = '';
    const to = resendTo[j.id] ?? '';
    try {
      const r = await request<SpoolAddResult & { jobs: SpoolJob[] }>('POST', `/spool/jobs/${encodeURIComponent(j.id)}/resend`, to ? { destination: to } : {});
      status = r.jobs.length ? `${addedMessage(r).replace(/。$/, '')}，并已发送打印。` : addedMessage(r);
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  function saveBlob(blob: Blob, name: string) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name;
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  }

  // Downloading counts as printing: what downloads leaves for the Printed
  // list, and what cannot be produced stays with the reason.
  async function download(entries: SpoolEntry[], format: 'pdf' | 'zip') {
    error = status = '';
    try {
      const { blob, filename } = await requestDownload('POST', '/spool/download', { entry_ids: entries.map((e) => e.id), format }, `spool.${format}`);
      saveBlob(blob, filename);
      await load();
      const left = spool.entries.filter((e) => entries.some((d) => d.id === e.id)).length;
      status = `已下载 ${count(entries.length - left)}。` + (left ? `${count(left)}无法生成，仍留在打印队列中。` : '');
    } catch (err) {
      error = messageOf(err);
    }
  }

  const when = (iso: string) => dueDate(iso);
  const jobOf = (e: SpoolEntry) => (e.job?.state === 'sending' ? `正在发送到 ${e.job.target}` : `等待发送到 ${e.job?.target}`);
</script>

<PageHeader title="打印队列" lede="等待打印的标签，按模板和打印机组好；正在打印它们的任务；以及已打印的标签，可再次打印。">
  {#snippet actions()}
    <SegmentedControl
      label="显示"
      options={[
        { value: 'waiting', label: '待打印' },
        { value: 'jobs', label: '任务' },
        { value: 'printed', label: '已打印' },
      ]}
      value={view}
      onchange={show}
    />
  {/snippet}
</PageHeader>

<div class="mb-4 flex flex-wrap items-center gap-4 text-sm">
  {#if view !== 'jobs'}
    <label class="flex items-center gap-2"><input type="checkbox" bind:checked={mine} onchange={load} /> 仅我添加的标签</label>
  {/if}
  {#if view !== 'waiting'}
    <label class="flex items-center gap-2"><input type="checkbox" bind:checked={older} onchange={load} /> 包含超过 30 天的记录</label>
  {/if}
  {#if view === 'waiting' && readyToPrint.length}
    <button type="button" class="btn-primary" onclick={() => print()}>打印所有已就绪的标签（{count(readyToPrint.reduce((n, e) => n + e.copies, 0))}）</button>
  {/if}
</div>

<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载打印队列…</p>
{:else if view === 'jobs'}
  {#if jobs.length === 0}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">{older ? '没有打印任务。' : '最近 30 天内没有打印任务。'}</p>
  {:else}
    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm" use:stack>
        <thead class="border-b border-zinc-300 dark:border-zinc-700">
          <tr>
            <th scope="col" class="py-2 pr-4">时间</th>
            <th scope="col" class="py-2 pr-4">打印机</th>
            <th scope="col" class="py-2 pr-4">模板</th>
            <th scope="col" class="py-2 pr-4">标签数</th>
            <th scope="col" class="py-2 pr-4">状态</th>
            <th scope="col" class="py-2"><span class="sr-only">操作</span></th>
          </tr>
        </thead>
        <tbody>
          {#each jobs as j (j.id)}
            <tr class="border-b border-zinc-200 align-top dark:border-zinc-800">
              <td class="py-2 pr-4 whitespace-nowrap">{when(j.created_at)}<span class="block text-xs text-zinc-600 dark:text-zinc-400">{actorName(j.created_by, session.user?.id)}</span></td>
              <td class="py-2 pr-4">
                {j.target}
                {#if j.members?.length}
                  <ul class="text-xs text-zinc-600 dark:text-zinc-400" aria-label="此任务的打印机">
                    {#each j.members as m (m.printer_id)}
                      <li>{m.printer}：{m.dropped ? '已退出' : m.sending ? `发送中，已打印 ${m.printed} 个` : `已打印 ${m.printed} 个`}</li>
                    {/each}
                  </ul>
                {/if}
              </td>
              <td class="py-2 pr-4">{j.template_name}</td>
              <td class="py-2 pr-4 whitespace-nowrap">{j.state === 'sending' ? `${j.printed} / ${j.labels}` : j.labels}</td>
              <td class="py-2 pr-4">
                <span class={j.state === 'failed' ? 'font-medium text-red-700 dark:text-red-400' : ''}>{jobStateName(j)}</span>
                {#if j.error}<span class="block text-xs">{j.error}</span>{/if}
              </td>
              <td class="py-2">
                {#if j.state === 'waiting'}
                  <button type="button" class="btn-secondary" aria-label="取消在 {j.target} 上打印 {count(j.labels)}的任务" onclick={() => cancel(j)}>取消</button>
                {:else if j.printed > 0 && !jobActive(j.state)}
                  <div class="flex flex-wrap items-center gap-2">
                    <label class="sr-only" for="resend-{j.id}">将 {j.target} 上 {when(j.created_at)} 的打印任务标签再次发送到</label>
                    <select id="resend-{j.id}" class="input" bind:value={resendTo[j.id]}>
                      <option value="">{j.target}</option>
                      {#each printersFor(spool, j.template_id).filter((p) => p.id !== j.printer_id) as p (p.id)}<option value="printer:{p.id}">{p.name}</option>{/each}
                      {#each poolsFor(spool, j.template_id).filter((p) => p.id !== j.pool_id) as p (p.id)}<option value="pool:{p.id}">{p.name}（打印机池）</option>{/each}
                      {#if !j.download}<option value="download">下载</option>{/if}
                    </select>
                    <button type="button" class="btn-secondary" onclick={() => resend(j)}>再次发送</button>
                  </div>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{:else if spool.entries.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">
    {#if view === 'printed'}{older ? '没有已打印的标签。' : '最近 30 天内没有已打印的标签。'}{:else}打印队列为空。请从资产列表、分类或资产页面添加标签。{/if}
  </p>
{:else}
  <p class="sr-only" role="status">共 {count(spool.entries.length)}，已选择 {selected.length} 个。</p>
  <p class="mb-2 text-sm"><label class="flex items-center gap-2"><input type="checkbox" checked={allSelected} onchange={toggleAll} disabled={!selectable.length} /> 全选 {count(selectable.length)}</label></p>

  {#if selected.length}
    <section class="sticky top-0 z-10 mb-4 rounded border border-zinc-300 bg-white p-3 dark:border-zinc-700 dark:bg-zinc-900" aria-label="更改所选标签">
      <p class="mb-2 text-sm font-medium">已选择 {count(selected.length)}</p>
      {#if view === 'printed'}
        <button type="button" class="btn-primary" onclick={printAgain}>重新加入打印队列</button>
      {:else}
        <div class="flex flex-wrap items-end gap-3">
          <button type="button" class="btn-primary" onclick={() => print(selected)}>打印</button>
          <form class="flex items-end gap-2" onsubmit={(e) => (e.preventDefault(), update({ template_id: setTemplate }, `已为 ${count(selected.length)}设置模板。`))}>
            <div>
              <label class="label" for="spool-template">模板</label>
              <select id="spool-template" class="input" bind:value={setTemplate}>
                <option value="">无</option>
                {#each templateChoices as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
              </select>
            </div>
            <button type="submit" class="btn-secondary">设置模板</button>
          </form>
          <form class="flex items-end gap-2" onsubmit={(e) => (e.preventDefault(), update({ destination: setDestination as SpoolDestination }, `已为 ${count(selected.length)}设置打印机。`))}>
            <div>
              <label class="label" for="spool-destination">打印到</label>
              <select id="spool-destination" class="input" bind:value={setDestination}>
                <option value="">未选择</option>
                {#if destinationChoices.length}
                  <optgroup label="打印机">
                    {#each destinationChoices as p (p.id)}<option value="printer:{p.id}">{p.name}</option>{/each}
                  </optgroup>
                {/if}
                {#if poolChoices.length}
                  <optgroup label="打印机池">
                    {#each poolChoices as p (p.id)}<option value="pool:{p.id}">{p.name}</option>{/each}
                  </optgroup>
                {/if}
                <option value="download">下载（PDF 或 ZIP）</option>
              </select>
            </div>
            <button type="submit" class="btn-secondary">设置打印机</button>
          </form>
          <form class="flex items-end gap-2" onsubmit={(e) => (e.preventDefault(), update({ copies: setCopies }, `已为 ${count(selected.length)}设置份数。`))}>
            <div>
              <label class="label" for="spool-copies">份数</label>
              <input id="spool-copies" class="input w-20" type="number" min="1" max="20" bind:value={setCopies} />
            </div>
            <button type="submit" class="btn-secondary">设置份数</button>
          </form>
          <ConfirmButton label="移除" confirmLabel="移除 {count(selected.length)}" question="将这些标签从打印队列中移除？" onconfirm={remove} />
        </div>
      {/if}
    </section>
  {/if}

  {#if view === 'printed'}
    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm" use:stack>
        <thead class="border-b border-zinc-300 dark:border-zinc-700">
          <tr>
            <th scope="col" class="w-8 py-2 pr-2"><span class="sr-only">选择</span></th>
            <th scope="col" class="py-2 pr-4">资产</th>
            <th scope="col" class="py-2 pr-4">模板</th>
            <th scope="col" class="py-2 pr-4">打印目标</th>
            <th scope="col" class="py-2 pr-4">份数</th>
            <th scope="col" class="py-2">操作人、时间</th>
          </tr>
        </thead>
        <tbody>
          {#each spool.entries as e (e.id)}
            <tr class="border-b border-zinc-200 dark:border-zinc-800">
              <td class="py-2 pr-2"><label class="-my-2 inline-flex min-h-11 min-w-11 items-center justify-center"><input type="checkbox" class="h-5 w-5" aria-label="选择 {e.asset_name}" value={e.id} bind:group={selected} /></label></td>
              <td class="py-2 pr-4 font-medium"><a class="inline-flex min-h-11 items-center hover:underline" href="/assets/{encodeURIComponent(e.asset_id)}">{e.asset_name}</a></td>
              <td class="py-2 pr-4">{e.printed_template}</td>
              <td class="py-2 pr-4">{e.printed_on}</td>
              <td class="py-2 pr-4">{e.copies}</td>
              <td class="py-2">{e.printed_by ? actorName(e.printed_by, session.user?.id) : ''}, {e.printed_at ? when(e.printed_at) : ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    {#each groups as g, gi (g.key)}
      {@const ready = g.entries.filter((e) => e.ready)}
      {@const readyLabels = ready.reduce((n, e) => n + e.copies, 0)}
      <section class="mb-6" aria-labelledby="spool-group-{gi}">
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
          <h2 id="spool-group-{gi}" class="text-lg font-semibold">
            {destinationName(spool, g.destination)} <span class="font-normal text-zinc-600 dark:text-zinc-400">· {templateName(spool, g.templateId)} · {count(g.entries.length)}</span>
          </h2>
          {#if g.destination === 'download' && g.templateId}
            <div class="flex gap-2">
              <button type="button" class="btn-secondary" disabled={!ready.length} onclick={() => download(ready, 'pdf')}>下载 PDF</button>
              <button type="button" class="btn-secondary" disabled={!ready.length} onclick={() => download(ready, 'zip')}>下载 ZIP</button>
            </div>
          {:else if printing(g.destination) && ready.length}
            <button type="button" class="btn-secondary" onclick={() => print(ready.map((e) => e.id))}>打印 {count(readyLabels)}</button>
          {/if}
        </div>
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm" use:stack>
            <thead class="border-b border-zinc-300 dark:border-zinc-700">
              <tr>
                <th scope="col" class="w-8 py-2 pr-2">
                  <label class="-my-2 inline-flex min-h-11 min-w-11 items-center justify-center"><input
                    type="checkbox"
                    class="h-5 w-5"
                    aria-label="选择 {destinationName(spool, g.destination)}、{templateName(spool, g.templateId)} 的全部标签"
                    checked={g.entries.some((e) => !e.job) && g.entries.every((e) => e.job || selected.includes(e.id))}
                    disabled={g.entries.every((e) => e.job)}
                    onchange={() => toggleGroup(g.entries)}
                  /></label>
                </th>
                <th scope="col" class="py-2 pr-4">资产</th>
                <th scope="col" class="py-2 pr-4">份数</th>
                <th scope="col" class="py-2 pr-4">添加人、时间</th>
                <th scope="col" class="py-2">状态</th>
              </tr>
            </thead>
            <tbody>
              {#each g.entries as e (e.id)}
                <tr class="border-b border-zinc-200 dark:border-zinc-800">
                  <td class="py-2 pr-2"><label class="-my-2 inline-flex min-h-11 min-w-11 items-center justify-center"><input type="checkbox" class="h-5 w-5" aria-label="选择 {e.asset_name}" value={e.id} bind:group={selected} disabled={!!e.job} /></label></td>
                  <td class="py-2 pr-4 font-medium"><a class="inline-flex min-h-11 items-center hover:underline" href="/assets/{encodeURIComponent(e.asset_id)}">{e.asset_name}</a></td>
                  <td class="py-2 pr-4">{e.copies}</td>
                  <td class="py-2 pr-4">{actorName(e.added_by, session.user?.id)}, {when(e.added_at)}</td>
                  <td class="py-2">
                    {#if e.job}
                      <span class="text-zinc-700 dark:text-zinc-300">{jobOf(e)}…</span>
                    {:else if e.problems.length}
                      <ul class="text-amber-800 dark:text-amber-300">
                        {#each e.problems as p, i (i)}<li><span aria-hidden="true">⚠</span> {p}</li>{/each}
                      </ul>
                    {:else}
                      <span class="text-zinc-600 dark:text-zinc-400">已就绪</span>
                      <FitWarnings warnings={entryWarnings(spool, e)} label="打印 {e.asset_name} 前的注意事项" />
                    {/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </section>
    {/each}
  {/if}
{/if}
