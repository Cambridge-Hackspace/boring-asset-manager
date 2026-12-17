<script lang="ts" module>
  import type { HookTrigger } from '../lib/models';

  /** The events about an asset a hook can fire on, as people read them. */
  export const hookEvents: { kind: string; label: string }[] = [
    { kind: 'asset.created', label: '已添加' },
    { kind: 'asset.edited', label: '已编辑' },
    { kind: 'asset.restored', label: '已从归档恢复' },
    { kind: 'asset.quantity_changed', label: '数量发生变化' },
    { kind: 'asset.running_low', label: '库存不足' },
    { kind: 'asset.restocked', label: '已补货' },
    { kind: 'asset.condition_changed', label: '状况发生变化' },
    { kind: 'asset.checked_out', label: '已借出' },
    { kind: 'asset.checked_in', label: '已归还' },
    { kind: 'asset.overdue', label: '借用已逾期' },
    { kind: 'asset.flow_overdue', label: '超过流程设定的期限' },
    { kind: 'asset.label_printed', label: '已打印标签' },
    { kind: 'asset.review_due', label: '到了复核日期' },
  ];

  /** What fires a hook, in a few words, for the list of hooks. */
  export function describeTriggers(triggers: HookTrigger[]): string {
    return triggers
      .map((t) => {
        switch (t.type) {
          case 'button':
            return '按钮';
          case 'event': {
            const names = t.kinds.map((k) => hookEvents.find((e) => e.kind === k)?.label ?? k);
            return `当${names.join('、')}时`;
          }
          case 'schedule':
            return `按定时计划，${t.cron}${t.time_zone ? `（${t.time_zone}）` : '（UTC）'}`;
        }
      })
      .join('; ');
  }
</script>

<script lang="ts">
  import type { Field } from '../lib/models';

  // The triggers of the hook being edited: a button, any number of event
  // triggers, and any number of schedules (docs/hooks.md).
  let { triggers = $bindable(), fields }: { triggers: HookTrigger[]; fields: Field[] } = $props();

  const button = $derived(triggers.some((t) => t.type === 'button'));
  const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';

  function setButton(on: boolean) {
    triggers = on ? [{ type: 'button' }, ...triggers.filter((t) => t.type !== 'button')] : triggers.filter((t) => t.type !== 'button');
  }
  function add(t: HookTrigger) {
    triggers = [...triggers, t];
  }
  function remove(i: number) {
    triggers = triggers.filter((_, j) => j !== i);
  }
  function toggleKind(i: number, kind: string, on: boolean) {
    const t = triggers[i];
    if (t?.type !== 'event') return;
    t.kinds = on ? [...t.kinds, kind] : t.kinds.filter((k) => k !== kind);
  }
</script>

