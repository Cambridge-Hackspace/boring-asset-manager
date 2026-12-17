<script lang="ts">
  // An asset's review (docs/review.md): its state, when it is next due,
  // who last confirmed it, and the moves the viewer may make; and changes
  // an assistant made, for the viewer to accept or reject.
  import { request, type Method } from '../lib/api';
  import { messageOf } from '../lib/errors';
  import type { AssetWithDetails, AssetReview } from '../lib/models';
  import { actorName } from '../lib/people';
  import { dueText, reviewChip, reviewLabel } from '../lib/review';
  import { session } from '../lib/session.svelte';
  import ErrorMessage from './ErrorMessage.svelte';

  let {
    asset,
    review,
    onchange,
  }: {
    asset: AssetWithDetails;
    review: AssetReview;
    /** Shows the asset as it is after a move or a decision, with what was done. */
    onchange: (a: AssetWithDetails, done: string) => void;
  } = $props();

  const path = $derived(`/assets/${encodeURIComponent(asset.asset.id)}`);
  const archived = $derived(!!asset.asset.archived_at);
  const proposal = $derived(review.proposal);
  const mayConfirm = $derived(!archived && session.canOn(asset.scopes, 'assets.confirm'));
  const mayVerify = $derived(!archived && session.canOn(asset.scopes, 'assets.verify'));
  const mayEdit = $derived(!archived && session.canOn(asset.scopes, 'assets.write'));
  // Someone cannot verify what they confirmed themselves, unless its categories allow it.
  const ownConfirmation = $derived(!!session.user && review.confirmed_by?.id === session.user.id && !review.rules.self_verify);

  let busy = $state(false);
  let error = $state('');
  // Saying why it goes back to draft, or why changes are rejected.
  let writing = $state<'' | 'return' | 'reject'>('');
  let note = $state('');

  async function act(method: Method, url: string, body: unknown, done: string) {
    busy = true;
    error = '';
    try {
      const r = await request<{ asset: AssetWithDetails }>(method, url, body);
      writing = '';
      note = '';
      onchange(r.asset, done);
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  const move = (m: 'confirm' | 'verify' | 'return', done: string) => act('POST', `${path}/review`, { move: m, note }, done);

  function submit(event: SubmitEvent) {
    event.preventDefault();
    if (writing === 'return') void move('return', '已退回草稿。');
    else void act('POST', `${path}/proposal/reject`, { note }, proposal?.new ? '已拒绝；该资产已归档。' : '已拒绝；它已恢复原样。');
  }

  const when = (iso: string) => iso.slice(0, 10);
</script>

<section class="mb-4 space-y-3" aria-label="审核">
  {#if proposal}
    <div class="notice-strong" role="region" aria-label="助理修改">
      <p class="text-sm">
        {#if proposal.new}新增{:else}修改{/if}：通过 {proposal.via || '助手'}{#if proposal.by}，操作人 {actorName(proposal.by, session.user?.id)}{/if}，{when(proposal.updated_at)}。
        {#if !proposal.undoable}这些修改只能接受。{:else if proposal.new}拒绝会归档它。{:else}拒绝会把它恢复原样。{/if}
      </p>
      {#if mayEdit}
        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn-primary" disabled={busy} onclick={() => act('POST', `${path}/proposal/accept`, {}, '已接受。')}>接受</button>
          {#if mayConfirm}
            <button type="button" class="btn-secondary" disabled={busy} onclick={() => act('POST', `${path}/proposal/accept`, { confirm: true }, '已接受并确认。')}>接受并确认</button>
          {/if}
          <a class="btn-secondary" href="{path}/edit">编辑</a>
          {#if proposal.undoable && (!proposal.new || session.canOn(asset.scopes, 'assets.delete'))}
            <button type="button" class="btn-secondary" disabled={busy} onclick={() => ((writing = 'reject'), (note = ''))}>拒绝…</button>
          {/if}
        </div>
      {/if}
    </div>
  {/if}
  <div class="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
    <span class={reviewChip(review.state)} data-review-state={review.state}>{#if review.state === 'verified'}<span aria-hidden="true">✓</span>{/if}{reviewLabel(review.state)}</span>
    {#if review.due_at}
      <span class={review.overdue ? 'font-medium text-red-700 dark:text-red-400' : review.due ? 'font-medium' : 'text-zinc-600 dark:text-zinc-400'}>{dueText(review)}</span>
    {/if}
    {#if review.confirmed_at}
      <span class="text-zinc-600 dark:text-zinc-400">由 {#if review.confirmed_by}{actorName(review.confirmed_by, session.user?.id)}{:else}某人{/if} 于 {when(review.confirmed_at)} 确认</span>
    {/if}
    {#if !proposal}
      <span class="flex flex-wrap gap-2">
        {#if mayConfirm}
          <button type="button" class="btn-secondary" disabled={busy} onclick={() => move('confirm', review.state === 'confirmed' ? '已再次确认。' : '已确认。')}>
            {review.state === 'draft' ? '确认' : '再次确认'}
          </button>
        {/if}
        {#if mayVerify && review.state !== 'draft'}
          <button type="button" class="btn-secondary" disabled={busy || ownConfirmation} title={ownConfirmation ? '由其他人验证你确认的内容' : undefined} onclick={() => move('verify', '已验证。')}>
            {review.state === 'verified' ? '再次验证' : '验证'}
          </button>
          <button type="button" class="btn-secondary" disabled={busy} onclick={() => ((writing = 'return'), (note = ''))}>退回草稿…</button>
        {/if}
      </span>
    {/if}
  </div>
  {#if ownConfirmation && mayVerify && review.state !== 'draft' && !proposal}
    <p class="text-sm text-zinc-600 dark:text-zinc-400">你已确认此项，因此由其他人验证。</p>
  {/if}
  <ErrorMessage {error} />
  {#if writing}
    <form class="card max-w-xl space-y-3" onsubmit={submit} aria-labelledby="review-note-heading">
      <h2 id="review-note-heading" class="text-lg font-semibold">{writing === 'return' ? '退回草稿' : '拒绝修改'}</h2>
      <div>
        <label class="label" for="review-note">{writing === 'return' ? '哪里有问题？' : '原因（可选）'}</label>
        <input id="review-note" class="input" maxlength="1000" required={writing === 'return'} bind:value={note} />
      </div>
      <div class="flex gap-2">
        <button type="submit" class="btn-primary" disabled={busy}>{writing === 'return' ? '退回草稿' : '拒绝'}</button>
        <button type="button" class="btn-secondary" onclick={() => (writing = '')}>取消</button>
      </div>
    </form>
  {/if}
</section>
