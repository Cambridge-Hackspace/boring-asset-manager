<!--
  An identity provider's form (docs/access.md#signing-in-with-an-identity-provider):
  its protocol's settings and secrets, its button, who gets an account, and
  the rules that give roles from what it says.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { DEFAULT_MFA_AMR, type Protocol, type Provider, type ProviderRule } from '../../lib/models';
  import DerivedKey from '../../components/DerivedKey.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  type Named = { id: string; name: string };
  let {
    protocols,
    roles,
    scopes,
    provider = null,
    position = 0,
    onsaved,
    oncancel,
  }: {
    protocols: Protocol[];
    roles: Named[];
    scopes: Named[];
    /** The provider to edit; null adds one. */
    provider?: Provider | null;
    /** Where a new one goes among the buttons. */
    position?: number;
    onsaved: () => void;
    oncancel: () => void;
  } = $props();

  // The form starts from the provider it was opened for and keeps its own state.
  const start = untrack(() => provider);
  const prefix = start ? `idp-${start.id}` : 'idp-new';
  let name = $state(start?.name ?? '');
  let key = $state(start?.key ?? '');
  let protocol = $state(start?.protocol ?? untrack(() => protocols[0]?.name ?? ''));
  let settings = $state<Record<string, string>>({ ...(start?.settings ?? {}) });
  let secrets = $state<Record<string, string>>({});
  let buttonLabel = $state(start?.button_label ?? '');
  let icon = $state(start?.icon ?? '');
  let enabled = $state(start?.enabled ?? true);
  let provision = $state(start?.provision ?? false);
  let defaultRoles = $state<string[]>([...(start?.default_role_ids ?? [])]);
  let domains = $state((start?.allowed_domains ?? []).join(', '));
  let groups = $state((start?.allowed_groups ?? []).join(', '));
  let linkByEmail = $state(start?.link_by_email ?? false);
  let trustEmail = $state(start?.trust_email ?? false);
  let mfaAMR = $state((start?.mfa_amr ?? DEFAULT_MFA_AMR).join(', '));
  let mfaACR = $state((start?.mfa_acr ?? []).join(', '));
  let mfaFallback = $state(start?.mfa_fallback ?? false);
  let mfaAlwaysLocal = $state(start?.mfa_always_local ?? false);
  let rules = $state<ProviderRule[]>((start?.rules ?? []).map((r) => ({ ...r, scope_ids: [...r.scope_ids] })));
  let renewKeys = $state(false);
  let busy = $state(false);
  let error = $state('');

  const info = $derived(protocols.find((p) => p.name === protocol));
  // Secrets already stored for this protocol can be left blank to keep them.
  const keeps = (field: string) => !!start && start.protocol === protocol && !!start.secrets_set[field];
  const list = (s: string) => s.split(',').map((v) => v.trim()).filter(Boolean);

  function addRule() {
    rules = [...rules, { claim: 'groups', value: '', role_id: roles[0]?.id ?? '', scope_ids: [] }];
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    busy = true;
    const sentSecrets: Record<string, string> = {};
    for (const f of info?.fields ?? []) {
      if (f.secret && secrets[f.name]?.trim()) sentSecrets[f.name] = secrets[f.name]!.trim();
    }
    const body = {
      key, name, protocol, settings, secrets: sentSecrets, button_label: buttonLabel, icon, enabled,
      position: start?.position ?? position, provision, default_role_ids: defaultRoles,
      allowed_domains: list(domains), allowed_groups: list(groups), link_by_email: linkByEmail, trust_email: trustEmail,
      mfa_amr: list(mfaAMR), mfa_acr: list(mfaACR), mfa_fallback: mfaFallback, mfa_always_local: mfaAlwaysLocal,
      rules: rules.map((r) => ({ claim: r.claim, value: r.value, role_id: r.role_id, scope_ids: r.scope_ids })),
      renew_keys: renewKeys,
    };
    try {
      if (start) await request('PUT', `/auth/providers/${encodeURIComponent(start.id)}`, body);
      else await request('POST', '/auth/providers', body);
      onsaved();
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }
</script>

<form class="card max-w-2xl space-y-4" onsubmit={save} aria-label={start ? `编辑 ${start.name}` : '新建身份提供商'}>
  <ErrorMessage {error} />
  <div class="grid gap-4 sm:grid-cols-2">
    <div>
      <label class="label" for="{prefix}-name">名称</label>
      <input id="{prefix}-name" class="input" required maxlength="255" bind:value={name} />
      {#key start?.id}
        <DerivedKey
          id="{prefix}-key"
          bind:value={key}
          from={name}
          follows={!start}
          what="其地址中的键"
          lead="其地址使用"
          warning={start ? '该提供商使用包含此键的地址进行配置：请同时在那里更改。' : ''}
          pattern="[a-z][a-z0-9_\-]*"
        />
      {/key}
    </div>
    <div>
      <label class="label" for="{prefix}-protocol">协议</label>
      <select id="{prefix}-protocol" class="input" bind:value={protocol}>
        {#each protocols as p (p.name)}<option value={p.name}>{p.label}</option>{/each}
      </select>
    </div>
  </div>

  {#if start}
    <p class="text-sm">
      请向该提供商提供以下地址，供其将用户回调至：
      <code class="font-mono break-all">{start.callback_url}</code>
    </p>
    {#if start.sp_metadata_url && start.protocol === protocol}
      <p class="text-sm">
        或者向它提供 BAM! 的元数据，其中包含该地址和 BAM! 的证书：
        <code class="font-mono break-all">{start.sp_metadata_url}</code>
      </p>
    {/if}
  {/if}

  {#each info?.fields ?? [] as f (f.name)}
    <div>
      <label class="label" for="{prefix}-f-{f.name}">{f.label}{f.required ? '' : '（可选）'}</label>
      {#if f.secret}
        <input
          id="{prefix}-f-{f.name}"
          class="input"
          type="password"
          autocomplete="off"
          required={f.required && !keeps(f.name)}
          placeholder={keeps(f.name) ? '已设置；留空以保留' : ''}
          aria-describedby="{prefix}-f-{f.name}-help"
          bind:value={secrets[f.name]}
        />
      {:else if f.multiline}
        <textarea id="{prefix}-f-{f.name}" class="input font-mono text-xs" rows="4" spellcheck="false" required={f.required} aria-describedby="{prefix}-f-{f.name}-help" bind:value={settings[f.name]}></textarea>
      {:else}
        <input id="{prefix}-f-{f.name}" class="input" autocomplete="off" required={f.required} aria-describedby="{prefix}-f-{f.name}-help" bind:value={settings[f.name]} />
      {/if}
      <p id="{prefix}-f-{f.name}-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        {f.help ?? ''}{f.secret ? ' 保存后不会再次显示。' : ''}
      </p>
    </div>
  {/each}

  {#if info?.renewable && start && start.protocol === protocol}
    <label class="flex items-start gap-2 text-sm">
      <input type="checkbox" class="mt-1" bind:checked={renewKeys} />
      <span>为此提供商生成新的密钥和证书。之后其身份提供商必须重新读取 BAM! 的元数据。</span>
    </label>
  {/if}

  <div class="grid gap-4 sm:grid-cols-2">
    <div>
      <label class="label" for="{prefix}-label">按钮标签（可选）</label>
      <input id="{prefix}-label" class="input" maxlength="255" placeholder={name ? `使用 ${name} 登录` : ''} bind:value={buttonLabel} />
    </div>
    <div>
      <label class="label" for="{prefix}-icon">按钮图标（可选）</label>
      <input id="{prefix}-icon" class="input" maxlength="255" placeholder="https://… 或 /…" bind:value={icon} />
    </div>
  </div>

  <fieldset class="space-y-2">
    <legend class="label">账户</legend>
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={provision} /> 为它所担保且 BAM! 从未见过的人创建账户
    </label>
    {#if provision}
      <div class="grid gap-4 pl-6 sm:grid-cols-2">
        <div>
          <label class="label" for="{prefix}-domains">仅适用于此域名的电子邮件（可选）</label>
          <input id="{prefix}-domains" class="input" placeholder="hackspace.org, example.org" bind:value={domains} />
        </div>
        <div>
          <label class="label" for="{prefix}-groups">仅适用于以下成员（可选）</label>
          <input id="{prefix}-groups" class="input" placeholder="members" bind:value={groups} />
        </div>
      </div>
      <fieldset class="space-y-1 pl-6">
        <legend class="text-sm">新账户初始拥有的角色</legend>
        {#each roles as r (r.id)}
          <label class="flex items-center gap-2 text-sm"><input type="checkbox" value={r.id} bind:group={defaultRoles} /> {r.name}</label>
        {/each}
        <p class="text-xs text-zinc-600 dark:text-zinc-400">若不选择任何角色，该账户在有人授予角色之前无法看到任何内容。</p>
      </fieldset>
    {/if}
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={linkByEmail} /> 关联到具有相同已验证电子邮件的账户
    </label>
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={trustEmail} aria-describedby="{prefix}-trust-help" /> 将其电子邮件视为已验证
    </label>
    <p id="{prefix}-trust-help" class="text-xs text-zinc-600 dark:text-zinc-400">
      仅适用于自行检查电子邮件但未声明这一点的提供商。否则，只有当提供商声明电子邮件已验证时才视为已验证。
    </p>
  </fieldset>

  <fieldset class="space-y-2">
    <legend class="label">双因素登录</legend>
    <p class="text-xs text-zinc-600 dark:text-zinc-400">
      适用于角色要求双因素登录的人。当提供商声明使用了以下任一种方式时，通过该提供商的登录才算作双因素登录。
    </p>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="{prefix}-amr">他们的登录方式（amr）</label>
        <input id="{prefix}-amr" class="input" placeholder="mfa, otp, hwk" bind:value={mfaAMR} />
      </div>
      <div>
        <label class="label" for="{prefix}-acr">或他们的登录级别（acr，可选）</label>
        <input id="{prefix}-acr" class="input" bind:value={mfaACR} />
      </div>
    </div>
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={mfaFallback} disabled={mfaAlwaysLocal} /> 当它未声明时，要求使用 BAM! 自己的第二因素
    </label>
    <p class="text-xs text-zinc-600 dark:text-zinc-400">
      否则，角色要求双因素登录的人会被拒绝，并被要求让提供商强制要求双因素登录。
    </p>
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={mfaAlwaysLocal} /> 无论它如何声明，始终要求使用 BAM! 自己的第二因素
    </label>
  </fieldset>

  <fieldset class="space-y-2">
    <legend class="label">根据其声明授予的角色</legend>
    <p class="text-xs text-zinc-600 dark:text-zinc-400">
      每次登录时都会检查：一旦声明不再存在，由规则授予的角色就会被收回。手动授予的角色不受影响。
    </p>
    {#each rules as r, i (i)}
      <div class="grid items-end gap-2 sm:grid-cols-[1fr_1fr_1fr_auto]" role="group" aria-label="规则 {i + 1}">
        <div>
          <label class="label" for="{prefix}-r{i}-claim">声明</label>
          <input id="{prefix}-r{i}-claim" class="input" required placeholder="groups" bind:value={r.claim} />
        </div>
        <div>
          <label class="label" for="{prefix}-r{i}-value">包含值</label>
          <input id="{prefix}-r{i}-value" class="input" required placeholder="makerspace-admins" bind:value={r.value} />
        </div>
        <div>
          <label class="label" for="{prefix}-r{i}-role">授予角色</label>
          <select id="{prefix}-r{i}-role" class="input" bind:value={r.role_id}>
            {#each roles as role (role.id)}<option value={role.id}>{role.name}</option>{/each}
          </select>
        </div>
        <button type="button" class="btn-secondary" aria-label="移除规则 {i + 1}" onclick={() => (rules = rules.filter((_, j) => j !== i))}>移除</button>
        {#if scopes.length}
          <fieldset class="sm:col-span-4">
            <legend class="text-xs">限定范围（不选则为所有范围）</legend>
            <div class="flex flex-wrap gap-x-4">
              {#each scopes as sc (sc.id)}
                <label class="flex items-center gap-1 text-sm"><input type="checkbox" value={sc.id} bind:group={r.scope_ids} /> {sc.name}</label>
              {/each}
            </div>
          </fieldset>
        {/if}
      </div>
    {/each}
    <button type="button" class="btn-secondary" onclick={addRule} disabled={!roles.length}>添加规则</button>
  </fieldset>

  <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={enabled} /> 已启用：其按钮会显示在登录页面</label>

  <div class="flex flex-wrap gap-2">
    <button type="submit" class="btn-primary" disabled={busy}>{start ? '保存提供商' : '添加提供商'}</button>
    <button type="button" class="btn-secondary" onclick={oncancel}>取消</button>
  </div>
</form>
