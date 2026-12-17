<script lang="ts">
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { calibrationText, scrapText } from '../../lib/lasers';
  import type { LaserCameraState, LaserJobAnswer } from '../../lib/models';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  // A laser's camera (docs/printing.md#camera-alignment): engraving the
  // calibration marks on scrap (a job like any other, framed and started on
  // the job's card by a person at the machine), finding them at the scrap's
  // height, and the instance's limits, for an admin.
  let {
    printerID,
    materialID,
    canManage,
    onprepared,
    oncalibrated,
  }: {
    printerID: string;
    materialID: string;
    canManage: boolean;
    onprepared: (a: LaserJobAnswer) => void | Promise<void>;
    oncalibrated: () => void | Promise<void>;
  } = $props();

  let camera = $state<LaserCameraState | null>(null);
  let z = $state(3);
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');
  let maxError = $state(0.5);
  let tolerance = $state(1);

  const base = $derived(`/printers/${encodeURIComponent(printerID)}`);

  async function load() {
    error = '';
    try {
      camera = await request<LaserCameraState>('GET', `${base}/calibration`);
      maxError = camera.max_error_mm;
      tolerance = camera.height_tolerance_mm;
      if (camera.calibration) z = camera.calibration.z_mm;
    } catch (err) {
      error = messageOf(err);
    }
  }

  $effect(() => {
    void printerID;
    void load();
  });

  async function run(what: () => Promise<void>) {
    error = notice = '';
    busy = true;
    try {
      await what();
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  const prepareMarks = () =>
    run(async () => {
      await onprepared(await request<LaserJobAnswer>('POST', `${base}/calibration/marks`, { material: materialID }));
      notice = '标记已生成：请在废料上框选标记，然后开始加工。请将废料留在原处。';
    });

  const calibrate = () =>
    run(async () => {
      await request('POST', `${base}/calibration`, { z_mm: Number(z) });
      await load();
      notice = '校准完成。在此高度测量工件即可在其上放置标签。';
      await oncalibrated();
    });

  const forget = () =>
    run(async () => {
      await request('DELETE', `${base}/calibration`);
      await load();
      notice = '已忘记校准。';
    });

  const saveSettings = (event: SubmitEvent) => {
    event.preventDefault();
    return run(async () => {
      await request('PUT', '/settings/lasers', { max_error_mm: Number(maxError), height_tolerance_mm: Number(tolerance) });
      await load();
      notice = '摄像头限制已保存。';
    });
  };
</script>

{#if camera?.camera}
  <section class="card space-y-3" aria-labelledby="camera-heading">
    <h2 id="camera-heading" class="text-lg font-semibold">摄像头</h2>
    <p class="text-sm" data-testid="calibration">{calibrationText(camera.calibration)}</p>
    <ErrorMessage {error} />
    {#if notice}<p class="text-sm text-green-700 dark:text-green-400" role="status">{notice}</p>{/if}
    <ol class="list-decimal space-y-3 pl-5 text-sm">
      <li class="space-y-2">
        <p>{camera.layout ? scrapText(camera.layout) : '在加工床上放一块浅色废料'}，在上方选择其材料，然后在其上雕刻标记。</p>
        <button type="button" class="btn-secondary" disabled={busy || !materialID} onclick={prepareMarks}>准备标记</button>
      </li>
      <li class="space-y-2">
        <p>保持废料在雕刻时的位置，然后查找标记。摄像头在不同高度看到的加工床不同，因此请填写废料表面高出加工床的高度。</p>
        <div class="flex flex-wrap items-end gap-2">
          <div>
            <label class="label" for="calibration-z">表面高度（mm）</label>
            <input id="calibration-z" class="input w-28" type="number" min="0" max="500" step="0.1" bind:value={z} />
          </div>
          <button type="button" class="btn-secondary" disabled={busy} onclick={calibrate}>查找标记</button>
        </div>
      </li>
    </ol>
    {#if camera.calibration}
      <button type="button" class="btn-secondary" disabled={busy} onclick={forget}>忘记校准</button>
    {/if}
    {#if canManage}
      <form class="space-y-2 border-t border-zinc-200 pt-3 dark:border-zinc-700" onsubmit={saveSettings} aria-labelledby="camera-limits-heading">
        <h3 id="camera-limits-heading" class="font-medium">限制（适用于所有激光机）</h3>
        <div class="grid gap-3 sm:grid-cols-2">
          <div>
            <label class="label" for="camera-max-error">最大校准误差（mm）</label>
            <input id="camera-max-error" class="input" type="number" min="0.01" max="10" step="0.01" required bind:value={maxError} />
          </div>
          <div>
            <label class="label" for="camera-tolerance">高度容差（mm）</label>
            <input id="camera-tolerance" class="input" type="number" min="0" max="50" step="0.1" required bind:value={tolerance} />
          </div>
        </div>
        <button type="submit" class="btn-secondary" disabled={busy}>保存限制</button>
      </form>
    {/if}
  </section>
{/if}
