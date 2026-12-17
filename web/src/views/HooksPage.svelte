<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../lib/api';
  import { messageOf } from '../lib/errors';
  import type { AssetHook, Field, HookTrigger } from '../lib/models';
  import ConfirmButton from '../components/ConfirmButton.svelte';
  import DerivedKey from '../components/DerivedKey.svelte';
  import ErrorMessage from '../components/ErrorMessage.svelte';
  import HookTriggers, { describeTriggers } from './HookTriggers.svelte';

  // /hooks: what categories can offer on their assets, such as Identify,
  // fired by a button, by events or on a schedule (docs/hooks.md). Which
  // categories offer them is set on each category's page.
  let { params: _params }: { params: Record<string, string> } = $props();
  let triggers = $state<HookTrigger[]>([{ type: 'button' }]);
  let fields = $state<Field[]>([]);

  let hooks = $state<AssetHook[]>([]);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');
  // The hook being edited: its ID, 'new', or none.
  let editing = $state<string | null>(null);
  let key = $state('');
  let label = $state('');
  let confirm = $state('');
  // The key the hook had when opened: what devices listen for now.
  let had = $state('');
  // Whether it refreshes the displays showing the asset (docs/hooks.md#actions).
  let refreshDisplays = $state(false);

  async function load() {
    try {
      hooks = (await request<{ hooks: AssetHook[] }>('GET', '/hooks')).hooks ?? [];
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  function edit(a?: AssetHook) {
    error = status = '';
    editing = a?.id ?? 'new';
    key = had = a?.key ?? '';
    label = a?.label ?? '';
    confirm = a?.confirm ?? '';
    refreshDisplays = (a?.actions ?? []).includes('refresh_displays');
    triggers = $state.snapshot(a?.triggers ?? [{ type: 'button' }]) as HookTrigger[];
    // Conditions name fields; they are read once, when first needed.
    if (fields.length === 0) void request<{ fields: Field[] }>('GET', '/fields').then((r) => (fields = r.fields ?? []), () => {});
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    if (triggers.length === 0) {
      error = '请选择触发方式：按钮、事件或定时计划。';
      return;
    }
    const body = { key: key.trim(), label, confirm, triggers, actions: refreshDisplays ? ['refresh_displays'] : [] };
    try {
      if (editing === 'new') await request('POST', '/hooks', body);
      else await request('PUT', `/hooks/${encodeURIComponent(editing!)}`, body);
      status = `已保存 ${label.trim()}。`;
      editing = null;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }

  async function remove(a: AssetHook) {
    error = status = '';
    try {
      await request('DELETE', `/hooks/${encodeURIComponent(a.id)}`);
      status = `已删除 ${a.label}。`;
      await load();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<div class="mb-2 flex flex-wrap items-center justify-between gap-2">
  <h1 class="text-2xl font-bold">钩子</h1>
  {#if editing === null}<button type="button" class="btn-primary" onclick={() => edit()}>新建钩子</button>{/if}
</div>
<p class="mb-4 max-w-prose text-sm text-zinc-600 dark:text-zinc-400">
  对资产执行的操作，例如<strong>识别</strong>，会通知正在监听的设备和通知渠道，例如一个会点亮资产所在抽屉的柜子。
  当有人在资产上按下钩子的按钮、资产发生某种变化，或到达定时计划的时间时，钩子就会触发。哪些分类提供每个钩子，请在分类页面中选择。
</p>
<ErrorMessage {error} />
{#if status}<p class="mb-2 text-sm text-green-700 dark:text-green-400" role="status">{status}</p>{/if}

{#if editing !== null}
  <form class="card mb-4 max-w-xl space-y-3" onsubmit={save} aria-label={editing === 'new' ? '新建钩子' : `编辑 ${label}`}>
    <div>
      <label class="label" for="hook-label">名称</label>
      <input id="hook-label" class="input" required maxlength="255" bind:value={label} />
      <!-- Made from the label while new; devices listen for it once saved. -->
      {#key editing}
        <DerivedKey
          id="hook-key"
          bind:value={key}
          from={label}
          follows={editing === 'new'}
          what="设备监听的键"
          lead="设备监听"
          warning={editing === 'new' ? '' : `设备和触发它的流程会以 ${had} 来识别这个钩子：请一并更改它们，否则它们将无法再收到它。`}
          pattern="[a-z][a-z0-9_\-]*"
        />
      {/key}
    </div>
    <div>
      <label class="label" for="hook-confirm">先询问（可选）</label>
      <input id="hook-confirm" class="input" maxlength="255" placeholder="点亮它的抽屉？" bind:value={confirm} />
    </div>
    <HookTriggers bind:triggers {fields} />
    <div>
      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" bind:checked={refreshDisplays} aria-describedby="hook-refresh-help" />
        刷新显示屏
      </label>
      <p id="hook-refresh-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        触发时，让显示该资产或其中物品的电子纸显示屏重新显示它们的标签。连续的一批变更只刷新一次。
        它不能因打印标签而触发，因为每次刷新都会打印标签。
      </p>
    </div>
    <div class="flex gap-2">
      <button type="submit" class="btn-primary">保存钩子</button>
      <button type="button" class="btn-secondary" onclick={() => (editing = null)}>取消</button>
    </div>
  </form>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">正在加载钩子…</p>
{:else if hooks.length === 0}
  <p class="text-sm text-zinc-600 dark:text-zinc-400">还没有钩子。</p>
{:else}
  <ul class="space-y-2">
    {#each hooks as a (a.id)}
      <li class="card flex flex-wrap items-center justify-between gap-2">
        <div>
          <span class="font-semibold">{a.label}</span> <span class="font-mono text-sm text-zinc-600 dark:text-zinc-400">{a.key}</span>
          {#if a.confirm}<span class="block text-sm text-zinc-600 dark:text-zinc-400">会询问：{a.confirm}</span>{/if}
          <span class="block text-sm text-zinc-600 dark:text-zinc-400">{describeTriggers(a.triggers ?? [{ type: 'button' }])}</span>
          {#if (a.actions ?? []).includes('refresh_displays')}<span class="block text-sm text-zinc-600 dark:text-zinc-400">刷新显示屏</span>{/if}
        </div>
        <div class="flex gap-2">
          <button type="button" class="btn-secondary" aria-label="编辑 {a.label}" onclick={() => edit(a)}>编辑</button>
          <ConfirmButton label="删除" confirmLabel="删除 {a.label}" question="删除这个钩子？所有分类都将不再提供它。" onconfirm={() => remove(a)} />
        </div>
      </li>
    {/each}
  </ul>
{/if}
