<script lang="ts">
  import { messageOf } from '../../lib/errors';
  import { formatBytes, type UploadState } from '../../lib/upload';
  import {
    actionSaid,
    aKind,
    choiceLabels,
    clashes,
    importJob,
    importSummary,
    itemKey,
    kindNames,
    mergeable,
    type Choice,
    type ImportPlan,
    type ImportRequest,
    type MergeKind,
    type TreeNode,
  } from '../../lib/packages';
  import ArchiveUpload from '../../components/ArchiveUpload.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  let { tree, onimported }: { tree: TreeNode[]; onimported?: () => void } = $props();

  // Importing a package, or kinds of a backup (docs/packages.md): checked first,
  // saying what it would do; what clashes with something here is chosen
  // for; then imported as checked.
  let uploaded = $state<UploadState | null>(null);
  let anchor = $state('');
  let choices = $state<Record<string, Choice>>({});
  let kinds = $state<MergeKind[]>([]);
  let plan = $state<ImportPlan | null>(null);
  let checkedFor = $state('');
  let checking = $state(false);
  let importing = $state(false);
  let done = $state<ImportPlan | null>(null);
  let error = $state('');

  const isBackup = $derived(plan?.header.type === 'backup');
  const offered = $derived(mergeable.filter((k) => plan?.header.kinds.includes(k)));
  const request = $derived<ImportRequest>({
    upload_id: uploaded?.id ?? '',
    anchor,
    choices: { ...choices },
    kinds: isBackup ? [...kinds] : undefined,
  });
  // the plan shown is what is imported: changing what is asked checks again
  const current = $derived(plan !== null && checkedFor === JSON.stringify(request));
  const blocked = $derived(!plan || plan.problems.length > 0 || plan.missing.length > 0);
  const canImport = $derived(current && !blocked && !importing && !checking && (!isBackup || kinds.length > 0));

  // categories, each under its parent, to import under
  const anchors = $derived.by(() => {
    const out: { id: string; label: string }[] = [];
    const walk = (nodes: TreeNode[], depth: number) => {
      for (const n of nodes) {
        out.push({ id: n.id, label: `${'— '.repeat(depth)}${n.name}` });
        walk(n.children, depth + 1);
      }
    };
    walk(tree, 0);
    return out;
  });

  async function check() {
    if (!uploaded) return;
    error = '';
    done = null;
    checking = true;
    const asked = $state.snapshot(request) as ImportRequest;
    try {
      const out = await importJob('/import/check', asked);
      plan = out.plan;
      checkedFor = JSON.stringify(asked);
      error = out.error;
      if (plan && plan.header.type === 'backup' && asked.kinds === undefined) {
        // first check of a backup: every kind it holds that can be merged
        kinds = mergeable.filter((k) => plan!.kinds.includes(k));
        checkedFor = JSON.stringify({ ...asked, kinds: [...kinds] });
      }
    } catch (err) {
      error = messageOf(err);
    } finally {
      checking = false;
    }
  }

  function uploadedOne(up: UploadState) {
    uploaded = up;
    plan = null;
    choices = {};
    kinds = [];
    void check();
  }

  async function runImport() {
    if (!plan) return;
    error = '';
    importing = true;
    try {
      const out = await importJob('/import', { ...($state.snapshot(request) as ImportRequest), fingerprint: plan.fingerprint });
      if (out.error) {
        error = out.error;
        if (out.plan) plan = out.plan;
      } else {
        done = out.plan;
        onimported?.();
      }
    } catch (err) {
      error = messageOf(err);
    } finally {
      importing = false;
    }
  }

  function choose(key: string, c: Choice) {
    choices = { ...choices, [key]: c };
  }

  const what = (p: ImportPlan) =>
    p.header.type === 'icons'
      ? `图标集 ${p.header.package?.name ?? ''}`
      : p.header.package
        ? `包 ${p.header.package.name}${p.header.package.version ? ` ${p.header.package.version}` : ''}`
        : '备份';
</script>

