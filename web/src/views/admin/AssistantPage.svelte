<!--
  /assistant-settings: the assistant beside the page (docs/assistant.md): its
  provider, key, limits and how long conversations are kept, and the guides
  that start conversations with a purpose.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { assistantApi, panel, type AssistantSettings, type Guide } from '../../lib/assistant.svelte';
  import type { Category, RelationType } from '../../lib/models';
  import CategoryPicker from '../../components/CategoryPicker.svelte';
  import ConfirmButton from '../../components/ConfirmButton.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import PageHeader from '../../components/PageHeader.svelte';

  let { params: _params }: { params: Record<string, string> } = $props();

  let settings = $state<AssistantSettings | null>(null);
  // What the form holds, apart from what was read, so a change shows.
  let form = $state({
    enabled: false,
    provider: 'anthropic',
    endpoint: '',
    model: '',
    name: '',
    max_tokens: 16000,
    max_steps: 20,
    max_tools: 128,
    person_messages: 100,
    person_tokens: 2000000,
    instance_messages: 1000,
    instance_tokens: 20000000,
    keep_days: 30,
  });
  let apiKey = $state('');
  let clearKey = $state(false);
  let acknowledge = $state(false);
  let error = $state('');
  let status = $state('');
  let busy = $state(false);

  let guides = $state<Guide[]>([]);
  let categories = $state<Category[]>([]);
  let linkTypes = $state<RelationType[]>([]);
  let guideError = $state('');
  let guideStatus = $state('');
  // The guide being edited: its address, "new" for a new one, or null.
  let editing = $state<string | null>(null);
  let draft = $state({ slug: '', name: '', purpose: '', enabled: true, category_ids: [] as string[], link_type_ids: [] as string[], questions: '' });

  const fixed = (k: string) => !!settings?.fixed?.[k];
  const turningOn = $derived(!!settings && form.enabled && !settings.enabled);
  // What turning it on means, for the provider and model in the form rather
  // than those saved: the server says it of what it holds.
  const disclosure = $derived.by(() => {
    if (!settings) return '';
    let text = settings.disclosure;
    if (settings.endpoint && form.endpoint) text = text.split(settings.endpoint).join(form.endpoint);
    if (settings.model && form.model) text = text.split(settings.model).join(form.model);
    return text;
  });

  function show(s: AssistantSettings) {
    settings = s;
    const { enabled, provider, endpoint, model, name, max_tokens, max_steps, max_tools, person_messages, person_tokens, instance_messages, instance_tokens, keep_days } = s;
    form = { enabled, provider, endpoint, model, name, max_tokens, max_steps, max_tools, person_messages, person_tokens, instance_messages, instance_tokens, keep_days };
    apiKey = '';
    clearKey = false;
    acknowledge = false;
  }

  async function loadGuides() {
    guides = await assistantApi.guides();
  }

  onMount(async () => {
    try {
      show(await assistantApi.settings());
      const [g, c, r] = await Promise.all([
        assistantApi.guides(),
        request<{ categories: Category[] }>('GET', '/categories'),
        request<{ relation_types: RelationType[] }>('GET', '/relation-types'),
      ]);
      guides = g;
      categories = c.categories ?? [];
      linkTypes = r.relation_types ?? [];
    } catch (err) {
      error = messageOf(err);
    }
  });

  // A provider chosen afresh takes its own address and model, unless they
  // were changed from the last one's.
  function chooseProvider(p: string) {
    if (!settings) return;
    const was = form.provider;
    if (!form.endpoint || form.endpoint === settings.default_endpoints[was]) form.endpoint = settings.default_endpoints[p] ?? '';
    if (!form.model || form.model === settings.default_models[was]) form.model = settings.default_models[p] ?? '';
    form.provider = p;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    busy = true;
    try {
      const body: Record<string, unknown> = { ...form, acknowledge, clear_key: clearKey };
      for (const k of ['max_tokens', 'max_steps', 'max_tools', 'person_messages', 'person_tokens', 'instance_messages', 'instance_tokens', 'keep_days']) {
        body[k] = Number(body[k]);
      }
      if (apiKey.trim()) body.api_key = apiKey.trim();
      show(await assistantApi.saveSettings(body));
      status = '已保存。';
      // The header offers the assistant, or stops, at once.
      void panel.load();
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  function edit(g: Guide | null) {
    guideError = guideStatus = '';
    editing = g ? g.slug : 'new';
    draft = g
      ? { slug: g.slug, name: g.name, purpose: g.purpose, enabled: g.enabled, category_ids: [...g.category_ids], link_type_ids: [...g.link_type_ids], questions: g.questions.join('\n') }
      : { slug: '', name: '', purpose: '', enabled: true, category_ids: [], link_type_ids: [], questions: '' };
  }

  async function saveGuide(event: SubmitEvent) {
    event.preventDefault();
    guideError = guideStatus = '';
    try {
      const g = await assistantApi.saveGuide(editing === 'new' ? null : editing, {
        ...draft,
        questions: draft.questions.split('\n').map((q) => q.trim()).filter(Boolean),
      });
      await loadGuides();
      editing = null;
      guideStatus = `已保存 ${g.name}。`;
    } catch (err) {
      guideError = messageOf(err);
    }
  }

  async function removeGuide(g: Guide) {
    guideError = guideStatus = '';
    try {
      await assistantApi.deleteGuide(g.slug);
      await loadGuides();
      guideStatus = `已删除 ${g.name}。`;
    } catch (err) {
      guideError = messageOf(err);
    }
  }

  type Limit = 'person_messages' | 'person_tokens' | 'instance_messages' | 'instance_tokens' | 'keep_days' | 'max_tokens' | 'max_steps' | 'max_tools';
  const limits: { key: Limit; label: string; hint: string }[] = [
    { key: 'person_messages', label: '每人每天的消息数', hint: '0 表示不限制' },
    { key: 'person_tokens', label: '每人每天的 Token 数', hint: '0 表示不限制' },
    { key: 'instance_messages', label: '所有人每天的消息数', hint: '0 表示不限制' },
    { key: 'instance_tokens', label: '所有人每天的 Token 数', hint: '0 表示不限制' },
    { key: 'keep_days', label: '保留对话天数', hint: '自最后一条消息起' },
    { key: 'max_tokens', label: '每条回复的最大 Token 数', hint: '' },
    { key: 'max_steps', label: '每条消息的最大步数', hint: '对模型的调用次数' },
    { key: 'max_tools', label: '提供的最大工具数', hint: '0 表示该用户可使用的全部工具' },
  ];
</script>

<PageHeader title="助手" lede="每个页面旁边的助手，以登录者的身份使用 BAM! 自己的工具。拥有 Use the assistant 权限的人可以看到它。" />

<section class="card mb-6 max-w-3xl space-y-4" aria-labelledby="assistant-model-heading">
  <h2 id="assistant-model-heading" class="text-lg font-semibold">模型</h2>
  <ErrorMessage {error} />
  {#if settings}
    <form class="space-y-4" onsubmit={save}>
      <label class="flex items-start gap-2 text-sm">
        <input class="mt-1" type="checkbox" bind:checked={form.enabled} disabled={fixed('enabled')} />
        <span>助手已开启{#if fixed('enabled')}（在配置中设置）{/if}</span>
      </label>
      {#if turningOn}
        <div class="notice-strong block space-y-2" role="note">
          <p class="text-sm">{disclosure}</p>
          <label class="flex items-start gap-2 text-sm">
            <input class="mt-1" type="checkbox" bind:checked={acknowledge} required />
            <span>我已阅读此说明，这里的人可能会知晓</span>
          </label>
        </div>
      {/if}
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="assistant-provider">提供商</label>
          <select id="assistant-provider" class="input" value={form.provider} disabled={fixed('provider')} onchange={(e) => chooseProvider((e.currentTarget as HTMLSelectElement).value)}>
            <option value="anthropic">Anthropic（Messages API）</option>
            <option value="openai">带工具的聊天补全（OpenAI 及兼容接口）</option>
          </select>
          {#if fixed('provider')}<p class="text-xs text-zinc-600 dark:text-zinc-400">在配置中设置</p>{/if}
        </div>
        <div>
          <label class="label" for="assistant-name">名称</label>
          <input id="assistant-name" class="input" bind:value={form.name} disabled={fixed('name')} maxlength="255" />
          {#if fixed('name')}<p class="text-xs text-zinc-600 dark:text-zinc-400">在配置中设置</p>{/if}
        </div>
        <div>
          <label class="label" for="assistant-endpoint">端点</label>
          <input id="assistant-endpoint" class="input" type="url" bind:value={form.endpoint} disabled={fixed('endpoint')} />
          {#if fixed('endpoint')}<p class="text-xs text-zinc-600 dark:text-zinc-400">在配置中设置</p>{/if}
        </div>
        <div>
          <label class="label" for="assistant-model">模型</label>
          <input id="assistant-model" class="input" bind:value={form.model} disabled={fixed('model')} />
          {#if fixed('model')}<p class="text-xs text-zinc-600 dark:text-zinc-400">在配置中设置</p>{/if}
        </div>
        <div class="sm:col-span-2">
          <label class="label" for="assistant-key">密钥</label>
          <input
            id="assistant-key"
            class="input"
            type="password"
            autocomplete="off"
            bind:value={apiKey}
            disabled={fixed('api_key') || clearKey}
            placeholder={settings.key_set ? '已设置密钥：留空以保留' : '未设置'}
          />
          <p class="text-xs text-zinc-600 dark:text-zinc-400">
            {#if fixed('api_key')}在配置中设置。{:else if settings.key_set}已设置密钥。此后不会再次显示。{:else}在此填写，之后不会再次显示。{/if}
          </p>
          {#if settings.key_set && !fixed('api_key')}
            <label class="mt-1 flex items-start gap-2 text-sm">
              <input class="mt-1" type="checkbox" bind:checked={clearKey} />
              <span>移除密钥</span>
            </label>
          {/if}
        </div>
      </div>
      <fieldset class="grid gap-3 sm:grid-cols-2">
        <legend class="mb-2 text-sm font-semibold">限制</legend>
        {#each limits as l (l.key)}
          <div>
            <label class="label" for="assistant-{l.key}">{l.label}</label>
            <input id="assistant-{l.key}" class="input" type="number" min="0" bind:value={form[l.key]} disabled={fixed(l.key)} />
            <p class="text-xs text-zinc-600 dark:text-zinc-400">{fixed(l.key) ? '在配置中设置' : l.hint}</p>
          </div>
        {/each}
      </fieldset>
      <div class="flex flex-wrap items-center gap-3">
        <button type="submit" class="btn-primary" disabled={busy}>保存</button>
        {#if status}<p role="status" class="text-sm text-green-700 dark:text-green-400">{status}</p>{/if}
      </div>
    </form>
  {:else if !error}
    <p class="text-sm" role="status">正在加载…</p>
  {/if}
</section>

<section class="card max-w-3xl space-y-4" aria-labelledby="guides-heading">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <h2 id="guides-heading" class="text-lg font-semibold">指南</h2>
    {#if editing === null}<button type="button" class="btn-secondary" onclick={() => edit(null)}>新建指南</button>{/if}
  </div>
  <p class="text-sm text-zinc-600 dark:text-zinc-400">
    指南会围绕一个目的发起对话，例如记录某个区域的设备，并确保其中的问题都得到回答。
  </p>
  <ErrorMessage error={guideError} />
  {#if guideStatus}<p role="status" class="text-sm text-green-700 dark:text-green-400">{guideStatus}</p>{/if}

  {#if editing !== null}
    <form class="space-y-3 rounded border border-zinc-300 p-3 dark:border-zinc-700" onsubmit={saveGuide} aria-label={editing === 'new' ? '新建指南' : '编辑指南'}>
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="guide-name">名称</label>
          <input id="guide-name" class="input" bind:value={draft.name} required maxlength="255" />
        </div>
        <div>
          <label class="label" for="guide-slug">地址</label>
          <input id="guide-slug" class="input font-mono" bind:value={draft.slug} required pattern="[a-z0-9][a-z0-9_\-]*" maxlength="64" />
          <p class="text-xs text-zinc-600 dark:text-zinc-400">位于 /g/{draft.slug || '…'}：小写字母、数字、- 和 _</p>
        </div>
      </div>
      <div>
        <label class="label" for="guide-purpose">目的</label>
        <textarea id="guide-purpose" class="input" rows="4" bind:value={draft.purpose} required maxlength="4000"></textarea>
      </div>
      <CategoryPicker id="guide-categories" label="适用的分类" {categories} bind:value={draft.category_ids} />
      {#if linkTypes.length}
        <fieldset>
          <legend class="label">适用的链接类型</legend>
          <div class="flex flex-wrap gap-x-4">
            {#each linkTypes as t (t.id)}
              <label class="flex min-h-11 items-center gap-2 text-sm">
                <input type="checkbox" value={t.id} bind:group={draft.link_type_ids} />
                {t.name}
              </label>
            {/each}
          </div>
        </fieldset>
      {/if}
      <div>
        <label class="label" for="guide-questions">要回答的问题，每行一个</label>
        <textarea id="guide-questions" class="input" rows="4" bind:value={draft.questions}></textarea>
      </div>
      <label class="flex items-start gap-2 text-sm">
        <input class="mt-1" type="checkbox" bind:checked={draft.enabled} />
        <span>向使用助手的人提供</span>
      </label>
      <div class="flex flex-wrap gap-2">
        <button type="submit" class="btn-secondary">保存指南</button>
        <button type="button" class="btn-secondary" onclick={() => (editing = null)}>取消</button>
      </div>
    </form>
  {/if}

  {#if guides.length}
    <ul class="divide-y divide-zinc-200 dark:divide-zinc-800">
      {#each guides as g (g.id)}
        <li class="flex flex-wrap items-center justify-between gap-2 py-2">
          <div class="min-w-0">
            <p class="font-medium">{g.name}{#if !g.enabled}<span class="chip-muted ml-2">已关闭</span>{/if}</p>
            <p class="text-xs text-zinc-600 dark:text-zinc-400">{g.questions.length} 个问题 · /g/{g.slug}</p>
          </div>
          <div class="flex flex-wrap gap-2">
            <a class="btn-secondary" href="/g/{encodeURIComponent(g.slug)}">打开</a>
            <a class="btn-secondary" href="/assistant/guides/{encodeURIComponent(g.slug)}/poster">海报</a>
            <button type="button" class="btn-secondary" onclick={() => edit(g)}>编辑</button>
            <ConfirmButton label="删除" question="删除指南 {g.name}？" onconfirm={() => removeGuide(g)} />
          </div>
        </li>
      {/each}
    </ul>
  {:else if editing === null}
    <p class="text-sm">尚无指南。</p>
  {/if}
</section>
