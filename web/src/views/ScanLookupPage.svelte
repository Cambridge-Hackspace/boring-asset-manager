<script lang="ts">
  import { onMount } from 'svelte';
  import { navigate } from '../lib/router.svelte';
  import { scanTarget } from '../lib/scan';
  import CodeScanner from '../components/CodeScanner.svelte';
  import TagReader from '../components/TagReader.svelte';

  // /scan: looking a code up, by the camera where the browser can read
  // codes, from an NFC tag where it can read those, or typed, pasted or
  // from a USB scanner (docs/scanning.md).
  let { params: _params }: { params: Record<string, string> } = $props();

  let code = $state('');
  let input: HTMLInputElement | undefined = $state();

  onMount(() => input?.focus());

  function go(text: string) {
    const to = scanTarget(text);
    if (to) navigate(to);
  }

  function lookUp(event: SubmitEvent) {
    event.preventDefault();
    go(code);
  }
</script>

<h1 class="mb-6 text-3xl font-bold">扫描标签</h1>
<!-- The camera first, as on a phone; typing, or a USB scanner, beneath. -->
<div class="max-w-md space-y-6">
  <section aria-label="摄像头">
    <CodeScanner
      onfound={go}
      unsupported="此浏览器无法用摄像头读取编码。手机自带的相机应用可以打开二维码指向其扫描页面的标签。"
    />
  </section>

  <TagReader onfound={navigate} />

  <form class="space-y-2" onsubmit={lookUp}>
    <label class="label" for="scan-code">或者输入编码</label>
    <div class="flex gap-2">
      <input id="scan-code" bind:this={input} class="input font-mono" autocomplete="off" placeholder="HS-100，或扫描链接" bind:value={code} />
      <button type="submit" class="btn-primary shrink-0 whitespace-nowrap" disabled={!code.trim()}>查找</button>
    </div>
    <p class="text-xs text-zinc-600 dark:text-zinc-400">输入或粘贴标签上的编码。USB 扫描器也会在此处输入。</p>
  </form>
</div>
