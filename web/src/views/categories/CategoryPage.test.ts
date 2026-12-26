import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import CategoryPage from './CategoryPage.svelte';
import { fakeApi } from '../../test/fetch';
import { router } from '../../lib/router.svelte';
import { session } from '../../lib/session.svelte';
import type { Category, EffectiveField } from '../../lib/models';

const cat = (id: string, name: string, parent: string | null = null, over: Partial<Category> = {}): Category => ({
  id, name, parent_id: parent, color_hex: '#1d4ed8', is_consumable: false, unit: '', is_lendable: false, is_running_low: false, created_at: '', updated_at: '', ...over,
});
const categories = [
  cat('tools', 'Tools'),
  cat('power', 'Power tools', 'tools'),
  cat('drills', 'Drills', 'power'),
  cat('paint', 'Paint', null, { is_consumable: true, unit: '', is_running_low: true, low_stock_threshold: 3 }),
  cat('uncategorized', 'Uncategorized'),
];
const fieldOf = (id: string, label: string) => ({ id, key: id, label, validation_type: 'text' as const, created_at: '', updated_at: '' });
const effective: EffectiveField[] = [
  { field: fieldOf('serial', 'Serial'), is_required: true, source_category_id: 'tools' },
  { field: fieldOf('voltage', 'Voltage'), is_required: false, source_category_id: 'power' },
];

// Opens the page at a tab, as a link to it would.
function at(tab: string) {
  history.replaceState(null, '', tab ? `/?tab=${tab}` : '/');
  router.path = location.pathname;
  router.search = location.search;
}

