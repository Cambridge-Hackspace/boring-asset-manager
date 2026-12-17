<script lang="ts">
  import { stack } from '../../lib/stack';
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { Field } from '../../lib/models';
  import { session } from '../../lib/session.svelte';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import FieldForm from './FieldForm.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let fields = $state<Field[]>([]);
  let loading = $state(true);
  let error = $state('');
  let editing = $state<string | null>(null); // a field ID, 'new', or null

  const canManage = $derived(session.can('categories.manage'));

  const typeLabels: Record<Field['validation_type'], string> = {
    text: '文本',
    number: '数字',
    date: '日期',
    url: '网址',
    select: '从列表中选择',
    person: '人员',
  };

  async function load() {
    try {
      fields = (await request<{ fields: Field[] }>('GET', '/fields')).fields ?? [];
      fields.sort((a, b) => a.label.localeCompare(b.label));
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function remove(f: Field) {
    error = '';
    try {
      await request('DELETE', `/fields/${encodeURIComponent(f.id)}`);
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  function saved() {
    editing = null;
    void load();
  }

  function describe(f: Field): string {
    if (f.validation_type === 'person') {
      const parts = [f.options?.multiple ? '可多人' : '单人', ...(f.options?.public ? ['公开'] : [])];
      return parts.join('、');
    }
    if (f.validation_type !== 'select') return '';
    const n = f.options?.choices.length ?? 0;
    return `${n} 个选项`;
  }
</script>

<div class="mb-4 flex flex-wrap items-center justify-between gap-2">
  <div>
    <h1 class="text-2xl font-bold">字段</h1>
    <p class="text-sm text-zinc-600 dark:text-zinc-400">资产可以记录的字段。由分类决定哪些字段适用。</p>
  </div>
  {#if canManage && editing !== 'new'}
    <button type="button" class="btn-primary" onclick={() => (editing = 'new')}>新建字段</button>
  {/if}
</div>

<ErrorMessage {error} />

{#if editing === 'new'}
  <div class="mb-4"><FieldForm onsaved={saved} oncancel={() => (editing = null)} /></div>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载字段…</p>
{:else if fields.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有字段。</p>
{:else}
  <div class="overflow-x-auto">
    <table class="w-full text-left text-sm" use:stack>
      <thead class="border-b border-zinc-300 dark:border-zinc-700">
        <tr>
          <th scope="col" class="py-2 pr-4">标签</th>
          <th scope="col" class="py-2 pr-4">键</th>
          <th scope="col" class="py-2 pr-4">类型</th>
          <th scope="col" class="py-2"><span class="sr-only">操作</span></th>
        </tr>
      </thead>
      <tbody>
        {#each fields as f (f.id)}
          {#if editing === f.id}
            <tr><td colspan="4" class="py-2"><FieldForm field={f} onsaved={saved} oncancel={() => (editing = null)} /></td></tr>
          {:else}
            <tr class="border-b border-zinc-200 dark:border-zinc-800">
              <td class="py-2 pr-4 font-medium">{f.label}</td>
              <td class="py-2 pr-4 font-mono">{f.key}</td>
              <td class="py-2 pr-4">{typeLabels[f.validation_type] ?? f.validation_type} <span class="text-zinc-600 dark:text-zinc-400">{describe(f)}</span></td>
              <td class="py-2 text-right">
                {#if canManage}
                  <span class="inline-flex flex-wrap justify-end gap-2">
                    <button type="button" class="btn-secondary" aria-label="编辑 {f.label}" onclick={() => (editing = f.id)}>编辑</button>
                    <ConfirmButton label="删除" question="删除“{f.label}”及为其记录的所有值？" onconfirm={() => remove(f)} />
                  </span>
                {/if}
              </td>
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
  </div>
{/if}
