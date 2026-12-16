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
      status = 'Saved.';
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }
</script>

<section class="card mt-6 max-w-2xl space-y-3" aria-labelledby="time-zone-heading">
  <h2 id="time-zone-heading" class="text-lg font-semibold">Time zone</h2>
  <p class="text-sm text-zinc-600 dark:text-zinc-400">
    The zone the space is in. Dates BAM! works out are told in it: the day a flow calls today, today in a search, the day something left past its
    date is overdue, and the dates on labels and documents.
  </p>
  <ErrorMessage {error} />
  <form class="flex flex-wrap items-end gap-3" onsubmit={save}>
    <div>
      <label class="label" for="time-zone">Time zone</label>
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
      <button type="button" class="btn-secondary" onclick={() => (zone = here)}>Use {here}</button>
    {/if}
    <button type="submit" class="btn-secondary" disabled={busy || !loaded}>Set time zone</button>
    {#if status}<p role="status" class="text-sm text-green-700 dark:text-green-400">{status}</p>{/if}
  </form>
  <p id="time-zone-hint" class="text-xs text-zinc-600 dark:text-zinc-400">
    A name from the tz database, such as America/Chicago or Europe/London. Left empty, it is UTC.
    {#if loaded}In {kept} it is now {now}.{/if}
  </p>
</section>
