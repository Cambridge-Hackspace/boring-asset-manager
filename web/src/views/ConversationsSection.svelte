<script lang="ts">
  // A person's conversations with the assistant beside the page
  // (docs/assistant.md#conversations): theirs alone, kept for a time the
  // instance sets, opened in the panel or deleted here.
  import { onMount } from 'svelte';
  import { messageOf } from '../lib/errors';
  import { assistantApi, panel, type Conversation } from '../lib/assistant.svelte';
  import ConfirmButton from '../components/ConfirmButton.svelte';
  import ErrorMessage from '../components/ErrorMessage.svelte';

  let conversations = $state<Conversation[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let status = $state('');
  const when = (iso: string) => new Date(iso).toLocaleString();

  async function load() {
    try {
      conversations = await assistantApi.conversations();
    } catch {
      // Without the assistant there are none to show.
      conversations = [];
    } finally {
      loaded = true;
    }
  }
  onMount(load);

  async function remove(c: Conversation) {
    error = status = '';
    try {
      await assistantApi.remove(c.id);
      if (panel.conversation === c.id) panel.choose(null);
      status = `已删除 ${c.title}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

{#if loaded && (conversations.length || panel.available)}
  <section class="card space-y-3" aria-labelledby="conversations-heading">
    <h2 id="conversations-heading" class="text-lg font-semibold">与助理的对话</h2>
    <p class="text-sm text-zinc-600 dark:text-zinc-400">
      除你之外没有人能读取它们，包括管理员。每条对话都会在最后一条消息之后的一段时间被删除，删除时间由本实例的保留设置决定。
    </p>
    <ErrorMessage {error} />
    {#if status}<p role="status" class="text-sm">{status}</p>{/if}
    {#if conversations.length}
      <ul class="divide-y divide-zinc-200 dark:divide-zinc-800">
        {#each conversations as c (c.id)}
          <li class="flex flex-wrap items-center justify-between gap-2 py-2">
            <div class="min-w-0">
              <p class="font-medium break-words">{c.title}</p>
              <p class="text-xs text-zinc-600 dark:text-zinc-400">最后更新 {when(c.updated_at)}</p>
            </div>
            <div class="flex flex-wrap gap-2">
              {#if panel.available}<button type="button" class="btn-secondary" onclick={() => panel.show(c.id)}>打开</button>{/if}
              <ConfirmButton label="删除" question="删除这条对话？" onconfirm={() => remove(c)} />
            </div>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="text-sm">还没有对话：请从页眉打开助理开始对话。</p>
    {/if}
  </section>
{/if}
