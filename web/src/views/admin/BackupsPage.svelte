<script lang="ts">
  import { messageOf } from '../../lib/errors';
  import { session } from '../../lib/session.svelte';
  import { formatBytes, type UploadState } from '../../lib/upload';
  import {
    kinds,
    replaceable,
    runJob,
    total,
    type CheckResult,
    type Kind,
    type ReplaceResult,
  } from '../../lib/backups';
  import ArchiveUpload from '../../components/ArchiveUpload.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  // Backing the instance up, and replacing what it holds with a backup
  // (docs/backups.md): both need users.manage and settings.manage.
  const allowed = $derived(session.can('users.manage') && session.can('settings.manage'));

  // A download without documents keeps only images among the attachments.
  let withoutDocuments = $state(false);
  let uploaded = $state<UploadState | null>(null);
  let checking = $state(false);
  let checked = $state<CheckResult | null>(null);
  let chosen = $state<Kind[]>([]);
  let confirm = $state('');
  let replacing = $state(false);
  let result = $state<ReplaceResult | null>(null);
  let error = $state('');

  const firstPart = $derived(!checked || checked.header.set.part === 1);
  const canReplace = $derived(
    checked !== null && !replacing && (!firstPart || (chosen.length > 0 && confirm === checked.instance_host && checked.schema_current)),
  );

  async function check(up: UploadState) {
    uploaded = up;
    checked = null;
    result = null;
    error = '';
    checking = true;
    try {
      checked = await runJob<CheckResult>('/backup/check', { upload_id: up.id });
      chosen = replaceable(checked.header);
    } catch (err) {
      error = messageOf(err);
    } finally {
      checking = false;
    }
  }

  async function replace(uploadId: string, which: Kind[], part: number) {
    error = '';
    replacing = true;
    try {
      result = await runJob<ReplaceResult>('/backup/replace', { upload_id: uploadId, kinds: which, confirm, part });
    } catch (err) {
      error = messageOf(err);
    } finally {
      replacing = false;
    }
  }

  function putBack() {
    if (!result?.before_upload_id || !result.summary?.kinds) return;
    void replace(result.before_upload_id, result.summary.kinds, 1);
  }

  const when = (iso: string) => new Date(iso).toLocaleString();
</script>

<PageHeader title="备份" lede="将整个实例打包为一个存档：可存放在安全的地方，或用于替换当前实例。" />

