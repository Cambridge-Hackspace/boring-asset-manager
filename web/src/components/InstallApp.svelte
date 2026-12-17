<script lang="ts">
  // Installing BAM! as an app of its own (docs/installing.md#on-a-phone):
  // a button where the browser offers to, as Chrome on Android does, and on
  // an iPhone or iPad, where none does, how Share › Add to Home Screen does
  // it. Nothing once it is installed.
  import { installedApp } from '../lib/install/app.svelte';

  let declined = $state(false);

  async function install() {
    declined = !(await installedApp.install());
  }
</script>

{#if !installedApp.standalone && (installedApp.installable || installedApp.ios)}
  <section class="card max-w-2xl space-y-2" aria-labelledby="install-heading">
    <h2 id="install-heading" class="text-lg font-bold">安装 BAM!</h2>
    {#if installedApp.installable}
      <p class="text-sm">把 BAM! 添加到这台设备的主屏幕，之后它可以独立窗口打开，即使没有信号也能立即打开。</p>
      <button type="button" class="btn-secondary" onclick={install}>安装</button>
    {:else}
      <p class="text-sm">
        要把 BAM! 添加到主屏幕，请用 Safari 打开，点<strong>分享</strong>，然后选择
        <strong>添加到主屏幕</strong>。之后它会以独立窗口打开，即使没有信号也能立即打开。
      </p>
    {/if}
    {#if declined}<p class="text-sm text-zinc-600 dark:text-zinc-400" role="status">未安装。浏览器的菜单里可以再次安装。</p>{/if}
    <p class="text-sm">
      <a class="inline-flex min-h-11 items-center underline" href="/help/install">了解更多安装方式</a>
    </p>
  </section>
{/if}
