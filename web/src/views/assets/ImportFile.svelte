<script lang="ts">
  import { IGNORE, describeLinkChange, describeProblem, duplicateTargets, linkCounts, summarize, type TargetOption } from '../../lib/importing';
  import type { ImportEntry } from '../../lib/importset.svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import { session } from '../../lib/session.svelte';

  let {
    entry,
    position,
    count,
    earlier,
    options,
    userId,
    disabled,
    onmove,
    onremove,
  }: {
    entry: ImportEntry;
    /** Its place in the set, from 1. */
    position: number;
    count: number;
    /** Whether a file before it is still to be imported. */
    earlier: boolean;
    options: TargetOption[];
    userId: string;
    disabled: boolean;
    onmove: (by: number) => void;
    onremove: () => void;
  } = $props();

  const groupNames = { Asset: '资产', Stock: '库存', Codes: '编码', Fields: '字段' } as const;
  const groups = $derived(
    (Object.keys(groupNames) as (keyof typeof groupNames)[]).map((g) => ({
      name: g,
      label: groupNames[g],
      options: options.filter((o) => o.group === g),
    })),
  );
  const duplicates = $derived(duplicateTargets(entry.mapping));
  const plan = $derived(entry.plan);
  const headingId = $derived(`import-file-${entry.id}`);
  const several = $derived(count > 1);

  // Adding the names matching no one as people without accounts
  // (docs/csv.md), then checking again.
  let adding = $state(false);
  let addError = $state('');
  async function addPeople() {
    if (!plan?.new_people?.length) return;
    adding = true;
    addError = '';
    try {
      for (const name of plan.new_people) await request('POST', '/people', { name });
      await entry.preview(true, userId);
    } catch (err) {
      addError = messageOf(err);
    } finally {
      adding = false;
    }
  }
</script>