{#if !allowed}
  <p class="max-w-2xl text-sm">备份和替换此实例需要同时拥有 users.manage 和 settings.manage 权限。</p>
{:else}
  <section class="card mb-6 max-w-2xl space-y-3" aria-labelledby="download-heading">
    <h2 id="download-heading" class="text-lg font-semibold">下载备份</h2>
    <p class="text-sm">
      备份包含此实例中的所有内容（资产、目录、标签、人员的姓名和邮箱、设置，以及所有附件和图片），保存为单个文件，无论多大；浏览器会在生成时保存它。请像保管数据库一样谨慎保管备份。
    </p>
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={withoutDocuments} />
      不包含文档：附件中只保留图片
    </label>
    <p class="text-sm text-zinc-600 dark:text-zinc-400">
      它从不包含密码、会话或令牌，也不包含通知渠道的密码。在服务器上运行 <code>bam backup</code> 可生成包含这些内容的备份。
    </p>
    <a class="btn-primary inline-block" href={withoutDocuments ? '/api/v1/backup?without_documents=1' : '/api/v1/backup'} download data-testid="download-backup">下载备份</a>
  </section>

  <section class="card mb-6 max-w-2xl space-y-4" aria-labelledby="replace-heading">
    <h2 id="replace-heading" class="text-lg font-semibold">从备份替换</h2>
    <p class="text-sm">
      恢复此实例备份中的内容：可以恢复全部，或只恢复某些类别，例如资产。未选择的内容保持不变。被替换的内容会先做备份，以便之后恢复。
    </p>

    <ArchiveUpload label="选择备份" onuploaded={(up) => check(up)} />

    {#if checking}
      <p class="text-sm" role="status">正在检查备份的每一个字节…</p>
    {/if}

    {#if checked && uploaded}
      <div class="space-y-3" data-testid="checked">
        <p class="text-sm">
          备份创建于 {when(checked.header.created_at)}，由 bam {checked.header.bam_version || '（从源码构建的版本）'} 创建：
          {total(checked.tables).toLocaleString()} 行，{checked.files.toLocaleString()} 个文件（{formatBytes(checked.file_bytes)}）。
          {#if checked.parts > 1}它是第 {checked.header.set.part} 部分，共 {checked.parts} 部分。{/if}
        </p>
        {#each checked.warnings as w (w)}
          <p class="rounded border border-amber-300 bg-amber-50 p-2 text-sm dark:border-amber-700 dark:bg-amber-950" role="note">{w}</p>
        {/each}

        {#if !checked.schema_current}
          <p class="text-sm" role="alert">
            此备份由另一个版本的 bam 创建。请改用 <code>bam restore</code> 将其恢复到新实例，然后再备份该实例。
          </p>
        {:else if firstPart}
          <fieldset class="space-y-2">
            <legend class="text-sm font-medium">要替换的内容</legend>
            {#each replaceable(checked.header) as k (k)}
              <label class="flex gap-2 text-sm">
                <input type="checkbox" class="mt-1" value={k} bind:group={chosen} />
                <span><span class="font-medium">{kinds[k].label}</span>：{kinds[k].replacing}</span>
              </label>
            {/each}
          </fieldset>
          <p class="text-sm text-zinc-600 dark:text-zinc-400">
            所有未勾选的内容都完全保持现状。
            {#if checked.parts > 1}其文件位于其他部分中：请在之后上传每一部分，顺序不限。{/if}
          </p>
          <label class="block text-sm">
            输入 <code class="font-semibold">{checked.instance_host}</code> 以确认
            <input class="input mt-1" bind:value={confirm} autocomplete="off" spellcheck="false" data-testid="confirm" />
          </label>
          <button type="button" class="btn-danger" disabled={!canReplace} onclick={() => replace(uploaded!.id, chosen, 1)}>
            {replacing ? '替换中…' : '替换'}
          </button>
        {:else}
          <p class="text-sm">此部分会添加第一部分的数据行所引用的文件。</p>
          <button type="button" class="btn-primary" disabled={!canReplace} onclick={() => replace(uploaded!.id, [], checked!.header.set.part)}>
            {replacing ? '正在添加文件…' : '添加其文件'}
          </button>
        {/if}
      </div>
    {/if}

    {#if result?.summary}
      <div class="space-y-2 rounded border border-green-300 bg-green-50 p-3 text-sm dark:border-green-800 dark:bg-green-950" role="status" data-testid="replaced">
        {#if result.summary.kinds?.length}
          <p class="font-medium">
            已替换 {result.summary.kinds.map((k) => kinds[k].label.toLowerCase()).join(', ')}：{total(result.summary.tables).toLocaleString()} 行，
            {result.summary.files.toLocaleString()} 个文件。
          </p>
          {#if total(result.summary.removed) + total(result.summary.lost) > 0}
            <p>移除了备份中不存在的 {(total(result.summary.removed) + total(result.summary.lost)).toLocaleString()} 行数据。</p>
          {/if}
        {:else}
          <p class="font-medium">已添加 {result.summary.files.toLocaleString()} 个文件（{formatBytes(result.summary.file_bytes)}）。</p>
        {/if}
        {#each result.summary.warnings ?? [] as w (w)}<p>{w}</p>{/each}
        {#if result.before_upload_id}
          <p>
            被替换的内容已先行备份，并保留一天：
            <a class="underline" href={`/api/v1/uploads/${result.before_upload_id}/content`} download>下载</a>，或
            <button type="button" class="underline" onclick={putBack} disabled={replacing}>恢复它</button>。
          </p>
        {/if}
      </div>
    {/if}

    <ErrorMessage {error} />
  </section>
{/if}
