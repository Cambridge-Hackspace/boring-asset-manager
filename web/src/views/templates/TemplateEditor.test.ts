import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import TemplateEditor from './TemplateEditor.svelte';
import { fakeApi } from '../../test/fetch';
import { session } from '../../lib/session.svelte';
import { NFC_MARK_D, type TemplateDoc } from '../../lib/template';

const template: TemplateDoc = {
  id: 'ql90',
  name: 'QL 90x29',
  units: 'mm',
  width: 90,
  height: 29,
  dpi: 300,
  elements: [{ type: 'text', x: 10, y: 5, width: 40, height: 10, content_binding: '{{asset.name}}', font_size: 12 }],
};

function api(extra: Record<string, (b: unknown) => unknown> = {}) {
  return fakeApi({
    'GET /generators': () => ({ generators: [{ type: 'qr', name: 'QR Code', error_correction_levels: ['M', 'L', 'Q', 'H'], code_rules: '', printable: true }] }),
    'GET /fields': () => ({ fields: [] }),
    'GET /templates/ql90': () => ({ template }),
    'GET /printers': () => ({ printers: [] }),
    'GET /printers/drivers': () => ({ drivers: [] }),
    'POST /templates/preview': () => '<svg/>',
    ...extra,
  });
}

const value = (selector: string) => (document.querySelector(selector) as HTMLInputElement).value;
const loaded = () => screen.findByDisplayValue('QL 90x29');
const canvasElement = (name: RegExp | string) => screen.getAllByRole('button', { name }).find((b) => b.hasAttribute('data-element'))!;
const layerNames = () =>
  within(screen.getByRole('list', { name: '图层' }))
    .getAllByRole('button')
    .filter((b) => b.title === '双击重命名')
    .map((b) => b.textContent?.trim());

// jsdom has no clipboard: one for a test, taken away after it.
function clipboard(fake: { writeText: (text: string) => Promise<void> }) {
  Object.defineProperty(navigator, 'clipboard', { value: fake, configurable: true });
  onTestFinished(() => void delete (navigator as { clipboard?: unknown }).clipboard);
}

async function saved(sent: { method: string; body: unknown }[]): Promise<TemplateDoc> {
  await fireEvent.click(screen.getByRole('button', { name: '保存' }));
  await vi.waitFor(() => expect(sent.some((r) => r.method === 'PUT')).toBe(true));
  return sent.find((r) => r.method === 'PUT')!.body as TemplateDoc;
}