<section class={several ? 'card mb-4' : 'mb-4'} aria-labelledby={headingId}>
  <div class="mb-2 flex flex-wrap items-center gap-2">
    <h2 id={headingId} class="mr-auto text-lg font-semibold break-all">
      {#if several}<span class="text-zinc-500">{position}.</span>{/if}
      {entry.name}
    </h2>
    {#if several && !entry.result}
      <button type="button" class="btn-secondary" aria-label="将 {entry.name} 上移" onclick={() => onmove(-1)} disabled={disabled || position === 1}>上移</button>
      <button type="button" class="btn-secondary" aria-label="将 {entry.name} 下移" onclick={() => onmove(1)} disabled={disabled || position === count}>下移</button>
    {/if}
    {#if !entry.result}
      <button type="button" class="btn-secondary" aria-label="移除 {entry.name}" onclick={onremove} disabled={disabled}>移除</button>
    {/if}
  </div>

  <ErrorMessage error={entry.error} />

  {#if entry.result}
    <p class="text-sm" role="status">
      已导入：新增 {entry.result.created} 个，更新 {entry.result.updated} 个，保持不变 {entry.result.unchanged} 个{linkCounts(entry.result.links_added, entry.result.links_moved, entry.result.links_removed) ? `；${linkCounts(entry.result.links_added, entry.result.links_moved, entry.result.links_removed)}` : ''}。
    </p>
  {:else if entry.skipped}
    <p class="mb-2 text-sm" role="status">未导入，因为排在它前面的文件失败了。</p>
  {/if}

  {#if plan && !entry.result}
    {#if entry.remembered}
      <p class="mb-2 text-sm">
        已从你上次为这些列使用的映射开始。
        <button type="button" class="underline" onclick={() => entry.useSuggested(userId)} disabled={disabled}>使用建议的映射</button>
      </p>
    {/if}
    <h3 class="mb-2 font-semibold">列</h3>
    <div class="mb-4 overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-zinc-300 dark:border-zinc-700">
          <tr>
            <th scope="col" class="py-2 pr-4">列</th>
            <th scope="col" class="py-2 pr-4">首个值</th>
            <th scope="col" class="py-2">导入到</th>
          </tr>
        </thead>
        <tbody>
          {#each plan.columns as column, i (i)}
            <tr class="border-b border-zinc-200 dark:border-zinc-800">
              <th scope="row" class="py-2 pr-4 font-medium">{column.header || `第 ${i + 1} 列`}</th>
              <td class="max-w-48 truncate py-2 pr-4 text-zinc-600 dark:text-zinc-400" title={column.sample}>{column.sample}</td>
              <td class="py-2">
                <select
                  class="input"
                  aria-label="{column.header || `第 ${i + 1} 列`} 导入到哪里"
                  aria-invalid={!entry.mapping[i] || duplicates.has(entry.mapping[i]!)}
                  bind:value={entry.mapping[i]}
                >
                  <option value="">请选择…</option>
                  <option value={IGNORE}>忽略此列</option>
                  {#each groups as group (group.name)}
                    {#if group.options.length}
                      <optgroup label={group.label}>
                        {#each group.options as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
                      </optgroup>
                    {/if}
                  {/each}
                </select>
                {#if entry.mapping[i] && duplicates.has(entry.mapping[i]!)}
                  <p class="error-text">另一列也映射到这里。</p>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#if entry.hasLinks}
      <div class="mb-4 max-w-prose">
        <label class="flex items-center gap-2 text-sm">
          <input type="checkbox" bind:checked={entry.removeLinks} aria-describedby="remove-links-help-{entry.id}" /> 同时移除没有任何行声明的链接
        </label>
        <p id="remove-links-help-{entry.id}" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
          不勾选时，导入只会添加链接，并在容器之间移动内容。勾选后，会移除文件中那些没有任何行提到的资产链接，这样你编辑过的导出文件就能原样导入回来。
        </p>
      </div>
    {/if}

    {#if session.can('assets.confirm') && (entry.plan?.create ?? 0) > 0}
      <div class="mb-4 max-w-prose">
        <label class="flex items-center gap-2 text-sm">
          <input type="checkbox" bind:checked={entry.confirm} aria-describedby="confirm-help-{entry.id}" /> 确认它新增的资产
        </label>
        <p id="confirm-help-{entry.id}" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
          当资产所属的分类使用审核状态时，导入新增的资产在有人确认之前会保持草稿状态。如果你已经检查过文件，请勾选此项。
        </p>
      </div>
    {/if}

    <h3 class="mb-2 font-semibold">检查</h3>
    {#if !entry.checked}
      <p class="mb-2 text-sm">自上次检查以来，映射已更改。</p>
      <button type="button" class="btn-secondary" onclick={() => entry.preview(true, userId)} disabled={disabled || entry.busy}>
        {entry.busy ? '正在检查…' : '重新检查'}
      </button>
    {:else}
      <p class="mb-2 text-sm" role="status">{summarize(plan)}</p>
      {#if plan.new_people?.length}
        <div class="mb-2 text-sm">
          <p>没有名为 {plan.new_people.map((n) => `“${n}”`).join('、')} 的人员。</p>
          {#if plan.can_add_people}
            <button type="button" class="btn-secondary mt-1" onclick={addPeople} disabled={disabled || adding}>
              {adding ? '正在添加…' : plan.new_people.length === 1 ? '将他们添加为无账号人员' : `将这 ${plan.new_people.length} 人添加为无账号人员`}
            </button>
          {:else}
            <p class="text-zinc-600 dark:text-zinc-400">请修正文件，或请有添加人员权限的人添加他们。</p>
          {/if}
          <ErrorMessage error={addError} />
        </div>
      {/if}
            {#if plan.unknown_categories.length}
        <p class="error-text mb-2">
          以下分类尚不存在；请先创建它们，或修正文件：{plan.unknown_categories.join('、')}。
        </p>
      {/if}
      {#if plan.problem_count}
        <p class="mb-1 text-sm font-medium" id="import-problems-{entry.id}">
          导入前需修正 {plan.problem_count} 个问题：
        </p>
        <ul class="mb-2 list-disc space-y-1 pl-5 text-sm" aria-labelledby="import-problems-{entry.id}">
          {#each plan.problems as p, i (i)}<li>{describeProblem(p)}</li>{/each}
          {#if plan.problem_count > plan.problems.length}
            <li>以及另外 {plan.problem_count - plan.problems.length} 个。</li>
          {/if}
        </ul>
      {/if}
      {#if plan.unresolved}
        <p class="mb-2 max-w-prose text-sm">
          {#if entry.waiting && earlier}
            {plan.unresolved === 1 ? '有一个链接指向的资产尚不存在。' : `${plan.unresolved} 个链接指向的资产尚不存在。`}如果排在它前面的文件会创建这些资产，就可以在它之后导入此文件：每个文件在导入时都会重新检查。
          {:else}
            {plan.unresolved === 1 ? '有一个链接指向的资产尚不存在。' : `${plan.unresolved} 个链接指向的资产尚不存在。`}如果是由另一个文件创建这些资产，请添加该文件并将其排在此文件之前。
          {/if}
        </p>
      {/if}
      {#if plan.link_changes.length}
        <details class="mb-2 text-sm">
          <summary class="cursor-pointer">链接变更</summary>
          <ul class="mt-1 list-disc space-y-1 pl-5">
            {#each plan.link_changes as c, i (i)}<li>{describeLinkChange(c)}</li>{/each}
            {#if entry.linkChanges > plan.link_changes.length}<li>以及另外 {entry.linkChanges - plan.link_changes.length} 个。</li>{/if}
          </ul>
        </details>
      {/if}
    {/if}
  {/if}
</section>
