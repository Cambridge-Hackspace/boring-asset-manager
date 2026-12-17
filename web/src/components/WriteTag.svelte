<script lang="ts">
  import { onDestroy } from 'svelte';
  import { request } from '../lib/api';
  import { lockTag, nfcMessage, scanLink, webNFC, writeLink, type NDEFWriter } from '../lib/nfc';
  import ConfirmButton from './ConfirmButton.svelte';
  import ErrorMessage from './ErrorMessage.svelte';

  // Writes an asset's scan link to an NFC tag (docs/scanning.md#nfc-tags):
  // through Web NFC where the browser has it, and elsewhere shows the link
  // to copy into an app that writes tags.
  let { assetId }: { assetId: string } = $props();

  const NFC = webNFC();
  let open = $state(false);
  let link = $state('');
  /** What the tag is waiting on, or has had done to it. */
  let step = $state<'' | 'writing' | 'written' | 'locking' | 'locked'>('');
  let error = $state('');
  let copied = $state(false);
  let reader: NDEFWriter | null = null;
  let stop: AbortController | null = null;

  onDestroy(() => stop?.abort());

  async function linkFor(): Promise<string> {
    let base: string | undefined;
    try {
      base = (await request<{ base_url?: string }>('GET', '/info')).base_url;
    } catch {
      // This page's address will do.
    }
    return scanLink(base, assetId, window.location.origin);
  }

  async function start() {
    error = '';
    copied = false;
    open = true;
    link = await linkFor();
    if (NFC) await write();
  }

  async function attempt(waiting: typeof step, done: typeof step, run: (r: NDEFWriter, signal: AbortSignal) => Promise<void>) {
    error = '';
    stop?.abort();
    stop = new AbortController();
    const before = step;
    step = waiting;
    try {
      reader ??= new NFC!();
      await run(reader, stop.signal);
      step = done;
    } catch (err) {
      step = before;
      error = nfcMessage(err);
    }
  }

  const write = () => attempt('writing', 'written', (r, signal) => writeLink(r, link, signal));
  const lock = () => attempt('locking', 'locked', (r, signal) => lockTag(r, signal));

  function cancel() {
    stop?.abort();
  }

  function close() {
    stop?.abort();
    open = false;
    step = error = '';
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(link);
      copied = true;
    } catch {
      error = '复制失败。请选中链接后手动复制。';
    }
  }
</script>

{#if !open}
  <button type="button" class="btn-secondary" onclick={start}>写入标签</button>
{:else}
  <section class="card" aria-labelledby="write-tag-heading">
    <h2 id="write-tag-heading" class="mb-2 text-lg font-semibold">写入 NFC 标签</h2>
    {#if NFC}
      {#if step === 'writing'}
        <p role="status" class="mb-2 text-sm">将空白标签贴在手机背面…</p>
        <button type="button" class="btn-secondary" onclick={cancel}>停止</button>
      {:else if step === 'locking'}
        <p role="status" class="mb-2 text-sm">再次将标签贴近手机以锁定…</p>
        <button type="button" class="btn-secondary" onclick={cancel}>停止</button>
      {:else if step === 'written' || step === 'locked'}
        <p role="status" class="mb-2 text-sm text-green-700 dark:text-green-400">
          {step === 'locked' ? '已锁定。标签中保存了' : '已写入。标签中保存了'} <span class="break-all">{link}</span>，手机贴近即可打开此资产的扫码页。
        </p>
        {#if step === 'written'}
          <p class="mb-2 text-sm">锁定后标签将无法再被写入。锁定不可撤销：此标签以后永远不能再写入。</p>
          <div class="flex flex-wrap gap-2">
            <ConfirmButton label="锁定标签" question="确定永久锁定？此标签以后不能再写入。" onconfirm={lock} />
            <button type="button" class="btn-secondary" onclick={write}>再写一个</button>
          </div>
        {/if}
      {:else}
        <button type="button" class="btn-primary" onclick={write}>重试</button>
      {/if}
    {:else}
      <p class="mb-2 text-sm">此浏览器无法写入 NFC 标签；Android 上的 Chrome 可以。请将下方链接复制到可写标签的应用（如 NFC Tools）中，作为链接（URL）记录写入。</p>
      <div class="flex flex-wrap items-center gap-2">
        <input class="input min-w-0 flex-1" readonly value={link} aria-label="要写入的链接" onfocus={(e) => e.currentTarget.select()} />
        <button type="button" class="btn-secondary" onclick={copy}>{copied ? '已复制' : '复制'}</button>
      </div>
    {/if}
    <ErrorMessage {error} />
    <p class="mt-2 text-xs text-zinc-600 dark:text-zinc-400">
      标签中保存的是本服务器地址，与二维码相同：地址变更后需要重新写入标签。
      <a class="underline" href="/help/nfc">关于 NFC 标签</a>
    </p>
    <p class="mt-2"><button type="button" class="btn-secondary" onclick={close}>完成</button></p>
  </section>
{/if}
