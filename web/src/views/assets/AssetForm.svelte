<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { ApiError, request } from '../../lib/api';
  import { assetPayload, type AssetCopy, type CopiedLink, errorTarget, inputType, keptValues, placeLink, placeOf, stockDraft, type StockDraft } from '../../lib/assets';
  import { messageOf } from '../../lib/errors';
  import { nfcAvailable, readTagSerial } from '../../lib/nfc';
  import { attachmentUrl, UNCATEGORIZED, type Attachment, type AssetWithDetails, type Category, type EffectiveField, type Field, type GeneratorInfo, type PurchaseRequest, type RelationType, type Vendor } from '../../lib/models';
  import { navigate, router } from '../../lib/router.svelte';
  import { session } from '../../lib/session.svelte';
  import { addToSpool, queueNewLabels, rememberQueueNewLabels } from '../../lib/spool';
  import { flattenTree } from '../../lib/tree';
  import { iconset } from '../../lib/iconset.svelte';
  import CategoryBadge from '../../components/CategoryBadge.svelte';
  import IconPicker from '../../components/IconPicker.svelte';
  import IsoIcon from '../../components/IsoIcon.svelte';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import LocationPicker from '../../components/LocationPicker.svelte';
  import PersonPicker from '../../components/PersonPicker.svelte';
  import { currencies, priceProblem, purchaseRequest } from '../../lib/purchases';
  import { usesReview } from '../../lib/review';

  // /assets/new and /assets/:id/edit
  let { params }: { params: Record<string, string> } = $props();
  const id = untrack(() => params.id ?? '');
  const isNew = !id;
  // Where a new asset starts from (docs/data-model.md): ?like=<id>, an asset like
  // that one; ?in=<id>, in that one; ?category=<id>, in that category; and
  // ?link=<type id>:<out|in>&to=<id>, linked to that one, read from the new
  // asset. They combine.
  const start = (key: string) => (isNew ? (untrack(() => router.query.get(key)) ?? '') : '');
  const like = start('like');
  const startIn = start('in');
  const startCategory = start('category');
  const [startType = '', startDir = ''] = start('link').split(':');
  const startTo = start('to');
  // Cancel goes back to where it was started from.
  const backTo = like || startIn || startTo;
  const cancelTo = !isNew
    ? `/assets/${encodeURIComponent(id)}`
    : backTo
      ? `/assets/${encodeURIComponent(backTo)}`
      : startCategory
        ? `/categories/${encodeURIComponent(startCategory)}`
        : '/assets';

  let categories = $state<Category[]>([]);
  let generators = $state<GeneratorInfo[]>([]);
  let effective = $state<EffectiveField[]>([]);
  let original = $state<AssetWithDetails | null>(null);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let errorFor = $state<string | null>(null);

  let name = $state('');
  let categoryIds = $state<string[]>([]);
  let codes = $state<Record<string, string>>({});
  let values = $state<Record<string, string>>({});
  let stock = $state<StockDraft>(stockDraft(null));
  // Its own icon (docs/icons.md); '' for its categories'.
  let ownIcon = $state('');
  let pickingIcon = $state(false);
  // its own label icon (docs/icons.md), drawn on its labels in place of its categories'
  let ownLabelIcon = $state('');
  let pickingLabelIcon = $state(false);
  // Where it is: the asset it is in (docs/stock-and-lending.md).
  let relationTypes = $state<RelationType[]>([]);
  let place = $state<{ id: string; name: string } | null>(null);
  // Links to make once it is created, each unless unticked: a copy's, as
  // its original has them, or the one it was started from.
  let startLinks = $state<(CopiedLink & { keep: boolean })[]>([]);
  let likeName = $state('');
  // A copy's attachments, its photos among them, copied once it is created unless unticked.
  let likeFiles = $state<Attachment[]>([]);
  let copyFiles = $state(true);
  const likeImages = $derived(likeFiles.filter((a) => a.kind === 'image'));
  const allImages = $derived(likeImages.length === likeFiles.length);
  // Where it came from (docs/data-model.md#purchases), which a copy does not
  // take: the vendors to choose from, and its attachments, one of which is
  // its invoice.
  let purchase = $state<PurchaseRequest>(purchaseRequest(undefined));
  let pricesHidden = $state(false);
  let vendors = $state<Vendor[]>([]);
  let ownFiles = $state<Attachment[]>([]);
  const hasPurchaseDraft = $derived(Object.values(purchase).some((v) => v.trim() !== ''));
  // Suggesting codes, and why one could not be.
  let codeNotes = $state<Record<string, string>>({});
  // Listening for an NFC tag to fill its code, while it is.
  let tagListening = $state<AbortController | null>(null);
  const canReadTags = nfcAvailable();
  // New assets' labels join the print queue (docs/printing.md), as each person last chose.
  const canSpool = isNew && session.canEverywhere('labels.print');
  // Where its categories use review states (docs/review.md), it is a draft
  // unless whoever adds it may confirm it and chooses to.
  let confirmIt = $state(false);
  const mayConfirm = $derived(isNew && session.can('assets.confirm') && usesReview(categories, categoryIds));
  let queueLabel = $state(canSpool && queueNewLabels(session.user?.id ?? ''));

  const tree = $derived(flattenTree(categories.filter((c) => c.id !== UNCATEGORIZED)));
  // Every field, to name values kept from former categories by their labels.
  let allFields = $state<Field[]>([]);
  const kept = $derived(original ? keptValues(original.field_values, effective, allFields) : []);

  // The icon its categories give it, as near as the form can tell: the
  // deepest chosen category drawn with one, and the category above it
  // whose icon that is (names are unique, so a category inherits exactly
  // when it shows its parent's). The server settles ties.
  $effect(() => {
    void iconset.load();
  });
  function fromCategories(shown: Record<string, string>) {
    const rows = tree.filter((r) => categoryIds.includes(r.category.id) && shown[r.category.id]);
    const deepest = rows.reduce<(typeof rows)[number] | undefined>((best, r) => (!best || r.depth > best.depth ? r : best), undefined);
    if (!deepest) return null;
    const name = shown[deepest.category.id]!;
    let from = deepest.category;
    for (let up = categories.find((c) => c.id === from.parent_id); up && shown[up.id] === name; up = categories.find((c) => c.id === up!.parent_id)) from = up;
    return { category: from, name };
  }
  const categoryIcon = $derived(fromCategories(iconset.categories));
  const shownIcon = $derived(ownIcon ? iconset.named(ownIcon) : categoryIcon ? iconset.named(categoryIcon.name) : undefined);
  // on labels: its own label icon, its own icon, its categories' label icon, their icon
  const categoryLabelIcon = $derived(fromCategories(iconset.labelCategories));
  const labelIconName = $derived(ownLabelIcon || ownIcon || categoryLabelIcon?.name || '');
  const shownLabelIcon = $derived(labelIconName ? iconset.named(labelIconName) : undefined);
  const iconColor = $derived(
    tree.filter((r) => categoryIds.includes(r.category.id)).reduce<(typeof tree)[number] | undefined>((best, r) => (!best || r.depth > best.depth ? r : best), undefined)?.category.color_hex ?? '',
  );

  onMount(async () => {
    try {
      const [cats, gens, types] = await Promise.all([
        request<{ categories: Category[] }>('GET', '/categories'),
        request<{ generators: GeneratorInfo[] }>('GET', '/generators'),
        request<{ relation_types: RelationType[] }>('GET', '/relation-types'),
      ]);
      categories = cats.categories ?? [];
      generators = gens.generators ?? [];
      relationTypes = types.relation_types ?? [];
      vendors = await request<{ vendors: Vendor[] }>('GET', '/vendors').then((r) => r.vendors ?? [], () => []);
      if (!isNew) {
        const a = (await request<{ asset: AssetWithDetails }>('GET', `/assets/${encodeURIComponent(id)}`)).asset;
        original = a;
        name = a.asset.name;
        categoryIds = a.categories.map((c) => c.id).filter((c) => c !== UNCATEGORIZED);
        codes = Object.fromEntries(a.generator_keys.map((k) => [k.generator_type, k.assigned_code]));
        values = { ...a.field_values };
        stock = stockDraft(a.asset.stock);
        ownIcon = a.asset.icon_name ?? '';
        ownLabelIcon = a.asset.label_icon_name ?? '';
        place = placeOf(a);
        purchase = purchaseRequest(a.purchase);
        pricesHidden = !!a.purchase?.prices_hidden;
        ownFiles = await request<{ attachments: Attachment[] }>('GET', `/assets/${encodeURIComponent(id)}/attachments`).then((r) => r.attachments ?? [], () => []);
        // Without them, kept values are named by their keys.
        if (Object.keys(a.field_values).length) void request<{ fields: Field[] }>('GET', '/fields').then((r) => (allFields = r.fields ?? []), () => {});
      } else if (like) {
        const [c, of, files] = await Promise.all([
          request<{ copy: AssetCopy }>('GET', `/assets/${encodeURIComponent(like)}/copy`),
          request<{ asset: AssetWithDetails }>('GET', `/assets/${encodeURIComponent(like)}`),
          request<{ attachments: Attachment[] }>('GET', `/assets/${encodeURIComponent(like)}/attachments`).catch(() => ({ attachments: [] })),
        ]);
        const copy = c.copy;
        likeName = of.asset.asset.name;
        likeFiles = files.attachments ?? [];
        name = copy.name;
        categoryIds = copy.category_ids;
        codes = Object.fromEntries(copy.generator_keys.map((k) => [k.generator_type, k.assigned_code]));
        values = { ...copy.field_values };
        ownIcon = copy.icon_name ?? '';
        stock = copy.stock
          ? { counted: true, quantity: copy.stock.quantity ?? 0, unit: copy.stock.unit, threshold: copy.stock.low_stock_threshold }
          : stockDraft(null);
        // Where it is goes in Where is it?; the rest are listed to keep or not.
        const located = copy.links.find((l) => l.is_location && !l.outgoing && l.type_id === relationTypes.find((t) => t.is_location)?.id);
        place = located ? located.asset : null;
        startLinks = copy.links.filter((l) => l !== located).map((l) => ({ ...l, keep: true }));
      }
      if (isNew) await startFrom();
      await resolveFields();
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
  });

  // Fills in where a new asset was started from, other than like.
  async function startFrom() {
    const named = async (assetId: string) => {
      const a = (await request<{ asset: AssetWithDetails }>('GET', `/assets/${encodeURIComponent(assetId)}`)).asset.asset;
      return { id: a.id, name: a.name };
    };
    if (startCategory && categories.some((c) => c.id === startCategory) && !categoryIds.includes(startCategory)) {
      categoryIds = [...categoryIds, startCategory];
    }
    if (startIn) place = await named(startIn);
    const t = relationTypes.find((r) => r.id === startType);
    if (t && startTo && (startDir === 'out' || startDir === 'in')) {
      const other = await named(startTo);
      const outgoing = t.is_symmetric || startDir === 'out';
      if (t.is_location && !outgoing) place = other;
      else startLinks = [...startLinks, { type_id: t.id, label: outgoing ? t.name : t.inverse_name, asset: other, outgoing, is_location: t.is_location, keep: true }];
    }
  }

  // The fields depend on the chosen categories; ask the server, which owns
  // the inheritance rules.
  let resolving = 0;
  async function resolveFields() {
    const ticket = ++resolving;
    try {
      const res = await request<{ fields: EffectiveField[] }>('POST', '/categories/effective-fields', { category_ids: categoryIds });
      if (ticket === resolving) effective = res.fields ?? [];
    } catch (err) {
      if (ticket === resolving) error = messageOf(err);
    }
  }

  function toggleCategory(catId: string, checked: boolean) {
    categoryIds = checked ? [...categoryIds, catId] : categoryIds.filter((c) => c !== catId);
    void resolveFields();
  }

  const locationType = $derived(relationTypes.find((t) => t.is_location));
  const hasCodes = $derived(Object.values(codes).some((c) => c?.trim()));

  async function nextCode(genType: string) {
    codeNotes = { ...codeNotes, [genType]: '' };
    try {
      const { code } = await request<{ code: string }>('GET', `/generators/${encodeURIComponent(genType)}/next-code`);
      if (code) codes[genType] = code;
      else codeNotes = { ...codeNotes, [genType]: 'No code of this type ends in a number yet: type the first, such as HS-001, and the next follow it.' };
    } catch (err) {
      codeNotes = { ...codeNotes, [genType]: messageOf(err) };
    }
  }

  // Fills the NFC tag code from a tag held to the phone.
  async function addTag(genType: string) {
    if (tagListening) {
      tagListening.abort();
      return;
    }
    const stop = new AbortController();
    tagListening = stop;
    codeNotes = { ...codeNotes, [genType]: 'Hold the tag to the back of the phone.' };
    try {
      codes[genType] = await readTagSerial(stop.signal);
      codeNotes = { ...codeNotes, [genType]: '' };
    } catch (err) {
      codeNotes = { ...codeNotes, [genType]: stop.signal.aborted ? '' : messageOf(err) };
    } finally {
      if (tagListening === stop) tagListening = null;
    }
  }

  // Puts the asset where it was said to be, if that changed.
  async function placeIt(saved: AssetWithDetails) {
    const was = placeOf(saved);
    if ((was?.id ?? null) === (place?.id ?? null) || !locationType) return;
    const path = `/assets/${encodeURIComponent(saved.asset.id)}/links`;
    if (place) {
      await request('POST', path, { type_id: locationType.id, asset_id: place.id, outgoing: false });
    } else {
      const link = placeLink(saved, relationTypes);
      if (link) await request('DELETE', `${path}/${encodeURIComponent(link.id)}`);
    }
  }

  // Save and add another: the form stays as it was, for the next one like
  // it, but for its codes, which go on to the next in each one's series.
  let made = $state<{ id: string; name: string }[]>([]);
  let nameInput: HTMLInputElement | undefined = $state();
  async function another(saved: AssetWithDetails) {
    made = [...made, { id: saved.asset.id, name: saved.asset.name }];
    const had = Object.entries(codes).filter(([, c]) => c?.trim());
    codes = {};
    if (had.length) {
      try {
        const next = (await request<{ copy: AssetCopy }>('GET', `/assets/${encodeURIComponent(saved.asset.id)}/copy`)).copy.generator_keys;
        codes = Object.fromEntries(next.filter((k) => had.some(([t]) => t === k.generator_type)).map((k) => [k.generator_type, k.assigned_code]));
      } catch {
        // Left blank, for the next to be typed or assigned.
      }
    }
    nameInput?.focus();
    nameInput?.select();
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    errorFor = null;
    busy = true;
    // an edit sends its icon only when it changed, so one no longer drawn stays
    const icon = isNew ? ownIcon || undefined : ownIcon !== (original?.asset.icon_name ?? '') ? ownIcon : undefined;
    const body = assetPayload({ name, categoryIds, codes, values, stock, icon }, effective, original?.asset.stock);
    const problem = priceProblem(purchase);
    if (problem) {
      error = problem;
      errorFor = 'purchase-price';
      busy = false;
      document.getElementById('purchase-price')?.focus();
      return;
    }
    // Every detail, so one emptied is forgotten; a new asset sends them only if it has any.
    if (!isNew || hasPurchaseDraft) body.purchase = Object.fromEntries(Object.entries(purchase).map(([k, v]) => [k, v.trim()]));
    if (mayConfirm && confirmIt) body.confirm = true;
    try {
      if (isNew) {
        const res = await request<{ asset: AssetWithDetails }>('POST', '/assets', body);
        // The asset is made; one that could not be placed says so on its page.
        await placeIt(res.asset).catch(() => undefined);
        if (ownLabelIcon) await setLabelIcon(res.asset.asset.id).catch(() => undefined);
        // As its original is linked: each on its own, so one that cannot be leaves the rest.
        for (const l of startLinks.filter((l) => l.keep)) {
          await request('POST', `/assets/${encodeURIComponent(res.asset.asset.id)}/links`, { type_id: l.type_id, asset_id: l.asset.id, outgoing: l.outgoing }).catch(() => undefined);
        }
        // Attachments can be added from its page if these cannot be copied.
        if (like && copyFiles && likeFiles.length) {
          await request('POST', `/assets/${encodeURIComponent(res.asset.asset.id)}/attachments/copy`, { from_asset_id: like }).catch(() => undefined);
        }
        if (canSpool) {
          rememberQueueNewLabels(session.user?.id ?? '', queueLabel);
          // The asset is made either way; one the spool cannot take now can
          // still be added from its page.
          if (queueLabel) await addToSpool({ asset_ids: [res.asset.asset.id] }).catch(() => undefined);
        }
        if ((event.submitter as HTMLButtonElement | null)?.value === 'another') await another(res.asset);
        else navigate(`/assets/${encodeURIComponent(res.asset.asset.id)}`, true);
      } else {
        const res = await request<{ asset: AssetWithDetails }>('PUT', `/assets/${encodeURIComponent(id)}`, body);
        await placeIt(res.asset);
        if (ownLabelIcon !== (original?.asset.label_icon_name ?? '')) await setLabelIcon(id);
        navigate(`/assets/${encodeURIComponent(id)}`, true);
      }
    } catch (err) {
      error = messageOf(err);
      if (err instanceof ApiError) {
        errorFor = errorTarget(err.message, effective, generators.map((g) => g.type));
        if (errorFor) document.getElementById(errorFor)?.focus();
      }
    } finally {
      busy = false;
    }
  }

  /** Sets its own label icon, which an update sets apart from its own icon. */
  function setLabelIcon(assetId: string) {
    return request('PUT', `/assets/${encodeURIComponent(assetId)}`, { icon_name: ownLabelIcon || null, icon_rendition: 'label' });
  }

  const describedBy = (target: string, help?: string) =>
    [help, errorFor === target ? `${target}-error` : undefined].filter(Boolean).join(' ') || undefined;
</script>

<nav aria-label="Breadcrumb" class="mb-2 text-sm">
  <a class="underline" href="/assets">Assets</a>
  {#if original}<span aria-hidden="true" class="mx-1 text-zinc-400">/</span><a class="underline" href="/assets/{encodeURIComponent(id)}">{original.asset.name}</a>{/if}
  {#if likeName}<span aria-hidden="true" class="mx-1 text-zinc-400">/</span><a class="underline" href="/assets/{encodeURIComponent(like)}">{likeName}</a>{/if}
</nav>
<h1 class="mb-4 text-2xl font-bold">{isNew ? (like ? 'New asset like this one' : 'New asset') : 'Edit asset'}</h1>
{#if likeName}
  <p class="-mt-2 mb-4 text-sm text-zinc-600 dark:text-zinc-400">
    Filled in from {likeName}, to change what differs. Its condition, loans and history are its own; nothing is saved until you create it.
  </p>
{/if}

{#if loading}
  <p role="status" class="text-sm text-zinc-600 dark:text-zinc-400">Loading…</p>
{:else}
  <form class="max-w-3xl space-y-6" onsubmit={save} novalidate>
    {#if made.length}
      <p role="status" class="text-sm text-green-700 dark:text-green-400">
        Created {#each made as m, i (m.id)}{#if i > 0}, {/if}<a class="underline" href="/assets/{encodeURIComponent(m.id)}">{m.name}</a>{/each}. The form is ready for the next.
      </p>
    {/if}
    {#if error && !errorFor}<ErrorMessage {error} />{/if}

    <div class="card space-y-4">
      <div>
        <label class="label" for="asset-name">Name</label>
        <input id="asset-name" class="input" required bind:this={nameInput} bind:value={name} />
      </div>
      <fieldset>
        <legend class="label">Categories</legend>
        {#if tree.length === 0}
          <p class="text-sm text-zinc-600 dark:text-zinc-400">No categories yet; the asset will be Uncategorized.</p>
        {:else}
          <ul class="max-h-64 space-y-1 overflow-y-auto">
            {#each tree as row (row.category.id)}
              <li style="padding-left: {row.depth * 1.25}rem">
                <label class="flex items-center gap-2 text-sm">
                  <input
                    type="checkbox"
                    checked={categoryIds.includes(row.category.id)}
                    onchange={(e) => toggleCategory(row.category.id, e.currentTarget.checked)}
                  />
                  <CategoryBadge category={row.category} />
                </label>
              </li>
            {/each}
          </ul>
        {/if}
      </fieldset>
      {#if iconset.all.length || ownIcon || ownLabelIcon}
        <fieldset>
          <legend class="label">Icon</legend>
          <div class="flex flex-wrap items-center gap-3">
            <span class="grid h-14 w-14 shrink-0 place-items-center rounded border border-zinc-200 bg-white dark:border-zinc-700 dark:bg-zinc-950">
              {#if shownIcon}<IsoIcon icon={shownIcon} height={44} categoryColor={iconColor} />{/if}
            </span>
            <p class="text-sm" id="asset-icon-note">
              {#if ownIcon}
                Its own, <span class="font-mono">{ownIcon}</span>{#if !iconset.all.some((i) => i.name === ownIcon)}: no icon is drawn by that name any more{/if}.
              {:else if categoryIcon}
                From {categoryIcon.category.name}.
              {:else}
                None: none of its categories has an icon.
              {/if}
            </p>
            <button type="button" class="btn-secondary" aria-expanded={pickingIcon} aria-describedby="asset-icon-note" onclick={() => ((pickingIcon = !pickingIcon), (pickingLabelIcon = false))}>Choose another…</button>
            {#if ownIcon}<button type="button" class="btn-secondary" onclick={() => (ownIcon = '')}>Use the category's</button>{/if}
          </div>
          {#if pickingIcon}
            <IconPicker
              value={ownIcon}
              categoryColor={iconColor}
              onpick={(n) => {
                ownIcon = n;
                pickingIcon = false;
              }}
              onclose={() => (pickingIcon = false)}
            />
          {/if}
          <div class="mt-3 flex flex-wrap items-center gap-3">
            <span class="grid h-14 w-14 shrink-0 place-items-center rounded border border-zinc-200 bg-white grayscale">
              {#if shownLabelIcon}<IsoIcon icon={shownLabelIcon} height={44} categoryColor={iconColor} label="On its labels" />{/if}
            </span>
            <p class="text-sm" id="asset-label-icon-note">
              On its labels:
              {#if ownLabelIcon}
                its own label icon, <span class="font-mono">{ownLabelIcon}</span>{#if !iconset.all.some((i) => i.name === ownLabelIcon)}: no icon is drawn by that name any more{/if}.
              {:else if ownIcon}
                its own icon, as above.
              {:else if categoryLabelIcon && categoryLabelIcon.name === categoryIcon?.name}
                the same as above.
              {:else if categoryLabelIcon}
                <span class="font-mono">{categoryLabelIcon.name}</span>, from {categoryLabelIcon.category.name}.
              {:else}
                none.
              {/if}
            </p>
            <button type="button" class="btn-secondary" aria-expanded={pickingLabelIcon} aria-describedby="asset-label-icon-note" onclick={() => ((pickingLabelIcon = !pickingLabelIcon), (pickingIcon = false))}
              >Choose a label icon…</button
            >
            {#if ownLabelIcon}<button type="button" class="btn-secondary" onclick={() => (ownLabelIcon = '')}>Don't use its own on labels</button>{/if}
          </div>
          {#if pickingLabelIcon}
            <IconPicker
              value={ownLabelIcon}
              categoryColor={iconColor}
              onpick={(n) => {
                ownLabelIcon = n;
                pickingLabelIcon = false;
              }}
              onclose={() => (pickingLabelIcon = false)}
            />
          {/if}
        </fieldset>
      {/if}
      {#if locationType}
        <fieldset>
          <legend class="label">Where is it?</legend>
          <LocationPicker value={place} exclude={id || undefined} onchange={(p) => (place = p)} />
        </fieldset>
      {/if}
      {#if startLinks.length}
        <fieldset>
          <legend class="label">{likeName ? `Links, as ${likeName} has them` : 'Links'}</legend>
          <ul class="space-y-1">
            {#each startLinks as l, i (l.type_id + l.asset.id + l.outgoing)}
              <li><label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={startLinks[i]!.keep} /> {l.label} {l.asset.name}</label></li>
            {/each}
          </ul>
        </fieldset>
      {/if}
      {#if likeFiles.length}
        <fieldset>
          <legend class="label">{allImages ? 'Photos' : 'Attachments'}</legend>
          <label class="flex items-center gap-2 text-sm">
            <input type="checkbox" bind:checked={copyFiles} />
            {#if allImages}
              {likeFiles.length === 1 ? 'Copy its photo' : `Copy its ${likeFiles.length} photos`}
            {:else}
              {likeFiles.length === 1 ? 'Copy its attachment' : `Copy its ${likeFiles.length} attachments`}
            {/if}
          </label>
          <ul class="mt-2 flex flex-wrap gap-2" class:opacity-40={!copyFiles} aria-hidden="true">
            {#each likeImages as p (p.id)}
              <li><img src={attachmentUrl('asset', like, p.id, true)} alt="" class="h-14 w-14 rounded object-cover" loading="lazy" /></li>
            {/each}
            {#each likeFiles.filter((a) => a.kind !== 'image') as a (a.id)}
              <li class="flex h-14 max-w-32 items-center rounded border border-zinc-300 px-2 text-xs dark:border-zinc-700"><span class="truncate">{a.name}</span></li>
            {/each}
          </ul>
        </fieldset>
      {/if}
    </div>

    <fieldset class="card space-y-4">
      <legend class="text-lg font-semibold">Stock</legend>
      <div>
        <label class="flex items-center gap-2 text-sm">
          <input type="checkbox" bind:checked={stock.counted} aria-describedby="stock-help" /> Count stock by quantity
        </label>
        <p id="stock-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
          For things kept in bulk, such as screws or solder, where this one asset stands for many. Leave it off for things
          labeled one by one, such as filament spools: a consumable category counts those.
        </p>
      </div>
      {#if stock.counted}
        <div class="grid gap-4 sm:grid-cols-3">
          <div>
            <label class="label" for="stock-quantity">Quantity</label>
            <input id="stock-quantity" class="input" type="number" min="0" step="1" bind:value={stock.quantity} />
          </div>
          <div>
            <label class="label" for="stock-unit">Unit (optional)</label>
            <input id="stock-unit" class="input" placeholder="pcs, g, m" bind:value={stock.unit} />
          </div>
          <div>
            <label class="label" for="stock-threshold">Low stock threshold (optional)</label>
            <input
              id="stock-threshold"
              class="input"
              type="number"
              min="1"
              step="1"
              aria-describedby="stock-threshold-help"
              bind:value={stock.threshold}
            />
          </div>
        </div>
        <p id="stock-threshold-help" class="text-xs text-zinc-600 dark:text-zinc-400">
          Flag it automatically when the quantity drops below the threshold, and clear the flag when there is enough again.
        </p>
      {/if}
    </fieldset>

    {#if effective.length || kept.length}
    <fieldset class="card space-y-4">
      <legend class="text-lg font-semibold">Fields</legend>
      {#each effective as e (e.field.id)}
        {@const target = `field:${e.field.key}`}
        <div>
          <label class="label" for={target}>
            {e.field.label}{#if e.is_required}<span aria-hidden="true" class="text-red-700 dark:text-red-400"> *</span>{/if}
          </label>
          {#if e.field.validation_type === 'person'}
            <PersonPicker
              id={target}
              bind:value={values[e.field.key]}
              multiple={!!e.field.options?.multiple}
              required={e.is_required}
              known={original?.people ?? {}}
              hidden={original?.hidden_people?.[e.field.key] ?? 0}
              {categoryIds}
              invalid={errorFor === target}
              describedBy={describedBy(target)}
            />
          {:else if e.field.validation_type === 'select'}
            <select id={target} class="input" required={e.is_required} aria-invalid={errorFor === target} aria-describedby={describedBy(target)} bind:value={values[e.field.key]}>
              <option value="">{e.is_required ? 'Choose…' : 'None'}</option>
              {#each e.field.options?.choices ?? [] as c (c.value)}
                <option value={c.value}>{c.label}</option>
              {/each}
            </select>
          {:else}
            <input
              id={target}
              class="input"
              type={inputType(e.field.validation_type)}
              required={e.is_required}
              aria-invalid={errorFor === target}
              aria-describedby={describedBy(target)}
              bind:value={values[e.field.key]}
            />
          {/if}
          {#if errorFor === target}<p id="{target}-error" class="error-text mt-1" role="alert">{error}</p>{/if}
        </div>
      {/each}
      {#if kept.length}
        <p class="text-sm text-zinc-600 dark:text-zinc-400">
          Kept from former categories, unchanged: {kept.map((k) => k.label ?? k.key).join(', ')}.
        </p>
      {/if}
      {#if effective.some((e) => e.is_required)}<p class="text-xs text-zinc-600 dark:text-zinc-400"><span aria-hidden="true">*</span> Required</p>{/if}
    </fieldset>
    {/if}

    <details class="card space-y-4" open={hasPurchaseDraft || errorFor === 'purchase-price'} data-purchase>
      <summary class="cursor-pointer text-lg font-semibold">Purchase{hasPurchaseDraft ? '' : ' (none yet)'}</summary>
      <p class="mt-3 text-sm text-zinc-600 dark:text-zinc-400">Where it came from. Every detail is optional{like ? ', and a copy starts with none' : ''}.</p>
      <div class="mt-3 grid gap-4 sm:grid-cols-2">
        <div>
          <label class="label" for="purchase-vendor">Vendor</label>
          <select id="purchase-vendor" class="input" bind:value={purchase.vendor_id}>
            <option value="">None</option>
            {#each vendors as v (v.id)}<option value={v.id}>{v.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="purchase-order-number">Order or invoice number</label>
          <input id="purchase-order-number" class="input" maxlength="255" disabled={pricesHidden} bind:value={purchase.order_number} />
        </div>
        <div>
          <label class="label" for="purchase-ordered">Ordered</label>
          <input id="purchase-ordered" class="input" type="date" bind:value={purchase.order_date} />
        </div>
        <div>
          <label class="label" for="purchase-received">Received</label>
          <input id="purchase-received" class="input" type="date" bind:value={purchase.received_date} />
        </div>
        <div>
          <label class="label" for="purchase-price">Price</label>
          <input
            id="purchase-price"
            class="input"
            inputmode="decimal"
            placeholder="12.50"
            disabled={pricesHidden}
            aria-invalid={errorFor === 'purchase-price'}
            aria-describedby={describedBy('purchase-price')}
            bind:value={purchase.price}
          />
          {#if errorFor === 'purchase-price'}<p id="purchase-price-error" class="error-text mt-1" role="alert">{error}</p>{/if}
        </div>
        <div>
          <label class="label" for="purchase-currency">Currency</label>
          <input id="purchase-currency" class="input uppercase" list="purchase-currencies" maxlength="3" placeholder="GBP" disabled={pricesHidden} bind:value={purchase.currency} />
          <datalist id="purchase-currencies">{#each currencies as c (c)}<option value={c}></option>{/each}</datalist>
        </div>
        <div>
          <label class="label" for="purchase-warranty">Warranty ends</label>
          <input id="purchase-warranty" class="input" type="date" aria-describedby="purchase-warranty-help" bind:value={purchase.warranty_end} />
          <p id="purchase-warranty-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">Notification channels can be told before it ends.</p>
        </div>
        {#if !isNew}
          <div>
            <label class="label" for="purchase-invoice">Invoice</label>
            <select id="purchase-invoice" class="input" disabled={pricesHidden} aria-describedby="purchase-invoice-help" bind:value={purchase.invoice_attachment_id}>
              <option value="">None</option>
              {#each ownFiles as f (f.id)}<option value={f.id}>{f.name}</option>{/each}
            </select>
            <p id="purchase-invoice-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">One of its attachments, added on its page.</p>
          </div>
        {/if}
      </div>
      {#if pricesHidden}
        <p class="text-sm text-zinc-600 dark:text-zinc-400">Its price, order number and invoice are hidden from you, and stay as they are.</p>
      {/if}
    </details>

    <details class="card space-y-4" open={hasCodes || Boolean(errorFor?.startsWith('code:'))}>
      <summary class="cursor-pointer text-lg font-semibold">Codes{hasCodes ? '' : ' (none yet)'}</summary>
      <p class="mt-3 text-sm text-zinc-600 dark:text-zinc-400">The codes its labels print, such as HS-106, for scanning. Leave blank for none; each code belongs to one asset at a time.</p>
      {#each generators as g (g.type)}
        {@const target = `code:${g.type}`}
        <div class="mt-3">
          <label class="label" for={target}>{g.name}</label>
          <div class="flex gap-2">
            <input
              id={target}
              class="input font-mono"
              aria-invalid={errorFor === target}
              aria-describedby={describedBy(target, `${target}-help`)}
              bind:value={codes[g.type]}
            />
            {#if !g.printable}
              {#if canReadTags}
                <button type="button" class="btn-secondary whitespace-nowrap" onclick={() => addTag(g.type)}>{tagListening ? 'Stop' : 'Add tag'}</button>
              {/if}
            {:else if !codes[g.type]?.trim()}
              <button type="button" class="btn-secondary whitespace-nowrap" onclick={() => nextCode(g.type)}>Assign the next code</button>
            {/if}
          </div>
          <p id="{target}-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">{g.code_rules}</p>
          {#if codeNotes[g.type]}<p class="mt-1 text-xs text-amber-900 dark:text-amber-200">{codeNotes[g.type]}</p>{/if}
          {#if errorFor === target}<p id="{target}-error" class="error-text mt-1" role="alert">{error}</p>{/if}
        </div>
      {/each}
    </details>

    {#if mayConfirm}
      <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={confirmIt} /> Confirm it: I have checked its record is right</label>
    {/if}
    {#if canSpool}
      <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={queueLabel} /> Add a label to the print queue</label>
    {/if}
    <div class="flex gap-2">
      <button type="submit" class="btn-primary" disabled={busy}>{isNew ? 'Create asset' : 'Save'}</button>
      {#if isNew}
        <button type="submit" class="btn-secondary" value="another" disabled={busy} title="Create it, and keep the form as it is for the next one">Create and add another</button>
      {/if}
      <a class="btn-secondary" href={cancelTo}>Cancel</a>
    </div>
  </form>
{/if}
