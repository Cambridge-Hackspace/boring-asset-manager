<script lang="ts">
  // A step as a phone shows it, beside the editor (docs/flows.md): drawn here
  // from its settings, with sample answers where a run would have its own.
  import type { Category, RelationType } from '../../lib/models';
  import { optionLabel, type Progress, type Step } from '../../lib/flows';
  import RunProgress from '../../components/RunProgress.svelte';
  import { kindLabels } from '../../lib/flowEditor';

  let {
    step,
    flowName,
    categories,
    progress = null,
    allCategories = [],
    relationTypes = [],
  }: { step: Step | null; flowName: string; categories: Category[]; progress?: Progress | null; allCategories?: Category[]; relationTypes?: RelationType[] } = $props();

  // A Link step reads from the asset, as its page reads a link.
  const relation = $derived.by(() => {
    const t = relationTypes.find((r) => r.id === step?.relation_type);
    if (!t) return '已关联到';
    return step?.outgoing || t.is_symmetric ? t.name : t.inverse_name;
  });

  const offered = $derived(step?.kind === 'choose_category' && step.categories?.length ? categories.filter((c) => step!.categories!.includes(c.id)) : categories);
</script>

<figure class="mx-auto w-[22rem] max-w-full rounded-[2rem] border-8 border-zinc-800 bg-zinc-50 p-4 text-base shadow dark:bg-zinc-950" aria-label="手机显示效果预览">
  {#if !step}
    <p class="text-zinc-600 dark:text-zinc-400">选择一个步骤查看预览。</p>
  {:else}
    <div class="space-y-3" inert>
      <RunProgress flowName={flowName || '流程'} {progress} />
      <p class="text-2xl font-bold">{step.title || (step.kind === 'done' ? '完成' : step.kind === 'confirm' ? '这样对吗？' : flowName || kindLabels[step.kind])}</p>
      {#if step.text}<p>{step.text}</p>{/if}
      {#if step.kind === 'choose_category'}
        {#if step.fixed}
          <p class="text-sm text-zinc-600 dark:text-zinc-400">始终为 {categories.find((c) => c.id === step!.fixed)?.name}：无需询问。</p>
        {:else}
          {#each offered as c (c.id)}
            <div class="flow-choice"><span class="h-5 w-5 rounded-full" style="background-color: {c.color_hex || '#71717a'}"></span>{c.name}</div>
          {/each}
        {/if}
      {:else if step.kind === 'form'}
        {#each step.questions ?? [] as q, i (i)}
          <div data-question={q.type || 'text'}>
            <span class="label">{q.label || '问题'}{q.required ? ' *' : ''}</span>
            {#if q.type === 'yes_no'}
              <div class="grid grid-cols-2 gap-2"><div class="flow-choice">是</div><div class="flow-choice">否</div></div>
            {:else if q.type === 'choice'}
              {#each q.options ?? [] as o, j (j)}<div class="flow-choice">{optionLabel(o) || '选项'}</div>{/each}
            {:else if q.type === 'photo'}
              <div class="flow-input text-zinc-500">拍照或选择一张照片</div>
            {:else if q.type === 'person'}
              <div class="flow-input text-zinc-500">输入名称…</div>
            {:else if q.type === 'long_text'}
              <div class="flow-input h-24"></div>
            {:else}
              <div class="flow-input text-zinc-500">{q.default || (q.type === 'date' ? '日期' : q.type === 'number' ? '数字' : '')}</div>
            {/if}
            {#if q.help}<p class="mt-1 text-sm text-zinc-600 dark:text-zinc-400">{q.help}</p>{/if}
          </div>
        {/each}
        <div class="flow-button-primary">下一步</div>
      {:else if step.kind === 'find'}
        {#if step.find_by?.includes('scan')}<div><span class="label">它的编号</span><div class="flow-input"></div></div>{/if}
        {#if step.find_by?.includes('search')}<div class="flow-input text-zinc-500">按名称搜索</div>{/if}
        {#if step.find_by?.includes('list')}<div class="flow-choice">这里的物品</div><div class="flow-choice">其他物品</div>{/if}
      {:else if step.kind === 'create'}
        {#if step.location?.mode === 'scan'}<div><span class="label">扫描存放位置</span><div class="flow-input"></div></div>{:else}<p class="text-sm text-zinc-600 dark:text-zinc-400">直接归档为 {step.name || '…'}，无需询问。</p>{/if}
      {:else if step.kind === 'link'}
        {#if step.find}
          {#if step.find.find_by.includes('scan')}<div><span class="label">它的编号</span><div class="flow-input"></div></div>{/if}
          {#if step.find.find_by.includes('search')}<div class="flow-input text-zinc-500">按名称搜索</div>{/if}
          {#if step.find.find_by.includes('list')}<div class="flow-choice">要关联的物品</div><div class="flow-choice">其他物品</div>{/if}
          {#if step.allow_create}
            <div>
              <span class="label">不在列表中？添加到{step.create_category ? ` ${allCategories.find((c) => c.id === step!.create_category)?.name ?? ''}` : ''}</span>
              <div class="flow-input text-zinc-500">名称</div>
            </div>
          {/if}
          {#if step.repeat}
            <p class="text-sm text-zinc-600 dark:text-zinc-400">之后可选择“再添加一个”或“完成”。</p>
          {:else if !step.required}
            <div class="flow-button-secondary">跳过</div>
          {/if}
        {:else}
          <p class="text-sm text-zinc-600 dark:text-zinc-400">无需询问，直接将其关联为你所选物品的“{relation}”关系。</p>
        {/if}
      {:else if step.kind === 'label' || step.kind === 'change' || step.kind === 'set_fields'}
        <p class="text-sm text-zinc-600 dark:text-zinc-400">到达此步骤即完成，无需询问。</p>
      {:else if step.kind === 'confirm'}
        <ul class="list-disc pl-5 text-sm"><li>接下来各步骤将执行的操作</li></ul>
        <div class="flow-button-primary">是，继续</div>
      {:else if step.kind === 'done'}
        <ul class="text-sm"><li>流程已完成的操作</li></ul>
        <div class="flow-button-primary">重新开始</div>
      {/if}
    </div>
  {/if}
</figure>
