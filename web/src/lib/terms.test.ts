import { describe, expect, it } from 'vitest';
import { neighborsOf, parseImport, sourceOf, splitNames, termMatches } from './terms';
import type { Term, TermLink } from './models';

const term = (id: string, label: string, alt_labels: string[] = [], note = ''): Term => ({ id, label, alt_labels, note, source: 'person', created_at: '', updated_at: '' });
const link = (term_id: string, relation: 'broader' | 'related', other_id: string): TermLink => ({ term_id, other_id, relation, source: 'person', created_at: '' });

describe('terms', () => {
  it('says where a term came from', () => {
    expect(sourceOf({ source: 'person', added_by_name: 'Ada' })).toBe('由 Ada 添加');
    expect(sourceOf({ source: 'agent', added_by_name: 'Ada', via: 'Claude Desktop' })).toBe('由 Ada 经由 Claude Desktop 添加');
    expect(sourceOf({ source: 'agent', via: 'Claude Desktop' })).toBe('经由 Claude Desktop 添加');
    expect(sourceOf({ source: 'import', import_id: 'i1' }, [{ id: 'i1', name: 'Filament words', terms: 3, links: 2, created_at: '' }])).toBe('来自导入项“Filament words”');
    expect(sourceOf({ source: 'import', import_id: 'gone' })).toBe('来自某个导入项');
    // Those who don't manage terms aren't told who added them.
    expect(sourceOf({ source: 'person' })).toBe('');
  });

  it('finds the terms a term links to, either way round', () => {
    const links = [link('tpu', 'broader', 'flex'), link('flex', 'broader', 'fil'), link('tpe', 'related', 'tpu')];
    expect(neighborsOf('flex', links)).toEqual({ broader: ['fil'], narrower: ['tpu'], related: [] });
    expect(neighborsOf('tpu', links)).toEqual({ broader: ['flex'], narrower: [], related: ['tpe'] });
  });

  it('reads other names one per line or by commas, and finds a term by any name', () => {
    expect(splitNames('TPU,  thermoplastic polyurethane\n\n Ninjaflex ')).toEqual(['TPU', 'thermoplastic polyurethane', 'Ninjaflex']);
    const tpu = term('tpu', 'TPU', ['thermoplastic  polyurethane'], 'Bends.');
    expect(termMatches(tpu, 'thermoplastic POLY')).toBe(true);
    expect(termMatches(tpu, 'bends')).toBe(true);
    expect(termMatches(tpu, 'nylon')).toBe(false);
    expect(termMatches(tpu, '  ')).toBe(true);
  });

  it('reads a file to import, as a list or with a name', () => {
    expect(parseImport('[{"label": "TPU", "broader": ["Flexible filament"], "related": [1, "TPE"]}]', 'words')).toEqual({
      name: 'words',
      terms: [{ label: 'TPU', alt_labels: [], note: '', broader: ['Flexible filament'], related: ['TPE'] }],
    });
    expect(parseImport('{"name": "Filament words", "terms": [{"label": "PLA", "alt_labels": ["polylactic acid"]}]}', 'file').name).toBe('Filament words');
    expect(() => parseImport('not json', 'x')).toThrow('文件不是 JSON 格式。');
    expect(() => parseImport('[]', 'x')).toThrow('文件中没有术语：请提供术语列表，或 {"name", "terms"} 形式的对象。');
    expect(() => parseImport('[{"label": "PLA"}, {"note": "no label"}]', 'x')).toThrow('第 2 个术语缺少名称。');
  });
});
