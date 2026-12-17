<!--
  How people sign in (docs/access.md#signing-in-with-an-identity-provider):
  the identity providers, each a button on the sign-in page, and whether a
  password signs in too.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { AccountEmailSettings, Protocol, Provider } from '../../lib/models';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';
  import ProviderForm from './ProviderForm.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  type Named = { id: string; name: string };
  let providers = $state<Provider[]>([]);
  let protocols = $state<Protocol[]>([]);
  let roles = $state<Named[]>([]);
  let scopes = $state<Named[]>([]);
  let passwords = $state(true);
  let secretKey = $state(true);
  let mails = $state<AccountEmailSettings>({ password_reset: false, factor_recovery_email: false, factor_recovery_email_required: false, can_email_links: false });
  /** The host passkeys are bound to, base_url's, and how many were added at another. */
  let passkeyHost = $state('');
  let passkeysElsewhere = $state(0);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  // The provider being edited, "new" for a new one, or null.
  let editing = $state<string | null>(null);

  const protocolLabel = (name: string) => protocols.find((p) => p.name === name)?.label ?? name;
  const roleName = (id: string) => roles.find((r) => r.id === id)?.name ?? id;

  async function load() {
    try {
      const res = await request<{
        providers: Provider[];
        protocols: Protocol[];
        roles: Named[];
        scopes: Named[];
        local_passwords: boolean;
        secret_key: boolean;
        account_emails: AccountEmailSettings;
        passkey_host?: string;
        passkeys_elsewhere?: number;
      }>(
        'GET',
        '/auth/providers',
      );
      providers = res.providers ?? [];
      protocols = res.protocols ?? [];
      roles = res.roles ?? [];
      scopes = res.scopes ?? [];
      passwords = res.local_passwords;
      secretKey = res.secret_key;
      if (res.account_emails) mails = res.account_emails;
      passkeyHost = res.passkey_host ?? '';
      passkeysElsewhere = res.passkeys_elsewhere ?? 0;
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function saved() {
    editing = null;
    notice = '已保存提供商。';
    await load();
  }

  async function setPasswords(on: boolean) {
    error = notice = '';
    try {
      await request('PUT', '/auth/settings', { local_passwords: on });
      passwords = on;
      notice = on ? '已开启使用密码登录。' : '已关闭使用密码登录。';
    } catch (err) {
      error = messageOf(err);
    }
  }

  // A setting of account emails, saved alone (docs/access.md#account-emails).
  async function setMail(key: 'password_reset' | 'factor_recovery_email' | 'factor_recovery_email_required', on: boolean, said: string) {
    error = notice = '';
    try {
      const res = await request<{ account_emails: AccountEmailSettings }>('PUT', '/auth/settings', { [key]: on });
      mails = res.account_emails;
      notice = said;
    } catch (err) {
      error = messageOf(err);
      await load();
    }
  }

  async function remove(p: Provider) {
    error = notice = '';
    try {
      await request('DELETE', `/auth/providers/${encodeURIComponent(p.id)}`);
      notice = `已移除 ${p.name}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  // Swaps a provider's place among the buttons with its neighbor's.
  async function move(i: number, by: number) {
    const a = providers[i]!;
    const b = providers[i + by]!;
    error = notice = '';
    const body = (p: Provider, position: number) => ({ ...p, position, secrets: {} });
    try {
      await request('PUT', `/auth/providers/${encodeURIComponent(a.id)}`, body(a, i + by));
      await request('PUT', `/auth/providers/${encodeURIComponent(b.id)}`, body(b, i));
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<PageHeader title="登录" lede="人们如何登录：使用密码，或通过你的空间已经运行的各身份提供商，每个提供商都是登录页面上的一个按钮。">
  {#snippet actions()}
    {#if editing === null && protocols.length}
      <button type="button" class="btn-primary" onclick={() => (editing = 'new')}>新建提供商</button>
    {/if}
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if notice}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{notice}</p>{/if}

{#if !loading}
  <section class="card mb-6 max-w-2xl space-y-2" aria-labelledby="passwords-heading">
    <h2 id="passwords-heading" class="font-semibold">密码</h2>
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" checked={passwords} onchange={(e) => setPasswords(e.currentTarget.checked)} /> 人们可以使用密码登录
    </label>
    <p class="text-xs text-zinc-600 dark:text-zinc-400">
      关闭后，登录页面只显示提供商的按钮，且无法设置密码。管理用户的用户仍可在 <a class="underline" href="/signin/local">/signin/local</a> 使用密码登录（如果某个提供商发生故障）；每次登录都会记录。在命令行中，<code>bam admin password</code> 始终有效。
    </p>
  </section>

  <section class="card mb-6 max-w-2xl space-y-2" aria-labelledby="account-emails-heading">
    <h2 id="account-emails-heading" class="font-semibold">账户电子邮件</h2>
    {#if !mails.can_email_links}
      <p class="text-sm">
        在配置好电子邮件并设置服务器的 <code>base_url</code> 后，才能通过电子邮件发送链接（参见文档中的“通知”和“电子邮件”部分）。在此之前无法发送邀请，以下选项也将保持关闭。
      </p>
    {/if}
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" checked={mails.password_reset} disabled={!mails.can_email_links}
        onchange={(e) => setMail('password_reset', e.currentTarget.checked, e.currentTarget.checked ? '已提供忘记密码。' : '未提供忘记密码。')} />
      在登录页面提供<em>忘记密码</em>
    </label>
    <p class="text-xs text-zinc-600 dark:text-zinc-400">
      将发送一封用于设置新密码的电子邮件链接，30 分钟内仅可使用一次；使用后他们将在所有位置退出登录。密码功能关闭时绝不会提供。
    </p>
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" checked={mails.factor_recovery_email} disabled={!mails.can_email_links}
        onchange={(e) => setMail('factor_recovery_email', e.currentTarget.checked, e.currentTarget.checked ? '丢失的第二因素可通过电子邮件移除。' : '丢失的第二因素无法通过电子邮件移除。')} />
      允许丢失第二因素的人通过电子邮件移除它
    </label>
    <p class="text-xs text-amber-900 dark:text-amber-200">
      输入密码后，会发送一封包含移除第二因素链接的电子邮件。这使他们的电子邮件成为绕开双因素登录的一种方式：任何能读取该邮件且知道密码的人都可以登录。
    </p>
    {#if mails.factor_recovery_email}
      <label class="flex items-center gap-2 pl-6 text-sm">
        <input type="checkbox" checked={mails.factor_recovery_email_required}
          onchange={(e) => setMail('factor_recovery_email_required', e.currentTarget.checked, '已保存。')} />
        同样适用于角色要求双因素登录的人
      </label>
    {/if}
  </section>

  <section class="card mb-6 max-w-3xl space-y-2 text-sm" aria-labelledby="passkeys-heading">
    <h2 id="passkeys-heading" class="text-lg font-semibold">通行密钥</h2>
    {#if passkeyHost}
      <p>
        通行密钥绑定到 <strong>{passkeyHost}</strong>，即 <code>[server] base_url</code> 的主机。更改该主机将使之前添加的所有通行密钥失效：使用通行密钥的人需使用恢复码或验证器应用登录，然后重新添加。
      </p>
    {:else}
      <p>通行密钥需要 <code>[server] base_url</code>，其中包含人们使用的地址。请让运行 BAM! 的人进行设置。</p>
    {/if}
    {#if passkeysElsewhere}
      <p class="text-amber-900 dark:text-amber-200" role="status">
        {passkeysElsewhere === 1 ? '1 个通行密钥' : `${passkeysElsewhere} 个通行密钥`}是在另一主机上添加的，无法在这里使用。
      </p>
    {/if}
  </section>

  {#if editing === 'new'}
    <div class="mb-6">
      <ProviderForm {protocols} {roles} {scopes} position={providers.length} onsaved={saved} oncancel={() => (editing = null)} />
    </div>
  {/if}
  {#if !secretKey}
    <p class="mb-4 text-sm text-amber-900 dark:text-amber-200">
      配置中没有密钥，因此无法保存提供商的机密信息。请让运行 BAM! 的人添加一个。
    </p>
  {/if}
  {#if !protocols.length}
    <p class="mb-4 text-sm text-zinc-600 dark:text-zinc-400">此 BAM! 尚无登录协议。</p>
  {/if}

  {#if providers.length === 0}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">尚无身份提供商。</p>
  {:else}
    <ul class="space-y-3">
      {#each providers as p, i (p.id)}
        <li class="card">
          {#if editing === p.id}
            <ProviderForm {protocols} {roles} {scopes} provider={p} onsaved={saved} oncancel={() => (editing = null)} />
          {:else}
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div>
                <h2 class="font-semibold">{p.name}</h2>
                <p class="text-sm text-zinc-600 dark:text-zinc-400">
                  {protocolLabel(p.protocol)}，{p.enabled ? '已启用' : '已停用'}。
                  {p.provision ? '会创建账户' + (p.default_role_ids.length ? `，并赋予 ${p.default_role_ids.map(roleName).join('、')}` : '') + '。' : '不创建账户。'}
                  {p.rules.length === 1 ? '1 条规则。' : `${p.rules.length} 条规则。`}
                </p>
                {#if p.from_config}<p class="text-sm">在配置文件中设置：请在那里更改。</p>{/if}
                {#if p.secrets_unreadable}
                  <p class="text-sm text-amber-900 dark:text-amber-200">其机密由另一密钥加密：请重新设置。</p>
                {/if}
              </div>
              {#if !p.from_config}
                <div class="flex flex-wrap gap-2">
                  <button type="button" class="btn-secondary" aria-label="上移 {p.name}" disabled={i === 0} onclick={() => move(i, -1)}>上移</button>
                  <button type="button" class="btn-secondary" aria-label="下移 {p.name}" disabled={i === providers.length - 1} onclick={() => move(i, 1)}>下移</button>
                  <button type="button" class="btn-secondary" aria-label="编辑 {p.name}" onclick={() => (editing = p.id)}>编辑</button>
                  <ConfirmButton
                    label="删除"
                    question="删除 {p.name}？所有人在该提供商的身份也会一并删除：没有密码且无其他登录方式的人将无法再登录。"
                    onconfirm={() => remove(p)}
                  />
                </div>
              {/if}
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
{/if}
