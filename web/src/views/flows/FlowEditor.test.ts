import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import FlowEditor from './FlowEditor.svelte';
import { fakeApi } from '../../test/fetch';
import { session } from '../../lib/session.svelte';
import type { Flow } from '../../lib/flows';
import { kindHelp, kindLabels } from '../../lib/flowEditor';

beforeEach(() => {
  session.permissions = ['flows.manage', 'flows.run', 'assets.read'];
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const flow: Flow = {
  id: 'f1',
  slug: 'leave',
  name: 'Leave something',
  enabled: true,
  created_at: '',
  updated_at: '',
  definition: {
    version: 2,
    category_ids: ['short', 'long'],
    steps: [
      { id: 'kind', kind: 'choose_category', title: 'What are you leaving?' },
      {
        id: 'about',
        kind: 'form',
        title: 'About it',
        questions: [
          { key: 'name', label: 'What is it?', type: 'text', required: true },
          { key: 'until', label: 'Until', type: 'date' },
        ],
      },
      {
        id: 'set',
        kind: 'set_fields',
        fields: [
          { field: 'owner', value: '{user}' },
          { field: 'until', value: '{until}' },
        ],
      },
      { id: 'file', kind: 'create', name: '{name}' },
      { id: 'done', kind: 'done', title: 'Filed' },
    ],
  },
};

function api(save: (body: unknown) => unknown, f: Flow = flow, more: Parameters<typeof fakeApi>[0] = {}) {
  return fakeApi({
    ...more,
    'GET /categories': () => ({
      categories: [
        { id: 'short', name: 'Short boards', color_hex: '#15803d' },
        { id: 'long', name: 'Long boards', color_hex: '#1d4ed8' },
      ],
    }),
    'GET /flows': () => ({ flows: [f] }),
    'GET /flows/leave': () => ({ flow: f }),
    'GET /categories/short/fields': () => ({ fields: [{ field: { id: 'o', key: 'owner', label: 'Owner', validation_type: 'text' }, is_required: true }] }),
    'GET /categories/long/fields': () => ({
      fields: [
        { field: { id: 'o', key: 'owner', label: 'Owner', validation_type: 'text' }, is_required: true },
        { field: { id: 'u', key: 'until', label: 'Leave by', validation_type: 'date' }, is_required: false },
        {
          field: { id: 'g', key: 'grain', label: 'Grain', validation_type: 'select', options: { choices: [{ label: 'Oak', value: 'oak' }, { label: 'Pine', value: 'pine' }] } },
          is_required: false,
        },
      ],
    }),
    'PUT /flows/leave': save,
  });
}

describe('FlowEditor', () => {
  it('opens one step at a time, previews it, and says what stops saving beside its step', async () => {
    const { sent } = api(() => ({ status: 400, body: { error: 'The flow cannot be saved', problems: [{ step: 'file', message: 'its steps use assets.write, which you do not hold' }] } }));
    render(FlowEditor, { params: { slug: 'leave' } });
    const steps = await screen.findByRole('list', { name: '步骤' });
    expect(within(steps).getAllByRole('listitem')).toHaveLength(5);

    // The first step starts open, and only it shows its settings.
    expect(screen.getByRole('button', { name: '1. 选择分类：What are you leaving?' }).getAttribute('aria-expanded')).toBe('true');
    expect(within(steps).getAllByLabelText('标题')).toHaveLength(1);
    // A step's ID is the API's, not something to type (#171).
    expect(within(steps).queryByLabelText('名称')).toBeNull();

    // The form asks its own questions, of any type; its preview shows them
    // as a phone would.
    await fireEvent.click(screen.getByRole('button', { name: '2. 表单：About it' }));
    expect(screen.getByRole('button', { name: '1. 选择分类：What are you leaving?' }).getAttribute('aria-expanded')).toBe('false');
    // Counted as a run counts them: Set fields, Create and Done ask nothing.
    expect(screen.getByText('预览 · 第 2 步，共 2 步')).toBeTruthy();
    const preview = screen.getByRole('figure', { name: '手机显示效果预览' });
    expect(preview.textContent).toContain('What is it? *');
    expect(preview.textContent).toContain('日期');
    // The form no longer lists the categories' fields.
    expect(screen.queryByText('Ask it')).toBeNull();
    const second = screen.getByRole('group', { name: '问题 2' });
    await fireEvent.input(within(second).getByRole('textbox', { name: '问题 2' }), { target: { value: 'Leave until' } });
    expect(preview.textContent).toContain('Leave until');
    await fireEvent.input(within(second).getByLabelText('问题 2 的帮助文本'), { target: { value: "When you'll take it home" } });
    expect(preview.textContent).toContain("When you'll take it home");
    expect(within(second).getAllByRole('option').map((o) => o.textContent)).toEqual(['文本', '长文本', '数字', '日期', '是或否', '单选', '人员', '照片']);

    // A yes/no question's default is yes or no.
    await fireEvent.click(screen.getByRole('button', { name: '添加问题' }));
    const third = screen.getByRole('group', { name: '问题 3' });
    await fireEvent.input(within(third).getByRole('textbox', { name: '问题 3' }), { target: { value: 'Fragile?' } });
    await fireEvent.change(within(third).getByLabelText('问题 3 的类型'), { target: { value: 'yes_no' } });
    await fireEvent.change(within(third).getByLabelText('问题 3 的默认值'), { target: { value: 'no' } });
    expect(preview.textContent).toContain('是否');

    // A choice lists its choices, each answered as a value made from it.
    await fireEvent.click(screen.getByRole('button', { name: '添加问题' }));
    const fourth = screen.getByRole('group', { name: '问题 4' });
    await fireEvent.input(within(fourth).getByRole('textbox', { name: '问题 4' }), { target: { value: 'Which wood?' } });
    await fireEvent.change(within(fourth).getByLabelText('问题 4 的类型'), { target: { value: 'choice' } });
    await fireEvent.input(within(fourth).getByLabelText('问题 4 的选项 1'), { target: { value: 'Red oak' } });
    expect(within(fourth).getByText(/答案值/).textContent).toContain('red_oak');
    await fireEvent.click(within(fourth).getByRole('button', { name: '添加选项' }));
    await fireEvent.input(within(fourth).getByLabelText('问题 4 的选项 2'), { target: { value: 'Pine' } });
    expect(preview.textContent).toContain('Red oak');
    expect(preview.textContent).toContain('Pine');
    // Moved up, it is asked third.
    await fireEvent.click(within(fourth).getByRole('button', { name: '上移问题 4' }));
    expect(within(screen.getByRole('group', { name: '问题 3' })).getByRole('textbox', { name: '问题 3' })).toHaveProperty('value', 'Which wood?');

    // The server's problems show beside the step they name, by its ID.
    await fireEvent.click(screen.getByRole('button', { name: '4. 创建' }));
    expect(screen.getByText('预览 · 无需询问，运行时自动执行并继续')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    const problem = await screen.findByText('its steps use assets.write, which you do not hold');
    expect(problem.closest('li')!.textContent).toContain('4. 创建');
    const body = sent.find((r) => r.method === 'PUT')!.body as { definition: Flow['definition'] };
    expect(body.definition.version).toBe(2);
    expect(body.definition.steps[1]!.questions).toEqual([
      { key: 'name', label: 'What is it?', type: 'text', required: true },
      { key: 'until', label: 'Leave until', type: 'date', help: "When you'll take it home" },
      { key: 'which_wood', label: 'Which wood?', type: 'choice', default: '', options: [{ value: 'red_oak', label: 'Red oak' }, { value: 'pine', label: 'Pine' }] },
      { key: 'fragile', label: 'Fragile?', type: 'yes_no', default: 'no' },
    ]);
    // The steps keep their IDs, so runs under way still match.
    expect(body.definition.steps.map((s) => s.id)).toEqual(['kind', 'about', 'set', 'file', 'done']);
  });

  it("sets fields chosen by category, says where it sets them, and checks them as the server does", async () => {
    const { sent } = api(() => ({ flow }));
    render(FlowEditor, { params: { slug: 'leave' } });
    await fireEvent.click(await screen.findByRole('button', { name: '3. 设置字段' }));
    expect(screen.getByText('设置到新资产上，随归档生效')).toBeTruthy();
    const first = screen.getByRole('group', { name: '字段 1' });
    // Chosen from the fields each category records, by their own labels.
    await vi.waitFor(() => expect(within(first).getAllByRole('group').map((g) => g.getAttribute('label'))).toEqual(['Short boards', 'Long boards']));
    const [short, long] = within(first).getAllByRole('group');
    // Those a category requires say so, as Create needs them (#172).
    await vi.waitFor(() => expect([...short!.querySelectorAll('option')].map((o) => o.textContent)).toEqual(['Owner（必填）']));
    expect([...long!.querySelectorAll('option')].map((o) => o.textContent)).toEqual(['Owner（必填）', 'Leave by', 'Grain']);
    const required = within(first).getByText('Short boards和Long boards 要求必填');
    expect(within(first).getByLabelText('字段 1').getAttribute('aria-describedby')).toBe(required.id);
    expect(within(screen.getByRole('group', { name: '字段 2' })).queryByText(/要求必填/)).toBeNull();
    expect((within(first).getByLabelText('字段 1 的值') as HTMLInputElement).value).toBe('{user}');

    // A choice field offers its choices.
    await fireEvent.click(screen.getByRole('button', { name: '添加字段' }));
    const third = screen.getByRole('group', { name: '字段 3' });
    await fireEvent.change(within(third).getByLabelText('字段 3'), { target: { value: 'grain' } });
    expect(within(third).getByText('可选值：oak, pine')).toBeTruthy();
    const offered = third.querySelectorAll('datalist option');
    expect([...offered].map((o) => (o as HTMLOptionElement).value)).toEqual(['oak', 'pine']);
    // One it does not offer stops saving, said beside the step.
    await fireEvent.input(within(third).getByLabelText('字段 3 的值'), { target: { value: 'teak' } });
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    expect((await screen.findByText('Grain：“teak”不是它的选项之一。')).closest('li')!.textContent).toContain('3. 设置字段');
    expect(sent.some((r) => r.method === 'PUT')).toBe(false);

    // So does a field a category requires and nothing sets, which the
    // step says before saving.
    expect(screen.queryByText(/^创建步骤还需要以下字段/)).toBeNull();
    await fireEvent.click(within(screen.getByRole('group', { name: '字段 1' })).getByRole('button', { name: '移除字段 1' }));
    expect(screen.getByText(/^创建步骤还需要以下字段/).textContent).toContain('Owner（Short boards和Long boards 要求必填）。');
    await fireEvent.input(within(screen.getByRole('group', { name: '字段 2' })).getByLabelText('字段 2 的值'), { target: { value: 'oak' } });
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    expect((await screen.findByText('Short boards 需要 Owner，但之前的“设置字段”步骤没有设置。')).closest('li')!.textContent).toContain('4. 创建');

    // Moved after Create, it sets the asset filed.
    await fireEvent.click(screen.getByRole('button', { name: '下移步骤 3' }));
    expect(screen.getByText('设置到归档的资产上')).toBeTruthy();

    // Change sets no fields: Set fields does, and is a step to add.
    await fireEvent.click(screen.getByRole('button', { name: '添加步骤' }));
    expect(screen.getByRole('menuitem', { name: '设置字段' })).toBeTruthy();
    await fireEvent.click(screen.getByRole('menuitem', { name: '变更' }));
    const change = screen.getByRole('group', { name: '更改 1' });
    expect(within(change).getAllByRole('option').map((o) => o.textContent)).not.toContain('设置字段');
  });

  it('adds a step before Done, and moves steps but not Done', async () => {
    api(() => ({ flow }));
    render(FlowEditor, { params: { slug: 'leave' } });
    const steps = await screen.findByRole('list', { name: '步骤' });
    await fireEvent.click(screen.getByRole('button', { name: '添加步骤' }));
    await fireEvent.click(screen.getByRole('menuitem', { name: '确认' }));
    const headings = () => within(steps).getAllByRole('heading').map((h) => h.textContent?.trim());
    expect(headings().at(-2)).toBe('5. 确认：这样对吗？');
    expect(headings().at(-1)).toBe('6. 完成：Filed');
    expect((screen.getByRole('button', { name: '下移步骤 5' }) as HTMLButtonElement).disabled).toBe(true);
    await fireEvent.click(screen.getByRole('button', { name: '上移步骤 5' }));
    expect(headings()[3]).toBe('4. 确认：这样对吗？');
    // The step added opens, and stays open as it moves.
    expect(screen.getByRole('button', { name: '4. 确认：这样对吗？' }).getAttribute('aria-expanded')).toBe('true');
    // Moving another step past it keeps it open too.
    await fireEvent.click(screen.getByRole('button', { name: '下移步骤 3' }));
    expect(screen.getByRole('button', { name: '3. 确认：这样对吗？' }).getAttribute('aria-expanded')).toBe('true');
  });

  it("makes a question's key from its text, and warns before renaming one a later step uses (#171)", async () => {
    const asked: Flow = {
      ...flow,
      definition: {
        ...flow.definition,
        steps: [
          flow.definition.steps[0]!,
          { id: 'about', kind: 'form', title: 'About it', questions: [{ key: 'what', label: 'What is it?' }] },
          { id: 'set', kind: 'set_fields', fields: [{ field: 'owner', value: '{user}' }] },
          { id: 'file', kind: 'create', name: '{owner}: {what}' },
          { id: 'done', kind: 'done', title: 'Filed', text: 'Filed {what}.' },
        ],
      },
    };
    const { sent } = api(() => ({ flow: asked }), asked);
    render(FlowEditor, { params: { slug: 'leave' } });
    await fireEvent.click(await screen.findByRole('button', { name: '2. 表单：About it' }));
    const first = screen.getByRole('group', { name: '问题 1' });
    // The question comes first, its key under it; a key it came with stays
    // as it is when the question is reworded.
    expect(within(first).getByText('{what}')).toBeTruthy();
    await fireEvent.input(within(first).getByRole('textbox', { name: '问题 1' }), { target: { value: 'What are you leaving?' } });
    expect(within(first).getByText('{what}')).toBeTruthy();
    expect(within(first).queryByRole('note')).toBeNull();
    // Warned on pressing Change, before anything is typed.
    await fireEvent.click(within(first).getByRole('button', { name: '更改问题 1 的键' }));
    expect(within(first).getByRole('note').textContent).toBe('第 4 步（创建）和第 5 步（完成：Filed）使用了 {what}：请在那里一并修改，否则将无法引用该值。');
    await fireEvent.input(within(first).getByLabelText('问题 1 的键'), { target: { value: 'thing' } });

    // A new question's key follows its text, until it is changed.
    await fireEvent.click(screen.getByRole('button', { name: '添加问题' }));
    const second = screen.getByRole('group', { name: '问题 2' });
    await fireEvent.input(within(second).getByRole('textbox', { name: '问题 2' }), { target: { value: 'Anything else?' } });
    expect(within(second).getByText('{anything_else}')).toBeTruthy();
    expect(within(second).queryByRole('note')).toBeNull();
    // Removing the first leaves the second as it was: still following.
    await fireEvent.click(within(first).getByRole('button', { name: '移除问题 1' }));
    const left = screen.getByRole('group', { name: '问题 1' });
    await fireEvent.input(within(left).getByRole('textbox', { name: '问题 1' }), { target: { value: 'Anything more?' } });
    expect(within(left).getByText('{anything_more}')).toBeTruthy();

    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'PUT')).toBe(true));
    const body = sent.find((r) => r.method === 'PUT')!.body as { definition: Flow['definition'] };
    expect(body.definition.steps[1]!.questions).toEqual([{ key: 'anything_more', label: 'Anything more?', type: 'text' }]);
  });

  it('offers, in Only when, only the values set before the step, and compares a choice question with its choices', async () => {
    const withWood: Flow = {
      ...flow,
      definition: {
        ...flow.definition,
        steps: flow.definition.steps.map((s) =>
          s.id === 'about'
            ? { ...s, questions: [...s.questions!, { key: 'wood', label: 'Which wood?', type: 'choice', options: [{ value: 'oak', label: 'Oak' }, { value: 'pine', label: 'Pine' }] }] }
            : s,
        ),
      },
    };
    const { sent } = api(() => ({ flow: withWood }), withWood);
    render(FlowEditor, { params: { slug: 'leave' } });
    await fireEvent.click(await screen.findByRole('button', { name: '4. 创建' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: '仅当' }));
    const depends = screen.getByLabelText('所依赖的值') as HTMLSelectElement;
    // The category, chosen before it, to start with, compared with the flow's categories.
    expect(depends.value).toBe('category_id');
    expect(within(screen.getByLabelText('所选分类')).getAllByRole('option').map((o) => o.textContent)).toEqual(['Short boards', 'Long boards']);
    // What runs have and earlier steps set; not what it sets itself, nor what comes after.
    const keys = [...depends.options].map((o) => o.value);
    expect(keys).toEqual(expect.arrayContaining(['today', 'now', 'user', 'flow', 'category', 'category_id', 'name', 'until', 'wood', 'owner']));
    expect(keys).not.toContain('asset');
    expect(keys).not.toContain('code');

    // A choice question is compared with its choices; a date, as a date.
    await fireEvent.change(depends, { target: { value: 'wood' } });
    const choice = screen.getByLabelText('所选选项') as HTMLSelectElement;
    expect([...choice.options].map((o) => [o.value, o.textContent])).toEqual([
      ['oak', 'Oak'],
      ['pine', 'Pine'],
    ]);
    await fireEvent.change(choice, { target: { value: 'pine' } });
    await fireEvent.change(depends, { target: { value: 'until' } });
    expect((screen.getByLabelText('日期') as HTMLInputElement).type).toBe('date');
    await fireEvent.change(depends, { target: { value: 'wood' } });
    await fireEvent.change(screen.getByLabelText('所选选项'), { target: { value: 'pine' } });

    // Its name suggests what is set before it, and marks what is not.
    const name = screen.getByRole('combobox', { name: '名称' }) as HTMLInputElement;
    name.value = '{name} {w';
    name.setSelectionRange(name.value.length, name.value.length);
    await fireEvent.input(name);
    const suggested = within(screen.getByRole('listbox', { name: '名称 可用的值' })).getAllByRole('option');
    expect(suggested.map((o) => o.textContent?.trim().split(' ')[0])).toEqual(['{wood}', '{now}', '{flow}', '{owner}']);
    await fireEvent.keyDown(name, { key: 'Enter' });
    expect(name.value).toBe('{name} {wood}');
    name.value = '{name} {asset}';
    await fireEvent.input(name);
    expect(screen.getByText('此前步骤中没有设置 {asset}。')).toBeTruthy();
    name.value = '{name}: {wood}';
    await fireEvent.input(name);

    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'PUT')).toBe(true));
    const body = sent.find((r) => r.method === 'PUT')!.body as { definition: Flow['definition'] };
    expect(body.definition.steps[3]).toMatchObject({ name: '{name}: {wood}', when: { value: 'wood', op: 'is', to: 'pine' } });
  });

  it('chooses its categories with the picker, and saves them', async () => {
    const { sent } = api(() => ({ flow }));
    render(FlowEditor, { params: { slug: 'leave' } });
    await screen.findByRole('list', { name: '步骤' });
    await fireEvent.click(screen.getByRole('button', { name: '移除 Long boards' }));
    expect(screen.queryByRole('button', { name: '移除 Long boards' })).toBeNull();
    // Short boards do not record until, so it is set no more.
    await fireEvent.click(screen.getByRole('button', { name: '3. 设置字段' }));
    await fireEvent.click(screen.getByRole('button', { name: '移除字段 2' }));
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'PUT')).toBe(true));
    const body = sent.find((r) => r.method === 'PUT')!.body as { definition: Flow['definition'] };
    expect(body.definition.category_ids).toEqual(['short']);
  });

  it('adds a step from a menu that says what each kind does, from the keyboard too (#172)', async () => {
    api(() => ({ flow }));
    render(FlowEditor, { params: { slug: 'leave' } });
    const steps = await screen.findByRole('list', { name: '步骤' });
    const button = screen.getByRole('button', { name: '添加步骤' });
    expect(button.getAttribute('aria-haspopup')).toBe('menu');
    expect(button.getAttribute('aria-expanded')).toBe('false');
    expect(button.className).not.toContain('btn-primary');
    expect(screen.queryByRole('menu')).toBeNull();

    // Every kind but Done, in order, each with what it does.
    await fireEvent.click(button);
    expect(button.getAttribute('aria-expanded')).toBe('true');
    const menu = screen.getByRole('menu', { name: '添加步骤' });
    const items = within(menu).getAllByRole('menuitem');
    const kinds = ['choose_category', 'form', 'set_fields', 'find', 'create', 'link', 'label', 'change', 'confirm'] as const;
    expect(items.map((i) => document.getElementById(i.getAttribute('aria-labelledby')!)!.textContent)).toEqual(kinds.map((k) => kindLabels[k]));
    expect(items.map((i) => document.getElementById(i.getAttribute('aria-describedby')!)!.textContent)).toEqual(kinds.map((k) => kindHelp[k]));
    expect(within(menu).getByRole('menuitem', { name: '设置字段' }).textContent).toContain('“创建”之前的新资产');
    await vi.waitFor(() => expect(document.activeElement).toBe(items[0]));

    // Arrows, Home and End move, the arrows wrapping; a letter goes to the next that starts with it.
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(items[1]);
    await fireEvent.keyDown(document.activeElement!, { key: 'End' });
    expect(document.activeElement).toBe(items[8]);
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(items[0]);
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowUp' });
    expect(document.activeElement).toBe(items[8]);
    await fireEvent.keyDown(document.activeElement!, { key: 'Home' });
    expect(document.activeElement).toBe(items[0]);
    await fireEvent.keyDown(document.activeElement!, { key: '查' });
    expect(document.activeElement).toBe(items[3]);

    // Escape closes it, back on the button, adding nothing.
    await fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
    expect(screen.queryByRole('menu')).toBeNull();
    expect(button.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(button);
    expect(within(steps).getAllByRole('listitem')).toHaveLength(5);

    // The up arrow opens it at the last; Enter adds the one chosen before Done, and opens it.
    await fireEvent.keyDown(button, { key: 'ArrowUp' });
    await vi.waitFor(() => expect(document.activeElement).toBe(screen.getByRole('menuitem', { name: '确认' })));
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowUp' });
    await fireEvent.keyDown(document.activeElement!, { key: 'Enter' });
    expect(screen.queryByRole('menu')).toBeNull();
    expect(document.activeElement).toBe(button);
    const headings = within(steps).getAllByRole('heading').map((h) => h.textContent?.trim());
    expect(headings.slice(-2)).toEqual(['5. 变更', '6. 完成：Filed']);
    expect(screen.getByRole('button', { name: '5. 变更' }).getAttribute('aria-expanded')).toBe('true');

    // Space adds too; a click elsewhere closes it.
    await fireEvent.keyDown(button, { key: 'ArrowDown' });
    await vi.waitFor(() => expect(document.activeElement).toBe(screen.getAllByRole('menuitem')[0]));
    await fireEvent.keyDown(document.activeElement!, { key: ' ' });
    expect(within(steps).getAllByRole('heading').at(-2)?.textContent?.trim()).toBe('6. 选择分类');
    await fireEvent.click(button);
    expect(screen.getByRole('menu')).toBeTruthy();
    await fireEvent.pointerDown(document.body);
    expect(screen.queryByRole('menu')).toBeNull();
  });

  it('offers every category, or some, and never shows none as all ticked (#172)', async () => {
    const offering: Flow = { ...flow, definition: { ...flow.definition, steps: [{ ...flow.definition.steps[0]!, categories: [] }, ...flow.definition.steps.slice(1)] } };
    const { sent } = api(() => ({ flow: offering }), offering);
    render(FlowEditor, { params: { slug: 'leave' } });
    const offer = await screen.findByRole('group', { name: '提供分类' });
    // An empty list is every category, said so, with nothing to tick.
    const every = within(offer).getByRole('radio', { name: '流程中的所有分类，包括之后新增的' }) as HTMLInputElement;
    const some = within(offer).getByRole('radio', { name: '仅其中部分分类' }) as HTMLInputElement;
    expect(every.checked).toBe(true);
    expect(within(offer).queryAllByRole('checkbox')).toHaveLength(0);

    // Some starts with them all ticked, and unticks one at a time.
    await fireEvent.click(some);
    const boxes = () => within(offer).getAllByRole('checkbox') as HTMLInputElement[];
    expect(boxes().map((b) => b.checked)).toEqual([true, true]);
    await fireEvent.click(within(offer).getByRole('checkbox', { name: 'Long boards' }));
    expect(boxes().map((b) => b.checked)).toEqual([true, false]);
    // The last cannot be unticked: none would be every one again.
    await fireEvent.click(within(offer).getByRole('checkbox', { name: 'Short boards' }));
    expect(boxes().map((b) => b.checked)).toEqual([true, false]);
    expect(some.checked).toBe(true);
    expect(within(offer).getByRole('alert').textContent).toBe('至少提供一个分类，或选择全部分类。');

    const puts = () => sent.filter((r) => r.method === 'PUT');
    const saved = (n: number) => (puts()[n]!.body as { definition: Flow['definition'] }).definition.steps[0]!;
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    await vi.waitFor(() => expect(puts()).toHaveLength(1));
    expect(saved(0).categories).toEqual(['short']);

    // Every again saves no list, as before.
    await fireEvent.click(every);
    expect(within(offer).queryAllByRole('checkbox')).toHaveLength(0);
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    await vi.waitFor(() => expect(puts()).toHaveLength(2));
    expect(JSON.parse(JSON.stringify(saved(1)))).not.toHaveProperty('categories');
  });

  it('says why Set fields has no fields to choose from (#172)', async () => {
    const one: Flow = { ...flow, definition: { ...flow.definition, category_ids: ['short'] } };
    fakeApi({
      'GET /categories': () => ({ categories: [{ id: 'short', name: 'Short boards', color_hex: '#15803d' }] }),
      'GET /flows': () => ({ flows: [one] }),
      'GET /flows/leave': () => ({ flow: one }),
      'GET /categories/short/fields': () => ({ fields: [] }),
    });
    render(FlowEditor, { params: { slug: 'leave' } });
    await fireEvent.click(await screen.findByRole('button', { name: '3. 设置字段' }));
    const why = await screen.findByText(/此流程的分类未记录任何字段/);
    expect(why.textContent).toContain('请到分类的“字段”页签中添加');
    expect(within(why).getByRole('link', { name: 'Short boards' }).getAttribute('href')).toBe('/categories/short?tab=fields');
    expect(screen.queryByRole('button', { name: '添加字段' })).toBeNull();

    // With no categories at all, it says to choose them.
    await fireEvent.click(screen.getByRole('button', { name: '移除 Short boards' }));
    const none = await screen.findByText(/此流程还没有分类/);
    expect(within(none).getByRole('link', { name: '存入或取出的分类' }).getAttribute('href')).toBe('#flow-categories-label');
  });

  it('gives what Create files the next code of a series, and says what that would be now (#409)', async () => {
    const { sent, fetchMock } = api(() => ({ flow }), flow, {
      'GET /generators': () => ({
        generators: [
          { type: 'qr', name: 'QR Code', printable: true },
          { type: 'code128', name: 'Code 128', printable: true },
          { type: 'nfc', name: 'NFC tag', printable: false },
        ],
      }),
      'GET /generators/code128/next-code': () => ({ code: 'WM-0042' }),
      'GET /generators/qr/next-code': () => ({ status: 400, body: { error: 'No next code: the series like "WM-0001" has run out' } }),
    });
    const asked = () => fetchMock.mock.calls.map((c) => String(c[0])).filter((u) => u.includes('/next-code'));
    render(FlowEditor, { params: { slug: 'leave' } });
    await fireEvent.click(await screen.findByRole('button', { name: '4. 创建' }));
    // Not given one, it asks nothing of the server.
    expect(screen.queryByLabelText('所属序列')).toBeNull();
    expect(sent.some((r) => r.path === '/generators')).toBe(false);

    await fireEvent.click(screen.getByRole('checkbox', { name: '分配编号：取序列中的下一个' }));
    const like = screen.getByLabelText('所属序列') as HTMLInputElement;
    const hint = () => document.getElementById(like.getAttribute('aria-describedby')!)!.textContent;
    expect(hint()).toBe('序列示例，例如 WM-0001。会保留其中的字母与补零格式，每归档一项就分配下一个编号。');
    // The types of code that run in series: not an NFC tag's serial number.
    const kind = screen.getByLabelText('编号类型') as HTMLSelectElement;
    await vi.waitFor(() => expect([...kind.options].map((o) => o.textContent)).toEqual(['QR Code', 'Code 128']));
    expect(kind.value).toBe('code128');

    // An example that ends in no number is said so at once, and not asked about.
    await fireEvent.input(like, { target: { value: 'WM-' } });
    expect(hint()).toBe('“WM-”不以数字结尾，所以无法续号。');
    await new Promise((r) => setTimeout(r, 400));
    expect(asked()).toEqual([]);

    await fireEvent.input(like, { target: { value: 'WM-0001' } });
    await vi.waitFor(() => expect(hint()).toBe('下一项归档的编号将是 WM-0042。'));
    expect(asked()).toEqual(['/api/v1/generators/code128/next-code?like=WM-0001']);

    // What the server refuses is said in its words.
    await fireEvent.change(kind, { target: { value: 'qr' } });
    await vi.waitFor(() => expect(hint()).toBe('No next code: the series like "WM-0001" has run out'));

    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'PUT')).toBe(true));
    const saved = () => (sent.filter((r) => r.method === 'PUT').at(-1)!.body as { definition: Flow['definition'] }).definition.steps[3]!;
    expect(saved().code).toEqual({ type: 'qr', like: 'WM-0001' });

    // Unticked, it files with no code, as before.
    await fireEvent.click(screen.getByRole('checkbox', { name: '分配编号：取序列中的下一个' }));
    expect(screen.queryByLabelText('所属序列')).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    await vi.waitFor(() => expect(sent.filter((r) => r.method === 'PUT')).toHaveLength(2));
    expect(saved().code).toBeUndefined();
  });

  it('says it saved a new flow, once it opens at its address', async () => {
    history.replaceState(null, '', '/flows/leave/edit?saved=1');
    api(() => ({ flow }));
    render(FlowEditor, { params: { slug: 'leave' } });
    expect((await screen.findByText('Leave something 已保存。')).getAttribute('role')).toBe('status');
    expect(location.search).toBe('');
  });

  it('edits a Link step: how it links, where it finds, how many, something new, or assets named (#264)', async () => {
    const f: Flow = {
      ...flow,
      definition: {
        version: 2,
        category_ids: ['short'],
        steps: [
          { id: 'find', kind: 'find', title: 'Which board?', find_by: ['list'] },
          { id: 'link', kind: 'link', title: 'Which kit?', required: true, find: { find_by: ['scan', 'search', 'list'] } },
          { id: 'done', kind: 'done', title: 'Added', text: '{linked}' },
        ],
      },
    };
    const { sent } = fakeApi({
      'GET /categories': () => ({
        categories: [
          { id: 'short', name: 'Short boards', color_hex: '' },
          { id: 'kits', name: 'Kits', color_hex: '' },
        ],
      }),
      'GET /flows': () => ({ flows: [f] }),
      'GET /flows/leave': () => ({ flow: f }),
      'GET /categories/short/fields': () => ({ fields: [] }),
      'GET /fields': () => ({ fields: [{ id: 'n', key: 'kit_number', label: 'Kit number', validation_type: 'text' }] }),
      'GET /relation-types': () => ({
        relation_types: [
          { id: 'contains', name: 'contains', inverse_name: 'contained in', is_symmetric: false, is_single: true, is_location: true, is_followed: false },
          { id: 'with', name: 'used with', inverse_name: 'used with', is_symmetric: true, is_single: false, is_location: false, is_followed: false },
        ],
      }),
      'GET /assets': () => ({ assets: [{ asset: { id: 'k1', name: 'Kit 1' }, categories: [{ id: 'kits', name: 'Kits' }], location: [] }] }),
      'PUT /flows/leave': () => ({ flow: f }),
    });
    render(FlowEditor, { params: { slug: 'leave' } });
    await fireEvent.click(await screen.findByRole('button', { name: '2. 关联：Which kit?' }));
    expect(screen.getByText('预览 · 第 2 步，共 2 步')).toBeTruthy();

    // Each kind of link either way round, and one that reads the same both ways once.
    const how = screen.getByLabelText('关联方式') as HTMLSelectElement;
    expect([...how.options].map((o) => o.textContent)).toEqual(['请选择…', 'contained in…', 'contains…', 'used with…']);
    await fireEvent.change(how, { target: { value: 'contains:out' } });
    expect(screen.getByText(/它的页面会显示“contains”和另一方的名称。\s*每个物品按这种方式只能关联到一个其他物品/)).toBeTruthy();
    await fireEvent.click(screen.getByLabelText('任意数量，可“再添加一个”或“完成”'));
    await fireEvent.click(screen.getByLabelText('不在列表中？允许用户添加'));
    await fireEvent.change(screen.getByLabelText('所属分类'), { target: { value: 'kits' } });
    await fireEvent.change(screen.getByLabelText('仅在某个字段满足条件时'), { target: { value: 'kit_number' } });
    const preview = screen.getByRole('figure', { name: '手机显示效果预览' });
    expect(preview.textContent).toContain('不在列表中？添加到 Kits');
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    await vi.waitFor(() => expect(sent.filter((r) => r.method === 'PUT')).toHaveLength(1));
    let body = sent.find((r) => r.method === 'PUT')!.body as { definition: Flow['definition'] };
    expect(body.definition.steps[1]).toEqual({
      id: 'link',
      kind: 'link',
      title: 'Which kit?',
      relation_type: 'contains',
      outgoing: true,
      required: true,
      repeat: true,
      allow_create: true,
      create_category: 'kits',
      find: { find_by: ['scan', 'search', 'list'], match: { field: 'kit_number', value: '' } },
    });

    // Or assets named here, asking nothing.
    await fireEvent.click(screen.getByLabelText('你固定的资产：每次直接关联，无需询问'));
    expect(screen.getByText('预览 · 无需询问，运行时自动执行并继续')).toBeTruthy();
    await fireEvent.input(screen.getByLabelText('添加资产'), { target: { value: 'Kit' } });
    await fireEvent.click(screen.getByRole('button', { name: '查找' }));
    await fireEvent.click(await screen.findByRole('button', { name: /添加 Kit 1/ }));
    expect(within(screen.getByRole('list', { name: '它关联到的资产' })).getByText('Kit 1')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    await vi.waitFor(() => expect(sent.filter((r) => r.method === 'PUT')).toHaveLength(2));
    body = sent.filter((r) => r.method === 'PUT')[1]!.body as { definition: Flow['definition'] };
    expect(body.definition.steps[1]).toEqual({ id: 'link', kind: 'link', title: 'Which kit?', relation_type: 'contains', outgoing: true, assets: ['k1'] });
  });

  it('makes a search page for a kiosk, open to signed-out visitors, and says when the public role finds nothing (#397)', async () => {
    const { sent } = api(() => ({ flow, warnings: ['The public role may read assets in none of this flow’s categories.'] }));
    render(FlowEditor, { params: { slug: 'leave' } });
    await screen.findByRole('list', { name: '步骤' });
    await fireEvent.click(screen.getByRole('radio', { name: /搜索页面/ }));
    // Its own settings, in place of steps.
    expect(screen.queryByRole('list', { name: '步骤' })).toBeNull();
    expect(screen.queryByRole('button', { name: '添加步骤' })).toBeNull();
    expect(screen.queryByLabelText('取回截止日期')).toBeNull();
    await fireEvent.input(screen.getByLabelText('始终限定条件'), { target: { value: 'condition = ok' } });
    await fireEvent.click(screen.getByRole('checkbox', { name: '库存' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: '分类' }));
    await fireEvent.input(screen.getByLabelText('闲置多少秒后清空'), { target: { value: '5' } });
    await fireEvent.click(screen.getByRole('checkbox', { name: /对未登录访客开放/ }));
    // Too short a wait is caught before saving, as the server would.
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    expect(await screen.findByText(/闲置 10 到 86400 秒后会自动清除/)).toBeTruthy();
    expect(sent.some((r) => r.method === 'PUT')).toBe(false);
    await fireEvent.input(screen.getByLabelText('闲置多少秒后清空'), { target: { value: '60' } });
    await fireEvent.click(screen.getByRole('button', { name: '保存流程' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'PUT')).toBe(true));
    const body = sent.find((r) => r.method === 'PUT')!.body as { definition: Flow['definition'] };
    expect(body.definition.public).toBe(true);
    expect(body.definition.steps).toEqual([{ id: 'search', kind: 'search', title: '查找物品', filter: 'condition = ok', columns: ['where', 'stock'], reset_after: 60 }]);
    expect(await screen.findByText(/The public role may read assets in none/)).toBeTruthy();

    // Back to steps, its steps come back, and it is no longer public.
    await fireEvent.click(screen.getByRole('radio', { name: /分步操作，一次一屏/ }));
    expect(await screen.findByRole('list', { name: '步骤' })).toBeTruthy();
    expect(screen.getByRole('button', { name: /4\. 创建/ })).toBeTruthy();
  });
});
