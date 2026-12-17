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
    if (m.revoked_at) return `已于 ${day(m.revoked_at)} 撤销${m.held_until ? `；其名称在 ${day(m.held_until)} 后可重新使用` : ''}`;
    if (!m.paired) {
      if (m.code_expires_at && new Date(m.code_expires_at) > new Date()) return `等待配对，配对的代码有效期至 ${moment(m.code_expires_at)}`;
      return '等待配对；其代码已过期';
    }
    return m.seen_at ? `已配对；上次联系时间 ${moment(m.seen_at)}` : `已于 ${day(m.paired_at)} 配对`;
  }

  /** What its relay job is doing, for a machine that holds it. */
  function relaying(m: Machine): string {
    if (!m.jobs.relay) return '否';
    if (!m.paired || m.revoked_at) return '是';
    return m.online ? '是，在线' : '是，未连接';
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
          status = `${added.machine.name} 已添加，并已配置自助终端任务。`;
        } catch (err) {
          error = `${added.machine.name} 已添加，但未配置自助终端任务：${messageOf(err)} 请在下方该机器的行中授予此任务。`;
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
    if (!m.jobs.kiosk) return '否';
    return m.jobs.kiosk.roles.map((a) => describeAssignment(roleName(a.role_id), a.scope_ids.map(scopeName))).join('；') || '是，但无角色';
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
      status = m.jobs.kiosk ? `已更改 ${m.name} 作为自助终端可执行的操作。` : `${m.name} 已获得自助终端任务。`;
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
      status = `${m.name} 不再拥有自助终端任务。`;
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
      status = on ? `${m.name} 已获得中继任务。` : `${m.name} 不再拥有中继任务。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function revoke(m: Machine) {
    error = status = '';
    try {
      await request('DELETE', `/machines/${encodeURIComponent(m.id)}`);
      status = m.paired ? `已撤销 ${m.name}。` : `已移除 ${m.name}。`;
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
      error = '无法复制；请选中该命令并手动复制。';
    }
  }
</script>

<PageHeader title="机器">
  {#snippet lede()}
    机器是此空间中的一台计算机，为 BAM! 执行任务，例如标签打印机旁的电脑。它通过代码配对一次，之后可在此为它分配任务，无需重新配对（<a class="underline" href="/help/machines">机器</a>）。
  {/snippet}
  {#snippet actions()}
    {#if !adding}<button type="button" class="btn-primary" onclick={() => ((adding = true), (made = null))}>添加机器</button>{/if}
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if made}
  <section class="card mb-6 max-w-2xl space-y-2 border-amber-400" aria-labelledby="code-heading">
    <h2 id="code-heading" class="text-lg font-semibold">配对 {made.machine.name}</h2>
    <p class="text-sm">
      请在 {moment(made.expires_at)} 之前在该机器上运行此命令。该代码只能使用一次，且不会再次显示。
    </p>
    <label class="sr-only" for="machine-command">用于配对机器的命令</label>
    <input id="machine-command" class="input font-mono" readonly value={made.command} onfocus={(e) => e.currentTarget.select()} />
    <div class="flex gap-2">
      <button type="button" class="btn-secondary" onclick={copy}>{copied ? '已复制' : '复制'}</button>
      <button type="button" class="btn-secondary" onclick={() => (made = null)}>完成</button>
    </div>
  </section>
{/if}

{#if adding}
  <form class="card mb-6 max-w-2xl space-y-4" onsubmit={add}>
    <h2 class="text-lg font-semibold">新建机器</h2>
    <div>
      <label class="label" for="machine-name">名称</label>
      <input id="machine-name" class="input" required maxlength="63" placeholder="wood-shop" aria-describedby="machine-name-hint" bind:value={name} />
      <p id="machine-name-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">仅限小写字母、数字和连字符。历史和打印机会以此名称称呼它。</p>
    </div>
    <fieldset>
      <legend class="label">它的任务</legend>
      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" bind:checked={asRelay} disabled={!list?.secret_key} aria-describedby="machine-relay-hint" /> 中继：访问其所在网络中的打印机和设备
      </label>
      <p id="machine-relay-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        {#if list && !list.secret_key}
          中继任务需要在 BAM! 配置中设置 <code>[auth] secret_key</code>。
        {:else if list && !list.relays}
          此服务器已关闭中继，因此在 <code>[relay]</code> 下启用 <code>websocket</code> 或 <code>bonemesh</code> 之前，它不会连接。
        {:else}
          任务可以随时授予或收回。若没有任何任务，机器虽已配对，但无法执行任何操作。
        {/if}
      </p>
      <label class="mt-3 flex items-center gap-2 text-sm">
        <input type="checkbox" bind:checked={asKiosk} disabled={!mayGiveKiosk} aria-describedby="machine-kiosk-hint" /> 自助终端：以自身身份为走到它面前的任何人运行流程
      </label>
      <p id="machine-kiosk-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        {#if !mayGiveKiosk}
          自助终端任务像 API 令牌一样拥有角色，因此需由可创建 API 令牌的人（<code>users.manage</code>）授予。
        {:else}
          其角色决定它可以做什么，与 API 令牌相同：只授予其流程所需的最小权限。
        {/if}
      </p>
      {#if asKiosk && mayGiveKiosk}
        <div class="mt-3">
          <RolePicker id="new-kiosk-roles" {roles} {scopes} bind:value={newKioskRoles} />
        </div>
      {/if}
    </fieldset>
    <div class="flex gap-2">
      <button type="submit" class="btn-primary" disabled={asKiosk && mayGiveKiosk && newKioskRoles.length === 0}>添加并生成代码</button>
      <button type="button" class="btn-secondary" onclick={() => (adding = false)}>取消</button>
    </div>
  </form>
{/if}

{#if kioskOf}
  <form class="card mb-6 max-w-2xl space-y-4" onsubmit={saveKiosk} aria-labelledby="kiosk-heading">
    <h2 id="kiosk-heading" class="text-lg font-semibold">{kioskOf.jobs.kiosk ? `${kioskOf.name} 作为自助终端可执行的操作` : `为 ${kioskOf.name} 授予自助终端任务`}</h2>
    <p class="text-sm">
      自助终端以自身身份为走到它面前的任何人运行流程。其角色决定它可以做什么，与 API 令牌相同：只授予其流程所需的最小权限，并缩小到这些流程归档时所用范围（<a class="underline" href="/help/machines">机器</a>）。
    </p>
    <RolePicker id="kiosk-roles" {roles} {scopes} bind:value={kioskRoles} />
    <div class="flex gap-2">
      <button type="submit" class="btn-primary" disabled={kioskRoles.length === 0}>{kioskOf.jobs.kiosk ? '保存其角色' : '授予自助终端任务'}</button>
      <button type="button" class="btn-secondary" onclick={() => (kioskOf = null)}>取消</button>
    </div>
  </form>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载机器…</p>
{:else if list && list.machines.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">尚无机器。</p>
{:else if list}
  <div class="overflow-x-auto">
    <table class="w-full text-left text-sm" use:stack>
      <thead class="border-b border-zinc-300 dark:border-zinc-700">
        <tr>
          <th scope="col" class="py-2 pr-4">名称</th>
          <th scope="col" class="py-2 pr-4">状态</th>
          <th scope="col" class="py-2 pr-4">中继</th>
          <th scope="col" class="py-2 pr-4">自助终端</th>
          <th scope="col" class="py-2 pr-4">版本</th>
          <th scope="col" class="py-2 pr-4">地址</th>
          <th scope="col" class="py-2"><span class="sr-only">操作</span></th>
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
                      label="收回中继任务"
                      confirmLabel="收回"
                      question="从 {m.name} 收回中继任务？它将立即无法访问打印机，但仍保持配对。"
                      onconfirm={() => setRelay(m, false)}
                    />
                  {:else if list.secret_key}
                    <button type="button" class="btn-secondary" onclick={() => setRelay(m, true)}>授予中继任务</button>
                  {/if}
                  {#if m.jobs.kiosk}
                    {#if mayGiveKiosk}<button type="button" class="btn-secondary" onclick={() => startKiosk(m)}>更改自助终端角色</button>{/if}
                    <ConfirmButton
                      label="收回自助终端任务"
                      confirmLabel="收回"
                      question="从 {m.name} 收回自助终端任务？它将立即无法运行任何内容，但仍保持配对。"
                      onconfirm={() => takeKiosk(m)}
                    />
                  {:else if mayGiveKiosk}
                    <button type="button" class="btn-secondary" onclick={() => startKiosk(m)}>授予自助终端任务</button>
                  {/if}
                  <button type="button" class="btn-secondary" onclick={() => newCode(m)}>新代码</button>
                  {#if m.paired}
                    <ConfirmButton label="撤销" question="撤销 {m.name}？它的所有任务将立即终止。" onconfirm={() => revoke(m)} />
                  {:else}
                    <ConfirmButton label="移除" question="移除 {m.name}？其代码将失效。" onconfirm={() => revoke(m)} />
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
