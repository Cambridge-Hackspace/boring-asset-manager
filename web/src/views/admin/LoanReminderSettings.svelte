<!--
  Loan reminders by email (docs/stock-and-lending.md#loan-reminders):
  whether they go, how many days before a loan is due, and how many times
  once it is overdue. They need email set up, with the server's address.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  interface Settings {
    on: boolean;
    days_before: number;
    overdue_times: number;
    can_email: boolean;
  }

  let on = $state(false);
  let daysBefore = $state(1);
  let overdueTimes = $state(4);
  let canEmail = $state(true);
  let error = $state('');
  let status = $state('');
  let busy = $state(false);
  // Nothing can be changed until the settings are read, so a change is not
  // overwritten as they arrive.
  let loaded = $state(false);

  function show(s: Settings) {
    [on, daysBefore, overdueTimes, canEmail] = [s.on, s.days_before, s.overdue_times, s.can_email];
    loaded = true;
  }

  onMount(async () => {
    try {
      show(await request<Settings>('GET', '/settings/loan-reminders'));
    } catch (err) {
      error = messageOf(err);
    }
  });

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    busy = true;
    try {
      show(await request<Settings>('PUT', '/settings/loan-reminders', { on, days_before: Number(daysBefore), overdue_times: Number(overdueTimes) }));
      status = '已保存。';
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }
</script>

<section class="card mb-6 max-w-3xl space-y-3" aria-labelledby="reminders-heading">
  <h2 id="reminders-heading" class="text-lg font-semibold">借用提醒</h2>
  <p class="text-sm text-zinc-600 dark:text-zinc-400">
    在借出物品到期前、逾期当天以及逾期后每周通过邮件提醒借用者。每个人都可以在“我的账号”中关闭这些提醒。
  </p>
  {#if !canEmail}
    <p class="text-sm text-amber-700 dark:text-amber-400">尚未设置邮件，或服务器地址未设置，因此无法发送提醒。</p>
  {/if}
  <ErrorMessage {error} />
  <form class="space-y-3" onsubmit={save}>
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={on} disabled={!loaded || (!canEmail && !on)} /> 发送借用提醒
    </label>
    <div class="flex flex-wrap items-end gap-3">
      <div>
        <label class="label" for="reminder-days">到期前多少天</label>
        <input id="reminder-days" class="input w-24" type="number" min="0" max="30" required disabled={!loaded} bind:value={daysBefore} />
      </div>
      <div>
        <label class="label" for="reminder-overdue">逾期后的提醒次数</label>
        <input id="reminder-overdue" class="input w-24" type="number" min="0" max="52" required disabled={!loaded} bind:value={overdueTimes} />
      </div>
      <button type="submit" class="btn-secondary" disabled={busy || !loaded}>保存</button>
      {#if status}<p role="status" class="text-sm text-green-700 dark:text-green-400">{status}</p>{/if}
    </div>
  </form>
</section>
