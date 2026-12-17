<script lang="ts">
  import { request } from '../lib/api';
  import { messageOf } from '../lib/errors';
  import type { PublicProviders, SearchSettings, User } from '../lib/models';
  import { describeAssignment, describeHeld } from '../lib/permissions';
  import { offline } from '../lib/offline/offline.svelte';
  import { session } from '../lib/session.svelte';
  import ErrorMessage from '../components/ErrorMessage.svelte';
  import PageHeader from '../components/PageHeader.svelte';
  import AssistantsSection from './AssistantsSection.svelte';
  import ConversationsSection from './ConversationsSection.svelte';
  import IdentitiesSection from './IdentitiesSection.svelte';
  import TwoFactorSection from './TwoFactorSection.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  // While passwords are off, none is set here (docs/access.md#turning-passwords-off).
  let passwordsOn = $state(true);
  request<PublicProviders>('GET', '/auth/providers/public').then(
    (p) => (passwordsOn = p.local_passwords),
    () => {},
  );

  let name = $state(session.user?.name ?? '');
  let nameError = $state('');
  let nameStatus = $state('');

  async function rename(event: SubmitEvent) {
    event.preventDefault();
    nameError = nameStatus = '';
    try {
      session.user = (await request<{ user: User }>('PUT', '/auth/name', { name })).user;
      name = session.user.name;
      nameStatus = '姓名已保存。';
    } catch (err) {
      nameError = messageOf(err);
    }
  }

  let emailError = $state('');
  let emailStatus = $state('');

  async function setEmail(on: boolean) {
    emailError = emailStatus = '';
    try {
      session.user = (await request<{ user: User }>('PUT', '/auth/email', { notifications: on })).user;
      emailStatus = on ? '发送给你所拥有角色的邮件会送达你。' : '发送给你所拥有角色的邮件将不再送达你。';
    } catch (err) {
      emailError = messageOf(err);
    }
  }

  async function setReminders(on: boolean) {
    emailError = emailStatus = '';
    try {
      session.user = (await request<{ user: User }>('PUT', '/auth/loan-reminders', { reminders: on })).user;
      emailStatus = on ? '你将会收到借用物品的提醒邮件。' : '你将不再收到借用物品的提醒邮件。';
    } catch (err) {
      emailError = messageOf(err);
    }
  }

  async function setMentions(on: boolean) {
    emailError = emailStatus = '';
    try {
      session.user = (await request<{ user: User }>('PUT', '/auth/mention-emails', { mentions: on })).user;
      emailStatus = on ? '有人提及你时，系统会给你发送邮件。' : '有人提及你时，系统将不再给你发送邮件。';
    } catch (err) {
      emailError = messageOf(err);
    }
  }

  // Whether a search that finds one asset opens it straight away
  // (docs/data-model.md#search): their own choice, or the instance's.
  let instanceDirect = $state<boolean | null>(null);
  request<SearchSettings>('GET', '/settings/search').then(
    (r) => (instanceDirect = r.direct),
    () => {},
  );
  const directChoice = $derived(session.user?.search_direct === true ? 'on' : session.user?.search_direct === false ? 'off' : 'instance');
  let searchError = $state('');
  let searchStatus = $state('');

  async function setDirect(choice: string) {
    searchError = searchStatus = '';
    const direct = choice === 'on' ? true : choice === 'off' ? false : null;
    try {
      session.user = (await request<{ user: User }>('PUT', '/auth/search-direct', { direct })).user;
      searchStatus = '已保存。';
    } catch (err) {
      searchError = messageOf(err);
    }
  }

  let current = $state('');
  let next = $state('');
  let confirm = $state('');
  let error = $state('');
  let status = $state('');
  let busy = $state(false);

  const mismatch = $derived(confirm !== '' && next !== confirm);

  async function change(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    if (next !== confirm) {
      error = '两次输入的新密码不一致。';
      return;
    }
    busy = true;
    try {
      await request('PUT', '/auth/password', { current_password: current, new_password: next });
      status = '密码已更改。你仍在这里保持登录；其他会话已退出登录。';
      current = next = confirm = '';
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }
</script>

<PageHeader title="你的账号">
  {#snippet lede()}已登录为 <strong>{session.user?.email}</strong>。{/snippet}
</PageHeader>

<!-- What you may do and your assistants; beside them, what you can change. -->
<div class="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
  <div class="space-y-6">
    <section class="card space-y-3" aria-labelledby="allowed-heading">
      <h2 id="allowed-heading" class="text-lg font-semibold">你可以做什么</h2>
      <p class="text-sm">
        {#if session.roles.length}你的角色：<strong>{session.roles.map((r) => describeAssignment(r, session.roleScopes[r] ?? [])).join('、')}</strong>。{:else}你还没有任何角色。{/if}
        本处的用户管理员可以更改它们。
      </p>
      {#if describeHeld(session.permissions).length}
        <ul class="space-y-1 text-sm">
          {#each describeHeld(session.permissions) as p (p.label)}
            <li>
              <strong>{p.label}</strong>{#if p.where.length}{' '}<span class="text-zinc-600 dark:text-zinc-400">（范围：{p.where.map((w) => (w === 'public' ? '公开内容' : w)).join('、')}）</span>{/if}：
              {p.description}
            </li>
          {/each}
        </ul>
      {/if}
    </section>

    <AssistantsSection />
    <ConversationsSection />
  </div>

  <div class="space-y-6">
    <form class="card space-y-4" onsubmit={rename}>
      <h2 class="text-lg font-semibold">姓名</h2>
      <div>
        <label class="label" for="own-name">你的姓名</label>
        <input id="own-name" class="input" required maxlength="255" autocomplete="name" aria-describedby="own-name-help" bind:value={name} />
        <p id="own-name-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">其他人会这样看到你，例如在资产历史记录中；他们永远看不到你的邮箱。你仍然使用邮箱登录。</p>
      </div>
      <ErrorMessage error={nameError} />
      {#if nameStatus}<p class="text-sm text-green-700 dark:text-green-400" role="status">{nameStatus}</p>{/if}
      <button type="submit" class="btn-secondary">保存姓名</button>
    </form>

    <section class="card space-y-3" aria-labelledby="email-heading">
      <h2 id="email-heading" class="text-lg font-semibold">邮箱</h2>
      <label class="flex items-start gap-2 text-sm">
        <input
          type="checkbox"
          class="mt-0.5"
          checked={session.user?.email_notifications !== false}
          aria-describedby="email-help"
          onchange={(event) => setEmail(event.currentTarget.checked)}
        />
        <span>接收通知渠道发送给我所属角色的邮件</span>
      </label>
      <p id="email-help" class="text-xs text-zinc-600 dark:text-zinc-400">发送至 {session.user?.email}。如果某个渠道明确写明了你的地址，它仍然会送达你。</p>
      <label class="flex items-start gap-2 text-sm">
        <input
          type="checkbox"
          class="mt-0.5"
          checked={session.user?.loan_reminders !== false}
          aria-describedby="reminders-help"
          onchange={(event) => setReminders(event.currentTarget.checked)}
        />
        <span>在借用物品到期前，以及逾期后，提醒我应归还的物品</span>
      </label>
      <p id="reminders-help" class="text-xs text-zinc-600 dark:text-zinc-400">当空间发送借用提醒时。</p>
      <label class="flex items-start gap-2 text-sm">
        <input
          type="checkbox"
          class="mt-0.5"
          checked={session.user?.mention_emails !== false}
          aria-describedby="mentions-help"
          onchange={(event) => setMentions(event.currentTarget.checked)}
        />
        <span>有人评论提及我时，给我发送邮件</span>
      </label>
      <p id="mentions-help" class="text-xs text-zinc-600 dark:text-zinc-400">仅限你可以看到的内容。</p>
      <ErrorMessage error={emailError} />
      {#if emailStatus}<p class="text-sm text-green-700 dark:text-green-400" role="status">{emailStatus}</p>{/if}
    </section>

    {#if session.can('assets.read')}
      <section class="card space-y-2" aria-labelledby="search-heading">
        <h2 id="search-heading" class="text-lg font-semibold">搜索</h2>
        <div>
          <label class="label" for="search-direct">当搜索恰好找到一个结果时</label>
          <select id="search-direct" class="input w-auto" value={directChoice} aria-describedby="search-direct-help" onchange={(event) => setDirect(event.currentTarget.value)}>
            <option value="instance">遵循空间的设置{instanceDirect === null ? '' : instanceDirect ? '：打开它' : '：列出它'}</option>
            <option value="on">立即打开它</option>
            <option value="off">列出它</option>
          </select>
        </div>
        <p id="search-direct-help" class="text-xs text-zinc-600 dark:text-zinc-400">
          如果为该物品设置了扫描页面，就打开其扫描页面；否则打开它自己的页面。该页面可以返回所有搜索结果。
        </p>
        <ErrorMessage error={searchError} />
        {#if searchStatus}<p class="text-sm text-green-700 dark:text-green-400" role="status">{searchStatus}</p>{/if}
      </section>
    {/if}

    {#if session.can('assets.read')}
      <section class="card space-y-2" aria-labelledby="offline-heading">
        <h2 id="offline-heading" class="text-lg font-semibold">离线</h2>
        <p class="text-sm">
          {offline.copy ? '此设备保留了一份你可以查看的内容的副本，以便在没有网络信号时使用。' : '此设备没有保留可在无网络信号时使用的副本。'}
          <a class="inline-flex min-h-11 items-center underline" href="/offline">离线副本</a>
        </p>
      </section>
    {/if}

    {#if passwordsOn}
    <form class="card space-y-4" onsubmit={change}>
      <h2 class="text-lg font-semibold">更改密码</h2>
      <div>
        <label class="label" for="current-password">当前密码</label>
        <input id="current-password" class="input" type="password" required autocomplete="current-password" bind:value={current} />
      </div>
      <div>
        <label class="label" for="new-password">新密码</label>
        <input id="new-password" class="input" type="password" required minlength="8" maxlength="72" autocomplete="new-password" aria-describedby="new-password-help" bind:value={next} />
        <p id="new-password-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">8-72 个字符。</p>
      </div>
      <div>
        <label class="label" for="confirm-password">重复新密码</label>
        <input id="confirm-password" class="input" type="password" required autocomplete="new-password" aria-invalid={mismatch} aria-describedby={mismatch ? 'mismatch' : undefined} bind:value={confirm} />
        {#if mismatch}<p id="mismatch" class="error-text mt-1">两次输入不一致。</p>{/if}
      </div>
      <ErrorMessage {error} />
      {#if status}<p class="text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}
      <button type="submit" class="btn-primary" disabled={busy}>更改密码</button>
    </form>
    {/if}

    <TwoFactorSection />
    <IdentitiesSection />
  </div>
</div>