beforeEach(() => {
  session.permissions = ['templates.manage'];
  vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => 'blob:preview', revokeObjectURL: () => {} }));
  localStorage.clear();
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('TemplateEditor', () => {
  it('lays out a toolbox, the tool options, the label, panels and a status bar', async () => {
    api();
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    expect(screen.getByRole('heading', { level: 1, name: 'QL 90x29' })).toBeTruthy();
    const tools = screen.getByRole('toolbar', { name: '工具' });
    expect(within(tools).getAllByRole('button').map((b) => b.getAttribute('aria-label'))).toEqual([
      '选择和移动', '文本', '码或二维码', '图片', '图标', '矩形', '椭圆', '直线', '多边形', '钢笔', '测量',
    ]);
    expect(screen.getByRole('group', { name: '工具选项' })).toBeTruthy();
    for (const panel of ['概览', '图层', '属性', '排列', '历史记录', '网格和参考线', '标签', '打印机', '预览数据']) {
      expect(screen.getByRole('button', { name: panel, expanded: true })).toBeTruthy();
    }
    // jsdom runs no workers: the server draws the label, and the status bar says so.
    expect(screen.getByText('实时预览不可用')).toBeTruthy();
    expect(screen.getByText('单击元素即可选中。在标签上拖动可框选。Shift+单击：选择多个。')).toBeTruthy();
  });

  it('previews through the server, and moves the selection with the arrow keys', async () => {
    const { sent } = api();
    render(TemplateEditor, { params: { id: 'ql90' } });
    await vi.waitFor(() => expect(sent.some((r) => r.path === '/templates/preview')).toBe(true));
    expect((sent.find((r) => r.path === '/templates/preview')!.body as { template: TemplateDoc }).template.elements).toHaveLength(1);

    // Focused, an element is selected, and its numbers are in the tool options.
    const box = await screen.findByRole('button', { name: '文本 1：{{asset.name}}', pressed: false });
    await fireEvent.focus(box);
    expect(box.getAttribute('aria-pressed')).toBe('true');
    await fireEvent.keyDown(box, { key: 'ArrowRight' });
    await fireEvent.keyDown(box, { key: 'ArrowDown', shiftKey: true });
    await fireEvent.keyDown(box, { key: 'ArrowRight', altKey: true });
    expect(value('#el-0-x')).toBe('10.55');
    expect(value('#el-0-y')).toBe('10');
    expect(screen.getByText('有未保存的更改')).toBeTruthy();

    await fireEvent.keyDown(window, { key: 'z', ctrlKey: true });
    await fireEvent.keyDown(window, { key: 'z', ctrlKey: true });
    expect(value('#el-0-y')).toBe('5');
    await fireEvent.keyDown(window, { key: 'Z', ctrlKey: true, shiftKey: true });
    expect(value('#el-0-y')).toBe('10');
  });

  it('keeps the newest preview when an earlier one answers after it', async () => {
    // Previews are held until released, the first one asked last.
    const held: { left: number; release: () => void }[] = [];
    let hold = false;
    const { sent } = api({
      'POST /templates/preview': (b) => {
        // The image is held; the description that comes with it, for text's drawn size, is not.
        if ((b as { format?: string }).format === 'json') return { elements: [] };
        if (!hold) return '<svg/>';
        return new Promise((resolve) => held.push({ left: (b as { template: TemplateDoc }).template.elements[0]!.x, release: () => resolve('<svg/>') }));
      },
    });
    let made = 0;
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => `blob:preview-${++made}`, revokeObjectURL: () => {} }));
    render(TemplateEditor, { params: { id: 'ql90' } });
    const image = () => screen.getByAltText('标签预览').getAttribute('src');
    await vi.waitFor(() => expect(image()).toBe('blob:preview-1'));

    hold = true;
    const box = await screen.findByRole('button', { name: '文本 1：{{asset.name}}', pressed: false });
    await fireEvent.focus(box);
    await fireEvent.keyDown(box, { key: 'ArrowRight' });
    await vi.waitFor(() => expect(held).toHaveLength(1));
    await fireEvent.keyDown(box, { key: 'ArrowRight' });
    await vi.waitFor(() => expect(held).toHaveLength(2));
    expect(held.map((h) => h.left)).toEqual([10.5, 11]);

    // The second answers first, and is shown; the first, late, is dropped.
    held[1]!.release();
    await vi.waitFor(() => expect(image()).toBe('blob:preview-2'));
    held[0]!.release();
    await new Promise((r) => setTimeout(r, 50));
    expect(image()).toBe('blob:preview-2');
    expect(sent.filter((r) => r.path === '/templates/preview' && !(r.body as { format?: string }).format)).toHaveLength(3);
  });

  it('deletes what is selected with Delete or Backspace, but not while a field is typed in', async () => {
    const two = { ...template, elements: [...template.elements, { type: 'text' as const, x: 60, y: 5, width: 20, height: 10, content_binding: 'B', font_size: 12 }] };
    api({ 'GET /templates/ql90': () => ({ template: two }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    const count = two.elements.length;
    // With nothing left, there is no list of layers.
    const layers = () => (screen.queryByRole('list', { name: '图层' }) ? layerNames().length : 0);
    expect(layers()).toBe(count);
    // Nothing selected, nothing comes off.
    await fireEvent.keyDown(window, { key: 'Delete' });
    expect(layers()).toBe(count);
    await fireEvent.keyDown(window, { key: 'a', ctrlKey: true });
    // In a field, the key edits the field.
    await fireEvent.keyDown(screen.getByLabelText('名称'), { key: 'Delete' });
    expect(layers()).toBe(count);
    await fireEvent.keyDown(window, { key: 'Delete' });
    expect(layers()).toBe(0);
    expect(screen.getByText(/未选择任何内容/)).toBeTruthy();
    await fireEvent.keyDown(window, { key: 'z', ctrlKey: true });
    expect(layers()).toBe(count);
    await fireEvent.keyDown(window, { key: 'a', ctrlKey: true });
    await fireEvent.keyDown(window, { key: 'Backspace' });
    expect(layers()).toBe(0);
  });

  it('selects all with Ctrl+A, none with Ctrl+Shift+A or Escape, and copies and pastes', async () => {
    const two = { ...template, elements: [...template.elements, { type: 'text' as const, x: 60, y: 5, width: 20, height: 10, content_binding: 'B', font_size: 12 }] };
    const { sent } = api({ 'GET /templates/ql90': () => ({ template: two }), 'PUT /templates/ql90': () => ({ template: two }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.keyDown(window, { key: 'a', ctrlKey: true });
    expect(screen.getByText('2 个元素')).toBeTruthy();
    await fireEvent.keyDown(window, { key: 'A', ctrlKey: true, shiftKey: true });
    expect(screen.queryByText('2 个元素')).toBeNull();
    await fireEvent.keyDown(window, { key: 'a', ctrlKey: true });
    await fireEvent.keyDown(window, { key: 'Escape' });
    expect(screen.getByText(/未选择任何内容/)).toBeTruthy();

    // Grouped, copied and pasted: a little way off, in a group of its own.
    await fireEvent.keyDown(window, { key: 'a', ctrlKey: true });
    await fireEvent.click(screen.getByRole('button', { name: '编组' }));
    expect(screen.getByText('分组 group-1')).toBeTruthy();
    await fireEvent.click(within(screen.getByRole('group', { name: '对齐' })).getByRole('button', { name: '上边缘' }));
    const data = new Map<string, string>();
    const clipboardData = { setData: (k: string, v: string) => data.set(k, v), getData: (k: string) => data.get(k) ?? '' };
    window.dispatchEvent(Object.assign(new Event('copy', { cancelable: true }), { clipboardData }));
    window.dispatchEvent(Object.assign(new Event('paste', { cancelable: true }), { clipboardData }));
    await vi.waitFor(() => expect(screen.getByText('分组 group-2')).toBeTruthy());

    const body = await saved(sent);
    expect(body.elements.map((e) => e.group)).toEqual(['group-1', 'group-1', 'group-2', 'group-2']);
    expect(body.elements.map((e) => e.y)).toEqual([5, 5, 7, 7]);
  });

  it('hides everything but the label with Tab, and shows it again', async () => {
    api();
    const { container } = render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    (document.activeElement as HTMLElement | null)?.blur();
    await fireEvent.keyDown(window, { key: 'Tab' });
    expect(screen.getByRole('button', { name: /仅画布模式。按 Tab/ })).toBeTruthy();
    expect((container.querySelector('aside[aria-label="面板"]') as HTMLElement).hidden).toBe(true);
    expect((container.querySelector('aside[aria-label="工具箱"]') as HTMLElement).hidden).toBe(true);
    // What was in the panels is kept, not made again.
    expect((document.querySelector('#tpl-name') as HTMLInputElement).value).toBe('QL 90x29');
    await fireEvent.keyDown(window, { key: 'Tab' });
    expect((container.querySelector('aside[aria-label="面板"]') as HTMLElement).hidden).toBe(false);
    // Focused on a field, Tab moves on, as it always does.
    (document.querySelector('#tpl-name') as HTMLElement).focus();
    await fireEvent.keyDown(document.querySelector('#tpl-name')!, { key: 'Tab' });
    expect((container.querySelector('aside[aria-label="面板"]') as HTMLElement).hidden).toBe(false);
  });

  it('collapses panels and moves them, as remembered in this browser', async () => {
    api();
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '排列', expanded: true }));
    expect(screen.getByRole('button', { name: '排列', expanded: false })).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: '上移 标签' }));
    const titles = () => screen.getAllByRole('button', { expanded: true }).concat(screen.getAllByRole('button', { expanded: false })).map((b) => b.id).filter((id) => id.startsWith('panel-'));
    expect(titles()).toContain('panel-label');
    expect(JSON.parse(localStorage.getItem('bam.editor.panels')!)).toEqual({
      order: ['overview', 'layers', 'properties', 'arrange', 'history', 'label', 'grid', 'printer', 'preview'],
      collapsed: ['arrange'],
    });
    cleanup();
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    expect(screen.getByRole('button', { name: '排列', expanded: false })).toBeTruthy();
    const order = [...document.querySelectorAll('[id^="panel-"]')].map((b) => b.id);
    expect(order).toEqual(['panel-overview', 'panel-layers', 'panel-properties', 'panel-arrange', 'panel-history', 'panel-label', 'panel-grid', 'panel-printer', 'panel-preview']);
  });

  it('zooms with the keys and the zoom box, and shows print size as approximate until calibrated', async () => {
    api();
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    const zoom = () => value('#zoom-level');
    // 1 is 100%: a printer dot a screen pixel.
    await fireEvent.keyDown(window, { key: '1' });
    expect(zoom()).toBe('100%');
    await fireEvent.keyDown(window, { key: '+' });
    expect(zoom()).toBe('150%');
    await fireEvent.keyDown(window, { key: '-' });
    await fireEvent.keyDown(window, { key: '-' });
    expect(zoom()).toBe('67%');
    // Typed in the zoom box.
    const box = document.querySelector('#zoom-level') as HTMLInputElement;
    await fireEvent.input(box, { target: { value: '250' } });
    await fireEvent.keyDown(box, { key: 'Enter' });
    expect(zoom()).toBe('250%');
    await fireEvent.input(box, { target: { value: '99999' } });
    await fireEvent.keyDown(box, { key: 'Enter' });
    expect(zoom()).toBe('6400%');

    // Print size keeps the percentage, at the label's real size: approximate here.
    await fireEvent.keyDown(window, { key: '1' });
    await fireEvent.click(screen.getByRole('button', { name: '打印尺寸' }));
    expect(screen.getByRole('button', { name: '打印尺寸' }).getAttribute('aria-pressed')).toBe('true');
    expect(zoom()).toBe('100%');
    await fireEvent.click(screen.getByRole('button', { name: '近似值：校准' }));
    await fireEvent.input(document.querySelector('#calibrate-mm')!, { target: { value: '75' } });
    await fireEvent.submit(document.querySelector('#calibrate-mm')!.closest('form')!);
    expect(screen.getByRole('button', { name: '已校准' })).toBeTruthy();
    expect(localStorage.getItem('bam.editor-print-size')).toBe('on');
    expect(Object.values(JSON.parse(localStorage.getItem('bam.screen-calibration')!))).toEqual([4]);
  });

  it('changes the units of the rulers from their menu', async () => {
    api();
    const { container } = render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.contextMenu(container.querySelector('[data-ruler="x"]')!);
    const menu = screen.getByRole('menu', { name: '标尺单位' });
    expect(within(menu).getByRole('menuitemradio', { name: '毫米' }).getAttribute('aria-checked')).toBe('true');
    await fireEvent.click(within(menu).getByRole('menuitemradio', { name: '英寸' }));
    expect(screen.queryByRole('menu')).toBeNull();
    expect(localStorage.getItem('bam.editor-ruler-units')).toBe('in');
  });

  it('gives numbers at an anchor, with the aspect locked or not, and takes units typed', async () => {
    const { sent } = api({ 'PUT /templates/ql90': () => ({ template }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.focus(canvasElement('文本 1：{{asset.name}}'));
    // At the top left, X and Y are the box's corner.
    expect([value('#el-0-x'), value('#el-0-y')]).toEqual(['10', '5']);
    await fireEvent.click(screen.getByRole('radio', { name: '中心' }));
    expect([value('#el-0-x'), value('#el-0-y')]).toEqual(['30', '10']);
    // Wider about the center, the height following with the aspect locked.
    await fireEvent.click(screen.getByRole('button', { name: '保持比例' }));
    await fireEvent.change(document.querySelector('#el-0-width')!, { target: { value: '8cm' } });
    expect([value('#el-0-width'), value('#el-0-height'), value('#el-0-x')]).toEqual(['80', '20', '30']);
    // The arrow keys step a field; Shift by ten.
    await fireEvent.keyDown(document.querySelector('#el-0-y')!, { key: 'ArrowUp', shiftKey: true });
    expect(value('#el-0-y')).toBe('20');
    // What cannot be read is put back.
    await fireEvent.change(document.querySelector('#el-0-x')!, { target: { value: 'wide' } });
    expect(value('#el-0-x')).toBe('30');
    expect((await saved(sent)).elements[0]).toMatchObject({ x: -10, y: 10, width: 80, height: 20 });
  });

  it('chooses what to snap to from one menu, remembered in this browser', async () => {
    api();
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '吸附到 ▾' }));
    const menu = screen.getByRole('menu', { name: '吸附到' });
    const items = within(menu).getAllByRole('menuitemcheckbox');
    expect(items.map((i) => [i.textContent?.trim(), i.getAttribute('aria-checked')])).toEqual([
      ['✓网格', 'true'],
      ['✓参考线', 'true'],
      ['✓其他元素：边缘和中心', 'true'],
      ['✓标签：边缘和中心', 'true'],
      ['✓旋转，吸附到 45°', 'true'],
    ]);
    await fireEvent.click(within(menu).getByRole('menuitemcheckbox', { name: /其他元素/ }));
    await fireEvent.click(within(menu).getByRole('menuitemcheckbox', { name: /旋转/ }));
    expect(JSON.parse(localStorage.getItem('bam.editor-snap')!)).toEqual({ grid: true, guides: true, elements: false, label: true });
    expect(localStorage.getItem('bam.editor-snap-angles')).toBe('off');
    await fireEvent.keyDown(menu, { key: 'Escape' });
    expect(screen.queryByRole('menu', { name: '吸附到' })).toBeNull();
  });

  it('keeps the grid with the template, and the guides shown, locked or deleted', async () => {
    const guided = { ...template, guides: { x: [45] } };
    const { sent } = api({ 'GET /templates/ql90': () => ({ template: guided }), 'PUT /templates/ql90': () => ({ template: guided }) });
    const { container } = render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    expect(container.querySelector('[data-grid]')).toBeNull();
    expect(container.querySelectorAll('line.guide')).toHaveLength(1);
    await fireEvent.click(screen.getByRole('checkbox', { name: '显示网格' }));
    expect(container.querySelector('[data-grid]')).not.toBeNull();
    // Equal spacing, until unlocked.
    await fireEvent.change(document.querySelector('#grid-x')!, { target: { value: '2' } });
    expect(value('#grid-y')).toBe('2');
    await fireEvent.click(screen.getByRole('button', { name: '保持间距相等' }));
    await fireEvent.change(document.querySelector('#grid-y')!, { target: { value: '1' } });
    await fireEvent.change(document.querySelector('#grid-offset-x')!, { target: { value: '0.5' } });
    await fireEvent.change(document.querySelector('#grid-subdivisions')!, { target: { value: '4' } });
    await fireEvent.click(screen.getByRole('checkbox', { name: '显示参考线' }));
    expect(container.querySelectorAll('line.guide')).toHaveLength(0);
    expect(localStorage.getItem('bam.editor-guides-shown')).toBe('off');
    await fireEvent.click(screen.getByRole('button', { name: '全部删除' }));
    const body = await saved(sent);
    expect(body.grid).toEqual({ x: 2, y: 1, offset_x: 0.5, subdivisions: 4, visible: true });
    expect(body.guides).toBeUndefined();
  });

  it('opens the menu from the keyboard, and stacks, locks, copies, pastes and deletes from it', async () => {
    const two = { ...template, layering: 'list' as const, elements: [...template.elements, { type: 'text' as const, x: 60, y: 5, width: 20, height: 10, content_binding: 'B', font_size: 12 }] };
    api({ 'GET /templates/ql90': () => ({ template: two }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    const first = canvasElement(/^文本 1/);
    await fireEvent.focus(first);
    await fireEvent.keyDown(first, { key: 'F10', shiftKey: true });
    const menu = screen.getByRole('menu', { name: '选择' });
    expect(within(menu).getByRole('menuitem', { name: '编组' }).hasAttribute('disabled')).toBe(true);
    await fireEvent.click(within(menu).getByRole('menuitem', { name: '置于顶层' }));
    expect(screen.queryByRole('menu')).toBeNull();
    expect(layerNames()).toEqual(['文本：{{asset.name}}', '文本：B']);

    await fireEvent.keyDown(canvasElement(/^文本 2/), { key: 'ContextMenu' });
    await fireEvent.click(screen.getByRole('menuitem', { name: '复制' }));
    await fireEvent.keyDown(canvasElement(/^文本 2/), { key: 'ContextMenu' });
    await fireEvent.click(screen.getByRole('menuitem', { name: '粘贴' }));
    expect(layerNames()).toEqual(['文本：{{asset.name}}', '文本：{{asset.name}}', '文本：B']);
    await fireEvent.keyDown(canvasElement(/^文本 3/), { key: 'ContextMenu' });
    await fireEvent.click(screen.getByRole('menuitem', { name: '删除' }));
    expect(layerNames()).toEqual(['文本：{{asset.name}}', '文本：B']);

    await fireEvent.keyDown(canvasElement(/^文本 1/), { key: 'ContextMenu' });
    // Escape closes it, doing nothing.
    await fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' });
    expect(screen.queryByRole('menu')).toBeNull();
    await fireEvent.keyDown(canvasElement(/^文本 1/), { key: 'ContextMenu' });
    await fireEvent.click(screen.getByRole('menuitem', { name: '锁定' }));
    expect(canvasElement(/^文本 1/).classList.contains('locked')).toBe(true);
  });

  it('hides an element while editing, though it still prints, and renames it', async () => {
    const { sent } = api({ 'PUT /templates/ql90': () => ({ template }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '隐藏 文本：{{asset.name}}' }));
    expect(screen.getByText('编辑时隐藏了 1 个元素。隐藏的元素仍会打印。')).toBeTruthy();
    // The label is drawn without it, and it cannot be taken on the label.
    await vi.waitFor(() => {
      const last = sent.filter((r) => r.path === '/templates/preview').at(-1)!.body as { template: TemplateDoc };
      expect(last.template.elements).toHaveLength(0);
    });
    expect(canvasElement(/^文本 1/).classList.contains('locked')).toBe(true);

    // Double-click names it; Escape lets a rename go.
    await fireEvent.dblClick(within(screen.getByRole('list', { name: '图层' })).getByRole('button', { name: '文本：{{asset.name}}' }));
    const input = screen.getByLabelText('文本：{{asset.name}} 的名称') as HTMLInputElement;
    await fireEvent.input(input, { target: { value: '  Asset   name ' } });
    await fireEvent.keyDown(input, { key: 'Enter' });
    expect(layerNames()).toEqual(['Asset name']);
    await fireEvent.keyDown(within(screen.getByRole('list', { name: '图层' })).getByRole('button', { name: 'Asset name' }), { key: 'F2' });
    await fireEvent.input(screen.getByLabelText('Asset name 的名称'), { target: { value: 'Other' } });
    await fireEvent.keyDown(screen.getByLabelText('Asset name 的名称'), { key: 'Escape' });
    expect(layerNames()).toEqual(['Asset name']);

    const body = await saved(sent);
    expect(body.elements).toHaveLength(1);
    expect(body.elements[0]).toMatchObject({ name: 'Asset name' });
  });

  it('shows groups as folders, opened and closed, renamed and hidden together', async () => {
    const grouped = {
      ...template,
      layering: 'list' as const,
      elements: [
        { type: 'text' as const, x: 1, y: 1, width: 10, height: 5, content_binding: 'A', font_size: 8, group: 'group-1' },
        { type: 'text' as const, x: 1, y: 10, width: 10, height: 5, content_binding: 'B', font_size: 8 },
        { type: 'text' as const, x: 1, y: 20, width: 10, height: 5, content_binding: 'C', font_size: 8, group: 'group-1' },
      ],
    };
    const { sent } = api({ 'GET /templates/ql90': () => ({ template: grouped }), 'PUT /templates/ql90': () => ({ template: grouped }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    // The group stands where its top member is, its members under it.
    expect(layerNames()).toEqual(['group-1', '文本：C', '文本：A', '文本：B']);
    await fireEvent.click(screen.getByRole('button', { name: '折叠分组 group-1' }));
    expect(layerNames()).toEqual(['group-1', '文本：B']);
    await fireEvent.click(screen.getByRole('button', { name: '展开分组 group-1' }));
    await fireEvent.click(screen.getByRole('button', { name: 'group-1' }));
    expect(screen.getByText('分组 group-1')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: '隐藏分组 group-1' }));
    expect(screen.getByText('编辑时隐藏了 2 个元素。隐藏的元素仍会打印。')).toBeTruthy();
    await fireEvent.dblClick(screen.getByRole('button', { name: 'group-1' }));
    await fireEvent.input(screen.getByLabelText('分组 group-1 的名称'), { target: { value: 'Header' } });
    await fireEvent.keyDown(screen.getByLabelText('分组 group-1 的名称'), { key: 'Enter' });
    expect((await saved(sent)).elements.map((e) => e.group)).toEqual(['Header', undefined, 'Header']);
  });

  it('lists every change by name, and goes back or on to any of them', async () => {
    api();
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '矩形' }), { detail: 0 });
    await fireEvent.click(screen.getByRole('button', { name: '向右旋转 90°' }));
    await fireEvent.click(screen.getByRole('button', { name: '置于底层' }));
    const history = () => within(screen.getByRole('list', { name: '历史记录' })).getAllByRole('button').map((b) => b.textContent?.trim());
    expect(history()).toEqual(['打开时', '添加 矩形', '更改 矩形', '置于底层']);
    expect(screen.getByRole('button', { name: '置于底层', current: 'step' })).toBeTruthy();
    // Back to just after it was added: one element on top, not turned.
    await fireEvent.click(within(screen.getByRole('list', { name: '历史记录' })).getByRole('button', { name: '添加 矩形' }));
    expect(layerNames()).toEqual(['矩形', '文本：{{asset.name}}']);
    await fireEvent.click(within(screen.getByRole('list', { name: '图层' })).getByRole('button', { name: '矩形' }));
    expect(value('#el-1-rotation')).toBe('0');
    // And on again.
    await fireEvent.click(within(screen.getByRole('list', { name: '历史记录' })).getByRole('button', { name: '置于底层' }));
    expect(layerNames()).toEqual(['文本：{{asset.name}}', '矩形']);
    await fireEvent.click(within(screen.getByRole('list', { name: '历史记录' })).getByRole('button', { name: '打开时' }));
    expect(layerNames()).toEqual(['文本：{{asset.name}}']);
  });

  it('fills a text box, between a least and a most size, from its properties', async () => {
    const { sent } = api({ 'PUT /templates/ql90': () => ({ template }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.focus(canvasElement('文本 1：{{asset.name}}'));
    expect(value('#el-0-fit')).toBe('shrink');
    expect(document.querySelector('#el-0-max')).toBeNull();
    await fireEvent.change(document.querySelector('#el-0-fit')!, { target: { value: 'fill' } });
    await fireEvent.change(document.querySelector('#el-0-max')!, { target: { value: '24' } });
    expect((await saved(sent)).elements[0]).toMatchObject({ fit: 'fill', max_font_size: 24 });
    // Back to shrinking, the most goes with it.
    await fireEvent.change(document.querySelector('#el-0-fit')!, { target: { value: 'shrink' } });
    const again = sent.filter((r) => r.method === 'PUT');
    // The first save done, the button reads Save again.
    await fireEvent.click(await screen.findByRole('button', { name: '保存' }));
    await vi.waitFor(() => expect(sent.filter((r) => r.method === 'PUT').length).toBe(again.length + 1));
    const last = sent.filter((r) => r.method === 'PUT').at(-1)!.body as TemplateDoc;
    expect(last.elements[0]!.fit).toBeUndefined();
    expect(last.elements[0]!.max_font_size).toBeUndefined();
  });

  const printers = () => ({
    printers: [
      { id: 'p0', name: 'Rollo', driver: 'tspl', model: 'Rollo X1038', media: '4x6', connection: { type: 'tcp', address: 'rollo' }, created_at: '', updated_at: '' },
      { id: 'p1', name: 'QL', driver: 'brother_ql', model: 'QL-810W', media: 'dk-11201', connection: { type: 'tcp', address: 'ql' }, created_at: '', updated_at: '',
        loaded: { id: 'dk-11201', name: 'DK-11201 29 × 90 mm die-cut', width_mm: 29, length_mm: 90, die_cut: true } },
    ],
  });

  it('checks the fit on the first printer that takes it, and shades what it does not print', async () => {
    const { sent } = api({
      'GET /printers': printers,
      'POST /printers/p0/fit': () => ({ fits: false, message: "This template can't print on Rollo: it is laid out at 300 DPI, but the Rollo X1038 prints at 203 DPI." }),
      'POST /printers/p1/fit': () => ({
        fits: true, warnings: ['Part of the template is where the printer does not print.'],
        printable: { x: 3.05, y: 1.55, width: 83.9, height: 25.9 }, edge_mm: 1, outside: [0], near_edge: [],
      }),
    });
    const { container } = render(TemplateEditor, { params: { id: 'ql90' } });
    // The Rollo does not take it, so the QL is chosen.
    expect(await screen.findByText('适合 QL，有 1 条警告。', {}, { timeout: 2000 })).toBeTruthy();
    expect(value('#tpl-printer')).toBe('p1');
    expect(screen.getByText('位于阴影标出的不可打印区域内：文本 1：{{asset.name}}。')).toBeTruthy();
    expect(screen.getByText('使用黑色和白色打印。')).toBeTruthy();
    expect(screen.getByText('已装纸：DK-11201 29 × 90 mm die-cut。')).toBeTruthy();
    // Four strips around what it prints, and the element reaching into them outlined.
    expect(container.querySelectorAll('.unprinted')).toHaveLength(4);
    expect(canvasElement(/^文本 1/).classList.contains('warned')).toBe(true);
    const fit = sent.find((r) => r.path === '/printers/p1/fit')!;
    expect(fit.body).toEqual({ width_mm: 90, height_mm: 29, dpi: 300, inks: ['black'], content: [{ x: 10, y: 5, width: 40, height: 10 }] });

    // The shading can be put away, and that is remembered.
    await fireEvent.click(screen.getByRole('checkbox', { name: '用阴影标出不可打印区域' }));
    await vi.waitFor(() => expect(container.querySelectorAll('.unprinted')).toHaveLength(0));
    expect(localStorage.getItem('bam.editor-printer-limits')).toBe('off');
    // Choosing None turns the check off, and is remembered.
    await fireEvent.change(document.querySelector('#tpl-printer')!, { target: { value: '' } });
    expect(localStorage.getItem('bam.editor-printer.ql90')).toBe('');
  });

  it('keeps a printer chosen by hand while it is still choosing one, and drops late answers', async () => {
    let release: () => void = () => {};
    const slow = new Promise<void>((r) => (release = r));
    let rolloChecks = 0;
    const { sent } = api({
      'GET /printers': printers,
      'POST /printers/p0/fit': async () => {
        if (++rolloChecks === 1) await slow;
        return { fits: true, warnings: [], printable: { x: 0, y: 0, width: 90, height: 29 }, edge_mm: 1, outside: [], near_edge: [] };
      },
      'POST /printers/p1/fit': () => ({ fits: false, message: "This template can't print on QL: wrong size." }),
    });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await vi.waitFor(() => expect(document.querySelector('#tpl-printer')).not.toBeNull());
    const select = document.querySelector('#tpl-printer') as HTMLSelectElement;
    await vi.waitFor(() => expect(sent.some((r) => r.path === '/printers/p0/fit')).toBe(true));
    await fireEvent.change(select, { target: { value: 'p1' } });
    expect(await screen.findByText(/can't print on QL/, {}, { timeout: 2000 })).toBeTruthy();
    release();
    await new Promise((r) => setTimeout(r, 400));
    expect(select.value).toBe('p1');
    expect(screen.queryByText('适合 Rollo。')).toBeNull();
  });

  it('test-prints the template as it is, saved or not', async () => {
    session.permissions = ['templates.manage', 'labels.print'];
    localStorage.setItem('bam.editor-printer.ql90', 'p1');
    const { sent } = api({
      'GET /printers': printers,
      'POST /printers/p1/fit': () => ({ fits: true, warnings: [], printable: { x: 0, y: 0, width: 90, height: 29 }, edge_mm: 1, outside: [], near_edge: [] }),
      'POST /printers/p1/test-print': () => ({ labels: 1, warnings: ["Part of the template is within 1 mm of the label's edge."] }),
    });
    render(TemplateEditor, { params: { id: 'ql90' } });
    expect(await screen.findByText('适合 QL。', {}, { timeout: 2000 })).toBeTruthy();
    // An unsaved change prints too.
    await fireEvent.change(document.querySelector('#tpl-height')!, { target: { value: '30' } });
    await fireEvent.click(screen.getByRole('button', { name: '测试打印' }));
    expect(await screen.findByText('已向 QL 发送测试标签。')).toBeTruthy();
    expect(within(screen.getByRole('list', { name: '已打印，但有警告' })).getByText(/within 1 mm/)).toBeTruthy();
    const printed = sent.find((r) => r.path === '/printers/p1/test-print')!.body as { template: TemplateDoc; asset_id?: string };
    expect(printed.template.height).toBe(30);
    expect(printed.asset_id).toBeUndefined();
  });

  it('scales the elements when taking the label size from a printer', async () => {
    api({ 'GET /printers': printers, 'GET /printers/drivers': () => ({ drivers: [] }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await vi.waitFor(() => expect(document.querySelector('#tpl-printer')).not.toBeNull());
    await fireEvent.change(document.querySelector('#tpl-printer')!, { target: { value: 'p1' } });
    await fireEvent.change(document.querySelector('#tpl-width')!, { target: { value: '180' } });
    await fireEvent.click(screen.getByRole('button', { name: '使用此打印机的标签尺寸' }));
    expect(value('#tpl-width')).toBe('90');
    await fireEvent.focus(canvasElement('文本 1：{{asset.name}}'));
    // Halved across, as the label was.
    expect(value('#el-0-x')).toBe('5');
  });

  it('keeps an adaptive template adaptive when saving it', async () => {
    const adaptive = { ...template, sizing: 'adaptive', adapt: { min_width: 25, max_width: 102, min_height: 20, max_height: 60, continuous_length: 'proportional' },
      elements: [{ ...template.elements[0]!, anchor_x: 'both' }] };
    const { sent } = api({ 'GET /templates/ql90': () => ({ template: adaptive }), 'PUT /templates/ql90': () => ({ template: adaptive }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.input(document.querySelector('#tpl-name')!, { target: { value: 'Any tag' } });
    const body = await saved(sent);
    expect(body).toMatchObject({ name: 'Any tag', sizing: 'adaptive', adapt: adaptive.adapt, elements: [{ anchor_x: 'both' }] });
  });

  it('makes a template adaptive, and sets how its elements follow the label', async () => {
    const { sent } = api({ 'PUT /templates/ql90': () => ({ template }), 'POST /templates/range': () => ({ fits: false, units: 'mm' }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('radio', { name: /适应多种尺寸/ }));
    expect(value('#tpl-min_width')).toBe('45');
    await fireEvent.change(document.querySelector('#tpl-min_width')!, { target: { value: '25' } });

    await fireEvent.click(within(screen.getByRole('list', { name: '图层' })).getByRole('button', { name: '文本：{{asset.name}}' }));
    await fireEvent.change(screen.getByLabelText('横向'), { target: { value: 'both' } });
    await fireEvent.change(screen.getByLabelText('放不下时'), { target: { value: 'alternative' } });
    await fireEvent.change(screen.getByLabelText('替代内容'), { target: { value: 'generator' } });
    const body = await saved(sent);
    expect(body.sizing).toBe('adaptive');
    expect(body.adapt).toMatchObject({ min_width: 25, max_width: 180, continuous_length: 'proportional' });
    expect(body.elements[0]).toMatchObject({ anchor_x: 'both', when_too_small: 'alternative', alternative: { type: 'generator' } });

    // Fixed again, the adaptive settings go.
    await fireEvent.click(screen.getByRole('radio', { name: /单一标签尺寸/ }));
    expect(document.querySelector('#tpl-min_width')).toBeNull();
    expect(screen.queryByLabelText('横向')).toBeNull();
  });

  it('undoes a field edit even after focus moves on, and not a rename', async () => {
    api();
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    const height = document.querySelector('#tpl-height') as HTMLInputElement;
    await fireEvent.focus(height);
    await fireEvent.change(height, { target: { value: '40' } });
    await fireEvent.focus(document.querySelector('#tpl-dpi')!);
    await fireEvent.click(screen.getByRole('button', { name: '撤销' }));
    expect(height.value).toBe('29');
    await fireEvent.input(document.querySelector('#tpl-name')!, { target: { value: 'Renamed' } });
    expect((screen.getByRole('button', { name: '撤销' }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('saves a new template and moves to the ID the server gave it', async () => {
    const id = '3f6c2a9e-8b1d-4e57-a0c4-91d2b7e5f803';
    const { sent } = api({ 'POST /templates': (b) => ({ status: 201, body: { template: { ...(b as TemplateDoc), id } } }) });
    render(TemplateEditor, { params: {} });
    expect(await screen.findByRole('heading', { level: 1, name: '新建模板' })).toBeTruthy();
    await fireEvent.input(document.querySelector('#tpl-name')!, { target: { value: 'Shelf tag' } });
    await fireEvent.click(screen.getByRole('button', { name: '保存' }));
    await vi.waitFor(() => expect(window.location.pathname).toBe(`/templates/${id}/edit`));
    expect((sent.find((r) => r.method === 'POST' && r.path === '/templates')!.body as TemplateDoc).name).toBe('Shelf tag');
  });

  it("copies a saved template's ID from its menu, rather than showing it (#171)", async () => {
    api();
    const writeText = vi.fn((_text: string) => Promise.resolve());
    clipboard({ writeText });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    expect(screen.queryByText('ql90')).toBeNull();
    const button = screen.getByRole('button', { name: '模板菜单' });
    await fireEvent.click(button);
    expect(button.getAttribute('aria-expanded')).toBe('true');
    await fireEvent.click(within(screen.getByRole('menu', { name: '模板' })).getByRole('menuitem', { name: '复制 ID' }));
    expect(screen.queryByRole('menu')).toBeNull();
    expect(writeText).toHaveBeenCalledWith('ql90');
    expect(await screen.findByText('已复制 QL 90x29 的 ID。')).toBeTruthy();
  });

  it('gives the ID to copy by hand when the clipboard refuses it', async () => {
    api();
    clipboard({ writeText: () => Promise.reject(new Error('denied')) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '模板菜单' }));
    await fireEvent.click(screen.getByRole('menuitem', { name: '复制 ID' }));
    expect((await screen.findByRole('alert')).textContent).toBe('无法复制 ID。ID 为 ql90。');
  });

  it('has no ID to copy before a new template is saved', async () => {
    api();
    render(TemplateEditor, { params: {} });
    await screen.findByRole('heading', { level: 1, name: '新建模板' });
    await fireEvent.click(screen.getByRole('button', { name: '模板菜单' }));
    expect(screen.getByRole('menuitem', { name: '复制 ID' }).hasAttribute('disabled')).toBe(true);
    await fireEvent.click(screen.getByRole('menuitem', { name: '查找操作…（Ctrl+Enter）' }));
    expect(screen.getByRole('dialog')).toBeTruthy();
  });

  it('adds the NFC 标记 from the action search', async () => {
    const { sent } = api();
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '模板菜单' }));
    await fireEvent.click(screen.getByRole('menuitem', { name: '查找操作…（Ctrl+Enter）' }));
    await fireEvent.input(screen.getByRole('combobox', { name: '搜索操作' }), { target: { value: '非接触' } });
    await fireEvent.pointerDown(screen.getByRole('option', { name: '添加 NFC 标记' }));
    const body = await saved(sent);
    expect(body.elements[1]).toMatchObject({ type: 'shape', shape: 'path', name: 'NFC 标记', d: NFC_MARK_D, fill: 'black', stroke: 'none' });
    expect(body.elements[1]!.width).toBe(body.elements[1]!.height);
  });

  it('saves, and shows save errors on the element they name', async () => {
    const { sent } = api({
      'PUT /templates/ql90': () => ({
        status: 400,
        body: { error: 'Invalid template', details: [{ path: 'elements[1].content_binding', message: 'unknown placeholder {{asset.nope}}' }] },
      }),
    });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    // From the keyboard, the code tool adds a code in the middle of the label.
    await fireEvent.click(screen.getByRole('button', { name: '码或二维码' }), { detail: 0 });
    const body = await saved(sent);
    expect(body.elements[1]).toMatchObject({ type: 'generator', generator_type: 'qr' });
    expect(await screen.findByText('unknown placeholder {{asset.nope}}')).toBeTruthy();
    expect(screen.getByText('码 2（qr）')).toBeTruthy();
    expect(canvasElement(/^码 2/).classList.contains('problem')).toBe(true);
  });

  it('keeps unsaved work in the browser and offers it back', async () => {
    api();
    const first = render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '文本' }), { detail: 0 });
    await vi.waitFor(() => expect(localStorage.getItem('bam.template-draft.ql90')).not.toBeNull());
    first.unmount();

    render(TemplateEditor, { params: { id: 'ql90' } });
    await fireEvent.click(await screen.findByRole('button', { name: '恢复这些更改' }));
    expect(within(screen.getByRole('list', { name: '图层' })).getAllByRole('listitem')).toHaveLength(2);
  });

  it('lists layers top first, and stacks them from the Arrange panel', async () => {
    const { sent } = api({ 'PUT /templates/ql90': () => ({ template }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '码或二维码' }), { detail: 0 });
    expect(layerNames()).toEqual(['二维码：{{scan_url}}', '文本：{{asset.name}}']);
    await fireEvent.click(screen.getByRole('button', { name: '置于底层' }));
    expect(layerNames()).toEqual(['文本：{{asset.name}}', '二维码：{{scan_url}}']);
    await fireEvent.click(screen.getByRole('button', { name: '上移一层' }));
    expect(layerNames()).toEqual(['二维码：{{scan_url}}', '文本：{{asset.name}}']);
    await fireEvent.click(screen.getByRole('button', { name: '撤销' }));
    expect(layerNames()).toEqual(['文本：{{asset.name}}', '二维码：{{scan_url}}']);
    // A locked element is not taken on the label, nor by Ctrl+A.
    await fireEvent.click(screen.getByRole('button', { name: '锁定 文本：{{asset.name}}' }));
    expect(canvasElement(/^文本 2/).classList.contains('locked')).toBe(true);
    await fireEvent.keyDown(window, { key: 'a', ctrlKey: true });
    expect(screen.getByText('码 1（qr）')).toBeTruthy();

    const body = await saved(sent);
    expect(body.layering).toBe('list');
    expect(body.elements.map((e) => e.type)).toEqual(['generator', 'text']);
    expect(body.elements[1]!.locked).toBe(true);
  });

  it('lists a template from before layering as it was drawn', async () => {
    api({
      'GET /templates/old': () => ({
        template: { ...template, id: 'old', elements: [{ type: 'generator', generator_type: 'qr', x: 1, y: 1, width: 9, height: 9 }, ...template.elements] },
      }),
    });
    render(TemplateEditor, { params: { id: 'old' } });
    await loaded();
    expect(layerNames()).toEqual(['二维码', '文本：{{asset.name}}']);
  });

  it('turns an element from the tool options', async () => {
    const { sent } = api({ 'PUT /templates/ql90': () => ({ template }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.focus(canvasElement('文本 1：{{asset.name}}'));
    await fireEvent.click(screen.getByRole('button', { name: '向右旋转 90°' }));
    expect(value('#el-0-rotation')).toBe('90');
    await fireEvent.change(document.querySelector('#el-0-rotation')!, { target: { value: '400' } });
    expect(value('#el-0-rotation')).toBe('40');
    expect(canvasElement(/^文本 1/).getAttribute('style')).toContain('rotate(40deg)');
    expect((await saved(sent)).elements[0]!.rotation).toBe(40);
  });

  it('pads a code, each side or all, in the template units, and names what is left over', async () => {
    const code = { ...template, elements: [{ type: 'generator' as const, generator_type: 'qr', x: 1, y: 1, width: 20, height: 20 }] };
    const { sent } = api({
      'GET /templates/ql90': () => ({ template: code }),
      'PUT /templates/ql90': () => ({ template: code }),
      'POST /templates/preview': (b) => {
        const body = b as { format?: string; template: TemplateDoc };
        if (body.format !== 'json') return '<svg/>';
        const left = body.template.elements[0]!.margin?.left === 0 ? 0 : 2;
        const pad = { top: 2, right: 2, bottom: 2, left };
        // Half a millimeter more each side, as the box is not a whole number of modules.
        const drawn = { top: 2.5, right: 2.5, bottom: 2.5, left: left + 0.5 };
        return {
          elements: [{ index: 0, code: { module: 0.5, module_dots: 6, margin: drawn, padding: pad, standard: { top: 2, right: 2, bottom: 2, left: 2 }, ...(left ? {} : { narrow: ['left'] }) } }],
          warnings: [],
        };
      },
    });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.focus(canvasElement(/^码 1/));
    // One field, the standard quiet zone as its placeholder.
    await vi.waitFor(() => expect((document.querySelector('#el-0-padding') as HTMLInputElement).placeholder).toBe('2 标准'));
    expect(screen.getByText(/横向 1 mm，纵向 1 mm 为剩余空间/)).toBeTruthy();
    // All sides at once, typed with a unit.
    await fireEvent.change(document.querySelector('#el-0-padding')!, { target: { value: '0.3cm' } });
    expect(value('#el-0-padding')).toBe('3');
    // Each side: the left to nothing, warned of.
    await fireEvent.click(screen.getByRole('button', { name: '分别设置' }));
    await fireEvent.change(document.querySelector('#el-0-padding-left')!, { target: { value: '0' } });
    expect(await screen.findByText(/码的标准静区在左侧不足/)).toBeTruthy();
    await fireEvent.change(document.querySelector('#el-0-code-align')!, { target: { value: 'left' } });
    await fireEvent.change(document.querySelector('#el-0-code-valign')!, { target: { value: 'top' } });
    expect((await saved(sent)).elements[0]).toMatchObject({
      margin: { top: 3, right: 3, bottom: 3, left: 0 },
      margin_unit: 'length',
      align: 'left',
      vertical_align: 'top',
    });
    // Back to the standard on every side.
    await fireEvent.click(screen.getByRole('button', { name: '标准' }));
    expect(value('#el-0-padding-top')).toBe('');
  });

  it('adds a shape from the keyboard, sets its paint, and chooses tools with the mouse', async () => {
    const { sent } = api({ 'PUT /templates/ql90': () => ({ template }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '矩形' }), { detail: 0 });
    expect(screen.getByText('形状 2（矩形）')).toBeTruthy();
    await fireEvent.click(within(screen.getByRole('radiogroup', { name: '填充' })).getByRole('radio', { name: '黑色' }));
    await fireEvent.change(document.querySelector('#el-1-radius')!, { target: { value: '2' } });
    await fireEvent.change(document.querySelector('#el-1-stroke-width')!, { target: { value: '0.05' } });
    expect(await screen.findByText(/其描边比 300 DPI 下的一个打印点还细/)).toBeTruthy();
    await fireEvent.click(within(screen.getByRole('radiogroup', { name: '描边' })).getByRole('radio', { name: '无' }));
    // A mouse click takes the tool in hand, to draw on the label; Escape puts it down.
    const ellipse = screen.getByRole('button', { name: '椭圆' });
    await fireEvent.click(ellipse, { detail: 1 });
    expect(ellipse.getAttribute('aria-pressed')).toBe('true');
    expect(screen.getByText('拖动以绘制椭圆，或单击放置。Esc：返回选择。')).toBeTruthy();
    await fireEvent.keyDown(window, { key: 'Escape' });
    expect(ellipse.getAttribute('aria-pressed')).toBe('false');
    expect(screen.getByRole('button', { name: '选择和移动' }).getAttribute('aria-pressed')).toBe('true');

    const body = await saved(sent);
    expect(body.elements[1]).toEqual({ type: 'shape', shape: 'rectangle', x: 37.75, y: 7.25, width: 14.5, height: 14.5, stroke: 'none', fill: 'black', corner_radius: 2 });
  });

  it('turns the template portrait and back, with what is on it, and chooses the feed', async () => {
    const { sent } = api({ 'PUT /templates/ql90': () => ({ template }), 'GET /printers': printers });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('radio', { name: '纵向' }));
    expect(value('#tpl-width')).toBe('29');
    expect(value('#tpl-height')).toBe('90');
    expect(canvasElement(/^文本 1/).getAttribute('style')).toContain('rotate(90deg)');
    await fireEvent.click(screen.getByRole('radio', { name: '横向' }));
    expect(value('#tpl-width')).toBe('90');
    await fireEvent.click(screen.getByRole('button', { name: '撤销' }));
    await fireEvent.change(await screen.findByLabelText('走纸方向'), { target: { value: 'along' } });
    const body = await saved(sent);
    expect(body).toMatchObject({ width: 29, height: 90, feed: 'along' });
    expect(body.elements[0]).toMatchObject({ rotation: 90 });
  });

  it('imports SVG artwork as shapes, selected together, saying what it left out', async () => {
    const shape = (x: number) => ({ type: 'shape' as const, shape: 'path' as const, x, y: 3, width: 5, height: 5, d: 'M0 0 L1 0 L1 1 Z', fill: 'black' as const, stroke: 'none' as const });
    const { sent } = api({
      'POST /templates/import-svg': () => ({ width: 72, height: 23.2, elements: [shape(10), shape(20)], skipped: ['text, which needs the fonts'] }),
      'PUT /templates/ql90': () => ({ template }),
    });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    const file = new File(['<svg viewBox="0 0 10 10"><path d="M0 0 L10 0 L10 10 Z"/></svg>'], 'logo.svg', { type: 'image/svg+xml' });
    await fireEvent.change(screen.getByLabelText('导入 SVG'), { target: { files: [file] } });
    expect(await screen.findByText('已从 logo.svg 导入 2 个形状。已忽略：text, which needs the fonts。')).toBeTruthy();
    expect(screen.getByText('2 个元素')).toBeTruthy();
    const asked = sent.find((r) => r.path === '/templates/import-svg')!.body as { svg: string; box: { x: number; width: number } };
    expect(asked.box).toMatchObject({ x: 9, width: 72 });
    expect((await saved(sent)).elements.map((e) => e.shape ?? e.type)).toEqual(['text', 'path', 'path']);
  });

  it('keeps guides and groups made before, though it has no tools for them yet', async () => {
    const kept = { ...template, guides: { x: [45] }, elements: [{ ...template.elements[0]!, group: 'group-1' }] };
    const { sent } = api({ 'GET /templates/ql90': () => ({ template: kept }), 'PUT /templates/ql90': () => ({ template: kept }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.change(document.querySelector('#tpl-dpi')!, { target: { value: '203' } });
    expect(await saved(sent)).toMatchObject({ dpi: 203, guides: { x: [45] }, elements: [{ group: 'group-1' }] });
  });
});

describe('TemplateEditor codes', () => {
  it('offers only the codes a label can print, not an NFC tag’s serial number', async () => {
    const { sent } = api({
      'GET /generators': () => ({
        generators: [
          { type: 'nfc', name: 'NFC tag', error_correction_levels: [], code_rules: '', printable: false },
          { type: 'qr', name: 'QR Code', error_correction_levels: ['M'], code_rules: '', printable: true },
        ],
      }),
      'PUT /templates/ql90': (b) => ({ template: b }),
    });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '码或二维码' }), { detail: 0 });
    expect(screen.queryByRole('option', { name: 'NFC tag' })).toBeNull();
    const body = await saved(sent);
    expect(body.elements[1]).toMatchObject({ type: 'generator', generator_type: 'qr' });
  });

  it('saves as a new template from the template menu, unsaved changes too, and opens it', async () => {
    const id = '7d1e4b2a-5c3f-4a8e-9b6d-0f2c8e1a4d57';
    const { sent } = api({ 'POST /templates': (b) => ({ status: 201, body: { template: { ...(b as TemplateDoc), id } } }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.input(document.querySelector('#tpl-name')!, { target: { value: 'QL 90x29 wide' } });
    await fireEvent.click(screen.getByRole('button', { name: '模板菜单' }));
    await fireEvent.click(within(screen.getByRole('menu', { name: '模板' })).getByRole('menuitem', { name: '另存为…' }));
    const name = document.querySelector('#save-as-name') as HTMLInputElement;
    expect(name.value).toBe('QL 90x29 wide 副本');
    await fireEvent.input(name, { target: { value: '  Bin tag  ' } });
    await fireEvent.click(screen.getByRole('button', { name: '保存副本', hidden: true }));
    await vi.waitFor(() => expect(window.location.pathname).toBe(`/templates/${id}/edit`));
    const body = sent.find((r) => r.method === 'POST' && r.path === '/templates')!.body as TemplateDoc;
    expect(body).toMatchObject({ name: 'Bin tag', width: 90, height: 29, elements: template.elements });
    // The original is left as it was saved.
    expect(sent.some((r) => r.method === 'PUT')).toBe(false);
    expect(localStorage.getItem('bam.template-draft.ql90')).toBeNull();
  });

  it('keeps the editor where it is when Save as is refused, and says why', async () => {
    const { sent } = api({ 'POST /templates': () => ({ status: 400, body: { error: 'Template is invalid', details: [{ path: 'name', message: 'must be 1-255 characters' }] } }) });
    render(TemplateEditor, { params: { id: 'ql90' } });
    await loaded();
    await fireEvent.click(screen.getByRole('button', { name: '模板菜单' }));
    await fireEvent.click(screen.getByRole('menuitem', { name: '另存为…' }));
    const before = window.location.pathname;
    await fireEvent.click(screen.getByRole('button', { name: '保存副本', hidden: true }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'POST' && r.path === '/templates')).toBe(true));
    expect(await screen.findByText('Template is invalid')).toBeTruthy();
    expect(window.location.pathname).toBe(before);
  });
});
