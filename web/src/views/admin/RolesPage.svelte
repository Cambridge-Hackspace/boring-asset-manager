<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { AccessWarning, APIToken, IncomingHook, Permission, PermissionKey, Role, RoleAssignment, Scope, UserWithRoles } from '../../lib/models';
  import type { Holder } from '../../lib/access';
  import PeopleMatrix from '../../components/PeopleMatrix.svelte';
  import RoleMatrix from '../../components/RoleMatrix.svelte';
  import { describeKey, heldIn, permissions, publicAllowed, scopable, setHeld } from '../../lib/permissions';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';
  import TabLinks from '../../components/TabLinks.svelte';
  import { router } from '../../lib/router.svelte';
  import { currentTab } from '../../lib/tabs';

  let { params: _params }: { params: Record<string, string> } = $props();

  let roles = $state<Role[]>([]);
  let scopes = $state<Scope[]>([]);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');

  // The role being edited: null for none, '' for a new one.
  let editing = $state<string | null>(null);
  let draft = $state<{ name: string; description: string; permissions: PermissionKey[]; requires_two_factor: boolean }>({
    name: '',
    description: '',
    permissions: [],
    requires_two_factor: false,
  });

  async function load() {
    try {
      const [r, s] = await Promise.all([
        request<{ roles: Role[] }>('GET', '/roles'),
        request<{ scopes: Scope[] }>('GET', '/scopes'),
      ]);
      roles = r.roles ?? [];
      scopes = s.scopes ?? [];
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
    // What makes access other than it looks (#439). The page stands without them.
    request<{ warnings: AccessWarning[] }>('GET', '/access/warnings').then(
      (w) => (warnings = w.warnings ?? []),
      () => (warnings = []),
    );
  }
  onMount(load);

  let warnings = $state<AccessWarning[]>([]);

  // The server refuses changes that would leave no one able to manage users;
  // say so plainly.
  function explain(err: unknown): string {
    const msg = messageOf(err);
    return msg.includes('anti-lockout')
      ? 'Refused: at least one active user must keep the Manage users permission, and this change would remove the last one.'
      : msg;
  }

  // The public role, being edited: it keeps its name and may only read.
  let editingPublic = $state(false);
  const offered = $derived(editingPublic ? permissions.filter((p) => publicAllowed.includes(p.key)) : permissions);

  function start(role?: Role) {
    error = status = '';
    editing = role?.id ?? '';
    editingPublic = !!role?.public;
    onlySome = [];
    draft = role
      ? { name: role.name, description: role.description, permissions: [...role.permissions], requires_two_factor: role.requires_two_factor }
      : { name: '', description: '', permissions: ['assets.read'], requires_two_factor: false };
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    try {
      if (editing) await request('PUT', `/roles/${encodeURIComponent(editing)}`, draft);
      else await request('POST', '/roles', draft);
      status = editing ? `Saved ${draft.name.trim()}.` : `Created ${draft.name.trim()}.`;
      editing = null;
      await load();
    } catch (err) {
      error = explain(err);
    }
  }

  // Whether a role requires two-factor sign-in: how the admin role's is
  // changed, and recorded in history when turned off.
  async function requireTwoFactor(role: Role, required: boolean) {
    error = status = '';
    try {
      await request('PUT', `/roles/${encodeURIComponent(role.id)}/two-factor`, { required });
      status = required ? `${role.name} requires two-factor sign-in.` : `${role.name} no longer requires two-factor sign-in.`;
      await load();
    } catch (err) {
      error = explain(err);
    }
  }

  async function remove(role: Role) {
    error = status = '';
    try {
      await request('DELETE', `/roles/${encodeURIComponent(role.id)}`);
      status = `Deleted ${role.name}.`;
      if (editing === role.id) editing = null;
      await load();
    } catch (err) {
      error = explain(err);
    }
  }

  const holders = (n: number) => (n === 1 ? '1 user' : `${n} users`);

  // Scopes matter once there is one besides the default.
  const scoped = $derived(scopes.length > 1);

  // Permissions set to "Only in…", which stay chosen while no scope is ticked yet.
  let onlySome = $state<Permission[]>([]);
  const chosen = (p: Permission, held: 'all' | string[]) => held === 'all' || held.length > 0 || onlySome.includes(p);

  function toggle(p: Permission, on: boolean) {
    onlySome = onlySome.filter((x) => x !== p);
    draft.permissions = setHeld(draft.permissions, p, on ? 'all' : []);
  }

  function choose(p: Permission, where: string) {
    onlySome = where === 'all' ? onlySome.filter((x) => x !== p) : [...onlySome, p];
    draft.permissions = setHeld(draft.permissions, p, where === 'all' ? 'all' : []);
  }

  function toggleScope(p: Permission, scope: string, on: boolean) {
    const held = heldIn(draft.permissions, p);
    const now = held === 'all' ? [] : held;
    draft.permissions = setHeld(draft.permissions, p, on ? [...now, scope] : now.filter((s) => s !== scope));
  }

  // Scopes themselves: the one being renamed, and a new one's name.
  let renaming = $state<string | null>(null);
  let scopeName = $state('');
  let newScope = $state('');

  async function saveScope(event: SubmitEvent, id?: string) {
    event.preventDefault();
    error = status = '';
    const name = (id ? scopeName : newScope).trim();
    try {
      if (id) await request('PUT', `/scopes/${encodeURIComponent(id)}`, { name });
      else await request('POST', '/scopes', { name });
      status = id ? `Renamed the scope to ${name}.` : `Created the scope ${name}.`;
      renaming = null;
      newScope = '';
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function removeScope(scope: Scope) {
    error = status = '';
    try {
      await request('DELETE', `/scopes/${encodeURIComponent(scope.id)}`);
      status = `Deleted the scope ${scope.name}.`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

  // The two views of who can do what (#436): roles by permission, and
  // holders by role.
  // Its two views, kept in the address as ?tab= so either can be linked to.
  const tabs = [
    { key: 'roles', label: 'Roles' },
    { key: 'people', label: 'People' },
  ];
  const tab = $derived(currentTab(router.search, tabs.map((t) => t.key)) as 'roles' | 'people');

  // A cell of the role matrix: saves the role with its other details as they are.
  async function saveRolePermissions(role: Role, permissions: PermissionKey[]) {
    error = status = '';
    try {
      await request('PUT', `/roles/${encodeURIComponent(role.id)}`, { name: role.name, description: role.description, permissions });
      status = `Saved ${role.name}.`;
      await load();
    } catch (err) {
      error = explain(err);
      await load();
    }
  }

  let holderRows = $state<Holder[]>([]);
  let holdersLoaded = $state(false);

  async function loadHolders() {
    try {
      const [users, tokens, hooks] = await Promise.all([
        request<{ users: UserWithRoles[] }>('GET', '/users').then((r) => r.users ?? []),
        request<{ tokens: APIToken[] }>('GET', '/tokens').then((r) => r.tokens ?? [], () => [] as APIToken[]),
        // Listing incoming hooks takes settings.manage, which a user manager may lack.
        request<{ incoming_hooks: IncomingHook[] }>('GET', '/incoming').then((r) => r.incoming_hooks ?? [], () => [] as IncomingHook[]),
      ]);
      holderRows = [
        ...users.map((u) => ({ kind: 'user' as const, id: u.id, name: u.name || u.email, roles: u.roles ?? [], editable: true })),
        // A personal token is its user, and holds no roles of its own.
        ...tokens
          .filter((t) => !t.user_id && !t.revoked_at)
          .map((t) => ({ kind: 'token' as const, id: t.id, name: t.name, roles: t.roles ?? [], editable: false, href: t.machine_id ? '/machines' : '/tokens' })),
        ...hooks.map((h) => ({ kind: 'hook' as const, id: h.id, name: h.name, roles: h.roles ?? [], editable: false, href: '/incoming-hooks' })),
      ];
      holdersLoaded = true;
    } catch (err) {
      error = messageOf(err);
    }
  }

  // Who holds what is read when it is first shown.
  $effect(() => {
    if (tab === 'people' && !holdersLoaded) untrack(() => loadHolders());
  });

  async function saveHolderRoles(holder: Holder, assigned: RoleAssignment[]) {
    error = status = '';
    try {
      await request('PUT', `/users/${encodeURIComponent(holder.id)}/roles`, { roles: assigned });
      status = `Roles updated for ${holder.name}.`;
      await Promise.all([loadHolders(), load()]);
    } catch (err) {
      error = explain(err);
      throw err;
    }
  }
</script>

<PageHeader title="Access" lede="A role is a set of permissions; it is given to someone in every scope or only in some. People may do everything any of their roles allows, where it is given.">
  {#snippet actions()}
    {#if editing === null}<button type="button" class="btn-primary" onclick={() => start()}>New role</button>{/if}
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if editing !== null}
  <form class="card mb-6 max-w-2xl space-y-4" onsubmit={save}>
    <h2 class="text-lg font-semibold">{editing ? 'Edit role' : 'New role'}</h2>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="role-name">Name</label>
        <input id="role-name" class="input" required maxlength="64" readonly={editingPublic} bind:value={draft.name} />
      </div>
      <div>
        <label class="label" for="role-description">Description (optional)</label>
        <input id="role-description" class="input" maxlength="255" bind:value={draft.description} />
      </div>
    </div>
    {#if !editingPublic}
      <label class="flex items-start gap-2 text-sm">
        <input type="checkbox" class="mt-1" bind:checked={draft.requires_two_factor} />
        <span>
          <span class="font-medium">Requires two-factor sign-in</span>
          <span class="text-zinc-600 dark:text-zinc-400">
            — whoever holds it signs in with a second factor; someone without one sets one up at their next sign-in, before
            anything else.
          </span>
        </span>
      </label>
    {/if}
    <fieldset class="space-y-2">
      <legend class="label">Permissions</legend>
      {#if editingPublic}
        <p class="text-sm text-zinc-600 dark:text-zinc-400">Everyone holds this role, signed in or not, so it may only look, and only in the scopes chosen here.</p>
      {:else if scoped}
        <p class="text-sm text-zinc-600 dark:text-zinc-400">Where a role applies is chosen when it is given to someone: in every scope, or only in some.</p>
      {/if}
      {#each offered as p (p.key)}
        {@const held = heldIn(draft.permissions, p.key)}
        <div>
          <label class="flex items-start gap-2 text-sm">
            <input
              class="mt-1"
              type="checkbox"
              checked={chosen(p.key, held)}
              onchange={(e) => toggle(p.key, e.currentTarget.checked)}
            />
            <span><span class="font-medium">{p.label}</span> <span class="text-zinc-600 dark:text-zinc-400">— {p.description}</span></span>
          </label>
          {#if editingPublic && scoped && scopable.includes(p.key) && chosen(p.key, held)}
            <div class="mt-1 ml-6 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
              <select
                class="input w-auto"
                aria-label="Where: {p.label}"
                value={held === 'all' ? 'all' : 'some'}
                onchange={(e) => choose(p.key, e.currentTarget.value)}
              >
                <option value="all">In every scope</option>
                <option value="some">Only in…</option>
              </select>
              {#if held !== 'all'}
                {#each scopes as s (s.id)}
                  <label class="flex items-center gap-1">
                    <input
                      type="checkbox"
                      aria-label="{p.label} in {s.name}"
                      checked={held.includes(s.name)}
                      onchange={(e) => toggleScope(p.key, s.name, e.currentTarget.checked)}
                    />
                    {s.name}
                  </label>
                {/each}
              {/if}
            </div>
          {/if}
        </div>
      {/each}
    </fieldset>
    <div class="flex gap-2">
      <button type="submit" class="btn-primary">{editing ? 'Save role' : 'Create role'}</button>
      <button type="button" class="btn-secondary" onclick={() => (editing = null)}>Cancel</button>
    </div>
  </form>
{/if}

{#if warnings.length}
  <section class="mb-6 max-w-3xl rounded border border-amber-300 bg-amber-50 p-3 dark:border-amber-700 dark:bg-amber-950" aria-labelledby="warnings-heading">
    <h2 id="warnings-heading" class="mb-1 font-semibold">Access that is not what it looks like ({warnings.length})</h2>
    <ul class="list-disc space-y-1 pl-5 text-sm">
      {#each warnings as w, i (i)}
        <li>
          {w.message}
          {#if w.kind === 'empty_scope' && w.scope_id}
            <a class="underline" href="/scopes/{w.scope_id}">Choose its categories</a>
          {:else if w.holder?.kind === 'user'}
            <a class="underline" href="/roles?tab=people">See who holds what</a>
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

<div class="mb-4"><TabLinks label="Access" {tabs} /></div>

{#if tab === 'people'}
  <div id="panel-people">
    {#if !holdersLoaded}
      <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">Loading who holds what…</p>
    {:else}
      <PeopleMatrix roles={roles.filter((r) => !r.public)} {scopes} holders={holderRows} onsave={saveHolderRoles} />
    {/if}
  </div>
{:else if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">Loading roles…</p>
{:else}
  <div id="panel-roles" class="mb-6">
    <RoleMatrix {roles} onsave={saveRolePermissions} onedit={(r) => start(r)} />
  </div>
  <ul class="space-y-3">
    {#each roles as r (r.id)}
      <li class="card">
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 class="font-semibold">{r.name}</h2>
            {#if r.description}<p class="text-sm text-zinc-600 dark:text-zinc-400">{r.description}</p>{/if}
            <p class="text-sm">{r.public ? 'Held by everyone, signed in or not.' : `Held by ${holders(r.user_count)}.`}</p>
            {#if r.requires_two_factor}<p class="text-sm font-medium">Requires two-factor sign-in.</p>{/if}
          </div>
          {#if r.protected}
            <span class="inline-flex flex-col items-end gap-2">
              <p class="text-sm text-zinc-600 dark:text-zinc-400">Built in: always has every permission.</p>
              {#if r.requires_two_factor}
                <ConfirmButton
                  label="Stop requiring two-factor sign-in"
                  question="Let admins sign in with a password alone? Whoever has their password then has every permission. This is recorded in history."
                  onconfirm={() => requireTwoFactor(r, false)}
                />
              {:else}
                <button type="button" class="btn-secondary" onclick={() => requireTwoFactor(r, true)}>Require two-factor sign-in</button>
              {/if}
            </span>
          {:else}
            <span class="inline-flex flex-wrap gap-2">
              <button type="button" class="btn-secondary" aria-label="Edit {r.name}" onclick={() => start(r)}>Edit</button>
              {#if !r.public}
                <ConfirmButton
                  label="Delete"
                  question={r.user_count
                    ? `Delete ${r.name}? ${holders(r.user_count)} will lose what it allows.`
                    : `Delete ${r.name}?`}
                  onconfirm={() => remove(r)}
                />
              {/if}
            </span>
          {/if}
        </div>
        <p class="mt-2 text-sm">
          {r.protected ? 'Every permission' : r.permissions.map(describeKey).join(', ') || 'No permissions'}
        </p>
      </li>
    {/each}
  </ul>
{/if}

{#if tab === 'roles'}
<section class="mt-8 max-w-2xl" aria-labelledby="scopes-heading">
  <h2 id="scopes-heading" class="mb-2 text-xl font-semibold">Scopes</h2>
  <p class="mb-4 text-sm text-zinc-600 dark:text-zinc-400">
    A scope is a label on categories, passed down to their subcategories. A role given to someone in some scopes only
    acts on the assets in those. Assets in no other scope are in <span class="font-mono">default</span>.
  </p>
  <form class="mb-4 flex flex-wrap items-end gap-2" onsubmit={(e) => saveScope(e)}>
    <div>
      <label class="label" for="new-scope">New scope</label>
      <input id="new-scope" class="input" required maxlength="64" placeholder="such as workshop" bind:value={newScope} />
    </div>
    <button type="submit" class="btn-secondary">Create scope</button>
  </form>
  <ul class="space-y-2">
    {#each scopes as s (s.id)}
      <li class="card flex flex-wrap items-center justify-between gap-2">
        {#if renaming === s.id}
          <form class="flex flex-wrap items-end gap-2" onsubmit={(e) => saveScope(e, s.id)}>
            <div>
              <label class="label" for="scope-{s.id}">Name</label>
              <input id="scope-{s.id}" class="input" required maxlength="64" bind:value={scopeName} />
            </div>
            <button type="submit" class="btn-primary">Rename</button>
            <button type="button" class="btn-secondary" onclick={() => (renaming = null)}>Cancel</button>
          </form>
        {:else}
          <div>
            <h3 class="font-mono font-semibold"><a class="inline-flex min-h-11 min-w-11 items-center underline-offset-2 hover:underline" href="/scopes/{s.id}">{s.name}</a></h3>
            <p class="text-sm text-zinc-600 dark:text-zinc-400">
              {s.name === 'public'
                ? `Built in: what everyone, signed in or not, may see. Put it on categories to make their assets public. On ${count(s.category_count, 'category', 'categories')}${s.vendor_count ? ` and ${count(s.vendor_count, 'vendor', 'vendors')}` : ''}.`
                : s.reserved
                ? 'Built in: assets in no other scope.'
                : `On ${count(s.category_count, 'category', 'categories')}${s.vendor_count ? ` and ${count(s.vendor_count, 'vendor', 'vendors')}` : ''}; used by ${count(s.role_count, 'role', 'roles')}${s.assignment_count ? `; given to people and tokens in it ${count(s.assignment_count, 'time', 'times')}` : ''}.`}
            </p>
          </div>
          {#if !s.reserved}
            <span class="inline-flex flex-wrap gap-2">
              <button type="button" class="btn-secondary" aria-label="Rename {s.name}" onclick={() => ((renaming = s.id), (scopeName = s.name))}>
                Rename
              </button>
              <ConfirmButton label="Delete scope" question="Delete the scope {s.name}?" onconfirm={() => removeScope(s)} />
            </span>
          {/if}
        {/if}
      </li>
    {/each}
  </ul>
</section>
{/if}
