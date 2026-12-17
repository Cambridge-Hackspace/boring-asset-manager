<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../lib/api';
  import { messageOf } from '../lib/errors';
  import type { RelationType } from '../lib/models';
  import ConfirmButton from '../components/ConfirmButton.svelte';
  import ErrorMessage from '../components/ErrorMessage.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let types = $state<RelationType[]>([]);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');
  // The type being edited: null for none, '' for a new one.
  let editing = $state<string | null>(null);
  let draft = $state({ name: '', inverse_name: '', is_symmetric: false, is_single: false, is_location: false, is_followed: false });

  const inUse = $derived(editing ? (types.find((t) => t.id === editing)?.link_count ?? 0) > 0 : false);

  async function load() {
    try {
      types = (await request<{ relation_types: RelationType[] }>('GET', '/relation-types')).relation_types ?? [];
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  function start(t?: RelationType) {
    error = status = '';
    editing = t?.id ?? '';
    draft = t
      ? { name: t.name, inverse_name: t.inverse_name, is_symmetric: t.is_symmetric, is_single: t.is_single, is_location: t.is_location, is_followed: t.is_followed }
      : { name: '', inverse_name: '', is_symmetric: false, is_single: false, is_location: false, is_followed: false };
  }

  // A symmetric relation has no direction, so it is neither single nor a
  // location; only a single relation can be a location.
  function symmetricChanged() {
    if (draft.is_symmetric) draft.is_single = draft.is_location = false;
  }
  function singleChanged() {
    if (!draft.is_single) draft.is_location = false;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    const body = { ...draft, inverse_name: draft.is_symmetric ? draft.name : draft.inverse_name };
    try {
      if (editing) await request('PUT', `/relation-types/${encodeURIComponent(editing)}`, body);
      else await request('POST', '/relation-types', body);
      status = `已保存 ${draft.name.trim()}。`;
      editing = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function remove(t: RelationType) {
    error = status = '';
    try {
      await request('DELETE', `/relation-types/${encodeURIComponent(t.id)}`);
      status = `已删除 ${t.name}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  function describe(t: RelationType): string {
    if (t.is_symmetric) return `A ${t.name} B，B ${t.name} A。${t.is_followed ? '在图谱和报表中沿多个层级追踪。' : ''}`;
    const parts = [`A ${t.name} B；B ${t.inverse_name} A。`];
    if (t.is_single) parts.push(`B 只能${t.inverse_name}一件资产。`);
    if (t.is_location) parts.push('它表示物品所在的位置。');
    if (t.is_followed) parts.push('在图谱和报表中沿多个层级追踪。');
    return parts.join(' ');
  }
</script>

<div class="mb-4 flex flex-wrap items-center justify-between gap-2">
  <h1 class="text-2xl font-bold">关联类型</h1>
  {#if editing === null}<button type="button" class="btn-primary" onclick={() => start()}>新建关联</button>{/if}
</div>
<p class="mb-4 max-w-2xl text-sm text-zinc-600 dark:text-zinc-400">
  资产之间可以建立关联的方式，例如一个装有螺丝的收纳盒。每条关联从两端的资产来看都应读得通。
</p>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if editing !== null}
  <form class="card mb-6 max-w-2xl space-y-4" onsubmit={save}>
    <h2 class="text-lg font-semibold">{editing ? '编辑关联' : '新建关联'}</h2>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="rel-name">名称（从第一个资产看）</label>
        <input id="rel-name" class="input" required maxlength="64" placeholder="包含" bind:value={draft.name} />
      </div>
      <div>
        <label class="label" for="rel-inverse" class:opacity-50={draft.is_symmetric}>名称（从第二个看）</label>
        <input id="rel-inverse" class="input" maxlength="64" placeholder="被包含于" required={!draft.is_symmetric} disabled={draft.is_symmetric} bind:value={draft.inverse_name} />
      </div>
    </div>
    <fieldset class="space-y-2" aria-describedby={inUse ? 'rel-in-use' : undefined}>
      <legend class="label">它的行为方式</legend>
      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" bind:checked={draft.is_symmetric} disabled={inUse} onchange={symmetricChanged} />
        双向读法相同，例如“与……配合使用”
      </label>
      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" bind:checked={draft.is_single} disabled={inUse || draft.is_symmetric} onchange={singleChanged} />
        第二个资产只能有一个此类关联，再次关联会转移它
      </label>
      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" bind:checked={draft.is_location} disabled={inUse || !draft.is_single} />
        标明物品所在的位置，例如“包含”
      </label>
      {#if inUse}<p id="rel-in-use" class="text-xs text-zinc-600 dark:text-zinc-400">已有链接使用它，因此只能更改它的名称，以及是否沿其追踪。</p>{/if}
    </fieldset>
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={draft.is_followed} />
      沿其链接追踪多个层级，例如“依赖于”：显示在资产的图谱中，也计入报表的统计
    </label>
    <div class="flex gap-2">
      <button type="submit" class="btn-primary">{editing ? '保存关联' : '创建关联'}</button>
      <button type="button" class="btn-secondary" onclick={() => (editing = null)}>取消</button>
    </div>
  </form>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载关联…</p>
{:else}
  <ul class="space-y-3">
    {#each types as t (t.id)}
      <li class="card flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 class="font-semibold">{t.is_symmetric ? t.name : `${t.name} / ${t.inverse_name}`}</h2>
          <p class="text-sm text-zinc-600 dark:text-zinc-400">{describe(t)}</p>
          <p class="text-sm">{t.link_count === 1 ? '1 条关联' : `${t.link_count} 条关联`}。</p>
        </div>
        <span class="inline-flex flex-wrap gap-2">
          <button type="button" class="btn-secondary" aria-label="编辑 {t.name}" onclick={() => start(t)}>编辑</button>
          {#if t.link_count === 0}
            <ConfirmButton label="删除" question="删除 {t.name}？" onconfirm={() => remove(t)} />
          {/if}
        </span>
      </li>
    {/each}
  </ul>
{/if}
