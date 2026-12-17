<!--
  The pages links emailed about someone's own account lead to
  (docs/access.md#account-emails): accepting an invitation, setting a new
  password, and removing a lost second factor. They open signed out.
-->
<script module lang="ts">
  /** The paths this page answers. */
  export const accountLinkPaths = ['/invite', '/reset-password', '/recover-factor'];
</script>

<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../lib/api';
  import { messageOf } from '../lib/errors';
  import { navigate, router } from '../lib/router.svelte';
  import { session } from '../lib/session.svelte';

  const path = router.path;
  const token = router.query.get('token') ?? '';

  let loaded = $state(false);
  let error = $state('');
  let done = $state('');
  let busy = $state(false);
  let who = $state<{ email: string; name?: string; local_passwords?: boolean; providers?: { key: string; label: string; icon?: string }[] } | null>(null);
  let email = $state('');
  let password = $state('');

  const heading = $derived(
    path === '/invite' ? '接受邀请' : path === '/reset-password' ? '设置新密码' : '移除两步验证',
  );

  onMount(async () => {
    // Asking for a reset needs no link.
    if (path === '/reset-password' && !token) {
      loaded = true;
      return;
    }
    const route = path === '/invite' ? '/auth/invite' : path === '/reset-password' ? '/auth/password-reset' : '/auth/factor-recovery';
    try {
      who = await request('GET', `${route}?token=${encodeURIComponent(token)}`);
    } catch (err) {
      error = messageOf(err);
    } finally {
      loaded = true;
    }
  });

  async function run(action: () => Promise<void>) {
    error = '';
    busy = true;
    try {
      await action();
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  function askForReset(event: SubmitEvent) {
    event.preventDefault();
    void run(async () => {
      done = (await request<{ message: string }>('POST', '/auth/password-reset', { email })).message;
    });
  }

  function setPassword(event: SubmitEvent) {
    event.preventDefault();
    void run(async () => {
      if (path === '/invite') {
        await request('POST', '/auth/invite', { token, password });
        await session.load();
        navigate('/', true);
        return;
      }
      done = (await request<{ message: string }>('POST', '/auth/password-reset/confirm', { token, password })).message;
    });
  }

  function removeFactor() {
    void run(async () => {
      done = (await request<{ message: string }>('POST', '/auth/factor-recovery', { token })).message;
    });
  }
</script>

<main id="main" class="mx-auto mt-16 max-w-sm space-y-4 px-4">
  <h1 class="text-center text-3xl font-black tracking-tight">BAM!</h1>
  <section class="card space-y-4" aria-labelledby="link-heading">
    <h2 id="link-heading" class="text-lg font-semibold">{heading}</h2>
    {#if error}<p class="error-text" role="alert">{error}</p>{/if}
    {#if done}
      <p role="status" class="text-sm">{done}</p>
      <a class="btn-primary block w-full text-center" href="/sign-in">登录</a>
    {:else if !loaded}
      <p class="text-sm text-zinc-600 dark:text-zinc-400">加载中…</p>
    {:else if path === '/reset-password' && !token}
      <form class="space-y-4" onsubmit={askForReset}>
        <p class="text-sm">请输入你账号的邮箱，我们会向该邮箱发送一个用于设置新密码的链接。</p>
        <div>
          <label class="label" for="reset-email">邮箱</label>
          <input id="reset-email" class="input" type="email" autocomplete="username" required bind:value={email} />
        </div>
        <button type="submit" class="btn-primary w-full" disabled={busy}>把链接发到我的邮箱</button>
      </form>
    {:else if who && path === '/recover-factor'}
      <p class="text-sm">
        此操作会移除 <strong>{who.email}</strong> 的两步验证，在设置新的两步验证方式之前，仅凭密码即可登录，
        并会让你的所有会话退出登录。
      </p>
      <p class="rounded border border-amber-400 p-2 text-sm dark:border-amber-600">
        任何能读取你的邮件并知道你的密码的人都可以执行此操作，因此邮件是绕过两步验证登录的一种方式。
        登录后请立即设置新的两步验证方式。
      </p>
      <button type="button" class="btn-danger w-full" disabled={busy} onclick={removeFactor}>移除我的两步验证</button>
    {:else if who}
      {#if path === '/invite'}
        <p class="text-sm">欢迎{who.name ? `，${who.name}` : ''}。你的账号是 <strong>{who.email}</strong>。</p>
        {#if who.providers?.length}
          <div class="space-y-2" aria-label="使用以下方式登录">
            {#each who.providers as p (p.key)}
              <a class="btn-secondary flex w-full items-center justify-center gap-2" href="/api/v1/auth/providers/{encodeURIComponent(p.key)}/start?invite={encodeURIComponent(token)}">
                {#if p.icon}<img src={p.icon} alt="" class="h-5 w-5" />{/if}{p.label}
              </a>
            {/each}
          </div>
        {/if}
      {/if}
      {#if path !== '/invite' || who.local_passwords}
        <form class="space-y-4" onsubmit={setPassword}>
          {#if path === '/invite' && who.providers?.length}<p class="text-sm">或者设置密码：</p>{/if}
          <div>
            <label class="label" for="new-password">新密码</label>
            <input id="new-password" class="input" type="password" autocomplete="new-password" required minlength="8" maxlength="72" bind:value={password} />
            <p class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">8-72 个字符。</p>
          </div>
          <button type="submit" class="btn-primary w-full" disabled={busy}>{path === '/invite' ? '设置并登录' : '设置我的密码'}</button>
        </form>
      {/if}
    {/if}
  </section>
</main>
