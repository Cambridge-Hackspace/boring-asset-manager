<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import { ApiError, request } from '../lib/api';
  import type { PublicProviders } from '../lib/models';
  import { getPasskey, passkeyMessage, passkeysSupported, type RequestOptions } from '../lib/passkeys';
  import { navigate, router } from '../lib/router.svelte';
  import { afterSignIn, session } from '../lib/session.svelte';

  /** The break-glass page, /signin/local, for signing in with a password while passwords are off. */
  let { local = false }: { local?: boolean } = $props();

  let email = $state('');
  let password = $state('');
  // A sign-in through a provider that failed comes back here, saying why.
  let error = $state(router.query.get('error') ?? '');
  let busy = $state(false);
  /** After a password, or a provider, accepted for someone with a second factor: its code. */
  let secondStep = $state(router.query.get('factor') === 'required');
  let code = $state('');
  let codeInput = $state<HTMLInputElement>();
  /** A recovery code in place of the app's (docs/access.md#recovery-codes). */
  let recovery = $state(false);
  /** The kinds of second factor that can finish the sign-in: "totp", "passkey". */
  let kinds = $state<string[]>(['totp']);
  const canApp = $derived(kinds.includes('totp'));
  const canPasskey = $derived(kinds.includes('passkey') && passkeysSupported());
  /** The identity providers' buttons, and whether passwords are on (docs/access.md). */
  let providers = $state<PublicProviders>({ providers: [], local_passwords: true });

  const next = $derived(router.query.get('next') ?? '');
  const startHref = (key: string) =>
    `/api/v1/auth/providers/${encodeURIComponent(key)}/start` + (next ? `?next=${encodeURIComponent(afterSignIn(next))}` : '');

  onMount(() => {
    request<PublicProviders>('GET', '/auth/providers/public').then(
      (p) => (providers = p),
      () => {},
    );
    if (secondStep) void loadKinds();
  });

  /** After a provider, the kinds are asked for: the password's answer had them. */
  async function loadKinds() {
    try {
      showKinds((await request<{ factors: string[] }>('GET', '/auth/login/factor')).factors ?? []);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) startOver(err.message);
    }
    await tick();
    codeInput?.focus();
  }

  /** With neither an app nor a passkey here, a recovery code is what is left. */
  function showKinds(k: string[]) {
    kinds = k;
    recovery = !k.includes('totp') && !(k.includes('passkey') && passkeysSupported());
  }

  // Once signed in (or already, say after the back button), carry on. Only
  // the user is tracked: navigating changes the query, and that must not
  // send the user on a second time.
  $effect(() => {
    if (!session.user) return;
    untrack(() => {
      if (router.path === '/sign-in' || router.path === '/signin/local') navigate(afterSignIn(router.query.get('next')), true);
    });
  });

  function explain(err: unknown): string {
    return err instanceof ApiError ? err.message : '无法连接 BAM!，请检查网络后重试。';
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    busy = true;
    try {
      const factors = await session.signIn(email, password, local);
      if (factors) {
        showKinds(factors);
        secondStep = true;
        password = '';
        await tick();
        codeInput?.focus();
      }
    } catch (err) {
      error = explain(err);
    } finally {
      busy = false;
    }
  }

  async function submitCode(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    busy = true;
    try {
      await session.finishSignIn(code);
    } catch (err) {
      error = explain(err);
      code = '';
      // An expired second step starts again from the password.
      if (err instanceof ApiError && err.status === 401 && err.message.includes('expired')) startOver(error);
    } finally {
      busy = false;
    }
  }

  /** A link to remove a lost second factor, emailed after the password. */
  let recoveryStatus = $state('');
  async function emailRecovery() {
    error = recoveryStatus = '';
    busy = true;
    try {
      recoveryStatus = (await request<{ message: string }>('POST', '/auth/login/factor/recover')).message;
    } catch (err) {
      error = explain(err);
    } finally {
      busy = false;
    }
  }

  async function usePasskey() {
    error = '';
    busy = true;
    try {
      const { public_key } = await request<{ public_key: RequestOptions }>('POST', '/auth/login/factor/passkey');
      await session.finishSignIn(await getPasskey(public_key));
    } catch (err) {
      error = err instanceof DOMException ? passkeyMessage(err) : explain(err);
      if (err instanceof ApiError && err.status === 401 && err.message.includes('expired')) startOver(error);
    } finally {
      busy = false;
    }
  }

  function startOver(message = '') {
    secondStep = false;
    recovery = false;
    code = '';
    error = message;
  }

  async function useRecovery(on: boolean) {
    recovery = on || (!canApp && !canPasskey);
    code = '';
    error = '';
    await tick();
    codeInput?.focus();
  }
</script>

