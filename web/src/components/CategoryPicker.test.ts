import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import type { Category } from '../lib/models';
import CategoryPicker from './CategoryPicker.svelte';

afterEach(() => cleanup());

const cat = (id: string, name: string, parent_id: string | null = null) => ({ id, name, parent_id }) as Category;
const categories = [cat('s', 'Storage'), cat('p', "Members' projects", 's'), cat('b', "Members' boxes", 's'), cat('b1', 'Small boxes', 'b'), cat('t', 'Tools')];

function picker(value: string[] = []) {
  const props = { value };
  render(CategoryPicker, { categories, value, label: 'Files into', id: 'cats', onchange: (v: string[]) => (props.value = v) });
  return props;
}

describe('CategoryPicker', () => {
  it('shows what is chosen, each with the way down to it, and removes one', async () => {
    const props = picker(['p', 't']);
    const field = screen.getByRole('group', { name: 'Files into' });
    expect(within(field).getByRole('button', { name: "移除 Members' projects" }).textContent).toContain("Storage / Members' projects");
    await fireEvent.click(screen.getByRole('button', { name: '移除 Tools' }));
    expect(props.value).toEqual(['p']);
  });

  it('opens one level at a time, goes down and back up, and chooses', async () => {
    const props = picker();
    await fireEvent.click(screen.getByRole('button', { name: '选择分类' }));
    expect(screen.getAllByRole('checkbox').map((c) => c.closest('label')!.textContent!.trim())).toEqual(['Storage', 'Tools']);

    await fireEvent.click(screen.getByRole('button', { name: '打开 Storage，其下有 2 个分类' }));
    expect(screen.getByRole('navigation', { name: '当前位置' }).textContent).toContain('Storage');
    expect(screen.getAllByRole('checkbox').map((c) => c.closest('label')!.textContent!.trim())).toEqual(['Storage 本身', "Members' boxes", "Members' projects"]);
    await fireEvent.click(screen.getByRole('checkbox', { name: "Members' boxes" }));
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Storage 本身' }));
    expect(props.value).toEqual(['b', 's']);
    expect(screen.getByRole('status').textContent).toBe('已选 2 个');

    await fireEvent.click(screen.getByRole('button', { name: '全部分类' }));
    expect(screen.getAllByRole('checkbox')).toHaveLength(2);
    await fireEvent.click(screen.getByRole('button', { name: '完成' }));
    expect(screen.queryByRole('checkbox')).toBeNull();
  });

  it('searches every level', async () => {
    picker();
    await fireEvent.click(screen.getByRole('button', { name: '选择分类' }));
    await fireEvent.input(screen.getByLabelText('查找分类'), { target: { value: 'box' } });
    expect(screen.getAllByRole('checkbox').map((c) => c.closest('label')!.textContent!.trim())).toEqual([
      "Storage / Members' boxes",
      "Storage / Members' boxes / Small boxes",
    ]);
    await fireEvent.input(screen.getByLabelText('查找分类'), { target: { value: 'nothing like it' } });
    expect(screen.getByText('没有分类名称包含该内容。')).toBeTruthy();
  });

  it('moves with the arrow keys, opening with → and going up with ←', async () => {
    picker();
    await fireEvent.click(screen.getByRole('button', { name: '选择分类' }));
    const storage = screen.getByRole('checkbox', { name: 'Storage' });
    storage.focus();
    await fireEvent.keyDown(storage, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(screen.getByRole('checkbox', { name: 'Tools' }));
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowUp' });
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowRight' });
    expect(document.activeElement).toBe(screen.getByRole('checkbox', { name: 'Storage 本身' }));
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowLeft' });
    expect(screen.getByRole('checkbox', { name: 'Tools' })).toBeTruthy();
  });
});
