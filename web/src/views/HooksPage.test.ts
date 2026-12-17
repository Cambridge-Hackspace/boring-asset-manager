import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import HooksPage from './HooksPage.svelte';
import { fakeApi } from '../test/fetch';
import { session } from '../lib/session.svelte';
import type { AssetHook } from '../lib/models';

beforeEach(() => {
  session.permissions = ['assets.read', 'categories.manage'];
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const identify: AssetHook = { id: 'h1', key: 'identify', label: 'Identify', confirm: '', triggers: [{ type: 'button' }], created_at: '', updated_at: '' };
const button = [{ type: 'button' }];

describe('HooksPage', () => {
  it('defines, edits and deletes hooks', async () => {
    let hooks: AssetHook[] = [];
    const { sent } = fakeApi({
      'GET /hooks': () => ({ hooks }),
      'GET /fields': () => ({ fields: [] }),
      'POST /hooks': (body) => {
        hooks = [{ id: 'a1', ...(body as Pick<AssetHook, 'key' | 'label' | 'confirm' | 'triggers'>), created_at: '', updated_at: '' }];
        return { status: 201, body: { hook: hooks[0] } };
      },
      'PUT /hooks/a1': (body) => {
        hooks = [{ ...hooks[0]!, ...(body as object) }];
        return { hook: hooks[0] };
      },
      'DELETE /hooks/a1': () => {
        hooks = [];
        return { message: 'Hook deleted' };
      },
    });
    render(HooksPage, { params: {} });
    expect(await screen.findByText('还没有钩子。')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: '新建钩子' }));
    const form = screen.getByRole('form', { name: '新建钩子' });
    await fireEvent.input(within(form).getByLabelText('名称'), { target: { value: 'Identify' } });
    // Its key is made from its label.
    expect(within(form).getByText('identify')).toBeTruthy();
    await fireEvent.submit(within(form).getByRole('button', { name: '保存钩子' }));
    expect(await screen.findByText('已保存 Identify。')).toBeTruthy();
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({ key: 'identify', label: 'Identify', confirm: '', triggers: button, actions: [] });

    await fireEvent.click(await screen.findByRole('button', { name: '编辑 Identify' }));
    await fireEvent.input(screen.getByLabelText('先询问（可选）'), { target: { value: 'Light it up?' } });
    await fireEvent.submit(screen.getByRole('button', { name: '保存钩子' }));
    expect(await screen.findByText('会询问：Light it up?')).toBeTruthy();

    await fireEvent.click(screen.getByRole('button', { name: '删除' }));
    await fireEvent.click(screen.getByRole('button', { name: '删除 Identify' }));
    expect(await screen.findByText('还没有钩子。')).toBeTruthy();
  });

  it("makes a new hook's key from its label, until it is changed (#171)", async () => {
    const { sent } = fakeApi({
      'GET /hooks': () => ({ hooks: [] }),
      'GET /fields': () => ({ fields: [] }),
      'POST /hooks': (b) => ({ status: 201, body: { hook: { ...identify, ...(b as object) } } }),
    });
    render(HooksPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '新建钩子' }));
    const form = screen.getByRole('form', { name: '新建钩子' });
    await fireEvent.input(within(form).getByLabelText('名称'), { target: { value: 'Light its drawer' } });
    expect(within(form).getByText('light_its_drawer')).toBeTruthy();
    // Nothing listens for a new hook yet: nothing to warn of.
    await fireEvent.click(within(form).getByRole('button', { name: '更改设备监听的键' }));
    expect(within(form).queryByRole('note')).toBeNull();
    await fireEvent.input(within(form).getByLabelText('设备监听的键'), { target: { value: 'light' } });
    await fireEvent.input(within(form).getByLabelText('名称'), { target: { value: 'Light up its drawer' } });
    await fireEvent.submit(within(form).getByRole('button', { name: '保存钩子' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'POST')).toBe(true));
    expect(sent.find((r) => r.method === 'POST')!.body).toEqual({ key: 'light', label: 'Light up its drawer', confirm: '', triggers: button, actions: [] });
  });

  it("keeps a hook's key as its label changes, and warns that devices listen for it", async () => {
    const { sent } = fakeApi({
      'GET /hooks': () => ({ hooks: [identify] }),
      'GET /fields': () => ({ fields: [] }),
      'PUT /hooks/h1': (b) => ({ hook: { ...identify, ...(b as object) } }),
    });
    render(HooksPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '编辑 Identify' }));
    const form = screen.getByRole('form', { name: '编辑 Identify' });
    await fireEvent.input(within(form).getByLabelText('名称'), { target: { value: 'Find it' } });
    expect(within(form).getByText('identify')).toBeTruthy();
    expect(within(form).queryByRole('note')).toBeNull();
    await fireEvent.click(within(form).getByRole('button', { name: '更改设备监听的键' }));
    expect(within(form).getByRole('note').textContent).toBe('设备和触发它的流程会以 identify 来识别这个钩子：请一并更改它们，否则它们将无法再收到它。');
    await fireEvent.submit(within(form).getByRole('button', { name: '保存钩子' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'PUT')).toBe(true));
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ key: 'identify', label: 'Find it', confirm: '', triggers: button, actions: [] });
  });

  it('fires a hook on events and on a schedule as well as, or instead of, a button', async () => {
    const { sent } = fakeApi({
      'GET /hooks': () => ({ hooks: [] }),
      'GET /fields': () => ({ fields: [{ id: 'f1', key: 'led', label: 'LED', validation_type: 'text' }] }),
      'POST /hooks': (b) => ({ status: 201, body: { hook: { ...identify, ...(b as object) } } }),
    });
    render(HooksPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '新建钩子' }));
    const form = screen.getByRole('form', { name: '新建钩子' });
    await fireEvent.input(within(form).getByLabelText('名称'), { target: { value: 'Light the drawer' } });
    // No button: it fires by itself.
    await fireEvent.click(within(form).getByRole('checkbox', { name: '有人在资产上按下的按钮' }));
    await fireEvent.click(within(form).getByRole('button', { name: '添加事件' }));
    await fireEvent.click(within(form).getByRole('checkbox', { name: '已借出' }));
    await fireEvent.click(within(form).getByRole('checkbox', { name: '已归还' }));
    await within(form).findByRole('option', { name: 'LED' });
    await fireEvent.change(within(form).getByLabelText('仅当'), { target: { value: 'condition' } });
    await fireEvent.change(within(form).getByLabelText('为'), { target: { value: 'ok' } });
    await fireEvent.input(within(form).getByLabelText('最短触发间隔（分钟）'), { target: { value: '5' } });
    await fireEvent.click(within(form).getByRole('button', { name: '添加定时计划' }));
    await fireEvent.input(within(form).getByLabelText('时间'), { target: { value: '30 8 * * 1-5' } });
    await fireEvent.input(within(form).getByLabelText('时区'), { target: { value: 'Europe/London' } });
    await fireEvent.change(within(form).getByLabelText('借用状态'), { target: { value: 'overdue' } });
    await fireEvent.submit(within(form).getByRole('button', { name: '保存钩子' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'POST')).toBe(true));
    expect((sent.find((r) => r.method === 'POST')!.body as { triggers: unknown }).triggers).toEqual([
      { type: 'event', kinds: ['asset.checked_out', 'asset.checked_in'], condition: { field: 'condition', equals: 'ok' }, interval_seconds: 300 },
      { type: 'schedule', cron: '30 8 * * 1-5', time_zone: 'Europe/London', filter: { loan: 'overdue' } },
    ]);
  });

  it('will not save a hook nothing fires', async () => {
    const { sent } = fakeApi({ 'GET /hooks': () => ({ hooks: [] }), 'GET /fields': () => ({ fields: [] }) });
    render(HooksPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '新建钩子' }));
    const form = screen.getByRole('form', { name: '新建钩子' });
    await fireEvent.input(within(form).getByLabelText('名称'), { target: { value: 'Nothing' } });
    await fireEvent.click(within(form).getByRole('checkbox', { name: '有人在资产上按下的按钮' }));
    await fireEvent.submit(within(form).getByRole('button', { name: '保存钩子' }));
    expect((await screen.findByRole('alert')).textContent).toContain('请选择触发方式');
    expect(sent.some((r) => r.method === 'POST')).toBe(false);
  });
  it('refreshes displays when it fires, if ticked, and keeps that when edited', async () => {
    let hooks: AssetHook[] = [{ ...identify, actions: ['refresh_displays'] }];
    const { sent } = fakeApi({
      'GET /hooks': () => ({ hooks }),
      'GET /fields': () => ({ fields: [] }),
      'PUT /hooks/h1': (b) => {
        hooks = [{ ...identify, ...(b as object) }];
        return { hook: hooks[0] };
      },
    });
    render(HooksPage, { params: {} });
    expect(await screen.findByText('刷新显示屏')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: '编辑 Identify' }));
    const box = screen.getByLabelText('刷新显示屏') as HTMLInputElement;
    expect(box.checked).toBe(true);
    await fireEvent.click(box);
    await fireEvent.submit(screen.getByRole('button', { name: '保存钩子' }));
    await vi.waitFor(() => expect(sent.some((r) => r.method === 'PUT')).toBe(true));
    expect((sent.find((r) => r.method === 'PUT')!.body as { actions: string[] }).actions).toEqual([]);
    await vi.waitFor(() => expect(screen.queryByText('刷新显示屏')).toBeNull());
  });
});
