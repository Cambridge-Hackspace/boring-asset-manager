<!--
  A scope's page (#438, docs/access.md#a-scope-s-page): what it covers (its own
  categories, those under them, its vendors, how many assets) and who holds what
  in it. Its categories are chosen here, all at once.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Category } from '../../lib/models';
  import { permissionLabel } from '../../lib/permissions';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';

  let { params }: { params: Record<string, string> } = $props();

  interface Detail {
    scope: { id: string; name: string; reserved: boolean };
    categories: { id: string; name: string; parent_id?: string; own: boolean }[];
    vendors: { id: string; name: string }[];
    assets: number;
    holders: { kind: 'user' | 'token' | 'hook'; id: string; name: string; permissions: string[]; roles: { name: string; where: string }[] }[];
  }

  let detail = $state<Detail | null>(null);
  let all = $state<Category[]>([]);
  let error = $state('');
  let status = $state('');
  let choosing = $state(false);
  let chosen = $state<string[]>([]);

  async function load() {
    try {
      const [d, c] = await Promise.all([
        request<Detail>('GET', `/scopes/${encodeURIComponent(params.id ?? '')}`),
        request<{ categories: Category[] }>('GET', '/categories').then((r) => r.categories ?? [], () => [] as Category[]),
      ]);
      detail = d;
      all = c;
    } catch (err) {
      error = messageOf(err);
    }
  }
  onMount(load);

  function choose() {
    chosen = (detail?.categories ?? []).filter((c) => c.own).map((c) => c.id);
    choosing = true;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    try {
      detail = await request<Detail>('PUT', `/scopes/${encodeURIComponent(params.id ?? '')}/categories`, { category_ids: chosen });
      status = 'Categories saved.';
      choosing = false;
    } catch (err) {
      error = messageOf(err);
    }
  }

  const kindLabel = { user: 'Person', token: 'API token or kiosk', hook: 'Incoming hook' } as const;
  const own = $derived((detail?.categories ?? []).filter((c) => c.own));
  const below = $derived((detail?.categories ?? []).filter((c) => !c.own));
  const nameOf = (id?: string) => (detail?.categories ?? []).find((c) => c.id === id)?.name ?? all.find((c) => c.id === id)?.name ?? '';
</script>

<PageHeader title={detail ? `Scope: ${detail.scope.name}` : 'Scope'} lede="What this scope covers, and who may do what in it.">
  {#snippet actions()}<a class="btn-secondary" href="/roles">Back to access</a>{/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if detail}
  {@const d = detail}
  <section class="mb-6 max-w-3xl" aria-labelledby="covers-heading">
    <h2 id="covers-heading" class="mb-2 text-lg font-semibold">What it covers</h2>
    {#if d.scope.name === 'default'}
      <p class="text-sm">Every asset in no other scope: {d.assets} {d.assets === 1 ? 'asset' : 'assets'}.</p>
    {:else}
      {#if own.length === 0}
        <p class="mb-2 text-sm font-medium text-amber-900 dark:text-amber-200" role="note">
          It is on no category, so no asset is in it: whoever is given a role here can do nothing with it.
        </p>
      {/if}
      <p class="mb-2 text-sm">{d.assets} {d.assets === 1 ? 'asset' : 'assets'} in {d.categories.length} {d.categories.length === 1 ? 'category' : 'categories'}.</p>
      {#if own.length}
        <h3 class="text-sm font-medium">Put on</h3>
        <ul class="mb-2 list-disc pl-6 text-sm">
          {#each own as c (c.id)}<li><a class="inline-flex min-h-11 min-w-11 items-center underline" href="/categories/{c.id}">{c.name}</a></li>{/each}
        </ul>
      {/if}
      {#if below.length}
        <h3 class="text-sm font-medium">And so under them</h3>
        <ul class="mb-2 list-disc pl-6 text-sm">
          {#each below as c (c.id)}<li><a class="underline" href="/categories/{c.id}">{c.name}</a>{#if c.parent_id}{' '}<span class="text-zinc-600 dark:text-zinc-400">(in {nameOf(c.parent_id)})</span>{/if}</li>{/each}
        </ul>
      {/if}
      {#if d.vendors.length}
        <h3 class="text-sm font-medium">Vendors</h3>
        <ul class="mb-2 list-disc pl-6 text-sm">
          {#each d.vendors as v (v.id)}<li>{v.name}</li>{/each}
        </ul>
      {/if}
      {#if !choosing}
        <button type="button" class="btn-secondary" onclick={choose}>Choose its categories</button>
      {:else}
        <form class="card mt-2 space-y-2" aria-label="Categories of {d.scope.name}" onsubmit={save}>
          <fieldset>
            <legend class="text-sm">Put {d.scope.name} on these categories; their subcategories have it from them.</legend>
            <div class="mt-1 grid gap-1 sm:grid-cols-2">
              {#each all as c (c.id)}
                <label class="inline-flex items-center gap-2 text-sm">
                  <input type="checkbox" value={c.id} bind:group={chosen} />
                  {c.name}
                </label>
              {/each}
            </div>
          </fieldset>
          <div class="flex gap-2">
            <button type="submit" class="btn-primary">Save categories</button>
            <button type="button" class="btn-secondary" onclick={() => (choosing = false)}>Cancel</button>
          </div>
        </form>
      {/if}
    {/if}
  </section>

  <section class="max-w-4xl" aria-labelledby="holders-heading">
    <h2 id="holders-heading" class="mb-2 text-lg font-semibold">Who may do what here</h2>
    {#if d.holders.length === 0}
      <p class="text-sm">No one, beyond what everyone may.</p>
    {:else}
      <div class="overflow-x-auto">
        <table class="w-full text-sm">
          <thead>
            <tr class="text-left text-zinc-600 dark:text-zinc-400">
              <th scope="col" class="py-1 pr-3 font-normal">Who</th>
              <th scope="col" class="py-1 pr-3 font-normal">May</th>
              <th scope="col" class="py-1 font-normal">Through</th>
            </tr>
          </thead>
          <tbody>
            {#each d.holders as h (h.kind + h.id)}
              <tr class="border-t border-zinc-200 align-top dark:border-zinc-700">
                <th scope="row" class="py-1 pr-3 text-left font-medium">{h.name}<span class="block text-xs font-normal text-zinc-600 dark:text-zinc-400">{kindLabel[h.kind]}</span></th>
                <td class="py-1 pr-3">{h.permissions.map(permissionLabel).join(', ')}</td>
                <td class="py-1">{h.roles.map((r) => `${r.name} (${r.where === 'here' ? 'given here' : 'given everywhere'})`).join('; ')}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>
{/if}
