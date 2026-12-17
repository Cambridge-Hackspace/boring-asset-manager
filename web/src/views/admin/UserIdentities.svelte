<!--
  Someone's identities at identity providers, on the Users page
  (docs/access.md#linking-accounts): unlinking one, and linking one by hand,
  by the subject the provider names them by.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Identity, PublicProviders } from '../../lib/models';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  let { userId, email, onclose }: { userId: string; email: string; onclose: () => void } = $props();

  let identities = $state<Identity[]>([]);
  let providers = $state<PublicProviders['providers']>([]);
  let provider = $state('');
  let subject = $state('');
  let error = $state('');
  let status = $state('');

  const path = $derived(`/users/${encodeURIComponent(userId)}/identities`);

  async function load() {
    try {
      const [mine, pub] = await Promise.all([
        request<{ identities: Identity[] }>('GET', path),
        request<PublicProviders>('GET', '/auth/providers/public'),
      ]);
      identities = mine.identities ?? [];
      providers = pub.providers ?? [];
      provider ||= providers[0]?.key ?? '';
    } catch (err) {
      error = messageOf(err);
    }
  }
  onMount(load);

  async function link(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    try {
      await request('POST', path, { provider_key: provider, subject });
      status = `已关联 ${subject}。`;
      subject = '';
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function unlink(i: Identity) {
    error = status = '';
    try {
      await request('DELETE', `${path}/${encodeURIComponent(i.id)}`);
      status = `已取消关联 ${i.provider_name}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<div class="mt-2 space-y-2 rounded border border-zinc-300 p-3 text-left text-sm dark:border-zinc-700" role="group" aria-label="{email} 的身份">
  {#if identities.length}
    <ul class="space-y-1">
      {#each identities as i (i.id)}
        <li class="flex flex-wrap items-center justify-between gap-2">
          <span><strong>{i.provider_name}</strong>: <code class="font-mono break-all">{i.subject}</code>{i.email ? `, ${i.email}` : ''}</span>
          <ConfirmButton label="取消关联" question="取消关联 {email} 的 {i.provider_name} 身份？" onconfirm={() => unlink(i)} />
        </li>
      {/each}
    </ul>
  {:else}
    <p>尚无身份提供商身份。</p>
  {/if}
  {#if providers.length}
    <form class="flex flex-wrap items-end gap-2" onsubmit={link}>
      <div>
        <label class="label" for="idp-{userId}">身份提供商</label>
        <select id="idp-{userId}" class="input w-auto" bind:value={provider}>
          {#each providers as p (p.key)}<option value={p.key}>{p.label}</option>{/each}
        </select>
      </div>
      <div>
        <label class="label" for="subject-{userId}">主体标识</label>
        <input id="subject-{userId}" class="input w-56" required aria-describedby="subject-{userId}-help" bind:value={subject} />
      </div>
      <button type="submit" class="btn-secondary">关联</button>
      <p id="subject-{userId}-help" class="w-full text-xs text-zinc-600 dark:text-zinc-400">
        身份提供商用来标识此人的 ID，例如 OpenID Connect 的 sub：凡以此 ID 登录者，都会以 {email} 的身份登录。
      </p>
    </form>
  {/if}
  <ErrorMessage {error} />
  {#if status}<p class="text-green-700 dark:text-green-400" role="status">{status}</p>{/if}
  <button type="button" class="btn-secondary" onclick={onclose}>关闭</button>
</div>
