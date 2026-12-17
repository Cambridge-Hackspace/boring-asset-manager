<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Printer, PrinterPool } from '../../lib/models';
  import { session } from '../../lib/session.svelte';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  // Printer pools (docs/printing.md): printers loaded alike that share print
  // jobs from the print queue. Managed with the printers.
  let { printers }: { printers: Printer[] } = $props();

  let pools = $state<PrinterPool[]>([]);
  let error = $state('');
  let status = $state('');
  // The pool being edited: its ID, 'new', or none.
  let editing = $state<string | null>(null);
  let name = $state('');
  let batchSize = $state(10);
  let fixedShares = $state(false);
  // Each printer's share, for those in the pool.
  let shares = $state<Record<string, number>>({});

  const canManage = $derived(session.can('settings.manage'));
  const printerName = (id: string) => printers.find((p) => p.id === id)?.name ?? '已删除的打印机';
  // Behind a spooler, a printer accepts a whole job at once, so it takes a
  // fixed share rather than the next batch when free.
  const spooled = (p: Printer) => p.connection.type === 'ipp' || p.connection.type === 'windows';

  async function load() {
    try {
      pools = (await request<{ pools: PrinterPool[] }>('GET', '/printer-pools')).pools ?? [];
    } catch (err) {
      error = messageOf(err);
    }
  }
  onMount(load);

  function edit(p?: PrinterPool) {
    error = status = '';
    editing = p?.id ?? 'new';
    name = p?.name ?? '';
    batchSize = p?.batch_size ?? 10;
    fixedShares = p?.fixed_shares ?? false;
    shares = Object.fromEntries((p?.members ?? []).map((m) => [m.printer_id, m.share]));
  }

  function toggle(id: string, on: boolean) {
    const next = { ...shares };
    if (on) next[id] = next[id] ?? 1;
    else delete next[id];
    shares = next;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    const body = { name, batch_size: batchSize, fixed_shares: fixedShares, members: Object.entries(shares).map(([printer_id, share]) => ({ printer_id, share })) };
    try {
      if (editing === 'new') await request('POST', '/printer-pools', body);
      else await request('PUT', `/printer-pools/${encodeURIComponent(editing!)}`, body);
      status = `已保存 ${name.trim()}。`;
      editing = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function remove(p: PrinterPool) {
    error = status = '';
    try {
      await request('DELETE', `/printer-pools/${encodeURIComponent(p.id)}`);
      status = `已删除 ${p.name}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<section class="mt-8" aria-labelledby="pools-heading">
  <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
    <h2 id="pools-heading" class="text-xl font-semibold">打印机池</h2>
    {#if canManage && editing === null}
      <button type="button" class="btn-secondary" onclick={() => edit()} disabled={!printers.length}>新建打印机池</button>
    {/if}
  </div>
  <p class="mb-3 max-w-prose text-sm text-zinc-600 dark:text-zinc-400">
    配置相同的打印机会分担发送到其打印机池的打印队列任务：每台打印机在完成上一批后领取下一批标签，因此较快的打印机会打印得更多。
    位于后台打印程序（IPP 或 Windows）之后的打印机则按固定份额分配；当打印机池启用此设置时，所有打印机均如此。
  </p>
  <ErrorMessage {error} />
  {#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

  {#if editing !== null}
    <form class="card mb-4 max-w-2xl space-y-3" onsubmit={save} aria-label={editing === 'new' ? '新建打印机池' : `编辑 ${name}`}>
      <div>
        <label class="label" for="pool-name">名称</label>
        <input id="pool-name" class="input" required maxlength="255" bind:value={name} />
      </div>
      <div>
        <label class="label" for="pool-batch">每批标签数</label>
        <input id="pool-batch" class="input w-24" type="number" min="1" max="100" required bind:value={batchSize} />
      </div>
      <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={fixedShares} /> 每台打印机按固定份额分配</label>
      <fieldset class="space-y-2">
        <legend class="label">打印机及其份额</legend>
        {#each printers as p (p.id)}
          <div class="flex flex-wrap items-center gap-3 text-sm">
            <label class="flex min-w-48 items-center gap-2">
              <input type="checkbox" checked={p.id in shares} onchange={(e) => toggle(p.id, e.currentTarget.checked)} /> {p.name}
            </label>
            {#if p.id in shares}
              <label class="flex items-center gap-2">
                份额 <input class="input w-20" type="number" min="1" max="100" aria-label="{p.name} 的份额" bind:value={shares[p.id]} />
              </label>
              {#if spooled(p) && !fixedShares}<span class="text-xs text-zinc-600 dark:text-zinc-400">位于后台打印程序之后：按其份额分配</span>{/if}
            {/if}
          </div>
        {/each}
      </fieldset>
      <div class="flex gap-2">
        <button type="submit" class="btn-primary" disabled={!Object.keys(shares).length}>保存打印机池</button>
        <button type="button" class="btn-secondary" onclick={() => (editing = null)}>取消</button>
      </div>
    </form>
  {/if}

  {#if pools.length === 0}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">尚无打印机池。</p>
  {:else}
    <ul class="space-y-3">
      {#each pools as p (p.id)}
        <li>
          <article class="card" aria-labelledby="pool-{p.id}">
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div>
                <h3 id="pool-{p.id}" class="font-semibold">{p.name}</h3>
                <p class="text-sm text-zinc-600 dark:text-zinc-400">
                  每批 {p.batch_size} 张标签{p.fixed_shares ? '，固定份额' : ''}：{p.members.map((m) => (p.fixed_shares || m.share > 1 ? `${printerName(m.printer_id)}（份额 ${m.share}）` : printerName(m.printer_id))).join(', ') || '没有剩余打印机'}
                </p>
              </div>
              {#if canManage}
                <div class="flex gap-2">
                  <button type="button" class="btn-secondary" onclick={() => edit(p)}>编辑</button>
                  <ConfirmButton label="删除" confirmLabel="删除 {p.name}" question="删除此打印机池？等待它的标签将无处可去。" onconfirm={() => remove(p)} />
                </div>
              {/if}
            </div>
          </article>
        </li>
      {/each}
    </ul>
  {/if}
</section>
