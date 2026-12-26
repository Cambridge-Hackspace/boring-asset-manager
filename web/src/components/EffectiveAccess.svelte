<!--
  What a holder can do, where, and which role gives it (#437,
  docs/access.md#effective-access): the server's answer, laid out by permission in
  the order roles list them. Every role counts, so a role given everywhere is
  seen beside one given in a scope only.
-->
<script lang="ts">
  import type { Access } from '../lib/models';
  import { permissionLabel, permissions } from '../lib/permissions';

  let { access, caption = 'What these roles allow' }: { access: Access; caption?: string } = $props();

  const order = (p: string) => permissions.findIndex((x) => x.key === p);
  const rows = $derived([...access.grants].sort((a, b) => order(a.permission) - order(b.permission)));

  function where(g: Access['grants'][number]): string {
    return g.everywhere ? 'everywhere' : (g.scopes ?? []).join(', ');
  }

  function from(g: Access['grants'][number]): string {
    return g.from
      .map((s) => (s.role_name === 'public' ? 'everyone (public)' : s.scopes?.length ? `${s.role_name} (in ${s.scopes.join(', ')})` : s.role_name))
      .join('; ');
  }

  const leftOut = $derived(access.assignments.filter((a) => (a.left_out ?? []).length > 0));
</script>

<div class="space-y-2">
  {#if !access.active}
    <p class="text-sm">Not active, so none of this is honoured.</p>
  {/if}
  <table class="w-full text-sm">
    <caption class="mb-1 text-left font-medium">{caption}</caption>
    <thead>
      <tr class="text-left text-zinc-600 dark:text-zinc-400">
        <th scope="col" class="py-1 pr-3 font-normal">Permission</th>
        <th scope="col" class="py-1 pr-3 font-normal">Where</th>
        <th scope="col" class="py-1 font-normal">Given by</th>
      </tr>
    </thead>
    <tbody>
      {#each rows as g (g.permission)}
        <tr class="border-t border-zinc-200 dark:border-zinc-700">
          <th scope="row" class="py-1 pr-3 text-left font-normal">{permissionLabel(g.permission)}</th>
          <td class="py-1 pr-3">{where(g)}</td>
          <td class="py-1 text-zinc-600 dark:text-zinc-400">{from(g)}</td>
        </tr>
      {:else}
        <tr><td colspan="3" class="py-1 text-zinc-600 dark:text-zinc-400">Nothing.</td></tr>
      {/each}
    </tbody>
  </table>
  {#each leftOut as a (a.role_id)}
    <p class="text-xs text-zinc-600 dark:text-zinc-400">
      {a.role_name}, given in {(a.scopes ?? []).join(', ')} only, does not give: {(a.left_out ?? []).map(permissionLabel).join(', ')}.
    </p>
  {/each}
</div>
