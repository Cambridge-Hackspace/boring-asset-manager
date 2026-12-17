<!--
  Asset states (docs/icons.md): the variant each state an asset can be in is
  drawn with. An asset in a state is drawn as <its icon>-<variant> when
  the build draws that, as an icon does that opts into an axis with that
  variant, and as its plain icon otherwise; in several, the worst its icon
  has.
-->
<script lang="ts">
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { drawnIn, iconStateNames, type IconStates } from '../../lib/iconStates';

  interface Props {
    states: IconStates;
    /** The names the build draws. */
    names: string[];
    canManage: boolean;
    onsaved: () => void;
  }
  let { states, names, canManage, onsaved }: Props = $props();

  let variants = $state<Record<string, string>>({});
  let error = $state('');
  let status = $state('');

  $effect(() => {
    variants = { ...states.variants };
  });

  function drawn(state: string): string {
    const these = drawnIn(names, (variants[state] ?? '').trim());
    if (!(variants[state] ?? '').trim()) return '按普通图标绘制。';
    if (!these.length) return '还没有图标使用此变体绘制。';
    const shown = these.slice(0, 3).join(', ') + (these.length > 3 ? ', …' : '');
    return `${these.length} 个图标：${shown}。`;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    const out = Object.fromEntries(states.states.map((st) => [st, (variants[st] ?? '').trim()]));
    try {
      await request('PUT', '/icons/states', { variants: out });
      status = '资产状态已保存。';
      onsaved();
    } catch (err) {
      error = messageOf(err);
    }
  }
</script>

<section class="card max-w-3xl" aria-labelledby="states-heading">
  <h2 id="states-heading" class="text-lg font-semibold">资产状态</h2>
  <p class="mb-3 text-sm text-zinc-600 dark:text-zinc-400">
    处于这些状态之一的资产，在构建中存在对应变体时（例如 <span class="font-mono">switch-down</span>）会以其图标的该变体绘制，否则以
    普通图标绘制。若同时处于多个状态，则显示其图标从上到下拥有的第一个变体。图标通过加入轴来获得变体，例如
    图库中状态徽标所起始的轴。
  </p>
  <form class="space-y-3" onsubmit={save}>
    <div class="grid gap-x-4 gap-y-3 sm:grid-cols-[auto_1fr]">
      {#each states.states as st (st)}
        <label class="text-sm font-medium sm:pt-3" for="state-{st}">{iconStateNames[st]}</label>
        <div>
          <input
            id="state-{st}"
            class="input w-48 font-mono"
            bind:value={variants[st]}
            placeholder="无"
            disabled={!canManage}
            aria-describedby="state-{st}-drawn"
          />
          <p id="state-{st}-drawn" class="mt-0.5 text-xs text-zinc-600 dark:text-zinc-400">{drawn(st)}</p>
        </div>
      {/each}
    </div>
    {#if error}<p role="alert" class="text-sm text-red-700 dark:text-red-400">{error}</p>{/if}
    {#if status}<p role="status" class="text-sm text-green-700 dark:text-green-400">{status}</p>{/if}
    {#if canManage}
      <div class="flex flex-wrap gap-2">
        <button class="btn-primary">保存资产状态</button>
        <button type="button" class="btn-secondary" onclick={() => (variants = { ...states.defaults })}>使用 bam 的默认值</button>
      </div>
    {/if}
  </form>
</section>
