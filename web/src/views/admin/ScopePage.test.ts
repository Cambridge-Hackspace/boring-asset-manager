import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import ScopePage from './ScopePage.svelte';
import { fakeApi } from '../../test/fetch';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const categories = [
  { id: 'c-tools', name: 'Tools' },
  { id: 'c-drills', name: 'Drills', parent_id: 'c-tools' },
  { id: 'c-kitchen', name: 'Kitchen' },
];
const tools = {
  scope: { id: 's-tools', name: 'tools', reserved: false },
  categories: [
    { id: 'c-tools', name: 'Tools', own: true },
    { id: 'c-drills', name: 'Drills', parent_id: 'c-tools', own: false },
  ],
  vendors: [{ id: 'v1', name: 'Tool shop' }],
  assets: 2,
  holders: [
    { kind: 'user', id: 'u1', name: 'keeper@hackspace.org', permissions: ['assets.read', 'assets.write'], roles: [{ name: 'Keepers', where: 'here' }] },
    { kind: 'token', id: 'k1', name: 'Tool scanner', permissions: ['assets.read'], roles: [{ name: 'Members', where: 'everywhere' }] },
  ],
};

describe('ScopePage', () => {
  it('says what a scope covers and who may do what in it', async () => {
    fakeApi({ 'GET /scopes/s-tools': () => tools, 'GET /categories': () => ({ categories }) });
    render(ScopePage, { params: { id: 's-tools' } });
    expect(await screen.findByRole('heading', { name: 'Scope: tools' })).toBeTruthy();
    const covers = screen.getByRole('region', { name: 'What it covers' });
    expect(covers.textContent).toContain('2 assets in 2 categories.');
    expect(within(covers).getByRole('link', { name: 'Tools' }).getAttribute('href')).toBe('/categories/c-tools');
    // A category under one it is put on, said to be.
    const putOn = within(covers).getByRole('heading', { name: 'Put on' }).nextElementSibling!;
    expect(within(putOn as HTMLElement).getAllByRole('listitem').map((li) => li.textContent!.trim())).toEqual(['Tools']);
    expect(covers.textContent).toContain('And so under them');
    expect(covers.textContent).toContain('Drills (in Tools)');
    expect(covers.textContent).toContain('Tool shop');
    expect(within(covers).queryByRole('note')).toBeNull();

    const rows = within(screen.getByRole('region', { name: 'Who may do what here' }))
      .getAllByRole('row')
      .slice(1)
      .map((r) => Array.from(r.children, (c) => c.textContent!.trim()).join(' | '));
    expect(rows).toEqual([
      'keeper@hackspace.orgPerson | Read assets, Edit assets | Keepers (given here)',
      'Tool scannerAPI token or kiosk | Read assets | Members (given everywhere)',
    ]);
  });

  it('warns of a scope on no category, and puts it on categories all at once', async () => {
    const empty = { ...tools, categories: [], vendors: [], assets: 0, holders: [tools.holders[0]] };
    const { sent } = fakeApi({
      'GET /scopes/s-tools': () => empty,
      'GET /categories': () => ({ categories }),
      'PUT /scopes/s-tools/categories': () => ({ ...tools, categories: [{ id: 'c-kitchen', name: 'Kitchen', own: true }], assets: 1 }),
    });
    render(ScopePage, { params: { id: 's-tools' } });
    const note = await screen.findByRole('note');
    expect(note.textContent).toContain('It is on no category, so no asset is in it');

    await fireEvent.click(screen.getByRole('button', { name: 'Choose its categories' }));
    const form = screen.getByRole('form', { name: 'Categories of tools' });
    await fireEvent.click(within(form).getByRole('checkbox', { name: 'Kitchen' }));
    await fireEvent.click(within(form).getByRole('button', { name: 'Save categories' }));
    await screen.findByText('Categories saved.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ category_ids: ['c-kitchen'] });
    expect(screen.queryByRole('note')).toBeNull();
    expect(screen.getByRole('region', { name: 'What it covers' }).textContent).toContain('1 asset in 1 category.');
  });

  it('starts the chooser from the categories it is put on', async () => {
    const { sent } = fakeApi({
      'GET /scopes/s-tools': () => tools,
      'GET /categories': () => ({ categories }),
      'PUT /scopes/s-tools/categories': () => tools,
    });
    render(ScopePage, { params: { id: 's-tools' } });
    await fireEvent.click(await screen.findByRole('button', { name: 'Choose its categories' }));
    const form = screen.getByRole('form', { name: 'Categories of tools' });
    expect((within(form).getByRole('checkbox', { name: 'Tools' }) as HTMLInputElement).checked).toBe(true);
    // From above is not its own: not ticked.
    expect((within(form).getByRole('checkbox', { name: 'Drills' }) as HTMLInputElement).checked).toBe(false);
    await fireEvent.click(within(form).getByRole('button', { name: 'Save categories' }));
    await screen.findByText('Categories saved.');
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ category_ids: ['c-tools'] });
  });
});
