<script lang="ts">
  import { stack } from '../../lib/stack';
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Relay, RelayCode, RelayList, RelayPrinter } from '../../lib/models';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let list = $state<RelayList | null>(null);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');

  // Adding a relay, and the code of the one just added or given a new code, shown once.
  let adding = $state(false);
  let name = $state('');
  let made = $state<RelayCode | null>(null);
  let copied = $state(false);

  const day = (iso: string | null | undefined) => (iso ? new Date(iso).toLocaleDateString() : '');
  const moment = (iso: string | null | undefined) => (iso ? new Date(iso).toLocaleString() : '');
  const transportNames: Record<string, string> = { bonemesh: 'BoneMesh', websocket: 'WebSocket' };

  async function load() {
    try {
      list = await request<RelayList>('GET', '/relays');
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const jobStates: Record<string, string> = { done: '已打印', failed: '失败', sending: '发送中', waiting: '等待中', canceled: '已取消' };

  /** A printer through a relay, and how its last job went. */
  function printerLine(p: RelayPrinter): string {
    if (!p.last_job) return `${p.name}：尚无任务`;
    const state = jobStates[p.last_job.state] ?? p.last_job.state;
    return `${p.name}：${state} ${moment(p.last_job.at)}${p.last_job.error ? `（${p.last_job.error}）` : ''}`;
  }

  /** Where a relay stands: waiting to pair, online or offline and since when, or revoked. */
  function standing(r: Relay): string {
    if (r.revoked_at) return `已于 ${day(r.revoked_at)} 撤销；其名称在 ${day(r.cert_expires_at)} 后可重新使用`;
    if (!r.paired) {
      if (r.code_expires_at && new Date(r.code_expires_at) > new Date()) return `等待配对，配对的代码有效期至 ${moment(r.code_expires_at)}`;
      return '等待配对；其代码已过期';
    }
    if (r.online) {
      const over = r.transports.map((t) => transportNames[t] ?? t).join(' 和 ');
      return `自 ${moment(r.status_at)} 起在线${over ? `，通过 ${over}` : ''}`;
    }
    return r.status_at ? `自 ${moment(r.status_at)} 起离线` : '尚未在线';
  }

  async function add(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    try {
      made = await request<RelayCode>('POST', '/relays', { name: name.trim() });
      copied = false;
      adding = false;
      name = '';
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function newCode(r: Relay) {
    error = status = '';
    try {
      made = await request<RelayCode>('POST', `/relays/${encodeURIComponent(r.id)}/code`);
      copied = false;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function revoke(r: Relay) {
    error = status = '';
    try {
      await request('DELETE', `/relays/${encodeURIComponent(r.id)}`);
      status = r.paired ? `已撤销 ${r.name}。` : `已移除 ${r.name}。`;
      if (made?.relay.id === r.id) made = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function rotate() {
    error = status = '';
    try {
      await request('POST', '/relays/mesh/rotate');
      status = '已轮换 Mesh 根。请为每个中继提供新代码以重新配对。';
      made = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function copy() {
    if (!made) return;
    try {
      await navigator.clipboard.writeText(made.command);
      copied = true;
    } catch {
      error = '无法复制；请选中该命令并手动复制。';
    }
  }
</script>

<PageHeader title="中继">
  {#snippet lede()}
    中继是在本地网络中的一台机器上运行的 BAM!，例如标签打印机旁的 Raspberry Pi，使此 BAM! 能够访问该网络中的打印机和设备。中继会主动连接 BAM!，因此该网络上的任何内容都不会向互联网开放（<a class="underline" href="/help/relays">中继</a>）。中继是拥有中继任务的<a class="underline" href="/machines">机器</a>。
  {/snippet}
  {#snippet actions()}
    {#if !adding && list?.secret_key}<button type="button" class="btn-primary" onclick={() => ((adding = true), (made = null))}>添加中继</button>{/if}
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if list && !list.secret_key}
  <p class="card mb-4 max-w-2xl text-sm" role="note">
    中继需要在 BAM! 配置中设置 <code>[auth] secret_key</code>，用于保护配对它们的密钥。请添加一个（如 <code>bam init</code> 所写入的），然后重新启动 BAM!。
  </p>
{:else if list && !list.bonemesh && !list.websocket}
  <p class="card mb-4 max-w-2xl text-sm" role="note">
    此服务器已关闭中继，因此无法配对或连接。请在配置的 <code>[relay]</code> 下启用 <code>websocket</code> 或 <code>bonemesh</code>。
  </p>
{/if}

{#if made}
  <section class="card mb-6 max-w-2xl space-y-2 border-amber-400" aria-labelledby="code-heading">
    <h2 id="code-heading" class="text-lg font-semibold">配对 {made.relay.name}</h2>
    <p class="text-sm">
      请在中继所在机器上、{moment(made.expires_at)} 之前运行此命令。该代码只能使用一次，且不会再次显示。
    </p>
    <label class="sr-only" for="relay-command">用于配对中继的命令</label>
    <input id="relay-command" class="input font-mono" readonly value={made.command} onfocus={(e) => e.currentTarget.select()} />
    <div class="flex gap-2">
      <button type="button" class="btn-secondary" onclick={copy}>{copied ? '已复制' : '复制'}</button>
      <button type="button" class="btn-secondary" onclick={() => (made = null)}>完成</button>
    </div>
  </section>
{/if}

{#if adding}
  <form class="card mb-6 max-w-2xl space-y-4" onsubmit={add}>
    <h2 class="text-lg font-semibold">新建中继</h2>
    <div>
      <label class="label" for="relay-name">名称</label>
      <input
        id="relay-name"
        class="input"
        required
        maxlength="63"
        placeholder="front-desk"
        aria-describedby="relay-name-hint"
        bind:value={name}
      />
      <p id="relay-name-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">仅限小写字母、数字和连字符。打印机会以此名称称呼它们的中继。</p>
    </div>
    <div class="flex gap-2">
      <button type="submit" class="btn-primary">添加并生成代码</button>
      <button type="button" class="btn-secondary" onclick={() => (adding = false)}>取消</button>
    </div>
  </form>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载中继…</p>
{:else if list && list.relays.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">尚无中继。</p>
{:else if list}
  <div class="overflow-x-auto">
    <table class="w-full text-left text-sm" use:stack>
      <thead class="border-b border-zinc-300 dark:border-zinc-700">
        <tr>
          <th scope="col" class="py-2 pr-4">名称</th>
          <th scope="col" class="py-2 pr-4">状态</th>
          <th scope="col" class="py-2 pr-4">版本</th>
          <th scope="col" class="py-2 pr-4">地址</th>
          <th scope="col" class="py-2 pr-4">可访问范围</th>
          <th scope="col" class="py-2 pr-4">打印机</th>
          <th scope="col" class="py-2 pr-4">证书</th>
          <th scope="col" class="py-2"><span class="sr-only">操作</span></th>
        </tr>
      </thead>
      <tbody>
        {#each list.relays as r (r.id)}
          <tr class="border-b border-zinc-200 dark:border-zinc-800">
            <td class="py-2 pr-4 font-medium">{r.name}</td>
            <td class="py-2 pr-4">{standing(r)}</td>
            <td class="py-2 pr-4">{r.version}</td>
            <td class="py-2 pr-4">{r.address}</td>
            <td class="py-2 pr-4">{r.allowlist.join(', ')}</td>
            <td class="py-2 pr-4">
              {#each r.printers ?? [] as p (p.id)}<span class="block">{printerLine(p)}</span>{/each}
            </td>
            <td class="py-2 pr-4 whitespace-nowrap">{r.paired && !r.revoked_at ? `有效期至 ${day(r.cert_expires_at)}` : ''}</td>
            <td class="py-2 text-right whitespace-nowrap">
              {#if !r.revoked_at}
                <div class="flex justify-end gap-2">
                  <button type="button" class="btn-secondary" onclick={() => newCode(r)}>新代码</button>
                  {#if r.paired}
                    <ConfirmButton label="撤销" question="撤销 {r.name}？它的连接将立即关闭，且无法再续期。" onconfirm={() => revoke(r)} />
                  {:else}
                    <ConfirmButton label="移除" question="移除 {r.name}？其代码将失效。" onconfirm={() => revoke(r)} />
                  {/if}
                </div>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

{#if list?.mesh}
  <section class="mt-8 max-w-2xl space-y-2" aria-labelledby="mesh-heading">
    <h2 id="mesh-heading" class="text-lg font-semibold">Mesh 根</h2>
    <p class="text-sm">
      Mesh 根 {list.mesh.name} 为每个中继签发证书。它创建于 {day(list.mesh.created_at)}，并使用配置中的密钥密封保存。轮换它将取消所有中继的配对，每个中继都需要使用新代码重新配对。
    </p>
    <ConfirmButton
      label="轮换 Mesh 根"
      confirmLabel="轮换"
      question="轮换 Mesh 根？所有中继将立即取消配对，并且只能使用新代码重新配对。"
      onconfirm={rotate}
    />
  </section>
{/if}
