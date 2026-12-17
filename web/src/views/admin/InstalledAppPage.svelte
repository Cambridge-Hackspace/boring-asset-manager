<!--
  How BAM! looks installed on a phone or computer (docs/installing.md#on-a-phone):
  its name under its icon, the icon, and the colors of the bar above it and
  of its opening screen. Each starts as BAM!'s, or the instance's name.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { installedApp, type AppSettings } from '../../lib/install/app.svelte';
  import type { ImageInfo } from '../../lib/models';
  import type { OfflineSettings } from '../../lib/offline/copy';
  import { session } from '../../lib/session.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';
  import TimeZoneSettings from './TimeZoneSettings.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  // BAM!'s colors, as the server defaults them.
  const defaults = { theme_color: '#faf7f0', theme_color_dark: '#0b0b0a', background_color: '#faf7f0' };

  let loaded = $state(false);
  let instanceName = $state('');
  let name = $state('');
  let shortName = $state('');
  let theme = $state(defaults.theme_color);
  let themeDark = $state(defaults.theme_color_dark);
  let background = $state(defaults.background_color);
  let icon = $state('');
  let images = $state<ImageInfo[]>([]);
  let error = $state('');
  let status = $state('');
  let busy = $state(false);
  // The offline copies (docs/installing.md#offline).
  let offlineOn = $state(true);
  let refreshMinutes = $state(60);
  let thumbnails = $state(true);

  function takeOffline(o: OfflineSettings) {
    [offlineOn, refreshMinutes, thumbnails] = [o.enabled, o.refresh_minutes, o.thumbnails];
  }

  // Changes with the icon, so the preview is drawn again.
  let drawn = $state(0);

  const swatch = 'h-11 w-14 rounded border-2 border-zinc-900 dark:border-zinc-400';
  const shownName =$derived(name.trim() || instanceName);
  const shownShort = $derived(shortName.trim() || shownName);

  function take(s: AppSettings) {
    instanceName = s.instance_name;
    [name, shortName, theme, themeDark, background, icon] = [s.name, s.short_name, s.theme_color, s.theme_color_dark, s.background_color, s.icon_image_id];
    installedApp.settings = s;
    drawn++;
  }

  onMount(async () => {
    try {
      take(await request<AppSettings>('GET', '/settings/app'));
      takeOffline(await request<OfflineSettings>('GET', '/settings/offline'));
      if (session.can('assets.read')) images = (await request<{ images: ImageInfo[] }>('GET', '/images')).images ?? [];
      loaded = true;
    } catch (err) {
      error = messageOf(err);
    }
  });

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    busy = true;
    try {
      take(
        await request<AppSettings>('PUT', '/settings/app', {
          name,
          short_name: shortName,
          theme_color: theme,
          theme_color_dark: themeDark,
          background_color: background,
          icon_image_id: icon,
        }),
      );
      takeOffline(await request<OfflineSettings>('PUT', '/settings/offline', { enabled: offlineOn, refresh_minutes: refreshMinutes, thumbnails }));
      status = '已保存。已安装此应用的手机将在下次检查时更新图标和名称，可能需要一天。';
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  async function upload(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    error = status = '';
    busy = true;
    try {
      const form = new FormData();
      form.append('file', file);
      const s = await request<AppSettings>('POST', '/settings/app/icon', form);
      take(s);
      if (session.can('assets.read')) images = (await request<{ images: ImageInfo[] }>('GET', '/images')).images ?? [];
      status = '标志已上传，已添加到图片库，并已设为图标。';
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
      input.value = '';
    }
  }

  function resetColors() {
    [theme, themeDark, background] = [defaults.theme_color, defaults.theme_color_dark, defaults.background_color];
  }
</script>

<PageHeader title="已安装应用" lede="人们可以从浏览器将 BAM! 安装到手机或电脑上，作为独立应用使用。这里设置它的名称、图标和颜色，以及离线使用时保留的内容。" />

<ErrorMessage {error} />
{#if loaded}
  <form class="max-w-3xl space-y-6" onsubmit={save}>
    <section class="card space-y-3" aria-labelledby="app-name-heading">
      <h2 id="app-name-heading" class="text-lg font-semibold">名称</h2>
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="app-name">名称</label>
          <input id="app-name" class="input w-full" maxlength="100" placeholder={instanceName} bind:value={name} aria-describedby="app-name-hint" />
          <p id="app-name-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">留空则使用实例名称（与 PDF 上显示的一致）：{instanceName}。</p>
        </div>
        <div>
          <label class="label" for="app-short-name">短名称</label>
          <input id="app-short-name" class="input w-full" maxlength="30" placeholder={shownName} bind:value={shortName} aria-describedby="app-short-hint" />
          <p id="app-short-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">显示在图标下方，大约可容纳 12 个字符。留空则使用名称。</p>
        </div>
      </div>
    </section>

    <section class="card space-y-3" aria-labelledby="app-icon-heading">
      <h2 id="app-icon-heading" class="text-lg font-semibold">图标</h2>
      <div class="flex flex-wrap items-start gap-6">
        <figure class="space-y-1 text-center">
          <img
            src="/app-icons/icon-192.png?v={drawn}"
            alt="图标"
            width="96"
            height="96"
            class="rounded-2xl border-2 border-zinc-900 dark:border-zinc-400"
          />
          <figcaption class="max-w-24 truncate text-xs">{shownShort}</figcaption>
        </figure>
        <div class="min-w-60 grow space-y-3">
          <div>
            <label class="label" for="app-icon">图标来源</label>
            <select id="app-icon" class="input w-full" bind:value={icon}>
              <option value="">BAM! 的标志</option>
              {#each images as img (img.id)}
                <option value={img.id}>{img.filename}</option>
              {/each}
            </select>
            <p class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
              来自<a class="inline-flex min-h-11 items-center underline" href="/images">图片库</a>的图片，会居中显示在背景色上。保存后在此预览。
            </p>
          </div>
          <div>
            <label class="label" for="app-icon-file">或上传标志</label>
            <input id="app-icon-file" type="file" accept="image/png,image/jpeg" class="input w-full" disabled={busy} onchange={upload} />
            <p class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">最佳效果是四周留有边距的正方形 PNG。无论是否登录，任何人都能看到图标。</p>
          </div>
        </div>
      </div>
    </section>

    <section class="card space-y-3" aria-labelledby="app-colors-heading">
      <h2 id="app-colors-heading" class="text-lg font-semibold">颜色</h2>
      <div class="flex flex-wrap gap-6">
        <div>
          <label class="label" for="app-theme">应用顶部栏（浅色）</label>
          <div class="flex items-center gap-2">
            <input id="app-theme" type="color" class={swatch} bind:value={theme} />
            <span class="font-mono text-sm">{theme}</span>
          </div>
        </div>
        <div>
          <label class="label" for="app-theme-dark">应用顶部栏（深色）</label>
          <div class="flex items-center gap-2">
            <input id="app-theme-dark" type="color" class={swatch} bind:value={themeDark} />
            <span class="font-mono text-sm">{themeDark}</span>
          </div>
        </div>
        <div>
          <label class="label" for="app-background">图标背后及启动时的背景色</label>
          <div class="flex items-center gap-2">
            <input id="app-background" type="color" class={swatch} bind:value={background} />
            <span class="font-mono text-sm">{background}</span>
          </div>
        </div>
      </div>
      <button type="button" class="btn-secondary" onclick={resetColors}>BAM! 的默认颜色</button>
    </section>

    <section class="card space-y-3" aria-labelledby="app-offline-heading">
      <h2 id="app-offline-heading" class="text-lg font-semibold">离线</h2>
      <p class="text-sm">
        已安装的应用会保存每个人可见内容的副本，以便扫码、查找物品和购物清单在无网络时也能使用。
        副本只包含他们可见的内容，并在他们退出登录或失去访问权限时删除。
      </p>
      <label class="flex min-h-11 items-center gap-2">
        <input type="checkbox" bind:checked={offlineOn} />
        保留副本以供离线使用
      </label>
      <div>
        <label class="label" for="app-offline-refresh">每隔多少分钟刷新一次副本</label>
        <input id="app-offline-refresh" class="input w-28" type="number" min="5" max="10080" step="1" required bind:value={refreshMinutes} aria-describedby="app-offline-refresh-hint" />
        <p id="app-offline-refresh-hint" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">在应用打开且联网时执行。最短 5 分钟，最长一周。</p>
      </div>
      <label class="flex min-h-11 items-center gap-2">
        <input type="checkbox" bind:checked={thumbnails} />
        允许人们在副本中保留照片缩略图
      </label>
    </section>

    <div class="flex flex-wrap items-center gap-3">
      <button type="submit" class="btn-primary" disabled={busy}>保存</button>
      {#if status}<p role="status" class="text-sm text-green-700 dark:text-green-400">{status}</p>{/if}
    </div>
  </form>
{/if}

<TimeZoneSettings />