<fieldset class="space-y-3">
  <legend class="label">触发方式</legend>
  <label class="flex items-center gap-2 text-sm">
    <input type="checkbox" checked={button} onchange={(e) => setButton(e.currentTarget.checked)} />
    有人在资产上按下的按钮
  </label>

  {#each triggers as t, i (i)}
    {#if t.type === 'event'}
      <fieldset class="rounded border border-zinc-300 p-3 dark:border-zinc-600">
        <legend class="px-1 text-sm font-semibold">当资产……</legend>
        <div class="grid gap-1 sm:grid-cols-2">
          {#each hookEvents as e (e.kind)}
            <label class="flex items-center gap-2 text-sm">
              <input type="checkbox" checked={t.kinds.includes(e.kind)} onchange={(ev) => toggleKind(i, e.kind, ev.currentTarget.checked)} />
              {e.label}
            </label>
          {/each}
        </div>
        <div class="mt-2 flex flex-wrap items-end gap-2">
          <div>
            <label class="label" for="cond-field-{i}">仅当</label>
            <select
              id="cond-field-{i}"
              class="input"
              value={t.condition?.field ?? ''}
              onchange={(e) => {
                const field = e.currentTarget.value;
                t.condition = field ? { field, equals: t.condition?.equals ?? '' } : null;
              }}
            >
              <option value="">始终</option>
              <option value="condition">它的状况</option>
              {#each fields as f (f.key)}<option value={f.key}>{f.label}</option>{/each}
            </select>
          </div>
          {#if t.condition}
            <div>
              <label class="label" for="cond-value-{i}">为</label>
              {#if t.condition.field === 'condition'}
                <select id="cond-value-{i}" class="input" bind:value={t.condition.equals}>
                  <option value="ok">正常</option>
                  <option value="needs_maintenance">需要维护</option>
                  <option value="out_of_service">停用</option>
                </select>
              {:else}
                <input id="cond-value-{i}" class="input" maxlength="255" bind:value={t.condition.equals} />
              {/if}
            </div>
          {/if}
          <div>
            <label class="label" for="interval-{i}">最短触发间隔（分钟）</label>
            <input
              id="interval-{i}"
              class="input w-28"
              type="number"
              min="0"
              max="10080"
              value={Math.round((t.interval_seconds ?? 0) / 60)}
              oninput={(e) => (t.interval_seconds = Math.max(0, Math.round(Number(e.currentTarget.value) || 0)) * 60)}
            />
          </div>
        </div>
        <button type="button" class="btn-secondary mt-2" onclick={() => remove(i)}>移除这些事件</button>
      </fieldset>
    {:else if t.type === 'schedule'}
      <fieldset class="rounded border border-zinc-300 p-3 dark:border-zinc-600">
        <legend class="px-1 text-sm font-semibold">按定时计划</legend>
        <div class="flex flex-wrap items-end gap-2">
          <div>
            <label class="label" for="cron-{i}">时间</label>
            <input id="cron-{i}" class="input font-mono" required aria-describedby="cron-help-{i}" bind:value={t.cron} />
          </div>
          <div>
            <label class="label" for="zone-{i}">时区</label>
            <input id="zone-{i}" class="input" placeholder="UTC" bind:value={t.time_zone} />
          </div>
        </div>
        <p id="cron-help-{i}" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
          依次为分钟、小时、日、月、星期，与 cron 相同：<code>0 9 * * 1</code> 表示每周一 9:00。
        </p>
        <p class="mt-2 text-sm">只针对提供此钩子的资产中符合以下条件者：</p>
        <div class="flex flex-wrap items-end gap-3">
          <label class="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={t.filter?.running_low ?? false} onchange={(e) => (t.filter = { ...t.filter, running_low: e.currentTarget.checked })} />
            库存不足
          </label>
          <div>
            <label class="label" for="loan-{i}">借用状态</label>
            <select id="loan-{i}" class="input" value={t.filter?.loan ?? ''} onchange={(e) => (t.filter = { ...t.filter, loan: e.currentTarget.value as '' | 'open' | 'overdue' })}>
              <option value="">不限</option>
              <option value="open">借出中</option>
              <option value="overdue">已逾期</option>
            </select>
          </div>
          <div>
            <label class="label" for="condition-{i}">状况为</label>
            <select id="condition-{i}" class="input" value={t.filter?.condition ?? ''} onchange={(e) => (t.filter = { ...t.filter, condition: e.currentTarget.value })}>
              <option value="">任意</option>
              <option value="ok">正常</option>
              <option value="needs_maintenance">需要维护</option>
              <option value="out_of_service">停用</option>
              <option value="problem">任何异常</option>
            </select>
          </div>
        </div>
        <button type="button" class="btn-secondary mt-2" onclick={() => remove(i)}>移除此定时计划</button>
      </fieldset>
    {/if}
  {/each}

  <div class="flex flex-wrap gap-2">
    <button type="button" class="btn-secondary" onclick={() => add({ type: 'event', kinds: [] })}>添加事件</button>
    <button type="button" class="btn-secondary" onclick={() => add({ type: 'schedule', cron: '0 9 * * 1', time_zone: browserZone, filter: {} })}>添加定时计划</button>
  </div>
</fieldset>
