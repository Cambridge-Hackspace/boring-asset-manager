<script lang="ts">
  // A category's review settings (docs/review.md): each its own, or taken
  // from its parent as fields are, with what is in effect beside it.
  import { untrack } from 'svelte';
  import { request } from '../lib/api';
  import { messageOf } from '../lib/errors';
  import type { Category, CategoryReview, ReviewRules } from '../lib/models';
  import { effectiveReview, inheritAll } from '../lib/review';
  import ErrorMessage from './ErrorMessage.svelte';

  let {
    category,
    categories,
    canManage,
    onsaved,
  }: {
    category: Category;
    /** Every category, for what its parent passes down. */
    categories: Category[];
    canManage: boolean;
    onsaved: (c: Category) => void;
  } = $props();

  // Each setting as the form holds it: '' takes the parent's.
  const own = untrack(() => category.review ?? inheritAll);
  let enabled = $state(own.enabled === null ? '' : own.enabled ? 'on' : 'off');
  let months = $state(own.months === null ? '' : String(own.months));
  let onEdit = $state(own.on_edit ?? '');
  let selfVerify = $state(own.self_verify === null ? '' : own.self_verify ? 'yes' : 'no');
  let busy = $state(false);
  let error = $state('');

  // What its parent passes down, and what is in effect as saved.
  const fromParent = $derived<ReviewRules>(
    category.parent_id ? effectiveReview(categories, category.parent_id) : { enabled: false, months: 0, on_edit: 'draft', self_verify: false },
  );
  const inEffect = $derived(category.effective_review ?? effectiveReview(categories, category.id));

  const onOff = (b: boolean) => (b ? '开启' : '关闭');
  const editText = (e: 'draft' | 'keep') => (e === 'draft' ? '退回草稿' : '保持当前状态');
  const yesNo = (b: boolean) => (b ? '允许' : '由他人验证');
  const monthsZh = (months: number) => (months <= 0 ? '不设审核日期' : months === 1 ? '每月' : `每 ${months} 个月`);

  async function save(event: SubmitEvent) {
    event.preventDefault();
    busy = true;
    error = '';
    const body: CategoryReview = {
      enabled: enabled === '' ? null : enabled === 'on',
      months: months === '' ? null : Number(months),
      on_edit: onEdit === '' ? null : (onEdit as 'draft' | 'keep'),
      self_verify: selfVerify === '' ? null : selfVerify === 'yes',
    };
    try {
      const r = await request<{ category: Category }>('PUT', `/categories/${encodeURIComponent(category.id)}/review`, body);
      onsaved(r.category);
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }
</script>

<section class="mt-6 max-w-2xl space-y-3" aria-labelledby="review-heading">
  <h2 id="review-heading" class="text-lg font-semibold">审核</h2>
  <p class="text-sm text-zinc-600 dark:text-zinc-400">
    启用审核状态后，此分类及其下级分类中的资产在有人确认前为草稿，并可由他人验证。每项设置可自行指定，或{category.parent_id ? '继承上级分类' : '使用默认值'}。
  </p>
  <dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1 text-sm" aria-label="当前生效">
    <dt class="text-zinc-600 dark:text-zinc-400">审核状态</dt><dd>{onOff(inEffect.enabled)}</dd>
    {#if inEffect.enabled}
      <dt class="text-zinc-600 dark:text-zinc-400">审核周期</dt><dd>{monthsZh(inEffect.months)}</dd>
      <dt class="text-zinc-600 dark:text-zinc-400">编辑已确认或已验证的资产</dt><dd>{editText(inEffect.on_edit)}</dd>
      <dt class="text-zinc-600 dark:text-zinc-400">确认人可自行验证</dt><dd>{yesNo(inEffect.self_verify)}</dd>
    {/if}
  </dl>
  {#if canManage}
    <form class="card space-y-3" onsubmit={save} aria-label="审核设置">
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="review-enabled">审核状态</label>
          <select id="review-enabled" class="input" bind:value={enabled}>
            <option value="">继承上级（{onOff(fromParent.enabled)}）</option>
            <option value="on">开启</option>
            <option value="off">关闭</option>
          </select>
        </div>
        <div>
          <label class="label" for="review-months">审核周期（月）</label>
          <select id="review-months" class="input" bind:value={months}>
            <option value="">继承上级（{monthsZh(fromParent.months)}）</option>
            <option value="0">不设审核日期</option>
            {#each [1, 3, 6, 12, 24, 36] as m (m)}<option value={String(m)}>{monthsZh(m)}</option>{/each}
            {#if months !== '' && ![0, 1, 3, 6, 12, 24, 36].includes(Number(months))}<option value={months}>{monthsZh(Number(months))}</option>{/if}
          </select>
        </div>
        <div>
          <label class="label" for="review-on-edit">编辑已确认或已验证的资产</label>
          <select id="review-on-edit" class="input" bind:value={onEdit}>
            <option value="">继承上级（{editText(fromParent.on_edit)}）</option>
            <option value="draft">退回草稿</option>
            <option value="keep">保持当前状态</option>
          </select>
        </div>
        <div>
          <label class="label" for="review-self-verify">确认人可自行验证</label>
          <select id="review-self-verify" class="input" bind:value={selfVerify}>
            <option value="">继承上级（{yesNo(fromParent.self_verify)}）</option>
            <option value="no">由他人验证</option>
            <option value="yes">允许</option>
          </select>
        </div>
      </div>
      <ErrorMessage {error} />
      <button type="submit" class="btn-secondary" disabled={busy}>保存审核设置</button>
    </form>
  {/if}
</section>
