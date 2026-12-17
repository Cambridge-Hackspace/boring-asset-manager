<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Channel, Delivery, EventKind, NotifierDriver } from '../../lib/models';
  import { outcome } from '../../lib/notifications';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';
  import ChannelForm from './ChannelForm.svelte';
  import LoanReminderSettings from './LoanReminderSettings.svelte';
  import ReviewSettings from './ReviewSettings.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let drivers = $state<NotifierDriver[]>([]);
  let events = $state<EventKind[]>([]);
  let channels = $state<Channel[]>([]);
  let deliveries = $state<Delivery[]>([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  // The channel being edited, "new" for a new one, or null.
  let editing = $state<string | null>(null);
  // The channel whose deliveries the log shows, or "" for every channel's.
  let logChannel = $state('');

  const driverLabel = (d: string) => drivers.find((x) => x.driver === d)?.label ?? d;
  const eventLabel = (k: string) => events.find((e) => e.kind === k)?.label ?? k;
  const when = (s: string) => new Date(s).toLocaleString();

  async function load() {
    try {
      const [d, c, l] = await Promise.all([
        request<{ drivers: NotifierDriver[]; events: EventKind[] }>('GET', '/notifiers/drivers'),
        request<{ channels: Channel[] }>('GET', '/notifiers'),
        request<{ deliveries: Delivery[] }>('GET', deliveriesPath()),
      ]);
      drivers = d.drivers ?? [];
      events = d.events ?? [];
      channels = c.channels ?? [];
      deliveries = l.deliveries ?? [];
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  function deliveriesPath(): string {
    return '/notifiers/deliveries?limit=50' + (logChannel ? `&channel_id=${encodeURIComponent(logChannel)}` : '');
  }

  async function loadLog() {
    try {
      deliveries = (await request<{ deliveries: Delivery[] }>('GET', deliveriesPath())).deliveries ?? [];
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function showLog(c: Channel) {
    logChannel = c.id;
    await loadLog();
    document.getElementById('log-heading')?.scrollIntoView?.({ block: 'start' });
  }

  async function retry(d: Delivery) {
    error = '';
    notice = '';
    try {
      await request('POST', `/notifiers/deliveries/${encodeURIComponent(d.id)}/retry`);
      notice = `正在重新发送至 ${d.channel_name}。`;
      await loadLog();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function saved() {
    editing = null;
    notice = '渠道已保存。';
    await load();
  }

  async function test(c: Channel) {
    error = '';
    notice = '';
    try {
      await request('POST', `/notifiers/${encodeURIComponent(c.id)}/test`);
      notice = `测试消息已发送至 ${c.name}。`;
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function remove(c: Channel) {
    error = '';
    notice = '';
    try {
      await request('DELETE', `/notifiers/${encodeURIComponent(c.id)}`);
      notice = `已删除 ${c.name}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<PageHeader title="通知" lede="BAM! 发送消息的地方，例如耗材不足、借用逾期和报告的问题；每个渠道只接收其选择的事件。">
  {#snippet actions()}
    {#if editing === null && drivers.length}
      <button type="button" class="btn-primary" onclick={() => (editing = 'new')}>新建渠道</button>
    {/if}
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if notice}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{notice}</p>{/if}

{#if editing === 'new'}
  <div class="mb-6">
    <ChannelForm {drivers} {events} onsaved={saved} oncancel={() => (editing = null)} />
  </div>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载渠道…</p>
{:else if channels.length === 0}
  <p class="mb-6 text-sm text-zinc-600 dark:text-zinc-400">尚无渠道。</p>
{:else}
  <ul class="mb-6 space-y-3">
    {#each channels as c (c.id)}
      <li class="card">
        {#if editing === c.id}
          <ChannelForm {drivers} {events} channel={c} onsaved={saved} oncancel={() => (editing = null)} />
        {:else}
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div>
              <h2 class="font-semibold">{c.name}</h2>
              <p class="text-sm text-zinc-600 dark:text-zinc-400">
                {driverLabel(c.driver)}，{c.enabled ? '已启用' : '已停用'}。
                {c.events.length ? c.events.map(eventLabel).join('；') + '。' : '未订阅任何事件。'}
              </p>
              {#if !c.enabled && c.disabled_reason}
                <p class="mt-1 text-sm text-amber-900 dark:text-amber-200">{c.disabled_reason} 修复后请编辑并重新启用。</p>
              {:else if c.enabled && c.failures}
                <p class="mt-1 text-sm text-amber-900 dark:text-amber-200">连续失败：{c.failures === 1 ? '1 次' : `${c.failures} 次`}{c.failing_since ? `，自 ${when(c.failing_since)} 起` : ''}。</p>
              {/if}
            </div>
            <div class="flex flex-wrap gap-2">
              <button type="button" class="btn-secondary" onclick={() => showLog(c)} aria-label="查看 {c.name} 的发送记录">发送记录</button>
              <button type="button" class="btn-secondary" onclick={() => test(c)} aria-label="向 {c.name} 发送测试消息">测试</button>
              <button type="button" class="btn-secondary" onclick={() => (editing = c.id)} aria-label="编辑 {c.name}">编辑</button>
              <ConfirmButton label="删除" question="删除“{c.name}”渠道及其发送记录？" onconfirm={() => remove(c)} />
            </div>
          </div>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<LoanReminderSettings />
<ReviewSettings />

<section aria-labelledby="log-heading">
  <div class="mb-2 flex items-center justify-between gap-2">
    <h2 id="log-heading" class="text-lg font-semibold">最近发送记录</h2>
    <div class="flex flex-wrap items-center gap-2">
      <label class="sr-only" for="log-channel">查看哪个渠道的发送记录</label>
      <select id="log-channel" class="input w-auto" bind:value={logChannel} onchange={loadLog}>
        <option value="">全部渠道</option>
        {#each channels as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
      </select>
      <button type="button" class="btn-secondary" onclick={load}>刷新</button>
    </div>
  </div>
  {#if deliveries.length === 0}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">尚未发送任何消息。</p>
  {:else}
    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-zinc-300 dark:border-zinc-700">
          <tr>
            <th scope="col" class="py-2 pr-4">时间</th>
            <th scope="col" class="py-2 pr-4">渠道</th>
            <th scope="col" class="py-2 pr-4">事件</th>
            <th scope="col" class="py-2 pr-4">结果</th>
            <th scope="col" class="py-2"><span class="sr-only">操作</span></th>
          </tr>
        </thead>
        <tbody>
          {#each deliveries as d (d.id)}
            <tr class="border-b border-zinc-200 align-top dark:border-zinc-800">
              <td class="py-2 pr-4 whitespace-nowrap">{when(d.created_at)}</td>
              <td class="py-2 pr-4">{d.channel_name}</td>
              <td class="py-2 pr-4">{eventLabel(d.event_kind)}{d.category_name || d.asset_name ? `: ${d.category_name || d.asset_name}` : ''}</td>
              <td class="py-2 pr-4">
                {outcome(d)}{#if d.status === 'pending' && d.attempts > 0}，下次尝试时间 {when(d.next_attempt_at)}{/if}
                {#if d.last_error}<span class="block text-xs text-zinc-600 dark:text-zinc-400">{d.last_error}</span>{/if}
                {#if d.response_status}
                  <details class="text-xs">
                    <summary>HTTP {d.response_status} 响应</summary>
                    {#if d.response_body}<pre class="mt-1 max-w-md overflow-x-auto whitespace-pre-wrap break-all">{d.response_body}</pre>{:else}<p>无响应正文。</p>{/if}
                  </details>
                {/if}
              </td>
              <td class="py-2 text-right">
                {#if d.status === 'failed'}
                  <button type="button" class="btn-secondary" onclick={() => retry(d)} aria-label="重新发送到 {d.channel_name}">重新发送</button>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>
