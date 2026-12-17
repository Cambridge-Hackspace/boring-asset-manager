<script lang="ts">
  // Reads codes with the camera (docs/scanning.md), calling onfound with
  // the text of the first one seen: with the browser's own code reader, or
  // where it has none, as on iOS, the one BAM! packages. Where the browser
  // has no camera to offer, it says so, and the code is typed instead.
  import { onDestroy, tick } from 'svelte';
  import { detectorClass, scanFormats, type Detector } from '../lib/codeReader';

  let {
    onfound,
    label = '用摄像头扫码',
    unsupported = '此浏览器无法用摄像头读取编号；请手动输入，或使用会输入编号的扫码枪。',
  }: { onfound: (text: string) => void; label?: string; unsupported?: string } = $props();

  const canScan = Boolean(navigator.mediaDevices?.getUserMedia);

  let video: HTMLVideoElement | undefined = $state();
  let stream: MediaStream | null = null;
  let scanning = $state(false);
  // Between the press and the camera showing, which the first scan in a
  // browser without its own code reader spends fetching BAM!'s.
  let starting = $state(false);
  let cameraError = $state('');
  let frame = 0;

  onDestroy(stop);

  async function start() {
    if (starting) return;
    cameraError = '';
    starting = true;
    try {
      await open();
    } finally {
      starting = false;
    }
  }

  async function open() {
    try {
      stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' } });
    } catch {
      stop();
      cameraError = '无法打开摄像头。请允许此站点使用摄像头，或改为手动输入编号。';
      return;
    }
    let detector: Detector;
    try {
      const DetectorType = await detectorClass();
      const supported = await DetectorType.getSupportedFormats();
      const formats = scanFormats.filter((f) => supported.includes(f));
      detector = new DetectorType({ formats: formats.length ? formats : [...supported] });
    } catch {
      stop();
      cameraError = '无法加载扫码器。请联网后重试，或改为手动输入编号。';
      return;
    }
    if (!stream) return;
    scanning = true;
    await tick();
    if (!video) return;
    video.srcObject = stream;
    try {
      await video.play();
    } catch {
      stop();
      cameraError = '无法打开摄像头。请允许此站点使用摄像头，或改为手动输入编号。';
      return;
    }
    const look = async () => {
      if (!scanning || !video) return;
      try {
        const found = await detector.detect(video);
        if (found[0]?.rawValue) {
          stop();
          onfound(found[0].rawValue);
          return;
        }
      } catch {
        // A frame it could not read: try the next.
      }
      frame = requestAnimationFrame(look);
    };
    frame = requestAnimationFrame(look);
  }

  function stop() {
    scanning = false;
    cancelAnimationFrame(frame);
    stream?.getTracks().forEach((t) => t.stop());
    stream = null;
  }
</script>

{#if canScan}
  <div class="space-y-3">
    {#if scanning}
      <!-- svelte-ignore a11y_media_has_caption -->
      <video bind:this={video} class="w-full rounded bg-black" playsinline muted></video>
      <button type="button" class="btn-secondary" onclick={stop}>停止</button>
    {:else}
      <button type="button" class="btn-secondary" onclick={start} disabled={starting}>{starting ? '正在启动摄像头…' : label}</button>
    {/if}
    {#if cameraError}<p class="error-text">{cameraError}</p>{/if}
  </div>
{:else}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">{unsupported}</p>
{/if}
