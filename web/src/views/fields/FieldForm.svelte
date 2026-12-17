<script lang="ts">
  import { untrack } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { fieldTypes, type Field, type FieldType, type SelectChoice } from '../../lib/models';
  import { valueFrom } from '../../lib/keys';
  import DerivedKey from '../../components/DerivedKey.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';

  // Creates a field, or edits one when field is given. The key cannot change.
  let { field, onsaved, oncancel }: { field?: Field; onsaved: (f: Field) => void; oncancel: () => void } = $props();

  const typeLabels: Record<FieldType, string> = {
    text: '文本',
    number: '数字',
    date: '日期',
    url: '网址',
    select: '从列表中选择',
    person: '人员',
  };

  // Copied from the field once: the form edits its own state.
  const initial = untrack(() => $state.snapshot(field));
  let key = $state(initial?.key ?? '');
  let label = $state(initial?.label ?? '');
  let type = $state<FieldType>(initial?.validation_type ?? 'text');
  // Each choice by a number of its own, so removing one leaves the others
  // as they were. A choice's value is made from its label (#171), but only
  // a new one's: the values assets already hold never change by themselves.
  type Choice = SelectChoice & { n: number; stored: boolean };
  let nextChoice = 0;
  const choice = (c: SelectChoice, stored: boolean): Choice => ({ ...c, n: nextChoice++, stored });
  let choices = $state<Choice[]>(initial?.options?.choices.map((c) => choice(c, true)) ?? [choice({ label: '', value: '' }, false)]);
  // Values two choices share, which the server refuses.
  const shared = $derived([...new Set(choices.map((c) => c.value.trim()).filter((v, i, all) => v && all.indexOf(v) !== i))]);
  let defaultChoice = $state(initial?.options?.default ?? '');
  // A person field's options (docs/data-model.md#person-fields).
  let multiple = $state(Boolean(initial?.options?.multiple));
  let isPublic = $state(Boolean(initial?.options?.public));
  let error = $state('');
  let busy = $state(false);

  const idPrefix = `field-${initial?.id ?? 'new'}`;

  // Suggests a key from the label while creating, until the key is edited.
  let keyEdited = $state(Boolean(initial));
  $effect(() => {
    if (!keyEdited) key = label.toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '');
  });

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    busy = true;
    const options =
      type === 'select'
        ? { choices: choices.filter((c) => c.label.trim() || c.value.trim()).map((c) => ({ label: c.label, value: c.value })), default: defaultChoice || null }
        : type === 'person'
          ? { ...(multiple ? { multiple: true } : {}), ...(isPublic ? { public: true } : {}) }
          : undefined;
    try {
      const body = { label, validation_type: type, options };
      const res = initial
        ? await request<{ field: Field }>('PUT', `/fields/${encodeURIComponent(initial.id)}`, body)
        : await request<{ field: Field }>('POST', '/fields', { ...body, key });
      onsaved(res.field);
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }
</script>

<form class="card space-y-4" onsubmit={save}>
  <h2 class="text-lg font-semibold">{initial ? `编辑“${initial.label}”` : '新建字段'}</h2>
  <div class="grid gap-4 sm:grid-cols-3">
    <div>
      <label class="label" for="{idPrefix}-label">标签</label>
      <input id="{idPrefix}-label" class="input" required bind:value={label} />
    </div>
    <div>
      <label class="label" for="{idPrefix}-key">键</label>
      <input
        id="{idPrefix}-key"
        class="input font-mono"
        required
        pattern="[a-z0-9_]+"
        disabled={Boolean(initial)}
        aria-describedby="{idPrefix}-key-help"
        bind:value={key}
        oninput={() => (keyEdited = true)}
      />
      <p id="{idPrefix}-key-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        {initial ? '字段创建后无法更改键。' : '小写字母、数字和下划线。用于标签绑定。'}
      </p>
    </div>
    <div>
      <label class="label" for="{idPrefix}-type">类型</label>
      <select id="{idPrefix}-type" class="input" bind:value={type}>
        {#each fieldTypes as t (t)}
          <option value={t}>{typeLabels[t]}</option>
        {/each}
      </select>
    </div>
  </div>

  {#if type === 'select'}
    <fieldset class="space-y-2">
      <legend class="label">选项</legend>
      {#each choices as c, i (c.n)}
        <div class="flex flex-wrap items-start gap-2">
          <div class="flex-1">
            <label class="sr-only" for="{idPrefix}-choice-{c.n}-label">选项 {i + 1}</label>
            <input id="{idPrefix}-choice-{c.n}-label" class="input" placeholder="标签" bind:value={c.label} />
            <DerivedKey
              id="{idPrefix}-choice-{c.n}-value"
              bind:value={c.value}
              from={c.label}
              follows={!c.stored}
              derive={valueFrom}
              what="选项 {i + 1} 的值"
              lead="存储为"
              warning={c.stored ? '仍保留旧值的资产会继续保留该值，它将不再匹配任何选项。' : ''}
              maxlength={255}
            />
          </div>
          <button type="button" class="btn-secondary" aria-label="删除选项 {i + 1}" onclick={() => choices.splice(i, 1)}>删除</button>
        </div>
      {/each}
      {#each shared as v (v)}<p class="error-text text-sm">两个选项都存储为 <span class="font-mono">{v}</span>：请修改其中一个。</p>{/each}
      <button type="button" class="btn-secondary" onclick={() => choices.push(choice({ label: '', value: '' }, false))}>添加选项</button>
      <div class="max-w-xs">
        <label class="label" for="{idPrefix}-default">默认值</label>
        <select id="{idPrefix}-default" class="input" bind:value={defaultChoice}>
          <option value="">无</option>
          {#each choices.filter((c) => c.value) as c (c.n)}
            <option value={c.value}>{c.label || c.value}</option>
          {/each}
        </select>
      </div>
    </fieldset>
  {/if}

  {#if type === 'person'}
    <fieldset class="space-y-2">
      <legend class="label">人员</legend>
      <label class="flex items-start gap-2">
        <input type="checkbox" class="mt-1" bind:checked={multiple} />
        <span>可多人 <span class="block text-xs text-zinc-600 dark:text-zinc-400">未勾选时只记录一个人。</span></span>
      </label>
      <label class="flex items-start gap-2">
        <input type="checkbox" class="mt-1" bind:checked={isPublic} />
        <span
          >公开 <span class="block text-xs text-zinc-600 dark:text-zinc-400"
            >姓名会显示给所有能查看该资产的人，包括未登录用户，就像“询问此资产”字段一样。未勾选时，只有能看到该人员的人才能看到姓名。</span
          ></span
        >
      </label>
    </fieldset>
  {/if}

  <ErrorMessage {error} />
  <div class="flex gap-2">
    <button type="submit" class="btn-primary" disabled={busy}>{initial ? '保存' : '创建字段'}</button>
    <button type="button" class="btn-secondary" onclick={oncancel}>取消</button>
  </div>
</form>