<section class="card mb-6 max-w-3xl space-y-4" aria-labelledby="import-heading">
  <h2 id="import-heading" class="text-lg font-semibold">导入包</h2>
  <p class="text-sm">
    将包或备份的部分内容导入此实例。导入前不会发生任何更改：系统会先检查，并显示将创建、使用、复制或跳过哪些内容。所有内容都会以新条目导入，因此同一个包可以在不同分类下导入两次。人员、设置、密码和会话绝不会导入。图标集（例如 isolex studio 生成的 zip 压缩 isolex 图库文件夹）会替换它更改的图标和颜色，其余内容保持不变。
  </p>

  <ArchiveUpload
    label="选择包、备份或图标集"
    accept=".gz,.tgz,.zip,application/gzip,application/zip"
    onuploaded={(up) => uploadedOne(up)}
  />

  {#if uploaded && plan?.header.type !== 'icons'}
    <label class="block max-w-md text-sm">
      将其顶级分类放在
      <select class="input mt-1" bind:value={anchor} data-testid="anchor">
        <option value="">顶级</option>
        {#each anchors as a (a.id)}<option value={a.id}>{a.label}</option>{/each}
      </select>
    </label>
  {/if}

  {#if checking}
    <p class="text-sm" role="status">正在检查，逐字节检查…</p>
  {/if}

  {#if plan && !done}
    <div class="space-y-3" data-testid="import-plan">
      <p class="text-sm">
        导入{what(plan)}{plan.header.package?.author ? `，作者 ${plan.header.package.author}` : ''}：
        {importSummary(plan)}
        {#if plan.files > 0}其 {plan.files.toLocaleString()} 个文件共 {formatBytes(plan.file_bytes)}。{/if}
      </p>
      {#if plan.header.package?.description}<p class="text-sm italic">{plan.header.package.description}</p>{/if}

      {#if isBackup}
        <fieldset class="space-y-1">
          <legend class="text-sm font-medium">要从备份合并的内容</legend>
          {#each offered as k (k)}
            <label class="flex gap-2 text-sm"><input type="checkbox" value={k} bind:group={kinds} /> {k}</label>
          {/each}
        </fieldset>
      {/if}

      {#each plan.warnings as w (w)}
        <p class="rounded border border-amber-300 bg-amber-50 p-2 text-sm dark:border-amber-700 dark:bg-amber-950" role="note">{w}</p>
      {/each}
      {#if plan.missing.length > 0}
        <p class="text-sm" role="alert" data-testid="import-missing">
          它需要你没有的权限：{plan.missing.join('；')}。
        </p>
      {/if}
      {#if plan.problems.length > 0}
        <div class="text-sm" role="alert" data-testid="import-problems">
          <p class="font-medium">按当前内容无法导入：</p>
          <ul class="list-disc pl-5">{#each plan.problems as p (p)}<li>{p}</li>{/each}</ul>
        </div>
      {/if}

      {#if clashes(plan).length > 0}
        <fieldset class="space-y-2" data-testid="clashes">
          <legend class="text-sm font-medium">此处已有的内容</legend>
          {#each clashes(plan) as it (itemKey(it))}
            {@const key = itemKey(it)}
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
              <span>
                <span class="font-medium">{it.name}</span>，{aKind(it.kind)}，
                {it.existing?.name ? `与这里的 ${it.existing.name}` : '与这里的一项'} {it.identical ? '相同' : '冲突'}
              </span>
              <select
                class="input w-auto"
                aria-label={`如何处理 ${kindNames[it.kind]} ${it.name}`}
                value={choices[key] ?? it.action}
                onchange={(e) => choose(key, e.currentTarget.value as Choice)}
              >
                {#each it.choices ?? [] as c (c)}<option value={c}>{choiceLabels[c]}</option>{/each}
              </select>
            </div>
          {/each}
        </fieldset>
      {/if}

      <details class="text-sm">
        <summary class="cursor-pointer">带来的全部内容（{plan.items.length}）</summary>
        <ul class="mt-2 space-y-1" data-testid="import-items">
          {#each plan.items as it (itemKey(it))}
            <li>
              <span class="font-medium">{it.name}</span>，{aKind(it.kind)}：{actionSaid(it)}。{it.note ? ` ${it.note}` : ''}
            </li>
          {/each}
        </ul>
      </details>

      {#if plan.permissions.length > 0}
        <p class="text-xs text-zinc-600 dark:text-zinc-400">它需要 {plan.permissions.join('；')}。</p>
      {/if}

      {#if current}
        <button type="button" class="btn-primary" disabled={!canImport} onclick={runImport} data-testid="import">
          {importing ? '正在导入…' : '导入'}
        </button>
      {:else}
        <button type="button" class="btn-primary" disabled={checking} onclick={check} data-testid="check-again">
          按这些选择重新检查
        </button>
      {/if}
    </div>
  {/if}

  {#if done}
    <div class="space-y-1 rounded border border-green-300 bg-green-50 p-3 text-sm dark:border-green-800 dark:bg-green-950" role="status" data-testid="imported">
      <p class="font-medium">已导入{what(done)}{done.anchor ? `，位于 ${done.anchor.name} 下` : ''}。</p>
      <p>{importSummary(done)}</p>
    </div>
  {/if}

  <ErrorMessage {error} />
</section>
