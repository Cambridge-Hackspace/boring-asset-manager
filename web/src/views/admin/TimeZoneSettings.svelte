<!--
  The instance's time zone (#424, docs/configuration.md#time-zone): the zone
  the space is in, which the dates BAM! works out are told in.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  interface TimeSettings {
    time_zone: string;
    today: string;
    now: string;
  }

  let zone = $state('');
  // The date and time in the zone kept, as the server tells it.
  let now = $state('');
  let kept = $state('');
  let error = $state('');
  let status = $state('');
  let busy = $state(false);
  // Nothing can be changed until the setting is read, so a change is not
  // overwritten as it arrives.
  let loaded = $state(false);

  // The zones this browser knows, to choose from; one typed that is not
  // among them is still sent, and the server says whether it knows it.
  const zones: string[] = (() => {
    try {
      return ['UTC', ...(Intl as unknown as { supportedValuesOf(key: string): string[] }).supportedValuesOf('timeZone')];
    } catch {
      return ['UTC'];
    }
  })();
  // Where this browser is, offered when it is not what is kept.
  const here: string = (() => {
    try {
      return Intl.DateTimeFormat().resolvedOptions().timeZone || '';
    } catch {
      return '';
    }
  })();

  function show(s: TimeSettings) {
    [zone, kept, now] = [s.time_zone, s.time_zone, s.now];
  }

  onMount(async () => {
    try {
      show(await request<TimeSettings>('GET', '/settings/time'));
      loaded = true;
    } catch (err) {
      error = messageOf(err);
    }
  });

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    busy = true;
    try {
      show(await request<TimeSettings>('PUT', '/settings/time', { time_zone: zone.trim() }));
      status = '已保存。';
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }
</script>

<section class="card mt-6 max-w-2xl space-y-3" aria-labelledby="time-zone-heading">
  <h2 id="time-zone-heading" class="text-lg font-semibold">时区</h2>
  <p class="text-sm text-zinc-600 dark:text-zinc-400">
    此空间所在的时区。BAM! 推算的日期均按该时区显示：流程中作为今天的日期、搜索中的今天、物品超过其日期而逾期的日期，以及标签和文档上的日期。
  </p>
  <ErrorMessage {error} />
  <form class="flex flex-wrap items-end gap-3" onsubmit={save}>
    <div>
      <label class="label" for="time-zone">时区</label>
      <input
        id="time-zone"
        class="input w-64"
        list="time-zones"
        autocomplete="off"
        spellcheck="false"
        placeholder="UTC"
        disabled={!loaded}
        aria-describedby="time-zone-hint"
        bind:value={zone}
      />
      <datalist id="time-zones">
        {#each zones as z (z)}<option value={z}></option>{/each}
      </datalist>
    </div>
    {#if loaded && here && here !== zone}
      <button type="button" class="btn-secondary" onclick={() => (zone = here)}>使用 {here}</button>
    {/if}
    <button type="submit" class="btn-secondary" disabled={busy || !loaded}>设置时区</button>
    {#if status}<p role="status" class="text-sm text-green-700 dark:text-green-400">{status}</p>{/if}
  </form>
  <p id="time-zone-hint" class="text-xs text-zinc-600 dark:text-zinc-400">
    tz 数据库中的时区名称，例如 America/Chicago 或 Europe/London。留空则为 UTC。
    {#if loaded}在 {kept} 中，当前时间为 {now}。{/if}
  </p>
</section>