beforeEach(() => {
  session.permissions = ['assets.read', 'categories.manage'];
  at('');
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function api(extra: Record<string, (b: unknown) => unknown> = {}) {
  return fakeApi({
    'GET /categories': () => ({ categories }),
    'GET /categories/power/fields': () => ({ fields: effective }),
    'GET /categories/paint/fields': () => ({ fields: [] }),
    'GET /categories/power': () => ({ category: categories[1], active_count: 4 }),
    'GET /categories/paint': () => ({ category: categories[3], active_count: 2 }),
    'GET /fields': () => ({ fields: [fieldOf('serial', 'Serial'), fieldOf('voltage', 'Voltage'), fieldOf('notes', 'Notes')] }),
    'GET /reports': () => ({ reports: [] }),
    'GET /templates': () => ({ templates: [] }),
    'GET /hooks': () => ({ hooks: [] }),
    'GET /categories/power/hooks': () => ({ hooks: [] }),
    ...extra,
  });
}

describe('CategoryPage', () => {
  it('links to its assets, and says which parts have changes not saved', async () => {
    api({ 'GET /assets': () => ({ assets: [{}, {}, {}] }) });
    render(CategoryPage, { params: { id: 'power' } });
    const link = await screen.findByRole('link', { name: 'See its 3 assets' });
    expect(link.getAttribute('href')).toBe('/assets?category=power');
    expect(screen.queryByText(/Not saved yet/)).toBeNull();
    await fireEvent.input(await screen.findByLabelText('Name'), { target: { value: 'Big tools' } });
    expect(await screen.findByText(/Not saved yet: its details\./)).toBeTruthy();
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'Power tools' } });
    await vi.waitFor(() => expect(screen.queryByText(/Not saved yet/)).toBeNull());
  });

  it('shows one part at a time, keeping changes not saved in another, and marks its tab', async () => {
    api();
    render(CategoryPage, { params: { id: 'power' } });
    const tabs = await screen.findByRole('navigation', { name: 'Parts of this category' });
    expect(within(tabs).getAllByRole('link').map((a) => a.textContent?.trim())).toEqual(['About', 'Fields', 'Stock and lending', 'Icon', 'Counts in', 'Review', 'Catalog', 'Attachments', 'Comments']);
    expect(within(tabs).getByRole('link', { name: 'About' }).getAttribute('aria-current')).toBe('page');
    expect(within(tabs).getByRole('link', { name: 'Fields' }).getAttribute('href')).toBe('/?tab=fields');
    expect(screen.queryByRole('table')).toBeNull();

    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'Big tools' } });
    at('fields');
    expect(await screen.findByRole('table')).toBeTruthy();
    expect(screen.queryByRole('textbox', { name: 'Name' })).toBeNull();
    expect(within(tabs).getByRole('link', { name: 'About (not saved)' })).toBeTruthy();
    at('');
    expect(((await screen.findByRole('textbox', { name: 'Name' })) as HTMLInputElement).value).toBe('Big tools');
  });

  it('duplicates it as saved, and opens the copy', async () => {
    const { sent } = api({ 'POST /categories/power/clone': () => ({ status: 201, body: { category: cat('copy', 'Power tools copy', 'tools') } }) });
    render(CategoryPage, { params: { id: 'power' } });
    const button = await screen.findByRole('button', { name: 'Duplicate' });
    // Not with changes waiting: the copy is of what is saved.
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'Big tools' } });
    expect((button as HTMLButtonElement).disabled).toBe(true);
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'Power tools' } });
    await vi.waitFor(() => expect((button as HTMLButtonElement).disabled).toBe(false));
    await fireEvent.click(button);
    await vi.waitFor(() => expect(router.path).toBe('/categories/copy'));
    expect(sent.some((r) => r.method === 'POST' && r.path === '/categories/power/clone')).toBe(true);
  });

  it('shows own and inherited fields, and only offers to remove its own', async () => {
    api();
    at('fields');
    render(CategoryPage, { params: { id: 'power' } });
    const table = await screen.findByRole('table');
    const rows = within(table).getAllByRole('row').slice(1);
    expect(rows[0]!.textContent).toContain('Inherited from');
    expect(rows[0]!.textContent).toContain('Tools');
    expect(within(rows[0]!).queryByRole('button', { name: 'Remove' })).toBeNull();
    expect(rows[1]!.textContent).toContain('This category');
    expect(within(rows[1]!).getByRole('button', { name: 'Remove' })).toBeTruthy();
    // Only fields not already its own can be added.
    const options = within(screen.getByLabelText('Add a field')).getAllByRole('option').map((o) => o.textContent);
    expect(options).toEqual(['Choose a field…', 'Serial', 'Notes']);
  });

  it('cannot become its own descendant, and always sends its parent', async () => {
    const { sent } = api({ 'PUT /categories/power': () => ({ category: categories[1] }) });
    render(CategoryPage, { params: { id: 'power' } });
    const parent = (await screen.findByLabelText('Parent')) as HTMLSelectElement;
    const choices = [...parent.options].map((o) => o.value);
    expect(choices).toEqual(['', 'paint', 'tools']); // not itself, Drills or Uncategorized

    await fireEvent.change(parent, { target: { value: '' } });
    await fireEvent.submit(screen.getByRole('button', { name: 'Save' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'PUT')).toBe(true));
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({
      name: 'Power tools', parent_id: null, color_hex: '#1d4ed8', is_consumable: false, unit: '', is_lendable: false, is_running_low: false, low_stock_threshold: null,
    });
  });

  it('only lets consumable categories run low', async () => {
    api();
    at('stock');
    render(CategoryPage, { params: { id: 'power' } });
    const low = (await screen.findByLabelText('Running low')) as HTMLInputElement;
    expect(low.disabled).toBe(true);
    await fireEvent.click(screen.getByLabelText('Consumable'));
    expect(low.disabled).toBe(false);
  });

  it('edits the low stock threshold, and drops it for non-consumables', async () => {
    const { sent } = api({ 'PUT /categories/paint': () => ({ category: categories[3] }) });
    at('stock');
    render(CategoryPage, { params: { id: 'paint' } });
    const input = (await screen.findByLabelText('Low stock threshold (optional)')) as HTMLInputElement;
    expect(input.value).toBe('3');
    await fireEvent.input(input, { target: { value: '5' } });
    await fireEvent.submit(screen.getByRole('button', { name: 'Save stock and lending' }));
    await vi.waitFor(() => expect(sent.filter((r) => r.method === 'PUT')).toHaveLength(1));
    expect(sent.find((r) => r.method === 'PUT')!.body).toMatchObject({ is_consumable: true, unit: '', low_stock_threshold: 5 });

    await fireEvent.click(screen.getByLabelText('Consumable'));
    expect(input.disabled).toBe(true);
    await fireEvent.submit(screen.getByRole('button', { name: 'Save stock and lending' }));
    await vi.waitFor(() => expect(sent.filter((r) => r.method === 'PUT')).toHaveLength(2));
    expect(sent.filter((r) => r.method === 'PUT')[1]!.body).toMatchObject({ is_consumable: false, unit: '', is_running_low: false, low_stock_threshold: null });
  });

  it('lets an area admin change their own categories only, as the server says (#442)', async () => {
    session.permissions = ['assets.read', 'tools:categories.manage'];
    const { sent } = api({
      'GET /categories/power': () => ({ category: categories[1], active_count: 4, can_manage: true }),
      'GET /categories/paint': () => ({ category: categories[3], active_count: 2, can_manage: false }),
    });
    // Each page is read once the server has answered for its category, not before.
    const answered = async (id: string) => {
      await vi.waitFor(() => expect(sent.some((r) => r.path === `/categories/${id}`)).toBe(true));
      await new Promise((r) => setTimeout(r, 50));
    };
    render(CategoryPage, { params: { id: 'power' } });
    await answered('power');
    expect(screen.queryByLabelText('Name')).toBeTruthy();
    cleanup();
    render(CategoryPage, { params: { id: 'paint' } });
    await answered('paint');
    expect(screen.getByRole('heading', { name: categories[3]!.name })).toBeTruthy();
    expect(screen.queryByLabelText('Name')).toBeNull();
  });

  it('shows stock and lets people with stock.record flag it by hand', async () => {
    session.permissions = ['assets.read', 'stock.record'];
    const { sent } = api({ 'PUT /categories/paint/running-low': () => ({ category: categories[3], changed: true }) });
    at('stock');
    render(CategoryPage, { params: { id: 'paint' } });
    const stock = await screen.findByRole('region', { name: 'Stock' });
    expect(stock.textContent).toContain('Running low.');
    expect(stock.textContent).toContain('2 active assets here and in its subcategories; flagged automatically below 3.');
    expect(screen.queryByLabelText('Name')).toBeNull();
    await fireEvent.click(within(stock).getByRole('button', { name: 'Mark restocked' }));
    await vi.waitFor(() => expect(sent.some((r) => r.path === '/categories/paint/running-low')).toBe(true));
    expect(sent.find((r) => r.path === '/categories/paint/running-low')!.body).toEqual({ running_low: false });
    expect(await screen.findByText('Marked as restocked.')).toBeTruthy();
  });

  it('offers no stock actions without stock.record, and none for non-consumables', async () => {
    // Editing assets is not enough.
    session.permissions = ['assets.read', 'assets.write'];
    api();
    at('stock');
    render(CategoryPage, { params: { id: 'paint' } });
    const stock = await screen.findByRole('region', { name: 'Stock' });
    expect(within(stock).queryByRole('button')).toBeNull();
    cleanup();
    at('fields');
    render(CategoryPage, { params: { id: 'power' } });
    await screen.findByRole('table');
    expect(screen.queryByRole('region', { name: 'Stock' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Stock and lending' })).toBeNull();
  });

  it('is read-only without categories.manage', async () => {
    session.permissions = ['assets.read'];
    api();
    at('fields');
    render(CategoryPage, { params: { id: 'power' } });
    await screen.findByRole('table');
    expect(screen.queryByLabelText('Name')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Remove' })).toBeNull();
  });

  it('puts it in scopes, for those who manage users, and shows them to category managers', async () => {
    const scopes = [
      { id: 'd', name: 'default', created_at: '', reserved: true, category_count: 0, role_count: 0 },
      { id: 'w', name: 'workshop', created_at: '', reserved: false, category_count: 1, role_count: 0 },
      { id: 'k', name: 'kitchen', created_at: '', reserved: false, category_count: 0, role_count: 0 },
    ];
    const scopeApi = () =>
      api({
        'GET /relation-types': () => ({ relation_types: [] }),
        'GET /categories/power/relation-types': () => ({ relation_type_ids: [] }),
        'GET /scopes': () => ({ scopes }),
        'GET /categories/power/scopes': () => ({ scope_ids: ['w'] }),
        'PUT /categories/power/scopes': (body) => body,
      });

    // A category manager sees them, but cannot change them.
    scopeApi();
    at('scopes');
    render(CategoryPage, { params: { id: 'power' } });
    const section = (await screen.findByRole('heading', { name: 'Who can see its assets' })).closest('section')!;
    const boxes = within(section).getAllByRole('checkbox') as HTMLInputElement[];
    // The default scope is not offered: it is where assets in no other are.
    expect(boxes.map((b) => b.parentElement!.textContent!.trim())).toEqual(['workshop', 'kitchen']);
    expect(boxes.map((b) => [b.checked, b.disabled])).toEqual([[true, true], [false, true]]);
    expect(within(section).queryByRole('button', { name: 'Save scopes' })).toBeNull();
    cleanup();

    session.permissions = ['assets.read', 'categories.manage', 'users.manage'];
    const { sent } = scopeApi();
    render(CategoryPage, { params: { id: 'power' } });
    await fireEvent.click(await screen.findByRole('checkbox', { name: 'kitchen' }));
    await fireEvent.submit(screen.getByRole('button', { name: 'Save scopes' }));
    await screen.findByText('Scopes saved.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ scope_ids: ['w', 'k'] });
  });

  // Everything the page loads for a category manager.
  const loaded = (extra: Record<string, (b: unknown) => unknown> = {}) =>
    api({
      'GET /relation-types': () => ({ relation_types: [] }),
      'GET /categories/power/relation-types': () => ({ relation_type_ids: [] }),
      'GET /scopes': () => ({ scopes: [] }),
      'GET /categories/power/scopes': () => ({ scope_ids: [] }),
      ...extra,
    });

  it('chooses a scan template, warning first when it would tie with another category', async () => {
    const scan = (id: string, name: string) => ({ id, name, kind: 'scan', default: id === 'd', spec: { filter: {}, sections: [] }, created_at: '', updated_at: '' });
    const { sent } = loaded({
      'GET /reports': () => ({ reports: [scan('d', 'Scanned'), scan('bins', 'Bins')] }),
      'GET /categories/scan-conflicts': (_b: unknown) => ({ categories: { tools: 0 } }),
      'PUT /categories/power/scan-template': () => ({ category: categories[1] }),
    });
    at('links');
    // The answer about the change: power would tie with paint over 2 assets.
    let asked = 0;
    const realFetch = globalThis.fetch;
    vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
      if (url.includes('scan-conflicts?')) {
        asked++;
        return Promise.resolve(new Response(JSON.stringify({ categories: { power: 2, paint: 2 } }), { headers: { 'Content-Type': 'application/json' } }));
      }
      return realFetch(url, init);
    });
    render(CategoryPage, { params: { id: 'power' } });
    const select = (await screen.findByLabelText('Shows')) as HTMLSelectElement;
    expect([...select.options].map((o) => o.textContent)).toEqual(['Its parent’s, or the default', 'Scanned (default)', 'Bins']);
    await fireEvent.change(select, { target: { value: 'bins' } });
    expect(await screen.findByText(/Saving this ties Paint with this category/)).toBeTruthy();
    expect(asked).toBe(1);
    await fireEvent.submit(screen.getByRole('button', { name: 'Save scan template' }));
    await screen.findByText('Scan template saved.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ scan_template_id: 'bins' });
  });

  it('says when its assets show a template chosen by a tie', async () => {
    loaded({ 'GET /reports': () => ({ reports: [] }), 'GET /categories/scan-conflicts': () => ({ categories: { power: 3 } }) });
    at('links');
    render(CategoryPage, { params: { id: 'power' } });
    const note = await screen.findByRole('note');
    expect(note.textContent).toContain('3 assets here show a scan template chosen by a tie');
    expect(within(note).getByRole('link', { name: 'See which' }).getAttribute('href')).toBe('/assets?conflict=scan_template');
  });

  it('lists label templates in order of preference, warning first when they would tie with another category', async () => {
    const tmpl = (id: string, name: string) => ({ id, name, units: 'mm', width: 62, height: 29, dpi: 300 });
    const { sent } = loaded({
      'GET /templates': () => ({ templates: [tmpl('shelf', 'Shelf'), tmpl('tag', 'Tag'), tmpl('wide', 'Wide')] }),
      'GET /categories/label-conflicts': () => ({ categories: {} }),
      'PUT /categories/power/label-template': () => ({ category: categories[1] }),
    });
    at('labels');
    const asked: string[] = [];
    const realFetch = globalThis.fetch;
    vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
      if (url.includes('label-conflicts?')) {
        asked.push(decodeURIComponent(url.split('?')[1]!));
        return Promise.resolve(new Response(JSON.stringify({ categories: { power: 1, paint: 1 } }), { headers: { 'Content-Type': 'application/json' } }));
      }
      return realFetch(url, init);
    });
    render(CategoryPage, { params: { id: 'power' } });
    const add = (await screen.findByLabelText('Add a template')) as HTMLSelectElement;
    expect([...add.options].map((o) => o.textContent)).toEqual(['Choose one', 'Shelf', 'Tag', 'Wide']);
    expect(screen.getByText('None: its parent’s, if it names any.')).toBeTruthy();

    for (const id of ['tag', 'wide']) {
      await fireEvent.change(add, { target: { value: id } });
      await fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    }
    // Added ones are no longer offered; the second moves up to first.
    expect([...add.options].map((o) => o.textContent)).toEqual(['Choose one', 'Shelf']);
    await fireEvent.click(screen.getByRole('button', { name: 'Move Wide up' }));
    const list = within(screen.getByRole('form', { name: 'Label templates' })).getByRole('list');
    expect(within(list).getAllByRole('listitem').map((li) => li.textContent?.split('↑')[0]?.trim())).toEqual(['1. Wide', '2. Tag']);
    expect(asked.at(-1)).toBe('category_id=power&label_template_ids=wide,tag');
    expect(await screen.findByText(/Saving this ties Paint with this category/)).toBeTruthy();

    await fireEvent.submit(screen.getByRole('button', { name: 'Save label templates' }));
    await screen.findByText('Label templates saved.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ label_template_ids: ['wide', 'tag'] });
  });

  it('lists the vendors it is bought from in order of preference, and saves them', async () => {
    const vendor = (id: string, name: string, website = '') => ({ id, name, website, account_number: '', address: '', notes: '', contacts: [], scope_ids: [], created_at: '', updated_at: '' });
    const vendors = [vendor('acme', 'Acme', 'https://acme.example'), vendor('corner', 'Corner shop'), vendor('zed', 'Zed Supplies')];
    const named = { ...categories[1]!, vendor_ids: ['corner'] };
    const { sent } = loaded({
      'GET /categories': () => ({ categories: [categories[0], named, ...categories.slice(2)] }),
      'GET /vendors': () => ({ vendors }),
      'PUT /categories/power/vendors': (body) => ({ category: { ...named, vendor_ids: (body as { vendor_ids: string[] }).vendor_ids } }),
    });
    at('vendors');
    render(CategoryPage, { params: { id: 'power' } });
    const form = await screen.findByRole('form', { name: 'Preferred vendors' });
    const add = within(form).getByLabelText('Add a vendor') as HTMLSelectElement;
    expect([...add.options].map((o) => o.textContent)).toEqual(['Choose one', 'Acme', 'Zed Supplies']);
    expect((within(form).getByRole('button', { name: 'Save vendors' }) as HTMLButtonElement).disabled).toBe(true);

    await fireEvent.change(add, { target: { value: 'acme' } });
    await fireEvent.click(within(form).getByRole('button', { name: 'Add vendor' }));
    await fireEvent.click(within(form).getByRole('button', { name: 'Move Acme up' }));
    const list = within(form).getByRole('list');
    expect(within(list).getAllByRole('listitem').map((li) => li.textContent?.split('↑')[0]?.trim())).toEqual(['1. Acme', '2. Corner shop']);
    expect(await screen.findByText(/Not saved yet: its vendors\./)).toBeTruthy();
    expect(within(screen.getByRole('navigation', { name: 'Parts of this category' })).getByRole('link', { name: 'Vendors (not saved)' })).toBeTruthy();

    await fireEvent.submit(within(form).getByRole('button', { name: 'Save vendors' }));
    await screen.findByText('Vendors saved.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ vendor_ids: ['acme', 'corner'] });
  });

  it('shows the vendors it is bought from to those who cannot change them', async () => {
    session.permissions = ['assets.read'];
    const named = { ...categories[1]!, vendor_ids: ['acme'] };
    api({
      'GET /categories': () => ({ categories: [categories[0], named, ...categories.slice(2)] }),
      'GET /vendors': () => ({ vendors: [{ id: 'acme', name: 'Acme', website: 'https://www.acme.example/', account_number: '', address: '', notes: '', contacts: [], scope_ids: [], created_at: '', updated_at: '' }] }),
    });
    at('vendors');
    render(CategoryPage, { params: { id: 'power' } });
    const section = (await screen.findByRole('heading', { name: 'Vendors' })).closest('section')!;
    expect(within(section).getByRole('link', { name: 'Acme' }).getAttribute('href')).toBe('/vendors/acme');
    expect(within(section).getByRole('link', { name: 'acme.example' }).getAttribute('href')).toBe('https://www.acme.example/');
    expect(within(section).queryByRole('button')).toBeNull();
  });

  it('says when its assets take a label template chosen by a tie', async () => {
    loaded({ 'GET /categories/label-conflicts': () => ({ categories: { power: 2 } }) });
    at('labels');
    render(CategoryPage, { params: { id: 'power' } });
    const note = await screen.findByRole('note');
    expect(note.textContent).toContain('2 assets here take a label template chosen by a tie');
    expect(within(note).getByRole('link', { name: 'See which' }).getAttribute('href')).toBe('/assets?conflict=label_template');
  });

  it('adds its assets to the print queue, with or without its subcategories’', async () => {
    session.permissions = ['assets.read', 'labels.print'];
    const { sent } = api({
      'GET /categories/label-conflicts': () => ({ categories: {} }),
      'POST /spool': () => ({ status: 201, body: { added: [{ id: 'e1' }, { id: 'e2' }], already_waiting: ['a3'], skipped: [] } }),
    });
    at('labels');
    render(CategoryPage, { params: { id: 'power' } });
    // Without categories.manage there is no template to choose, only the spool.
    const add = await screen.findByRole('button', { name: 'Add its assets to the print queue' });
    expect(screen.queryByLabelText('Add a template')).toBeNull();
    await fireEvent.click(add);
    expect(await screen.findByText('Added 2 labels to the print queue; 1 label already waiting.')).toBeTruthy();
    await fireEvent.click(screen.getByRole('checkbox', { name: /With its subcategories/ }));
    await fireEvent.click(add);
    await vi.waitFor(() => expect(sent.filter((r) => r.method === 'POST').length).toBe(2));
    expect(sent.filter((r) => r.method === 'POST').map((r) => r.body)).toEqual([
      { category_id: 'power', subcategories: true },
      { category_id: 'power', subcategories: false },
    ]);
  });

  it('chooses the hooks it offers, and whether its subcategories’ assets get them', async () => {
    const act = (id: string, label: string) => ({ id, key: id, label, confirm: '', created_at: '', updated_at: '' });
    const { sent } = loaded({
      'GET /hooks': () => ({ hooks: [act('identify', 'Identify'), act('open', 'Open drawer')] }),
      'GET /categories/power/hooks': () => ({ hooks: [{ hook_id: 'open', cascades: false }] }),
      'PUT /categories/power/hooks': (body) => body,
    });
    at('links');
    render(CategoryPage, { params: { id: 'power' } });
    const section = (await screen.findByRole('heading', { name: 'Hooks' })).closest('section')!;
    expect((within(section).getByRole('checkbox', { name: 'Open drawer' }) as HTMLInputElement).checked).toBe(true);
    expect((within(section).getByRole('checkbox', { name: 'On its subcategories’ assets too' }) as HTMLInputElement).checked).toBe(false);
    await fireEvent.click(within(section).getByRole('checkbox', { name: 'Identify' }));
    await fireEvent.submit(within(section).getByRole('button', { name: 'Save hooks' }));
    await screen.findByText('Hooks saved.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({
      hooks: [
        { hook_id: 'identify', cascades: true },
        { hook_id: 'open', cascades: false },
      ],
    });
  });
});

describe('CategoryPage contracts', () => {
  it('lists the contracts naming it in a tab of their own', async () => {
    const contract = {
      id: 'k1', vendor_id: 'v1', vendor_name: 'Acme', kind: 'service', name: 'Tool servicing', reference: '', start_date: '', end_date: '2099-06-30',
      auto_renews: false, notice_days: 0, notes: '', asset_ids: [], category_ids: ['power'], assets: [], categories: [{ id: 'power', name: 'Power tools' }], created_at: '', updated_at: '',
    };
    const { sent } = api({ 'GET /contracts': () => ({ contracts: [contract] }) });
    at('contracts');
    render(CategoryPage, { params: { id: 'power' } });
    const list = await screen.findByRole('list', { name: 'Contracts naming it' });
    expect(within(list).getByRole('link', { name: 'Tool servicing' }).getAttribute('href')).toBe('/contracts/k1');
    expect(list.textContent).toContain('Service: Under service contract with Acme until June 2099');
    expect(sent.find((r) => r.path === '/contracts')).toBeTruthy();
    const tabs = screen.getByRole('navigation', { name: 'Parts of this category' });
    expect(within(tabs).getByRole('link', { name: 'Contracts' })).toBeTruthy();
  });
});

describe('CategoryPage links', () => {
  const extra = {
    'GET /relation-types': () => ({ relation_types: [] }),
    'GET /categories/power/relation-types': () => ({ relation_type_ids: [] }),
    'GET /scopes': () => ({ scopes: [] }),
    'GET /categories/power/scopes': () => ({ scope_ids: [] }),
  };

  it('edits what it counts in and what counts in it, offering nothing that would lead back to it', async () => {
    const linked = { ...categories[1]!, implies: ['paint'] };
    const { sent } = api({
      ...extra,
      'GET /categories': () => ({ categories: [categories[0], linked, ...categories.slice(2)] }),
      'PUT /categories/power/links': (body) => {
        const b = body as { implies: string[]; included_by: string[] };
        return { category: { ...linked, implies: b.implies, included_by: b.included_by }, link_warnings: [] };
      },
    });
    at('counts');
    render(CategoryPage, { params: { id: 'power' } });
    const form = await screen.findByRole('form', { name: 'What it counts in' });
    expect(within(within(form).getByRole('list', { name: 'Also counts in' })).getByRole('link', { name: 'Paint' }).getAttribute('href')).toBe('/categories/paint');
    // Not itself, Uncategorized, what it already counts in, nor what is inside it.
    const addImplied = within(form).getByLabelText('Add a category it counts in') as HTMLSelectElement;
    expect([...addImplied.options].map((o) => o.textContent)).toEqual(['Choose one', 'Tools']);
    // Nor, from the other side, what is above it.
    const addIncluded = within(form).getByLabelText('Add a category it includes') as HTMLSelectElement;
    expect([...addIncluded.options].map((o) => o.textContent)).toEqual(['Choose one', 'Tools › Power tools › Drills', 'Paint']);

    await fireEvent.change(addIncluded, { target: { value: 'drills' } });
    await fireEvent.click(within(form).getAllByRole('button', { name: 'Add' })[1]!);
    await fireEvent.click(within(form).getByRole('button', { name: 'Remove Paint from also counts in' }));
    expect(await screen.findByText(/Not saved yet: what it counts in\./)).toBeTruthy();
    await fireEvent.submit(within(form).getByRole('button', { name: 'Save links' }));
    await screen.findByText('Links saved.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ implies: [], included_by: ['drills'] });
  });

  it('warns of a link adding nothing to its total, and shows links read-only to others', async () => {
    session.permissions = ['assets.read'];
    const linked = { ...categories[3]!, unit: 'pcs', included_by: ['tools'] };
    api({
      'GET /categories': () => ({ categories: [categories[0], categories[1], categories[2], linked, categories[4]] }),
      'GET /categories/paint': () => ({
        category: linked, active_count: 2, total: 0,
        link_warnings: [{ category_id: 'tools', implied_id: 'paint', unit: 'pcs', message: "None of Tools' assets count in pcs, so they add nothing to Paint's total." }],
      }),
    });
    at('counts');
    render(CategoryPage, { params: { id: 'paint' } });
    expect(await screen.findByText("None of Tools' assets count in pcs, so they add nothing to Paint's total.")).toBeTruthy();
    const list = screen.getByRole('list', { name: 'Also includes' });
    expect(within(list).getByRole('link', { name: 'Tools' })).toBeTruthy();
    expect(within(list).queryByRole('button')).toBeNull();
    expect(screen.queryByLabelText('Add a category it includes')).toBeNull();
  });
});
