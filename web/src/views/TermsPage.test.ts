import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import TermsPage from './TermsPage.svelte';
import { fakeApi } from '../test/fetch';
import { session } from '../lib/session.svelte';
import type { Term, TermImport, TermLink, WordNetStatus } from '../lib/models';

const term = (id: string, label: string, extra: Partial<Term> = {}): Term => ({
  id, label, alt_labels: [], note: '', source: 'person', added_by_name: 'Ada', created_at: '', updated_at: '', ...extra,
});

beforeEach(() => {
  session.permissions = ['terms.manage'];
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('TermsPage', () => {
  it('adds a term, keeps it open to link it, and links it narrower than another', async () => {
    let terms: Term[] = [term('flex', 'Flexible filament', { via: 'Claude Desktop', source: 'agent' })];
    let links: TermLink[] = [];
    const { sent } = fakeApi({
      'GET /terms': () => ({ terms, links, imports: [] }),
      'POST /terms': (body) => {
        const made = term('tpu', (body as Term).label, { alt_labels: (body as Term).alt_labels });
        terms = [...terms, made];
        return { status: 201, body: { term: made } };
      },
      'PUT /terms/tpu/links/broader/flex': () => {
        links = [{ term_id: 'tpu', other_id: 'flex', relation: 'broader', source: 'person', created_at: '' }];
        return { message: 'Terms linked' };
      },
    });
    render(TermsPage, { params: {} });
    const flex = (await screen.findByRole('heading', { name: 'Flexible filament' })).closest('li')!;
    expect(flex.textContent).toContain('由 Ada 经由 Claude Desktop 添加.');

    await fireEvent.click(screen.getByRole('button', { name: '新建术语' }));
    // One primary action at a time.
    expect(screen.queryByRole('button', { name: '新建术语' })).toBeNull();
    await fireEvent.input(screen.getByLabelText('首选名称'), { target: { value: 'TPU' } });
    await fireEvent.input(screen.getByLabelText('其他名称，每行一个'), { target: { value: 'thermoplastic polyurethane\nNinjaflex' } });
    await fireEvent.click(screen.getByRole('button', { name: '添加术语' }));
    await screen.findByText('已添加 TPU。请在下方将其与其他术语关联。');
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({ label: 'TPU', alt_labels: ['thermoplastic polyurethane', 'Ninjaflex'], note: '' });

    await fireEvent.change(screen.getByLabelText('添加一项上位词'), { target: { value: 'flex' } });
    const broader = screen.getByRole('heading', { name: '上位词' }).parentElement!;
    await fireEvent.click(within(broader).getByRole('button', { name: '关联' }));
    await screen.findByRole('button', { name: '从上位词中移除 Flexible filament' });
    const card = (await screen.findAllByRole('heading', { name: 'Flexible filament' })).map((h) => h.closest('li')).find(Boolean)!;
    expect(card.textContent).toContain('搜索它会找到 TPU。');
  });

  it('shows what a search would find, and removes an import as one', async () => {
    const imp: TermImport = { id: 'i1', name: 'Filament words', terms: 2, links: 1, added_by_name: 'Ada', created_at: '' };
    let imports = [imp];
    let terms = [term('tpu', 'TPU', { source: 'import', import_id: 'i1' })];
    fakeApi({
      'GET /terms': () => ({ terms, links: [], imports }),
      'GET /terms/expand': () => ({ search: 'flexible filament', expansion: [{ label: 'TPU', why: 'TPU, narrower than Flexible filament' }], related: ['TPE'] }),
      'DELETE /terms/imports/i1': () => {
        imports = [];
        terms = [];
        return { message: 'Import removed' };
      },
    });
    render(TermsPage, { params: {} });
    expect((await screen.findByRole('heading', { name: 'TPU' })).closest('li')!.textContent).toContain('来自导入项“Filament words”.');

    await fireEvent.input(screen.getByLabelText('词语'), { target: { value: 'flexible filament' } });
    await fireEvent.click(screen.getByRole('button', { name: '查看搜索结果' }));
    expect((await screen.findByTestId('expansion')).textContent).toContain('TPU, narrower than Flexible filament');
    expect(screen.getByText('建议：TPE。')).toBeTruthy();

    await fireEvent.click(screen.getByRole('button', { name: '移除导入项' }));
    await fireEvent.click(await screen.findByRole('button', { name: '移除导入项' }));
    await screen.findByText('已移除导入项 Filament words。');
    expect(await screen.findByText('还没有术语。')).toBeTruthy();
  });

  describe('seeding from WordNet', () => {
    const status = (extra: Partial<WordNetStatus> = {}): WordNetStatus => ({
      name: 'WordNet 3.1',
      source_url: 'https://wordnetcode.princeton.edu/wn3.1.dict.tar.gz',
      default_source_url: 'https://wordnetcode.princeton.edu/wn3.1.dict.tar.gz',
      sha256: 'abc',
      size: 16358468,
      cached: false,
      notice: 'WordNet 3.1 Copyright 2011 by Princeton University.',
      ...extra,
    });

    it('says it downloads once, seeds the meanings asked for, and shows the license', async () => {
      let kept = false;
      let imports: TermImport[] = [];
      const { sent } = fakeApi({
        'GET /terms': () => ({ terms: [], links: [], imports }),
        'GET /terms/wordnet': () => status({ cached: kept }),
        'POST /terms/wordnet/seed': () => {
          kept = true;
          const imp: TermImport = { id: 'w1', name: 'WordNet 3.1', terms: 12, links: 4, added_by_name: 'Ada', created_at: '' };
          imports = [imp];
          return { status: 201, body: { import: imp, downloaded: true } };
        },
      });
      render(TermsPage, { params: {} });
      const kept1 = await screen.findByTestId('wordnet-kept');
      expect(kept1.textContent).toContain('尚未保存在此服务器上：初始化时会从 https://wordnetcode.princeton.edu/wn3.1.dict.tar.gz 下载一次（16 MB）。');
      // Only an admin sets where it comes from.
      expect(screen.queryByLabelText('下载地址')).toBeNull();
      expect(screen.getByText('WordNet 3.1 Copyright 2011 by Princeton University.')).toBeTruthy();

      // The three most used, to start with.
      expect((screen.getByLabelText('每个词的词义数量') as HTMLSelectElement).value).toBe('3');
      await fireEvent.change(screen.getByLabelText('每个词的词义数量'), { target: { value: '2' } });
      await fireEvent.click(screen.getByRole('button', { name: '从 WordNet 初始化' }));
      await screen.findByText('已从 WordNet 3.1 导入 12 个术语和 4 条关联。');
      expect(sent.find((r) => r.path === '/terms/wordnet/seed')!.body).toEqual({ senses: 2 });
      await vi.waitFor(() => expect(screen.getByTestId('wordnet-kept').textContent).toContain('已保存在此服务器上。'));
      expect(screen.queryByLabelText('或者上传文件')).toBeNull();
      expect(await screen.findByText('WordNet 3.1')).toBeTruthy();
    });

    it('says when there is nothing new', async () => {
      fakeApi({
        'GET /terms': () => ({ terms: [], links: [], imports: [] }),
        'GET /terms/wordnet': () => status({ cached: true }),
        'POST /terms/wordnet/seed': () => ({ import: null, downloaded: false, message: 'Nothing new: every term WordNet has for these names is here already' }),
      });
      render(TermsPage, { params: {} });
      await fireEvent.click(await screen.findByRole('button', { name: '从 WordNet 初始化' }));
      expect(await screen.findByText('Nothing new: every term WordNet has for these names is here already')).toBeTruthy();
    });

    it('lets an admin point it at a mirror, and anyone who manages terms upload it', async () => {
      session.permissions = ['terms.manage', 'settings.manage'];
      let source = 'https://wordnetcode.princeton.edu/wn3.1.dict.tar.gz';
      const { sent } = fakeApi({
        'GET /terms': () => ({ terms: [], links: [], imports: [] }),
        'GET /terms/wordnet': () => status({ source_url: source }),
        'PUT /terms/wordnet': (body) => {
          source = (body as { source_url: string }).source_url || status().default_source_url;
          return status({ source_url: source });
        },
        'PUT /terms/wordnet/file': () => status({ cached: true }),
      });
      render(TermsPage, { params: {} });
      await fireEvent.input(await screen.findByLabelText('下载地址'), { target: { value: ' http://mirror.lan/wn.tar.gz ' } });
      await fireEvent.click(screen.getByRole('button', { name: '保存地址' }));
      await screen.findByText('WordNet 的下载地址为 http://mirror.lan/wn.tar.gz。');
      expect(sent.find((r) => r.method === 'PUT' && r.path === '/terms/wordnet')!.body).toEqual({ source_url: 'http://mirror.lan/wn.tar.gz' });

      const file = new File([new Uint8Array([0x1f, 0x8b])], 'wn3.1.dict.tar.gz');
      await fireEvent.change(screen.getByLabelText('或者上传文件'), { target: { files: [file] } });
      await fireEvent.click(screen.getByRole('button', { name: '上传 WordNet' }));
      await screen.findByText('WordNet 3.1 已保存在此服务器上。');
    });

    it("says so in its place when its status can't be read", async () => {
      fakeApi({ 'GET /terms': () => ({ terms: [], links: [], imports: [] }) });
      render(TermsPage, { params: {} });
      expect(await screen.findByText(/无法从 WordNet 初始化/)).toBeTruthy();
      expect(screen.queryByRole('alert')).toBeNull();
    });
  });
});
