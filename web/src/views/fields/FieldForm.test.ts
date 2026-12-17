import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import FieldForm from './FieldForm.svelte';
import { fakeApi } from '../../test/fetch';
import type { Field } from '../../lib/models';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const field = (over: Partial<Field> = {}): Field => ({
  id: 'f1',
  key: 'condition',
  label: 'Condition',
  validation_type: 'select',
  options: { choices: [{ label: 'Good', value: 'good' }], default: 'good' },
  created_at: '',
  updated_at: '',
  ...over,
});

describe('FieldForm', () => {
  it('creates a select field, suggesting the key from the label', async () => {
    const { sent } = fakeApi({ 'POST /fields': (b) => ({ status: 201, body: { field: { ...field(), ...(b as object) } } }) });
    const onsaved = vi.fn();
    render(FieldForm, { onsaved, oncancel: () => {} });

    await fireEvent.input(screen.getByLabelText('标签'), { target: { value: 'Shelf Location' } });
    expect((screen.getByLabelText('键') as HTMLInputElement).value).toBe('shelf_location');

    await fireEvent.change(screen.getByLabelText('类型'), { target: { value: 'select' } });
    // One box a choice: its value is made from its label.
    await fireEvent.input(screen.getByLabelText('选项 1'), { target: { value: 'Top Shelf' } });
    expect(screen.getByText('top_shelf')).toBeTruthy();
    expect(screen.queryByLabelText('选项 1 的值')).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: '添加选项' }));
    // A blank second choice is dropped rather than sent.
    await fireEvent.submit(screen.getByRole('button', { name: '创建字段' }));

    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    expect(sent[0]).toEqual({
      method: 'POST',
      path: '/fields',
      body: { key: 'shelf_location', label: 'Shelf Location', validation_type: 'select', options: { choices: [{ label: 'Top Shelf', value: 'top_shelf' }], default: null } },
    });
  });

  it('creates a person field naming several people, public', async () => {
    const { sent } = fakeApi({ 'POST /fields': (b) => ({ status: 201, body: { field: { ...field(), ...(b as object) } } }) });
    const onsaved = vi.fn();
    render(FieldForm, { onsaved, oncancel: () => {} });
    await fireEvent.input(screen.getByLabelText('标签'), { target: { value: 'Trained' } });
    await fireEvent.change(screen.getByLabelText('类型'), { target: { value: 'person' } });
    await fireEvent.click(screen.getByRole('checkbox', { name: /可多人/ }));
    await fireEvent.click(screen.getByRole('checkbox', { name: /公开/ }));
    await fireEvent.submit(screen.getByRole('button', { name: '创建字段' }));
    await vi.waitFor(() => expect(onsaved).toHaveBeenCalled());
    expect(sent[0]!.body).toEqual({ key: 'trained', label: 'Trained', validation_type: 'person', options: { multiple: true, public: true } });
  });

  it('stops making a value from the label once it is changed by hand', async () => {
    const { sent } = fakeApi({ 'POST /fields': (b) => ({ status: 201, body: { field: { ...field(), ...(b as object) } } }) });
    render(FieldForm, { onsaved: () => {}, oncancel: () => {} });
    await fireEvent.input(screen.getByLabelText('标签'), { target: { value: 'Size' } });
    await fireEvent.change(screen.getByLabelText('类型'), { target: { value: 'select' } });
    await fireEvent.input(screen.getByLabelText('选项 1'), { target: { value: 'Small' } });
    await fireEvent.click(screen.getByRole('button', { name: '更改选项 1 的值' }));
    await fireEvent.input(screen.getByLabelText('选项 1 的值'), { target: { value: 's' } });
    await fireEvent.input(screen.getByLabelText('选项 1'), { target: { value: 'Smallest' } });
    // Two choices made the same are said to clash before the server refuses them.
    await fireEvent.click(screen.getByRole('button', { name: '添加选项' }));
    await fireEvent.input(screen.getByLabelText('选项 2'), { target: { value: 'S' } });
    expect(screen.getByText(/两个选项都存储为/).textContent).toContain('s');
    await fireEvent.input(screen.getByLabelText('选项 2'), { target: { value: '10 mm' } });
    expect(screen.queryByText(/两个选项都存储为/)).toBeNull();
    await fireEvent.submit(screen.getByRole('button', { name: '创建字段' }));
    await vi.waitFor(() => expect(sent).toHaveLength(1));
    expect((sent[0]!.body as Field).options!.choices).toEqual([
      { label: 'Smallest', value: 's' },
      { label: '10 mm', value: '10_mm' },
    ]);
  });

  it('never changes a value already stored by itself, and warns before it is changed', async () => {
    const { sent } = fakeApi({ 'PUT /fields/f1': (b) => ({ field: { ...field(), ...(b as object) } }) });
    render(FieldForm, { field: field(), onsaved: () => {}, oncancel: () => {} });
    await fireEvent.input(screen.getByLabelText('选项 1'), { target: { value: 'Very good' } });
    expect(screen.getByText('good')).toBeTruthy();
    expect(screen.queryByRole('note')).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: '更改选项 1 的值' }));
    expect(screen.getByRole('note').textContent).toBe('仍保留旧值的资产会继续保留该值，它将不再匹配任何选项。');
    // A choice added while editing is made from its label.
    await fireEvent.click(screen.getByRole('button', { name: '添加选项' }));
    await fireEvent.input(screen.getByLabelText('选项 2'), { target: { value: 'Worn out' } });
    // Removing the first leaves the second as it was.
    await fireEvent.click(screen.getByRole('button', { name: '删除选项 1' }));
    await fireEvent.input(screen.getByLabelText('选项 1'), { target: { value: 'Worn through' } });
    await fireEvent.submit(screen.getByRole('button', { name: '保存' }));
    await vi.waitFor(() => expect(sent).toHaveLength(1));
    expect((sent[0]!.body as Field).options!.choices).toEqual([{ label: 'Worn through', value: 'worn_through' }]);
  });

  it('edits without sending the key, and shows server errors', async () => {
    const { sent } = fakeApi({ 'PUT /fields/f1': () => ({ status: 400, body: { error: 'select default value must match one of the available choices' } }) });
    render(FieldForm, { field: field(), onsaved: () => {}, oncancel: () => {} });
    expect((screen.getByLabelText('键') as HTMLInputElement).disabled).toBe(true);
    await fireEvent.submit(screen.getByRole('button', { name: '保存' }));
    expect(await screen.findByRole('alert')).toHaveProperty('textContent', expect.stringContaining('default value must match'));
    expect(sent[0]!.body).toEqual({ label: 'Condition', validation_type: 'select', options: { choices: [{ label: 'Good', value: 'good' }], default: 'good' } });
  });
});
