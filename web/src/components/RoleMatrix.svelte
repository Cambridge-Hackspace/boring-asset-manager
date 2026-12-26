<!--
  The roles as a matrix (#436, docs/access.md#the-access-page): a row per role, a
  column per permission, grouped. A role holds permissions; where it applies is
  chosen when it is given (the People tab). Ticking a cell saves the role.
  The admin role holds everything and cannot change; the public role may only
  look, and says in which scopes.
-->
<script lang="ts">
  import type { Permission, PermissionKey, Role } from '../lib/models';
  import { heldIn, permissionGroups, permissionLabel, publicAllowed } from '../lib/permissions';

  let {
    roles,
    onsave,
    onedit,
  }: {
    roles: Role[];
    /** Saves a role with the permissions given; rejects with the reason it was refused. */
    onsave: (role: Role, permissions: PermissionKey[]) => Promise<void>;
    /** Opens a role's own form: its name, description and two-factor setting. */
    onedit: (role: Role) => void;
  } = $props();

  let busy = $state<string | null>(null);

  function held(role: Role, p: Permission): 'all' | string[] {
    return role.protected ? 'all' : heldIn(role.permissions, p);
  }

  function editable(role: Role, p: Permission): boolean {
    if (role.protected) return false;
    if (role.public) return false; // its scopes are chosen in its form
    return true;
  }

  async function toggle(role: Role, p: Permission, on: boolean) {
    const rest = role.permissions.filter((k) => k !== p && !k.endsWith(':' + p));
    busy = `${role.id}/${p}`;
    try {
      await onsave(role, on ? [...rest, p] : rest);
    } finally {
      busy = null;
    }
  }
</script>

<!-- relative: holds the cells' sr-only text, absolutely placed, inside the scroller,
     or it widens the page. Dense: a grid of small controls, 32 px each (web/e2e/gate.spec.ts). -->
<div class="relative overflow-x-auto rounded border border-zinc-200 dark:border-zinc-700" role="region" aria-label="Roles and their permissions" data-dense>
  <table class="min-w-max border-collapse text-sm">
    <thead>
      <tr>
        <th scope="col" rowspan="2" class="sticky left-0 z-10 bg-white p-2 text-left align-bottom dark:bg-zinc-900">Role</th>
        {#each permissionGroups as g (g.name)}
          <th scope="colgroup" colspan={g.keys.length} class="border-l border-zinc-200 px-2 pt-2 text-left text-xs font-semibold tracking-wide text-zinc-600 uppercase dark:border-zinc-700 dark:text-zinc-400">{g.name}</th>
        {/each}
      </tr>
      <tr>
        {#each permissionGroups as g (g.name)}
          {#each g.keys as p, i (p)}
            <th scope="col" class="h-36 px-1 pb-2 align-bottom font-normal {i === 0 ? 'border-l border-zinc-200 dark:border-zinc-700' : ''}">
              <span class="inline-block [writing-mode:vertical-rl] rotate-180 whitespace-nowrap">{permissionLabel(p)}</span>
            </th>
          {/each}
        {/each}
      </tr>
    </thead>
    <tbody>
      {#each roles as r (r.id)}
        <tr class="border-t border-zinc-200 dark:border-zinc-700">
          <th scope="row" class="sticky left-0 z-10 bg-white p-2 text-left font-medium whitespace-nowrap dark:bg-zinc-900">
            <button type="button" class="inline-flex min-h-8 min-w-8 items-center underline-offset-2 hover:underline" aria-label="Edit {r.name}" onclick={() => onedit(r)}>{r.name}</button>
            {#if r.protected}<span class="block text-xs font-normal text-zinc-600 dark:text-zinc-400">every permission</span>{/if}
            {#if r.public}<span class="block text-xs font-normal text-zinc-600 dark:text-zinc-400">everyone</span>{/if}
          </th>
          {#each permissionGroups as g (g.name)}
            {#each g.keys as p, i (p)}
              {@const where = held(r, p)}
              {@const on = where === 'all' || where.length > 0}
              <td class="px-1 text-center {i === 0 ? 'border-l border-zinc-200 dark:border-zinc-700' : ''}">
                {#if r.public && !publicAllowed.includes(p)}
                  <span class="sr-only">{r.name} may not {permissionLabel(p)}</span>
                {:else}
                  <label class="inline-flex size-8 cursor-pointer items-center justify-center">
                    <input
                      type="checkbox"
                      aria-label="{r.name}: {permissionLabel(p)}"
                      checked={on}
                      disabled={!editable(r, p) || busy !== null}
                      onchange={(e) => toggle(r, p, e.currentTarget.checked)}
                    />
                  </label>
                  {#if where !== 'all' && where.length > 0}
                    <span class="block text-[0.65rem] leading-tight text-zinc-600 dark:text-zinc-400">{where.join(', ')}</span>
                  {/if}
                {/if}
              </td>
            {/each}
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
</div>
