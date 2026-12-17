<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { DisplaySettings, DisplayToken, DisplayView } from '../../lib/models';
  import { session } from '../../lib/session.svelte';
  import { driverName } from '../../lib/stock';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';

  // /displays: the e-paper displays, which are printers (docs/printing.md#displays):
  // what each shows, refreshing it, the tokens of those that fetch their
  // image, and how displays are kept current. Displays are added and changed
  // with the printers.
  let { params: _params }: { params: Record<string, string> } = $props();

  let displays = $state<DisplayView[]>([]);
  let tokens = $state<Record<string, DisplayToken[]>>({});
  let settings = $state<DisplaySettings | null>(null);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');

  // A token just made, shown once: its display, name and address, and for
  // an OpenPaper frame, which sends it as a password, the token and user name.
  let made = $state<{ display: string; name: string; url: string; username?: string; secret: string } | null>(null);
  // paperlesspaper's API key as typed: '' leaves the one set.
  let paperlessKey = $state('');
  // SoluM's password as typed: '' leaves the one set.
  let solumPassword = $state('');
  let copied = $state(false);
  let tokenNames = $state<Record<string, string>>({});

  const canManage = $derived(session.can('settings.manage'));
  const canPrint = $derived(session.can('labels.print'));
  const moment = (iso: string | null | undefined) => (iso ? new Date(iso).toLocaleString() : '');

  async function load() {
    try {
      const [list, s] = await Promise.all([
        request<{ displays: DisplayView[] }>('GET', '/displays').then((r) => r.displays ?? []),
        request<DisplaySettings>('GET', '/settings/displays'),
      ]);
      displays = list;
      settings = s;
      if (canManage) {
        const pulling = list.filter((d) => d.connection.type === 'pull');
        const lists = await Promise.all(
          pulling.map((d) => request<{ tokens: DisplayToken[] }>('GET', `/displays/${encodeURIComponent(d.id)}/tokens`).then((r) => r.tokens ?? [])),
        );
        tokens = Object.fromEntries(pulling.map((d, i) => [d.id, lists[i]!]));
      }
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  /** How a display is reached, as people say it. */
  function reached(d: DisplayView): string {
    switch (d.connection.type) {
      case 'pull':
        return d.driver === 'trmnl' ? `通过 TRMNL ${d.connection.address} 获取其图像` : '获取其图像';
      case 'paperlesspaper':
        return `通过 paperlesspaper 的云端推送至纸张 ${d.connection.address}`;
      case 'webhook':
        return '通过 Webhook 渠道推送';
      case 'solum':
        return `通过 SoluM 的 AIMS 推送至标签 ${d.connection.address}`;
      case 'openepaperlink':
        return `推送至接入点 ${d.connection.address}${d.connection.relay ? `，通过中继 ${d.connection.relay}` : ''}`;
    }
    return d.connection.type;
  }

  /** What a display shows, and since when. */
  function showing(d: DisplayView): string {
    const s = d.shown;
    if (!s?.shown_at) return '尚未显示任何内容';
    const what = s.asset_name ? `${s.asset_name}，使用 ${s.template_name || '已删除的模板'}` : '测试标签';
    return `${what}，自 ${moment(s.shown_at)} 起`;
  }

  async function refresh(d: DisplayView) {
    error = status = '';
    try {
      await request('POST', `/displays/${encodeURIComponent(d.id)}/refresh`);
      status = `${d.name} 将通过打印队列刷新。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function makeToken(event: SubmitEvent, d: DisplayView) {
    event.preventDefault();
    error = status = '';
    const name = (tokenNames[d.id] ?? '').trim() || d.name;
    try {
      const r = await request<{ token: DisplayToken; secret: string; url: string; username?: string }>('POST', `/displays/${encodeURIComponent(d.id)}/tokens`, { name });
      made = { display: d.name, name: r.token.name, url: r.url, username: r.username, secret: r.secret };
      copied = false;
      tokenNames[d.id] = '';
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function revoke(d: DisplayView, t: DisplayToken) {
    error = status = '';
    try {
      await request('DELETE', `/displays/${encodeURIComponent(d.id)}/tokens/${encodeURIComponent(t.id)}`);
      status = `已撤销 ${t.name}：${d.name} 无法再使用它获取图像。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function copy() {
    if (!made) return;
    try {
      await navigator.clipboard.writeText(made.username ? made.secret : made.url);
      copied = true;
    } catch {
      error = '无法复制；请选中地址并手动复制。';
    }
  }

  // Saves the settings; clear says which secret to clear instead.
  async function saveSettings(event: SubmitEvent, clear: '' | 'key' | 'password' = '') {
    event.preventDefault();
    if (!settings) return;
    error = status = '';
    try {
      const key = clear === 'key' ? '' : paperlessKey.trim();
      const password = clear === 'password' ? '' : solumPassword;
      settings = await request<DisplaySettings>('PUT', '/settings/displays', {
        refresh_window_seconds: Number(settings.refresh_window_seconds),
        pull_refresh_seconds: Number(settings.pull_refresh_seconds),
        paperlesspaper_base_url: settings.paperlesspaper_base_url,
        ...(key || clear === 'key' ? { paperlesspaper_api_key: key } : {}),
        solum_base_url: settings.solum_base_url,
        solum_company: settings.solum_company,
        solum_store: settings.solum_store,
        solum_username: settings.solum_username,
        ...(password || clear === 'password' ? { solum_password: password } : {}),
      });
      paperlessKey = solumPassword = '';
      status = clear === 'key' ? '已清除 paperlesspaper 的 API 密钥。' : clear === 'password' ? '已清除 SoluM 的密码。' : '已保存显示屏设置。';
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<PageHeader title="显示屏">
  {#snippet lede()}
    电子纸显示屏像打印出的标签一样显示标签模板，但内容可以变化。它们属于打印机：在
    <a class="underline" href="/printers">打印机</a> 下添加一个，并将资产的标签打印到它上面。当资产发生变化时，钩子可以刷新它
    （<a class="underline" href="/help/displays">显示屏</a>）。
  {/snippet}
</PageHeader>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if made}
  <section class="card mb-6 max-w-2xl space-y-2 border-amber-400" aria-labelledby="token-heading">
    <h2 id="token-heading" class="text-lg font-semibold">{made.name}，用于 {made.display}</h2>
    {#if made.username}
      <p class="text-sm">
        在相框的设置中，将以下地址填入以供其获取图像，并使用 HTTP 身份验证：用户名 <code>{made.username}</code>，密码为此令牌。
        令牌仅显示一次：任何持有它的人都能看到该显示屏显示的内容。
      </p>
      <label class="label" for="token-url">地址</label>
      <input id="token-url" class="input font-mono" readonly value={made.url} onfocus={(e) => e.currentTarget.select()} />
      {#if made.url.length > 128}
        <p class="text-sm text-amber-700 dark:text-amber-400">相框最多接受 128 个字符的地址，而此地址长度为 {made.url.length}。</p>
      {/if}
      <label class="label" for="token-secret">密码</label>
      <input id="token-secret" class="input font-mono" readonly value={made.secret} onfocus={(e) => e.currentTarget.select()} />
    {:else}
      <p class="text-sm">
        请向显示屏提供此地址以获取其图像。其中的令牌仅显示一次：任何持有它的人都能看到该显示屏显示的内容。
      </p>
      <label class="sr-only" for="token-url">显示屏获取图像所用的地址</label>
      <input id="token-url" class="input font-mono" readonly value={made.url} onfocus={(e) => e.currentTarget.select()} />
    {/if}
    <div class="flex gap-2">
      <button type="button" class="btn-secondary" onclick={copy}>{copied ? '已复制' : made.username ? '复制密码' : '复制'}</button>
      <button type="button" class="btn-secondary" onclick={() => (made = null)}>完成</button>
    </div>
  </section>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载显示屏…</p>
{:else if displays.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">尚无显示屏。请在 <a class="underline" href="/printers">打印机</a> 下，使用显示屏型号添加一个。</p>
{:else}
  <ul class="space-y-3">
    {#each displays as d (d.id)}
      <li>
        <article class="card space-y-3" aria-labelledby="display-{d.id}">
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div>
              <h2 id="display-{d.id}" class="font-semibold">{d.name}</h2>
              <p class="text-sm text-zinc-600 dark:text-zinc-400">{d.model} ({driverName(d.driver)}). {reached(d)}.</p>
              <p class="text-sm">{showing(d)}.</p>
              {#if d.shown?.refresh_at}<p class="text-sm text-zinc-600 dark:text-zinc-400">刷新计划于 {moment(d.shown.refresh_at)} 进行。</p>{/if}
              {#if d.connection.type === 'pull'}
                <p class="text-sm text-zinc-600 dark:text-zinc-400">
                  {d.shown?.fetched_at ? `上次获取图像于 ${moment(d.shown.fetched_at)}` : '尚未获取其图像'}；每 {d.refresh_seconds} 秒再次请求。
                </p>
              {/if}
            </div>
            {#if canPrint && d.shown?.asset_id}
              <button type="button" class="btn-secondary" aria-label="立即刷新 {d.name}" onclick={() => refresh(d)}>立即刷新</button>
            {/if}
          </div>

          {#if canManage && d.connection.type === 'pull'}
            <div class="space-y-2 border-t border-zinc-200 pt-3 dark:border-zinc-800">
              <h3 class="text-sm font-semibold">令牌</h3>
              {#if d.driver === 'trmnl'}
                <p class="text-xs text-zinc-600 dark:text-zinc-400">TRMNL 在自行设置时会获取自己的令牌。撤销其令牌即可重新设置。</p>
              {/if}
              {#if (tokens[d.id] ?? []).length === 0}
                <p class="text-sm text-zinc-600 dark:text-zinc-400">尚无令牌：显示屏无法获取图像。</p>
              {:else}
                <ul class="space-y-1 text-sm">
                  {#each tokens[d.id] ?? [] as t (t.id)}
                    <li class="flex flex-wrap items-center justify-between gap-2">
                      <span>{t.name}，创建于 {moment(t.created_at)}{t.last_used_at ? `，上次使用于 ${moment(t.last_used_at)}` : '，尚未使用'}</span>
                      <ConfirmButton label="撤销" confirmLabel="撤销 {t.name}" question="撤销此令牌？显示屏将无法再使用它获取图像。" onconfirm={() => revoke(d, t)} />
                    </li>
                  {/each}
                </ul>
              {/if}
              {#if d.driver !== 'trmnl'}
                <form class="flex flex-wrap items-end gap-2" onsubmit={(e) => makeToken(e, d)}>
                  <div>
                    <label class="label" for="token-name-{d.id}">令牌名称</label>
                    <input id="token-name-{d.id}" class="input" maxlength="255" placeholder={d.name} bind:value={tokenNames[d.id]} />
                  </div>
                  <button type="submit" class="btn-secondary">创建令牌</button>
                </form>
              {/if}
            </div>
          {/if}
        </article>
      </li>
    {/each}
  </ul>
{/if}

{#if settings && canManage}
  <form class="card mt-6 max-w-2xl space-y-4" onsubmit={saveSettings} aria-labelledby="display-settings-heading">
    <h2 id="display-settings-heading" class="text-lg font-semibold">保持显示屏最新</h2>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="refresh-window">等待同批其余变更（秒）</label>
        <input id="refresh-window" class="input" type="number" min="0" max="3600" step="1" required aria-describedby="refresh-window-help" bind:value={settings.refresh_window_seconds} />
        <p id="refresh-window-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
          刷新会在首次变更后等待这么久，因此一连串变更只触发一次刷新。电子纸较慢，并且部分标签会限制刷新次数。
        </p>
      </div>
      <div>
        <label class="label" for="pull-refresh">主动获取的显示屏重新请求的间隔（秒）</label>
        <input id="pull-refresh" class="input" type="number" min="60" max="86400" step="1" required aria-describedby="pull-refresh-help" bind:value={settings.pull_refresh_seconds} />
        <p id="pull-refresh-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">除非显示屏自身的选项另有规定。</p>
      </div>
    </div>
    <fieldset class="space-y-4">
      <legend class="text-sm font-semibold">paperlesspaper 云端</legend>
      <p class="text-xs text-zinc-600 dark:text-zinc-400">适用于通过 paperlesspaper 云端推送的 OpenPaper 相框。请在 paperlesspaper Web 应用中的账户下创建 API 密钥。</p>
      <div class="grid gap-4 sm:grid-cols-2">
        <div>
          <label class="label" for="paperless-base">API 地址</label>
          <input id="paperless-base" class="input font-mono" type="url" required bind:value={settings.paperlesspaper_base_url} />
        </div>
        <div>
          <label class="label" for="paperless-key">API 密钥</label>
          <input
            id="paperless-key"
            class="input font-mono"
            type="password"
            autocomplete="off"
            aria-describedby="paperless-key-help"
            placeholder={settings.paperlesspaper_api_key_set ? '已设置：输入新值以替换' : '未设置'}
            bind:value={paperlessKey}
          />
          <p id="paperless-key-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">使用服务器的密钥加密保存，之后不会再次显示。</p>
        </div>
      </div>
    </fieldset>
    <fieldset class="space-y-4">
      <legend class="text-sm font-semibold">SoluM 的 AIMS</legend>
      <p class="text-xs text-zinc-600 dark:text-zinc-400">适用于通过您的 AIMS 账户推送的 SoluM 货架标签：标签所在的公司和门店，以及登录者。</p>
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="sm:col-span-2">
          <label class="label" for="solum-base">AIMS 地址</label>
          <input id="solum-base" class="input font-mono" type="url" required bind:value={settings.solum_base_url} />
        </div>
        <div>
          <label class="label" for="solum-company">公司代码</label>
          <input id="solum-company" class="input font-mono" maxlength="255" bind:value={settings.solum_company} />
        </div>
        <div>
          <label class="label" for="solum-store">门店代码</label>
          <input id="solum-store" class="input font-mono" maxlength="255" bind:value={settings.solum_store} />
        </div>
        <div>
          <label class="label" for="solum-username">AIMS 用户名</label>
          <input id="solum-username" class="input" maxlength="255" autocomplete="off" bind:value={settings.solum_username} />
        </div>
        <div>
          <label class="label" for="solum-password">AIMS 密码</label>
          <input
            id="solum-password"
            class="input"
            type="password"
            autocomplete="new-password"
            aria-describedby="solum-password-help"
            placeholder={settings.solum_password_set ? '已设置：输入新值以替换' : '未设置'}
            bind:value={solumPassword}
          />
          <p id="solum-password-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">使用服务器的密钥加密保存，之后不会再次显示。</p>
        </div>
      </div>
    </fieldset>
    <div class="flex flex-wrap gap-2">
      <button type="submit" class="btn-primary">保存</button>
      {#if settings.paperlesspaper_api_key_set}
        <button type="button" class="btn-secondary" onclick={(e) => saveSettings(e as unknown as SubmitEvent, 'key')}>清除 paperlesspaper 的 API 密钥</button>
      {/if}
      {#if settings.solum_password_set}
        <button type="button" class="btn-secondary" onclick={(e) => saveSettings(e as unknown as SubmitEvent, 'password')}>清除 SoluM 的密码</button>
      {/if}
    </div>
  </form>
{/if}
