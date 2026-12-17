import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import PdfDownload from './PdfDownload.svelte';
import DocumentSettings from '../views/packages/DocumentSettings.svelte';
import { fakeApi } from '../test/fetch';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

async function openIt() {
  const details = screen.getByText('PDF…').closest('details')!;
  details.open = true;
  await fireEvent(details, new Event('toggle'));
}

const linkQuery = () => new URL(screen.getByRole('link', { name: '下载 PDF' }).getAttribute('href')!, 'http://x').searchParams;

describe('PdfDownload', () => {
  it('asks nothing until opened, then starts from the instance’s page size', async () => {
    const { sent } = fakeApi({ 'GET /settings/documents': () => ({ instance_name: 'Shop', page_size: 'a4' }) });
    render(PdfDownload, { base: '/api/v1/reports/low/export.pdf' });
    expect(sent).toHaveLength(0);
    await openIt();
    await vi.waitFor(() => expect(linkQuery().get('page_size')).toBe('a4'));
    expect(screen.getByRole('link', { name: '下载 PDF' }).getAttribute('href')).toMatch(/^\/api\/v1\/reports\/low\/export\.pdf\?/);
    expect(screen.queryByRole('group', { name: '列' })).toBeNull();

    await fireEvent.change(screen.getByLabelText('方向'), { target: { value: 'landscape' } });
    await fireEvent.click(screen.getByLabelText('每张资产照片'));
    await fireEvent.click(screen.getByLabelText('每张资产标签'));
    expect(linkQuery().get('orientation')).toBe('landscape');
    expect(linkQuery().get('photos')).toBe('1');
    expect(linkQuery().get('labels')).toBe('1');
  });

  it('chooses the asset list’s columns, fields among them, with its filters', async () => {
    fakeApi({
      'GET /settings/documents': () => ({ instance_name: 'Shop', page_size: 'letter' }),
      'GET /fields': () => ({ fields: [{ id: 'f', key: 'serial', label: 'Serial number' }] }),
    });
    render(PdfDownload, { base: '/api/v1/assets/export.pdf', query: { search: 'drill', category_id: '' }, assetColumns: true });
    await openIt();
    await fireEvent.click(await screen.findByLabelText('Serial number'));
    await fireEvent.click(screen.getByLabelText('数量'));
    const q = linkQuery();
    expect(q.get('columns')).toBe('name,categories,field.serial');
    expect(q.get('search')).toBe('drill');
    expect(q.has('category_id')).toBe(false);
  });

  it('makes the asset list into a sheet per asset or a stocktake, with its filters but no columns or pictures', async () => {
    fakeApi({
      'GET /settings/documents': () => ({ instance_name: 'Shop', page_size: 'letter' }),
      'GET /fields': () => ({ fields: [] }),
    });
    render(PdfDownload, { base: '/api/v1/assets/export.pdf', query: { search: 'drill' }, assetColumns: true });
    await openIt();
    await fireEvent.click(screen.getByLabelText('每张资产照片'));
    await fireEvent.click(screen.getByLabelText('盘点清单'));
    const href = () => screen.getByRole('link', { name: '下载 PDF' }).getAttribute('href')!;
    expect(href()).toMatch(/^\/api\/v1\/assets\/stocktake\.pdf\?/);
    expect(screen.queryByLabelText('每张资产照片')).toBeNull();
    expect(screen.queryByRole('group', { name: '列' })).toBeNull();
    expect(linkQuery().get('search')).toBe('drill');
    expect(linkQuery().has('photos')).toBe(false);
    expect(linkQuery().has('columns')).toBe(false);

    await fireEvent.click(screen.getByLabelText('每资产一页'));
    expect(href()).toMatch(/^\/api\/v1\/assets\/sheets\.pdf\?/);
    await fireEvent.click(screen.getByLabelText('表格'));
    expect(href()).toMatch(/^\/api\/v1\/assets\/export\.pdf\?/);
    expect(linkQuery().get('photos')).toBe('1');
  });
});

describe('DocumentSettings', () => {
  it('saves the name on every page and the page size', async () => {
    const { sent } = fakeApi({
      'GET /settings/documents': () => ({ instance_name: 'BAM!', page_size: 'letter' }),
      'PUT /settings/documents': (body) => body,
    });
    render(DocumentSettings);
    const name = (await screen.findByLabelText('每页页眉')) as HTMLInputElement;
    await vi.waitFor(() => expect(name.value).toBe('BAM!'));
    await fireEvent.input(name, { target: { value: 'Cambridge Hackspace' } });
    await fireEvent.change(screen.getByLabelText('页面大小'), { target: { value: 'a4' } });
    await fireEvent.click(screen.getByRole('button', { name: '保存' }));
    expect(await screen.findByText('已保存。')).toBeTruthy();
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ instance_name: 'Cambridge Hackspace', page_size: 'a4' });
  });
});
