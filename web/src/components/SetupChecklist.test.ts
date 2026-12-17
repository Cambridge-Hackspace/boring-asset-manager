import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import SetupChecklist from './SetupChecklist.svelte';
import { fakeApi } from '../test/fetch';
import { session } from '../lib/session.svelte';

beforeEach(() => {
  localStorage.clear();
  session.user = { id: 'u1', email: 'ada@hackspace.org', name: '' } as typeof session.user;
  session.permissions = ['users.manage', 'settings.manage', 'categories.manage'];
});
afterEach(() => {
  cleanup();
  session.user = null;
  session.permissions = [];
});

const setUp = (printers: number, channels: number) =>
  fakeApi({
    'GET /printers': () => ({ printers: Array.from({ length: printers }, (_, i) => ({ id: `p${i}` })) }),
    'GET /categories': () => ({ categories: [{ id: 'c' }] }),
    'GET /roles': () => ({ roles: [{ id: 'a', protected: true, public: false }, { id: 'p', protected: false, public: true }] }),
    'GET /users': () => ({ users: [{ id: 'u1' }] }),
    'GET /scopes': () => ({ scopes: [{ name: 'public', category_count: 0 }] }),
    'GET /notifiers': () => ({ channels: Array.from({ length: channels }, (_, i) => ({ id: `n${i}` })) }),
  });

describe('SetupChecklist', () => {
  it('ticks what is done, links the rest, and can be hidden', async () => {
    setUp(1, 0);
    render(SetupChecklist);
    expect(await screen.findByRole('heading', { name: '初始设置' })).toBeTruthy();
    expect(screen.getByRole('link', { name: '填写你的姓名，方便历史记录显示' }).getAttribute('href')).toBe('/account');
    expect(screen.queryByRole('link', { name: '添加标签打印机' })).toBeNull();
    expect(screen.getByText('添加标签打印机')).toBeTruthy();
    expect(screen.getByRole('link', { name: '为成员创建一个角色，说明他们能做什么' }).getAttribute('href')).toBe('/roles');
    expect(screen.getByRole('link', { name: '添加使用系统的人员' })).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: '隐藏' }));
    expect(screen.queryByRole('heading', { name: '初始设置' })).toBeNull();
    expect(localStorage.getItem('bam.setup-hidden')).toBe('1');
  });

  it('goes once everything but the optional steps is done', async () => {
    session.user = { id: 'u1', email: 'ada@hackspace.org', name: 'Ada' } as typeof session.user;
    session.permissions = ['settings.manage', 'categories.manage'];
    setUp(1, 0);
    render(SetupChecklist);
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByRole('heading', { name: '初始设置' })).toBeNull();
  });
});
