<!--
  What a holder can do now, from the server (#437, docs/access.md#effective-access):
  shown when asked for, as a holder's row is opened.
-->
<script lang="ts">
  import { request } from '../lib/api';
  import { messageOf } from '../lib/errors';
  import type { Access } from '../lib/models';
  import EffectiveAccess from './EffectiveAccess.svelte';

  let { kind, id, name }: { kind: 'user' | 'token' | 'hook'; id: string; name: string } = $props();

  let open = $state(false);
  let access = $state<Access | null>(null);
  let error = $state('');

  async function toggle() {
    open = !open;
    if (!open || access) return;
    try {
      access = (await request<{ access: Access }>('GET', `/access/${kind}/${encodeURIComponent(id)}`)).access;
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<button type="button" class="inline-flex min-h-11 items-center text-xs underline" aria-expanded={open} aria-label="What {name} can do" onclick={toggle}>What they can do</button>
{#if open}
  <div class="mt-2 rounded border border-zinc-200 p-3 dark:border-zinc-700">
    {#if error}
      <p role="alert" class="text-sm">{error}</p>
    {:else if access}
      <EffectiveAccess {access} caption="What {name} can do" />
    {:else}
      <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">Working it out…</p>
    {/if}
  </div>
{/if}
