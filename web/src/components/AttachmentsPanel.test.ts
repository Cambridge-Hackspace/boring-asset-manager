import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import AttachmentsPanel from './AttachmentsPanel.svelte';
import { fakeApi } from '../test/fetch';
import type { Attachment, AttachmentLimits } from '../lib/models';

const limits: AttachmentLimits = { max_file_bytes: 25 << 20, max_image_bytes: 15 << 20, max_per_object: 3, allowed_types: [] };
const image = (id: string): Attachment => ({ id, kind: 'image', name: `${id}.jpg`, description: '', filename: `${id}.jpg`, content_type: 'image/jpeg', byte_size: 10, width_px: 4, height_px: 3, created_at: '2026-11-05T10:00:00Z' });
const pdf = (id: string): Attachment => ({ id, kind: 'document', name: 'Manual', description: 'The maker’s manual', filename: 'manual.pdf', content_type: 'application/pdf', byte_size: 2_000, added_by_name: 'Ada', created_at: '2026-11-05T10:00:00Z' });

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('AttachmentsPanel', () => {
  it('shows images as photos and documents as downloads, and adds, moves, renames and removes them', async () => {
    const { sent } = fakeApi({
      'GET /assets/a1/attachments': () => ({ attachments: [image('p1'), pdf('d1')], limits }),
      'POST /assets/a1/attachments': () => ({ status: 201, body: { attachments: [image('p1'), pdf('d1'), image('p2')], limits } }),
      'PUT /assets/a1/attachments': () => ({ attachments: [pdf('d1'), image('p1'), image('p2')], limits }),
      'PUT /assets/a1/attachments/d1': () => ({ attachment: { ...pdf('d1'), name: 'Drill manual' } }),
      'DELETE /assets/a1/attachments/p1': () => ({ attachments: [pdf('d1'), image('p2')], limits }),
    });
    const done: string[] = [];
    render(AttachmentsPanel, { owner: 'asset', ownerId: 'a1', ownerName: 'Drill', canEdit: true, onchange: (d: string) => done.push(d) });

    const photo = await screen.findByRole('img', { name: '照片 1：Drill（列表中显示）' });
    expect(photo.getAttribute('src')).toBe('/api/v1/assets/a1/attachments/p1?size=thumb');
    expect(photo.closest('a')!.getAttribute('href')).toBe('/api/v1/assets/a1/attachments/p1');
    const download = screen.getByRole('link', { name: '下载 Manual' });
    expect(download.getAttribute('href')).toBe('/api/v1/assets/a1/attachments/d1');
    expect(download.getAttribute('download')).toBe('manual.pdf');
    expect(download.textContent).toContain('PDF');
    expect(screen.getByText('The maker’s manual')).toBeTruthy();
    expect(screen.getByText(/由 Ada 添加/)).toBeTruthy();

    const file = new File(['jpeg'], 'side.jpg', { type: 'image/jpeg' });
    await fireEvent.change(screen.getByLabelText('添加文件'), { target: { files: [file] } });
    await vi.waitFor(() => expect(done).toContain('附件已添加。'));
    expect(sent.find((r) => r.method === 'POST')!.body).toBeInstanceOf(FormData);
    expect(await screen.findByText('最多可有 3 个附件；移除一个后即可添加另一个。')).toBeTruthy();
    expect(screen.queryByLabelText('添加文件')).toBeNull();

    await fireEvent.click(screen.getByRole('button', { name: '将 Manual 前移' }));
    await vi.waitFor(() => expect(done).toContain('附件已前移。'));
    expect(sent.find((r) => r.method === 'PUT' && r.path === '/assets/a1/attachments')!.body).toEqual({ attachment_ids: ['d1', 'p1', 'p2'] });

    await fireEvent.click(screen.getByRole('button', { name: '编辑 Manual 的名称或说明' }));
    await fireEvent.input(screen.getByLabelText('名称'), { target: { value: 'Drill manual' } });
    await fireEvent.click(screen.getByRole('button', { name: '保存' }));
    await vi.waitFor(() => expect(done).toContain('附件已保存。'));
    expect(sent.find((r) => r.path === '/assets/a1/attachments/d1')!.body).toEqual({ name: 'Drill manual', description: 'The maker’s manual' });
    expect(await screen.findByRole('link', { name: '下载 Drill manual' })).toBeTruthy();

    const item = screen.getByRole('img', { name: '照片 1：Drill（列表中显示）' }).closest('li')!;
    await fireEvent.click(within(item).getByRole('button', { name: '移除' }));
    await fireEvent.click(within(within(item).getByRole('group')).getByRole('button', { name: '移除' }));
    await vi.waitFor(() => expect(done).toContain('附件已移除。'));
  });

  it('shows a category’s, and only shows them to those who cannot change them', async () => {
    fakeApi({ 'GET /categories/c1/attachments': () => ({ attachments: [pdf('d1')], limits }) });
    render(AttachmentsPanel, { owner: 'category', ownerId: 'c1', ownerName: 'Drills', canEdit: false, onchange: () => {} });
    expect((await screen.findByRole('link', { name: '下载 Manual' })).getAttribute('href')).toBe('/api/v1/categories/c1/attachments/d1');
    expect(screen.queryByLabelText('添加文件')).toBeNull();
    expect(screen.queryByRole('button')).toBeNull();
  });

  it('shows a vendor’s, from the vendor’s own address', async () => {
    fakeApi({ 'GET /vendors/v1/attachments': () => ({ attachments: [pdf('d1'), image('i1')], limits }) });
    render(AttachmentsPanel, { owner: 'vendor', ownerId: 'v1', ownerName: 'Acme', canEdit: false, onchange: () => {} });
    expect((await screen.findByRole('link', { name: '下载 Manual' })).getAttribute('href')).toBe('/api/v1/vendors/v1/attachments/d1');
    expect(screen.getByRole('img', { name: '照片 1：Acme' }).getAttribute('src')).toBe('/api/v1/vendors/v1/attachments/i1?size=thumb');
  });

  it('says when there are none, and what may be added', async () => {
    fakeApi({ 'GET /categories/c1/attachments': () => ({ attachments: [], limits: { ...limits, allowed_types: ['application/zip'] } }) });
    render(AttachmentsPanel, { owner: 'category', ownerId: 'c1', ownerName: 'Drills', canEdit: true, onchange: () => {} });
    expect(await screen.findByText('暂无附件。')).toBeTruthy();
    expect((screen.getByLabelText('添加文件') as HTMLInputElement).accept).toContain('application/zip');
    expect(screen.getByText(/以及 application\/zip 最大/)).toBeTruthy();
  });
});
