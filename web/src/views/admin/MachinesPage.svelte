<script lang="ts">
  import { stack } from '../../lib/stack';
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Machine, MachineCode, MachineList, Role, RoleAssignment, Scope } from '../../lib/models';
  import { describeAssignment } from '../../lib/permissions';
  import { session } from '../../lib/session.svelte';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';
  import RolePicker from '../../components/RolePicker.svelte';

  // Machines (docs/machines.md, #411): a machine pairs once, with a code
  // shown once, and is then given jobs, each apart from pairing.
  let { params: _params }: { params: Record<string, string> } = $props();

  let list = $state<MachineList | null>(null);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');

  // Adding a machine, and the code of the one just added or given a new code, shown once.
  let adding = $state(false);
  let name = $state('');
  let asRelay = $state(false);
  // The kiosk job as the machine is added (#423): its roles are chosen in
  // the same form, and given once the machine is there.
  let asKiosk = $state(false);
  let newKioskRoles = $state<RoleAssignment[]>([]);
  let made = $state<MachineCode | null>(null);
  let copied = $state(false);

  // The kiosk job (#412): the roles it is given decide what the machine may
  // do, as an API token's do, so giving it needs what making a token needs.
  let roles = $state<Role[]>([]);
  let scopes = $state<Scope[]>([]);
  let kioskOf = $state<Machine | null>(null);
  let kioskRoles = $state<RoleAssignment[]>([]);
  const mayGiveKiosk = $derived(session.permissions.includes('users.manage'));
  const roleName = (id: string) => roles.find((r) => r.id === id)?.name ?? id;
  const scopeName = (id: string) => scopes.find((s) => s.id === id)?.name ?? id;

  const day = (iso: string | null | undefined) => (iso ? new Date(iso).toLocaleDateString() : '');
  const moment = (iso: string | null | undefined) => (iso ? new Date(iso).toLocaleString() : '');

  async function load() {
    try {
      [list, roles, scopes] = await Promise.all([
        request<MachineList>('GET', '/machines'),
        // Extra: the machines show without them, and a kiosk's roles by ID.
        request<{ roles: Role[] }>('GET', '/roles').then((r) => (r.roles ?? []).filter((role) => !role.public), () => []),
        request<{ scopes: Scope[] }>('GET', '/scopes').then((r) => r.scopes ?? [], () => []),
      ]);
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  /** Where a machine stands: waiting to pair, paired and when last heard from, or revoked. */
  function standing(m: Machine): string {
    if (m.revoked_at) return `Revoked ${day(m.revoked_at)}${m.held_until ? `; its name is free after ${day(m.held_until)}` : ''}`;
    if (!m.paired) {
      if (m.code_expires_at && new Date(m.code_expires_at) > new Date()) return `Waiting to pair, with a code that works until ${moment(m.code_expires_at)}`;
      return 'Waiting to pair; its code has expired';
    }
    return m.seen_at ? `Paired; last heard from ${moment(m.seen_at)}` : `Paired ${day(m.paired_at)}`;
  }

  /** What its relay job is doing, for a machine that holds it. */
  function relaying(m: Machine): string {
    if (!m.jobs.relay) return 'No';
    if (!m.paired || m.revoked_at) return 'Yes';
    return m.online ? 'Yes, online' : 'Yes, not linked';
  }

  async function add(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    try {
      const added = await request<MachineCode>('POST', '/machines', { name: name.trim(), jobs: { relay: asRelay } });
      // The kiosk job holds roles, so it is given as a token is made: by
      // its own request, as this signed-in person. The machine is added
      // either way, and its code is shown, since it is shown only once.
      const kiosk = asKiosk && mayGiveKiosk ? { roles: newKioskRoles } : null;
      made = added;
      copied = false;
      adding = false;
      name = '';
      asRelay = asKiosk = false;
      newKioskRoles = [];
      if (kiosk) {
        try {
          await request('PUT', `/machines/${encodeURIComponent(added.machine.id)}/jobs`, { kiosk });
          status = `${added.machine.name} is added, with the kiosk job.`;
        } catch (err) {
          error = `${added.machine.name} is added, but without the kiosk job: ${messageOf(err)} Give it from the machine's row below.`;
        }
      }
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function newCode(m: Machine) {
    error = status = '';
    try {
      made = await request<MachineCode>('POST', `/machines/${encodeURIComponent(m.id)}/code`);
      copied = false;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  /** What its kiosk job lets it do: its roles, each in every scope or narrowed to some. */
  function kiosk(m: Machine): string {
    if (!m.jobs.kiosk) return 'No';
    return m.jobs.kiosk.roles.map((a) => describeAssignment(roleName(a.role_id), a.scope_ids.map(scopeName))).join('; ') || 'Yes, with no role';
  }

  function startKiosk(m: Machine) {
    kioskOf = m;
    kioskRoles = (m.jobs.kiosk?.roles ?? []).map((a) => ({ role_id: a.role_id, scope_ids: [...a.scope_ids] }));
    made = null;
    adding = false;
  }

  async function saveKiosk(event: SubmitEvent) {
    event.preventDefault();
    const m = kioskOf;
    if (!m) return;
    error = status = '';
    try {
      await request('PUT', `/machines/${encodeURIComponent(m.id)}/jobs`, { kiosk: { roles: kioskRoles } });
      status = m.jobs.kiosk ? `Changed what ${m.name} may do as a kiosk.` : `${m.name} has the kiosk job.`;
      kioskOf = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function takeKiosk(m: Machine) {
    error = status = '';
    try {
      await request('PUT', `/machines/${encodeURIComponent(m.id)}/jobs`, { kiosk: null });
      status = `${m.name} no longer has the kiosk job.`;
      if (kioskOf?.id === m.id) kioskOf = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function setRelay(m: Machine, on: boolean) {
    error = status = '';
    try {
      await request('PUT', `/machines/${encodeURIComponent(m.id)}/jobs`, { relay: on });
      status = on ? `${m.name} has the relay job.` : `${m.name} no longer has the relay job.`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function revoke(m: Machine) {
    error = status = '';
    try {
      await request('DELETE', `/machines/${encodeURIComponent(m.id)}`);
      status = m.paired ? `Revoked ${m.name}.` : `Removed ${m.name}.`;
      if (made?.machine.id === m.id) made = null;
      if (kioskOf?.id === m.id) kioskOf = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function copy() {
    if (!made) return;
    try {
      await navigator.clipboard.writeText(made.command);
      copied = true;
    } catch {
      error = 'Could not copy; select the command and copy it by hand.';
    }
  }
</script>

<PageHeader title="Machines">
  {#snippet lede()}
    A machine is a computer in the space that does a job for BAM!, such as one beside a label printer. It pairs once, with a code, and is then given its
    jobs here, each apart from pairing (<a class="underline" href="/help/machines">Machines</a>).
  {/snippet}
  {#snippet actions()}
    {#if !adding}<button type="button" class="btn-primary" onclick={() => ((adding = true), (made = null))}>Add machine</button>{/if}
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if made}
  <section class="card mb-6 max-w-2xl space-y-2 border-amber-400" aria-labelledby="code-heading">
    <h2 id="code-heading" class="text-lg font-semibold">Pair {made.machine.name}</h2>
    <p class="text-sm">
      On the machine, run this command before {moment(made.expires_at)}. The code works once, and will not be shown again.
    </p>
    <label class="sr-only" for="machine-command">The command that pairs the machine</label>
    <input id="machine-command" class="input font-mono" readonly value={made.command} onfocus={(e) => e.currentTarget.select()} />
    <div class="flex gap-2">
      <button type="button" class="btn-secondary" onclick={copy}>{copied ? 'Copied' : 'Copy'}</button>
      <button type="button" class="btn-secondary" onclick={() => (made = null)}>Done</button>
    </div>
  </section>
{/if}

{#if adding}
  <form class="card mb-6 max-w-2xl space-y-4" onsubmit={add}>
    <h2 class="text-lg font-semibold">New machine</h2>
    <div>
      <label class="label" for="machine-name">Name</label>
      <input id="machine-name" class="input" required maxlength="63" placeholder="wood-shop" aria-describedby="machine-name-hint" bind:value={name} />
      <p id="machine-name-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">Lowercase letters, digits and hyphens. History and printers name it by this.</p>
    </div>
    <fieldset>
      <legend class="label">Its jobs</legend>
      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" bind:checked={asRelay} disabled={!list?.secret_key} aria-describedby="machine-relay-hint" /> Relay: reach printers and devices on its network
      </label>
      <p id="machine-relay-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        {#if list && !list.secret_key}
          The relay job needs <code>[auth] secret_key</code> in BAM!'s configuration.
        {:else if list && !list.relays}
          Relays are off on this server, so it will not link until <code>websocket</code> or <code>bonemesh</code> is turned on under <code>[relay]</code>.
        {:else}
          A job can be given or taken away later. With none, the machine is paired and can do nothing.
        {/if}
      </p>
      <label class="mt-3 flex items-center gap-2 text-sm">
        <input type="checkbox" bind:checked={asKiosk} disabled={!mayGiveKiosk} aria-describedby="machine-kiosk-hint" /> Kiosk: run flows as itself, for whoever walks up to it
      </label>
      <p id="machine-kiosk-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        {#if !mayGiveKiosk}
          The kiosk job holds roles, as an API token does, so it is given by someone who may make API tokens (<code>users.manage</code>).
        {:else}
          Its roles decide what it may do, as an API token's do: give it only what its flows need.
        {/if}
      </p>
      {#if asKiosk && mayGiveKiosk}
        <div class="mt-3">
          <RolePicker id="new-kiosk-roles" {roles} {scopes} bind:value={newKioskRoles} />
        </div>
      {/if}
    </fieldset>
    <div class="flex gap-2">
      <button type="submit" class="btn-primary" disabled={asKiosk && mayGiveKiosk && newKioskRoles.length === 0}>Add and make a code</button>
      <button type="button" class="btn-secondary" onclick={() => (adding = false)}>Cancel</button>
    </div>
  </form>
{/if}

{#if kioskOf}
  <form class="card mb-6 max-w-2xl space-y-4" onsubmit={saveKiosk} aria-labelledby="kiosk-heading">
    <h2 id="kiosk-heading" class="text-lg font-semibold">{kioskOf.jobs.kiosk ? `What ${kioskOf.name} may do as a kiosk` : `Give ${kioskOf.name} the kiosk job`}</h2>
    <p class="text-sm">
      A kiosk runs flows as itself, for whoever walks up to it. Its roles decide what it may do, as an API token's do: give it only what its flows need,
      narrowed to the scopes they file into (<a class="underline" href="/help/machines">Machines</a>).
    </p>
    <RolePicker id="kiosk-roles" {roles} {scopes} bind:value={kioskRoles} />
    <div class="flex gap-2">
      <button type="submit" class="btn-primary" disabled={kioskRoles.length === 0}>{kioskOf.jobs.kiosk ? 'Save its roles' : 'Give the kiosk job'}</button>
      <button type="button" class="btn-secondary" onclick={() => (kioskOf = null)}>Cancel</button>
    </div>
  </form>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">Loading machines…</p>
{:else if list && list.machines.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">No machines yet.</p>
{:else if list}
  <div class="overflow-x-auto">
    <table class="w-full text-left text-sm" use:stack>
      <thead class="border-b border-zinc-300 dark:border-zinc-700">
        <tr>
          <th scope="col" class="py-2 pr-4">Name</th>
          <th scope="col" class="py-2 pr-4">Status</th>
          <th scope="col" class="py-2 pr-4">Relay</th>
          <th scope="col" class="py-2 pr-4">Kiosk</th>
          <th scope="col" class="py-2 pr-4">Version</th>
          <th scope="col" class="py-2 pr-4">Address</th>
          <th scope="col" class="py-2"><span class="sr-only">Actions</span></th>
        </tr>
      </thead>
      <tbody>
        {#each list.machines as m (m.id)}
          <tr class="border-b border-zinc-200 dark:border-zinc-800">
            <td class="py-2 pr-4 font-medium">{m.name}</td>
            <td class="py-2 pr-4">{standing(m)}</td>
            <td class="py-2 pr-4">{relaying(m)}</td>
            <td class="py-2 pr-4">{kiosk(m)}</td>
            <td class="py-2 pr-4">{m.version}</td>
            <td class="py-2 pr-4">{m.address}</td>
            <td class="py-2 text-right whitespace-nowrap">
              {#if !m.revoked_at}
                <div class="flex justify-end gap-2">
                  {#if m.jobs.relay}
                    <ConfirmButton
                      label="Take the relay job away"
                      confirmLabel="Take away"
                      question="Take the relay job from {m.name}? It stops reaching printers at once, and stays paired."
                      onconfirm={() => setRelay(m, false)}
                    />
                  {:else if list.secret_key}
                    <button type="button" class="btn-secondary" onclick={() => setRelay(m, true)}>Give the relay job</button>
                  {/if}
                  {#if m.jobs.kiosk}
                    {#if mayGiveKiosk}<button type="button" class="btn-secondary" onclick={() => startKiosk(m)}>Change its kiosk roles</button>{/if}
                    <ConfirmButton
                      label="Take the kiosk job away"
                      confirmLabel="Take away"
                      question="Take the kiosk job from {m.name}? It may run nothing at once, and stays paired."
                      onconfirm={() => takeKiosk(m)}
                    />
                  {:else if mayGiveKiosk}
                    <button type="button" class="btn-secondary" onclick={() => startKiosk(m)}>Give the kiosk job</button>
                  {/if}
                  <button type="button" class="btn-secondary" onclick={() => newCode(m)}>New code</button>
                  {#if m.paired}
                    <ConfirmButton label="Revoke" question="Revoke {m.name}? Every job it has ends at once." onconfirm={() => revoke(m)} />
                  {:else}
                    <ConfirmButton label="Remove" question="Remove {m.name}? Its code stops working." onconfirm={() => revoke(m)} />
                  {/if}
                </div>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
