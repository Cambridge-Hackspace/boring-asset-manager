import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import WriteTag from './WriteTag.svelte';
import { fakeApi } from '../test/fetch';

type WithNFC = Window & { NDEFReader?: unknown };

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  delete (window as WithNFC).NDEFReader;
});

describe('WriteTag', () => {
  it('writes the scan link to a tag, then locks it once asked again', async () => {
    const write = vi.fn(async () => {});
    const makeReadOnly = vi.fn(async () => {});
    (window as WithNFC).NDEFReader = class {
      write = write;
      makeReadOnly = makeReadOnly;
    };
    fakeApi({ 'GET /info': () => ({ base_url: 'https://bam.example.org/' }) });
    render(WriteTag, { assetId: 'a1' });

    await fireEvent.click(screen.getByRole('button', { name: '写入标签' }));
    expect((await screen.findByText(/^已写入。/)).textContent).toContain('已写入。标签中保存了 https://bam.example.org/scan/a1');
    expect(write).toHaveBeenCalledWith({ records: [{ recordType: 'url', data: 'https://bam.example.org/scan/a1' }] }, expect.objectContaining({ signal: expect.any(AbortSignal) }));
    expect(screen.getByText(/锁定不可撤销/)).toBeTruthy();

    await fireEvent.click(screen.getByRole('button', { name: '锁定标签' }));
    expect(makeReadOnly).not.toHaveBeenCalled();
    await fireEvent.click(screen.getByRole('button', { name: '锁定标签' }));
    expect((await screen.findByText(/^已锁定。/)).textContent).toContain('https://bam.example.org/scan/a1');
    expect(makeReadOnly).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('button', { name: '锁定标签' })).toBeNull();
  });

  it('says why a tag wasn’t written, and tries again', async () => {
    const write = vi.fn().mockRejectedValueOnce(new DOMException('lost', 'NetworkError')).mockResolvedValueOnce(undefined);
    (window as WithNFC).NDEFReader = class {
      write = write;
      makeReadOnly = vi.fn();
    };
    fakeApi({ 'GET /info': () => ({ base_url: '' }) });
    render(WriteTag, { assetId: 'a1' });

    await fireEvent.click(screen.getByRole('button', { name: '写入标签' }));
    expect((await screen.findByRole('alert')).textContent).toMatch(/标签已移开/);
    await fireEvent.click(screen.getByRole('button', { name: '重试' }));
    expect((await screen.findByText(/^已写入。/)).textContent).toContain(`${window.location.origin}/scan/a1`);
  });

  it('shows the link to copy where the browser can’t write tags', async () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } });
    fakeApi({ 'GET /info': () => ({ base_url: 'https://bam.example.org' }) });
    render(WriteTag, { assetId: 'a1' });

    await fireEvent.click(screen.getByRole('button', { name: '写入标签' }));
    expect(await screen.findByText(/NFC Tools/)).toBeTruthy();
    const field = screen.getByRole<HTMLInputElement>('textbox', { name: '要写入的链接' });
    await vi.waitFor(() => expect(field.value).toBe('https://bam.example.org/scan/a1'));
    await fireEvent.click(screen.getByRole('button', { name: '复制' }));
    expect(writeText).toHaveBeenCalledWith('https://bam.example.org/scan/a1');
    expect(screen.getByRole('button', { name: '已复制' })).toBeTruthy();
  });
});
