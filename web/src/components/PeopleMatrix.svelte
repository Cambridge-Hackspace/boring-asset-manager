<!--
  Who holds which role, and where (#436, docs/access.md#the-access-page): a row per
  holder, a column per role. A cell says "everywhere", the scopes the role is
  given in, or nothing. Choosing a cell edits that one assignment: held or not,
  and in every scope or only in some. Holders this page cannot change (tokens,
  hooks) are shown, and changed on their own pages.
-->
<script lang="ts">
  import type { Holder } from '../lib/access';
  import HolderAccess from './HolderAccess.svelte';
  import type { Role, RoleAssignment, Scope } from '../lib/models';

  let {
    roles,
    scopes,
    holders,
    onsave,
  }: {
    roles: Role[];
    scopes: Scope[];
    holders: Holder[];
    /** Saves a holder's roles, all of them; rejects with the reason it was refused. */
    onsave: (holder: Holder, roles: RoleAssignment[]) => Promise<void>;
  } = $props();

  const kinds: { kind: Holder['kind']; label: string }[] = [
    { kind: 'user', label: 'People' },
    { kind: 'token', label: 'API tokens and kiosks' },
    { kind: 'hook', label: 'Incoming hooks' },
  ];

  const scopeName = (id: string) => scopes.find((s) => s.id === id)?.name ?? id;

  function cell(h: Holder, role: Role): string {
    const a = h.roles.find((x) => x.role_id === role.id);
    if (!a) return '';
    return a.scope_ids.length ? a.scope_ids.map(scopeName).join(', ') : 'everywhere';
  }

  // The assignment being edited, and its draft.
  let editing = $state<{ holder: Holder; role: Role } | null>(null);
  let draftHeld = $state(false);
  let draftScopes = $state<string[]>([]);
  let busy = $state(false);

  function open(holder: Holder, role: Role) {
    const a = holder.roles.find((x) => x.role_id === role.id);
    editing = { holder, role };
    draftHeld = !!a;
    draftScopes = [...(a?.scope_ids ?? [])];
  }

  async function save() {
    if (!editing) return;
    const { holder, role } = editing;
    const others = holder.roles.filter((a) => a.role_id !== role.id);
    const next = draftHeld ? [...others, { role_id: role.id, scope_ids: draftScopes }] : others;
    busy = true;
    try {
      await onsave(holder, next);
      editing = null;
    } finally {
      busy = false;
    }
  }
</script>

{#if editing}
  {@const e = editing}
  <form class="card mb-4 max-w-xl space-y-3" aria-label="{e.holder.name}: {e.role.name}" onsubmit={(ev) => { ev.preventDefault(); save(); }}>
    <h3 class="font-semibold">{e.holder.name}: {e.role.name}</h3>
    <label class="flex min-h-11 items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={draftHeld} /> Holds {e.role.name}
    </label>
    {#if draftHeld}
      <fieldset class="ml-6">
        <legend class="text-sm">Only in these scopes (none ticked: everywhere)</legend>
        <div class="flex flex-wrap gap-x-4">
          {#each scopes as s (s.id)}
            <label class="inline-flex min-h-11 items-center gap-1 text-sm">
              <input
                type="checkbox"
                aria-label="{e.role.name} in {s.name}"
                checked={draftScopes.includes(s.id)}
                onchange={(ev) => (draftScopes = ev.currentTarget.checked ? [...draftScopes, s.id] : draftScopes.filter((x) => x !== s.id))}
              />
              <span class="font-mono">{s.name}</span>
            </label>
          {/each}
        </div>
      </fieldset>
    {/if}
    <div class="flex gap-2">
      <button type="submit" class="btn-primary" disabled={busy}>Save</button>
      <button type="button" class="btn-secondary" onclick={() => (editing = null)}>Cancel</button>
    </div>
  </form>
{/if}

<!-- relative and dense, as the role matrix (RoleMatrix.svelte). -->
<div class="relative overflow-x-auto rounded border border-zinc-200 dark:border-zinc-700" role="region" aria-label="Who holds which role" data-dense>
  <table class="min-w-max border-collapse text-sm">
    <thead>
      <tr>
        <th scope="col" class="sticky left-0 z-10 bg-white p-2 text-left dark:bg-zinc-900">Holder</th>
        {#each roles as r (r.id)}
          <th scope="col" class="p-2 text-left font-semibold whitespace-nowrap">{r.name}</th>
        {/each}
      </tr>
    </thead>
    {#each kinds as k (k.kind)}
      {@const rows = holders.filter((h) => h.kind === k.kind)}
      {#if rows.length}
        <tbody>
          <tr>
            <th scope="colgroup" colspan={roles.length + 1} class="bg-zinc-50 p-2 text-left text-xs font-semibold tracking-wide text-zinc-600 uppercase dark:bg-zinc-800 dark:text-zinc-400">{k.label}</th>
          </tr>
          {#each rows as h (h.kind + h.id)}
            <tr class="border-t border-zinc-200 dark:border-zinc-700">
              <th scope="row" class="sticky left-0 z-10 bg-white p-2 text-left font-medium whitespace-nowrap dark:bg-zinc-900">
                {h.name}
                <span class="block font-normal"><HolderAccess kind={h.kind} id={h.id} name={h.name} /></span>
                {#if !h.editable && h.href}<a class="flex min-h-8 items-center text-xs font-normal underline" href={h.href}>change on its page</a>{/if}
              </th>
              {#each roles as r (r.id)}
                {@const text = cell(h, r)}
                <td class="p-1">
                  {#if h.editable}
                    <button
                      type="button"
                      class="min-h-8 w-full rounded px-2 py-1 text-left hover:bg-zinc-100 dark:hover:bg-zinc-800 {text ? '' : 'text-zinc-400'}"
                      aria-label="{h.name}, {r.name}: {text || 'not held'}"
                      onclick={() => open(h, r)}>{text || '—'}</button>
                  {:else}
                    <span class="px-2 {text ? '' : 'text-zinc-400'}">{text || '—'}</span>
                  {/if}
                </td>
              {/each}
            </tr>
          {/each}
        </tbody>
      {/if}
    {/each}
  </table>
</div>
