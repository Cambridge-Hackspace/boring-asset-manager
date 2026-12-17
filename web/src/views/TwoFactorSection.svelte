<!--
  Two-factor sign-in on the account page (docs/access.md): set up an
  authenticator app with a QR code, confirmed with a code from it, and add
  passkeys, each named. Removing one takes the password and a current
  factor. Recovery codes come with the first, shown once, and new ones take
  a current factor.
-->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { ApiError, request } from '../lib/api';
  import { messageOf } from '../lib/errors';
  import type { Factor } from '../lib/models';
  import {
    createPasskey,
    getPasskey,
    passkeyMessage,
    passkeysSupported,
    type CreationOptions,
    type PasskeyAssertion,
    type RequestOptions,
  } from '../lib/passkeys';
  import ErrorMessage from '../components/ErrorMessage.svelte';

  // ondone, if given, is called once a factor is set up and its recovery
  // codes put away.
  let { ondone }: { ondone?: () => void } = $props();

  let factors = $state<Factor[]>([]);
  let available = $state(true);
  let passkeysHere = $state(false);
  let codesLeft = $state(0);
  let loaded = $state(false);
  let error = $state('');
  let status = $state('');
  let busy = $state(false);

  /** An app being set up: its QR code and secret, until confirmed. */
  let setup = $state<{ qr_svg: string; secret: string } | null>(null);
  let code = $state('');
  let codeInput = $state<HTMLInputElement>();

  /** A passkey being added: its name. */
  let addingPasskey = $state(false);
  let passkeyName = $state('');
  let passkeyNameInput = $state<HTMLInputElement>();

  /** The factor being removed, with the password and a current factor. */
  let removing = $state<string | null>(null);
  let password = $state('');
  /** A code from the app, confirming it is them. */
  let proofCode = $state('');

  /** New recovery codes, shown until they are put away; never again. */
  let shown = $state<string[] | null>(null);
  let shownHeading = $state<HTMLElement>();
  /** Asking for new recovery codes, with a current factor. */
  let renewing = $state(false);

  const hasApp = $derived(factors.some((f) => f.kind === 'totp'));
  const usable = (f: Factor) => f.kind !== 'passkey' || !f.rp_id || f.rp_id === location.hostname;
  const hasPasskey = $derived(passkeysSupported() && factors.some((f) => f.kind === 'passkey' && usable(f)));
  const canAddPasskey = $derived(passkeysHere && passkeysSupported());

  const codesText = $derived(
    shown ? `BAM! 恢复码，用于在无法使用两步验证时登录。\n每个只能使用一次。\n\n${shown.join('\n')}\n` : '',
  );

  onMount(() => {
    void load();
  });

  async function load() {
    try {
      const res = await request<{ factors: Factor[]; available: boolean; passkeys?: boolean; recovery_codes_left: number }>('GET', '/auth/me/factors');
      factors = res.factors ?? [];
      available = res.available;
      passkeysHere = !!res.passkeys;
      codesLeft = res.recovery_codes_left ?? 0;
    } catch (err) {
      error = messageOf(err);
    } finally {
      loaded = true;
    }
  }

  async function show(codes: string[]) {
    shown = codes;
    await tick();
    shownHeading?.focus();
  }

  /** Says what a passkey or the server answered. */
  function explain(err: unknown): string {
    return err instanceof ApiError ? err.message : err instanceof DOMException ? passkeyMessage(err) : messageOf(err);
  }

  /** A current factor: a code from the app, or one of the person's passkeys. */
  async function proof(withPasskey: boolean): Promise<{ code: string } | { passkey: PasskeyAssertion }> {
    if (!withPasskey) return { code: proofCode };
    const { public_key } = await request<{ public_key: RequestOptions }>('POST', '/auth/me/factors/passkey/challenge');
    return { passkey: await getPasskey(public_key) };
  }

  async function start() {
    error = status = '';
    busy = true;
    try {
      setup = await request<{ qr_svg: string; secret: string }>('POST', '/auth/me/factors/totp');
      code = '';
      await tick();
      codeInput?.focus();
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  async function confirmSetup(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    busy = true;
    try {
      const res = await request<{ recovery_codes?: string[] }>('POST', '/auth/me/factors/totp/confirm', { code });
      setup = null;
      status = '两步验证已开启。现在登录会要求输入验证器应用中的验证码。';
      await load();
      if (res.recovery_codes?.length) await show(res.recovery_codes);
      else ondone?.();
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  async function startPasskey() {
    error = status = '';
    addingPasskey = true;
    passkeyName = '';
    await tick();
    passkeyNameInput?.focus();
  }

  async function addPasskey(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    busy = true;
    try {
      const { public_key } = await request<{ public_key: CreationOptions }>('POST', '/auth/me/factors/passkey');
      const made = await createPasskey(public_key);
      const res = await request<{ recovery_codes?: string[] }>('POST', '/auth/me/factors/passkey/confirm', { name: passkeyName, ...made });
      addingPasskey = false;
      status = `已添加通行密钥“${passkeyName.trim()}”。登录时现在可以要求使用这把通行密钥。`;
      await load();
      if (res.recovery_codes?.length) await show(res.recovery_codes);
      else ondone?.();
    } catch (err) {
      error = explain(err);
    } finally {
      busy = false;
    }
  }

  async function renew(withPasskey: boolean) {
    error = status = '';
    busy = true;
    try {
      const res = await request<{ recovery_codes: string[] }>('POST', '/auth/me/factors/recovery', await proof(withPasskey));
      renewing = false;
      proofCode = '';
      await load();
      await show(res.recovery_codes);
    } catch (err) {
      error = explain(err);
    } finally {
      busy = false;
    }
  }

  async function remove(id: string, withPasskey: boolean) {
    error = '';
    if (!password) {
      error = '请输入你的密码。';
      return;
    }
    busy = true;
    try {
      await request('DELETE', `/auth/me/factors/${encodeURIComponent(id)}`, { password, ...(await proof(withPasskey)) });
      removing = null;
      password = proofCode = '';
      await load();
      status = factors.length ? '已移除。' : '两步验证已关闭。登录时仅需输入密码。';
    } catch (err) {
      error = explain(err);
    } finally {
      busy = false;
    }
  }

  /** Prints the codes alone, from a page of their own. */
  function printCodes() {
    const w = window.open('', '_blank');
    if (!w) {
      error = '浏览器阻止了用于打印的窗口。请改为下载恢复码。';
      return;
    }
    const doc = w.document;
    doc.title = 'BAM! 恢复码';
    const pre = doc.createElement('pre');
    pre.style.font = '16px/1.6 monospace';
    pre.textContent = codesText;
    doc.body.append(pre);
    w.print();
  }

  const when = (iso?: string) => (iso ? new Date(iso).toLocaleDateString() : '');
</script>

<!-- A current factor, confirming it is them: a code from the app, or a passkey. -->
{#snippet proofFields(field: string, action: string, danger: boolean, run: (withPasskey: boolean) => void, cancel: () => void)}
  {#if hasApp}
    <div>
      <label class="label" for={field}>验证器应用中的验证码</label>
      <input id={field} class="input font-mono" inputmode="numeric" autocomplete="one-time-code" maxlength="7" required={!hasPasskey} bind:value={proofCode} />
    </div>
  {/if}
  <div class="flex flex-wrap gap-2">
    {#if hasApp}
      <button type="submit" class={danger ? 'btn-danger' : 'btn-primary'} disabled={busy}>{action}</button>
    {/if}
    {#if hasPasskey}
      <button type="button" class={hasApp ? 'btn-secondary' : danger ? 'btn-danger' : 'btn-primary'} disabled={busy} onclick={() => run(true)}>
        使用通行密钥{action}
      </button>
    {/if}
    <button type="button" class="btn-secondary" onclick={cancel}>取消</button>
  </div>
{/snippet}

<section class="card space-y-3" aria-labelledby="two-factor-heading">
  <h2 id="two-factor-heading" class="text-lg font-semibold">两步验证</h2>
  {#if !loaded}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">加载中…</p>
  {:else}
    {#if factors.length}
      <ul class="space-y-2 text-sm" aria-label="两步验证方式">
        {#each factors as f (f.id)}
          <li>
            {#if f.kind === 'passkey'}
              <strong>通行密钥“{f.name}”</strong>，添加于 {when(f.confirmed_at)}{#if f.last_used_at}；上次使用 {when(f.last_used_at)}{/if}。
              {#if !usable(f)}
                <span class="text-amber-700 dark:text-amber-400">它添加于 {f.rp_id}，因此无法在此处使用。</span>
              {/if}
            {:else}
              <strong>验证器应用</strong>，设置于 {when(f.confirmed_at)}{#if f.last_used_at}；上次使用 {when(f.last_used_at)}{/if}。
            {/if}
            {#if removing === f.id}
              <form
                class="mt-2 space-y-2"
                onsubmit={(event) => {
                  event.preventDefault();
                  void remove(f.id, false);
                }}
              >
                <div>
                  <label class="label" for="remove-password">你的密码</label>
                  <input id="remove-password" class="input" type="password" required autocomplete="current-password" bind:value={password} />
                </div>
                {@render proofFields('remove-code', '移除', true, (withPasskey) => void remove(f.id, withPasskey), () => (removing = null))}
              </form>
            {:else}
              <button
                type="button"
                class="btn-secondary mt-1"
                aria-label={f.kind === 'passkey' ? `移除通行密钥 ${f.name}` : '移除验证器应用'}
                onclick={() => {
                  removing = f.id;
                  password = proofCode = '';
                  status = '';
                }}>移除…</button
              >
            {/if}
          </li>
        {/each}
      </ul>
    {/if}

    {#if shown}
      <div class="space-y-2 rounded border border-amber-400 p-3 dark:border-amber-600">
        <h3 class="font-semibold" tabindex="-1" bind:this={shownHeading}>你的恢复码</h3>
        <p class="text-sm">
          如果丢失了两步验证设备，每个恢复码可以在没有第二重验证的情况下登录一次。请把它们保存在安全且与手机和密钥分开的地方。
          它们只会现在显示一次。
        </p>
        <ul class="grid grid-cols-2 gap-x-6 gap-y-1 font-mono text-sm" aria-label="恢复码">
          {#each shown as c (c)}<li>{c}</li>{/each}
        </ul>
        <div class="flex flex-wrap gap-2">
          <a class="btn-secondary" href={'data:text/plain;charset=utf-8,' + encodeURIComponent(codesText)} download="bam-recovery-codes.txt">下载</a>
          <button type="button" class="btn-secondary" onclick={printCodes}>打印</button>
          <button
            type="button"
            class="btn-primary"
            onclick={() => {
              shown = null;
              ondone?.();
            }}>我已保存</button
          >
        </div>
      </div>
    {:else if setup}
      <p class="text-sm">使用验证器应用（例如 Aegis、Google Authenticator 或 1Password）扫描此二维码，然后输入它显示的验证码。</p>
      <img class="mx-auto h-48 w-48 bg-white p-1" src={'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(setup.qr_svg)} alt="扫描到验证器应用中的二维码" />
      <p class="text-sm">或者将此密钥输入应用：<code class="font-mono break-all">{setup.secret}</code></p>
      <form class="space-y-2" onsubmit={confirmSetup}>
        <div>
          <label class="label" for="setup-code">验证器应用中的验证码</label>
          <input id="setup-code" class="input font-mono tracking-widest" inputmode="numeric" autocomplete="one-time-code" maxlength="7" required bind:this={codeInput} bind:value={code} />
        </div>
        <div class="flex flex-wrap gap-2">
          <button type="submit" class="btn-primary" disabled={busy}>开启</button>
          <button type="button" class="btn-secondary" onclick={() => (setup = null)}>取消</button>
        </div>
      </form>
    {:else if addingPasskey}
      <form class="space-y-2" onsubmit={addPasskey}>
        <div>
          <label class="label" for="passkey-name">为这把通行密钥命名</label>
          <input id="passkey-name" class="input" required maxlength="100" placeholder="YubiKey、手机…" bind:this={passkeyNameInput} bind:value={passkeyName} />
          <p class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">随后浏览器会要求你触碰安全密钥，或解锁你的手机或电脑。</p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button type="submit" class="btn-primary" disabled={busy}>添加通行密钥</button>
          <button type="button" class="btn-secondary" onclick={() => (addingPasskey = false)}>取消</button>
        </div>
      </form>
    {:else}
      {#if factors.length}
        <div class="space-y-2 text-sm">
          <p>
            <strong>恢复码：</strong>
            {codesLeft === 1 ? '剩余 1 个' : `剩余 ${codesLeft} 个`}，每个都可以在无法使用第二重验证时登录一次。
          </p>
          {#if codesLeft < 3}
            <p class="text-amber-700 dark:text-amber-400" role="status">
              {codesLeft === 0 ? '已没有恢复码' : '恢复码不多了'}：请生成新的恢复码，以免丢失第二重验证方式后无法登录。
            </p>
          {/if}
          {#if renewing}
            <form
              class="space-y-2"
              onsubmit={(event) => {
                event.preventDefault();
                void renew(false);
              }}
            >
              <p class="text-xs text-zinc-600 dark:text-zinc-400">新恢复码会替换所有旧恢复码。</p>
              {@render proofFields('renew-code', '生成新恢复码', false, (withPasskey) => void renew(withPasskey), () => (renewing = false))}
            </form>
          {:else}
            <button
              type="button"
              class="btn-secondary"
              onclick={() => {
                renewing = true;
                proofCode = '';
                status = '';
              }}>生成新的恢复码…</button
            >
          {/if}
        </div>
      {:else}
        <p class="text-sm">
          登录时除了密码外还要求第二重验证，让仅凭密码不足以登录：可以使用通行密钥，例如安全密钥或手机的屏幕锁，
          也可以使用手机上的验证器应用中的验证码。
        </p>
      {/if}
      {#if canAddPasskey || (available && !hasApp)}
        <div class="flex flex-wrap gap-2">
          {#if canAddPasskey}
            <button type="button" class="btn-secondary" disabled={busy} onclick={startPasskey}>添加通行密钥</button>
          {/if}
          {#if available && !hasApp}
            <button type="button" class="btn-secondary" disabled={busy} onclick={start}>设置验证器应用</button>
          {/if}
        </div>
      {:else if !factors.length}
        <p class="text-sm">此处尚不可用：BAM! 的管理员需要在其配置中添加一个密钥，或设置它的地址。</p>
      {/if}
    {/if}
  {/if}
  <ErrorMessage {error} />
  {#if status}<p class="text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}
</section>