<main class="mx-auto mt-16 max-w-sm px-4">
  <h1 class="mb-6 text-center text-3xl font-black tracking-tight">BAM!</h1>
  {#if secondStep}
    <form class="card space-y-4" onsubmit={submitCode} aria-describedby={error ? 'sign-in-error' : 'code-help'}>
      <h2 class="text-lg font-semibold">{canPasskey && !canApp && !recovery ? '使用通行密钥' : '输入验证码'}</h2>
      {#if canPasskey && !recovery}
        <button type="button" class={canApp ? 'btn-secondary w-full' : 'btn-primary w-full'} disabled={busy} onclick={usePasskey}>使用通行密钥</button>
        {#if canApp}<p class="text-center text-xs text-zinc-600 dark:text-zinc-400">或输入验证器应用中的验证码</p>{/if}
      {/if}
      {#if recovery || canApp}
      <div>
        {#if recovery}
          <label class="label" for="code">恢复码</label>
          <input
            id="code"
            class="input font-mono tracking-widest"
            autocomplete="off"
            autocapitalize="off"
            spellcheck="false"
            maxlength="16"
            required
            aria-describedby="code-help"
            bind:this={codeInput}
            bind:value={code}
          />
          <p id="code-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">你在设置两步验证时保存的恢复码之一，例如 4f8kq-29xmd。每个只能使用一次。</p>
        {:else}
          <label class="label" for="code">验证器应用中的验证码</label>
          <input
            id="code"
            class="input font-mono tracking-widest"
            inputmode="numeric"
            autocomplete="one-time-code"
            pattern="[0-9 ]*"
            maxlength="7"
            required
            aria-describedby="code-help"
            bind:this={codeInput}
            bind:value={code}
          />
          <p id="code-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">你的应用为 {email || '你的账号'} 当前显示的 6 位数字。</p>
        {/if}
      </div>
      {/if}
      {#if error}
        <p id="sign-in-error" class="error-text" role="alert">{error}</p>
      {/if}
      {#if recovery || canApp}
        <button type="submit" class="btn-primary w-full" disabled={busy}>{busy ? '验证中…' : '登录'}</button>
      {/if}
      <button type="button" class="btn-secondary w-full" onclick={() => startOver()}>返回</button>
      {#if recovery && (canApp || canPasskey)}
        <button type="button" class="w-full text-sm underline" onclick={() => useRecovery(false)}>{canApp ? '使用验证器应用中的验证码' : '使用通行密钥'}</button>
      {:else if !recovery}
        <button type="button" class="w-full text-sm underline" onclick={() => useRecovery(true)}>使用恢复码</button>
      {/if}
      {#if providers.factor_recovery_email}
        <div class="space-y-1 text-center text-xs">
          <p class="text-zinc-600 dark:text-zinc-400">丢失了两步验证设备和恢复码？</p>
          <button type="button" class="underline" disabled={busy} onclick={emailRecovery}>通过邮件发送移除两步验证的链接</button>
          {#if recoveryStatus}<p role="status">{recoveryStatus}</p>{/if}
        </div>
      {:else}
        <p class="text-center text-xs text-zinc-600 dark:text-zinc-400">丢失了两步验证设备和恢复码？请联系管理员移除。</p>
      {/if}
    </form>
  {:else}
    {#if !local && providers.providers.length}
      <div class="card mb-4 space-y-2" aria-label="使用以下方式登录">
        {#each providers.providers as p (p.key)}
          <a class="btn-secondary flex w-full items-center justify-center gap-2" href={startHref(p.key)}>
            {#if p.icon}<img src={p.icon} alt="" class="h-5 w-5" />{/if}{p.label}
          </a>
        {/each}
        {#if !providers.local_passwords && error}
          <p id="sign-in-error" class="error-text" role="alert">{error}</p>
        {/if}
      </div>
    {/if}
    {#if local || providers.local_passwords}
    <form class="card space-y-4" onsubmit={submit} aria-describedby={error ? 'sign-in-error' : undefined}>
      <h2 class="text-lg font-semibold">{local ? '使用密码登录' : '登录'}</h2>
      {#if local && !providers.local_passwords}
        <p class="text-sm">此处已关闭密码登录。此页面供管理员在登录按钮不可用时使用，每次使用都会被记录。</p>
      {/if}
      <div>
        <label class="label" for="email">邮箱</label>
        <input id="email" class="input" type="email" autocomplete="username" required bind:value={email} />
      </div>
      <div>
        <label class="label" for="password">密码</label>
        <input id="password" class="input" type="password" autocomplete="current-password" required bind:value={password} />
      </div>
      {#if error}
        <p id="sign-in-error" class="error-text" role="alert">{error}</p>
      {/if}
      <button type="submit" class="btn-primary w-full" disabled={busy}>{busy ? '登录中…' : '登录'}</button>
      {#if providers.password_reset && !local}
        <p class="text-center text-sm"><a class="underline" href="/reset-password">忘记密码</a></p>
      {:else}
        <p class="text-center text-xs text-zinc-600 dark:text-zinc-400">忘记密码？请联系管理员重置。</p>
      {/if}
    </form>
    {/if}
  {/if}
  <p class="mt-4 text-center text-sm"><a class="inline-flex min-h-11 min-w-11 items-center justify-center underline" href="/help">帮助</a></p>
</main>
