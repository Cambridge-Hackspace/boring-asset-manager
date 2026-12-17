// Scan templates and scanning (docs/scanning.md).

import type { ReportSection, ReportSpec, ScanAction } from './models';

const actionLabels: Record<ScanAction, string> = {
  open: '打开页面',
  edit: '编辑',
  use: '领用',
  borrow: '借出',
  return: '归还',
  report: '报告问题',
  hooks: '钩子（例如“识别”）',
  add_similar: '添加类似资产',
  add_inside: '放入内部物品',
  flows: '流程（例如“领取”）',
};

/** A quick action's name, as editors and previews show it. */
export function scanActionLabel(action: ScanAction): string {
  return actionLabels[action] ?? action;
}

/** A new scan template: the asset's name and where it is, what it holds, and a way to its page. */
export function newScanSpec(): ReportSpec {
  return {
    filter: {},
    sections: [
      newScanSection('details'),
      newScanSection('table'),
      { type: 'actions', columns: [], actions: ['open'] },
    ],
  };
}

export function newScanSection(type: 'details' | 'table' | 'actions'): ReportSection {
  switch (type) {
    case 'details':
      return { type, title: '', columns: [{ heading: '名称', binding: '{{asset.name}}' }, { heading: '位置', binding: '{{asset.location}}' }] };
    case 'table':
      return { type, title: '内部物品', source: 'contents', columns: [{ heading: '物品', binding: '{{asset.name}}' }], sort_by: 0, descending: false };
    case 'actions':
      return { type, columns: [], actions: ['open'] };
  }
}

/** A scan template's spec as the API takes it: empty titles and defaults left out. */
export function cleanedScanSpec(spec: ReportSpec): ReportSpec {
  return {
    filter: {},
    sections: spec.sections.map((s) => {
      if (s.type === 'actions') return { type: 'actions', actions: [...(s.actions ?? [])] } as ReportSection;
      const out: ReportSection = { type: s.type, columns: s.columns.map((c) => ({ heading: c.heading, binding: c.binding })) };
      if (s.title?.trim()) out.title = s.title.trim();
      if (s.type === 'table') {
        out.source = 'contents';
        if (s.sort_by) out.sort_by = s.sort_by;
        if (s.descending) out.descending = true;
      }
      return out;
    }),
  };
}

/**
 * Where a code read by a camera or scanner, or typed, leads: a scan link or
 * an asset's address (from this or another of the server's addresses) to
 * its page here, and anything else to the scan page for that code. Null
 * for nothing.
 */
export function scanTarget(text: string): string | null {
  const t = text.trim();
  if (!t) return null;
  if (/^https?:\/\//i.test(t)) {
    try {
      const url = new URL(t);
      const m = /^\/(scan|assets)\/([^/]+)\/?$/.exec(url.pathname);
      if (m) return `/${m[1]}/${m[2]}`;
    } catch {
      // Not a link after all: look it up as a code.
    }
  }
  return `/scan/${encodeURIComponent(t)}`;
}
