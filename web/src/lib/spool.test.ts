import { afterEach, describe, expect, it, vi } from 'vitest';
import { addedMessage, destinationName, entryWarnings, groupEntries, jobStateName, poolsFor, printedMessage, printersFor, queueNewLabels, rememberQueueNewLabels, shared, templatesFor, templateName } from './spool';
import type { Spool, SpoolEntry } from './models';

const entry = (id: string, destination: SpoolEntry['destination'], template: string | null): SpoolEntry => ({
  id,
  asset_id: `a-${id}`,
  asset_name: `Asset ${id}`,
  asset_archived: false,
  template_id: template,
  destination,
  copies: 1,
  added_by: { id: 'me', name: 'Me' },
  added_at: '2026-10-16T10:00:00Z',
  problems: [],
});

const spool = (entries: SpoolEntry[]): Spool => ({
  entries,
  templates: [
    { id: 'shelf', name: 'Shelf' },
    { id: 'tag', name: 'Tag' },
  ],
  printers: [
    { id: 'p1', name: 'Front desk' },
    { id: 'p2', name: 'Back room' },
  ],
  pools: [{ id: 'bench', name: 'Bench' }],
  fits: { shelf: ['p1'], tag: ['p1', 'p2'] },
  pool_fits: { shelf: [], tag: ['bench'] },
});

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe('the spool', () => {
  it('says what adding did', () => {
    expect(addedMessage({ added: [entry('1', '', null)], already_waiting: [], skipped: [] })).toBe('已将 1 个标签加入打印队列。');
    expect(
      addedMessage({
        added: [],
        already_waiting: ['a', 'b'],
        skipped: [
          { asset_id: 'c', reason: 'archived' },
          { asset_id: 'd', reason: 'not found' },
        ],
      }),
    ).toBe('没有新标签加入打印队列；已有 2 个标签在等待；1 个已归档，从未打印标签；1 个未找到。');
  });

  it('groups entries by printer and template, printers first and nowhere last', () => {
    const s = spool([entry('1', '', null), entry('2', 'download', 'tag'), entry('3', 'printer:p2', 'tag'), entry('4', 'printer:p1', 'shelf'), entry('5', 'printer:p1', 'shelf')]);
    expect(groupEntries(s).map((g) => [g.destination, g.templateId, g.entries.map((e) => e.id)])).toEqual([
      ['printer:p2', 'tag', ['3']],
      ['printer:p1', 'shelf', ['4', '5']],
      ['download', 'tag', ['2']],
      ['', null, ['1']],
    ]);
  });

  it('names destinations, gone ones too', () => {
    const s = spool([]);
    expect(destinationName(s, 'printer:p1')).toBe('Front desk');
    expect(destinationName(s, 'printer:gone')).toBe('已删除的打印机');
    expect(destinationName(s, 'download')).toBe('下载');
    expect(destinationName(s, '')).toBe('未选择打印机');
    expect(templateName(s, 'tag')).toBe('Tag');
    expect(templateName(s, 'gone')).toBe('已删除的模板');
    expect(templateName(s, null)).toBe('未选择模板');
  });

  it('offers only the printers a template suits, and the reverse', () => {
    const s = spool([]);
    expect(printersFor(s, 'shelf').map((p) => p.name)).toEqual(['Front desk']);
    expect(printersFor(s, null).length).toBe(2);
    expect(templatesFor(s, 'printer:p2').map((t) => t.name)).toEqual(['Tag']);
    expect(templatesFor(s, 'download').length).toBe(2);
  });

  it('finds what a selection shares', () => {
    expect(shared([entry('1', 'download', 'tag'), entry('2', 'download', 'shelf')], (e) => e.destination)).toBe('download');
    expect(shared([entry('1', 'download', 'tag'), entry('2', 'download', 'shelf')], (e) => e.template_id)).toBeUndefined();
    expect(shared([], (e: SpoolEntry) => e.id)).toBeUndefined();
  });

  it('remembers whether each person queues new labels, ticked at first', () => {
    expect(queueNewLabels('ada')).toBe(true);
    rememberQueueNewLabels('ada', false);
    expect(queueNewLabels('ada')).toBe(false);
    expect(queueNewLabels('bo')).toBe(true);
    // Storage that refuses falls back to ticked, and forgets quietly.
    vi.stubGlobal('localStorage', {
      getItem: () => {
        throw new Error('blocked');
      },
      setItem: () => {
        throw new Error('blocked');
      },
    });
    expect(queueNewLabels('ada')).toBe(true);
    expect(() => rememberQueueNewLabels('ada', false)).not.toThrow();
  });

  it('says what printing did, and how jobs stand', () => {
    const job = (labels: number) => ({ id: 'j', template_id: 't', template_name: 'Tag', printer_id: 'p', target: 'Front', download: false, state: 'waiting' as const, labels, printed: 0, entries: 1, created_by: { id: 'me' }, created_at: '' });
    expect(printedMessage({ jobs: [job(2), job(3)], skipped: [] })).toBe('已将 5 个标签发送打印，共 2 个任务。');
    expect(printedMessage({ jobs: [], skipped: [{ entry_id: 'e', asset_name: 'Saw', reason: '未选择模板' }] })).toBe(
      '没有可打印的标签；1 个标签被跳过：Saw（未选择模板）。',
    );
    expect(jobStateName({ state: 'waiting', download: false })).toBe('等待中');
    expect(jobStateName({ state: 'sending', download: false })).toBe('发送中');
    expect(jobStateName({ state: 'done', download: true })).toBe('已下载');
    expect(jobStateName({ state: 'done', download: false })).toBe('已打印');
    expect(jobStateName({ state: 'failed', download: false })).toBe('失败');
    expect(jobStateName({ state: 'canceled', download: false })).toBe('已取消');
  });

  it('knows pools: their names, the templates they take, and their warnings', () => {
    const s = spool([entry('1', 'pool:bench', 'tag'), entry('2', 'printer:p1', 'shelf')]);
    expect(destinationName(s, 'pool:bench')).toBe('Bench');
    expect(destinationName(s, 'pool:gone')).toBe('已删除的打印机池');
    expect(poolsFor(s, 'shelf')).toEqual([]);
    expect(poolsFor(s, 'tag').map((p) => p.name)).toEqual(['Bench']);
    expect(templatesFor(s, 'pool:bench').map((t) => t.name)).toEqual(['Tag']);
    // Pools print, so they come with the printers.
    expect(groupEntries(s).map((g) => g.destination)).toEqual(['pool:bench', 'printer:p1']);
    expect(printedMessage({ jobs: [], skipped: [], warnings: ['Wide sits out Bench'] })).toBe('没有可打印的标签。 Wide sits out Bench。');
  });
});

describe('entryWarnings', () => {
  const spool = { fit_warnings: { t1: { 'printer:p1': ['Content at the edge does not print.'], 'pool:b1': ['QL: Content at the edge does not print.'] } } };

  it('gives the warnings for where an entry is going', () => {
    expect(entryWarnings(spool, { template_id: 't1', destination: 'printer:p1' })).toEqual(['Content at the edge does not print.']);
    expect(entryWarnings(spool, { template_id: 't1', destination: 'pool:b1' })).toEqual(['QL: Content at the edge does not print.']);
  });

  it('gives none elsewhere, or without a template or destination', () => {
    expect(entryWarnings(spool, { template_id: 't1', destination: 'printer:p2' })).toEqual([]);
    expect(entryWarnings(spool, { template_id: null, destination: 'printer:p1' })).toEqual([]);
    expect(entryWarnings(spool, { template_id: 't1', destination: '' })).toEqual([]);
    expect(entryWarnings({}, { template_id: 't1', destination: 'printer:p1' })).toEqual([]);
  });
});
