import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import FactorSetupPage from './FactorSetupPage.svelte';
import { fakeApi } from '../test/fetch';
import { session } from '../lib/session.svelte';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  session.factorSetup = false;
  session.user = null;
});

const app = { id: 'f1', kind: 'totp', created_at: '2026-11-01T00:00:00Z', confirmed_at: '2026-11-01T00:00:00Z' };
const ada = { id: 'u1', email: 'ada@test.org', name: 'Ada', is_active: true, created_at: '', updated_at: '' };

describe('FactorSetupPage', () => {
  it('has someone whose role requires it set up an app, and lets them in once the codes are put away', async () => {
    let on = false;
    fakeApi({
      'GET /auth/me/factors': () => ({ factors: on ? [app] : [], available: true, recovery_codes_left: on ? 10 : 0 }),
      'POST /auth/me/factors/totp': () => ({ qr_svg: '<svg/>', secret: 'ABCD EFGH' }),
      'POST /auth/me/factors/totp/confirm': () => {
        on = true;
        return { factor: app, recovery_codes: ['4f8kq-29xmd'] };
      },
      'GET /auth/me': () => ({ user: ada, permissions: ['assets.read'], factor_setup_required: !on }),
    });
    session.user = ada as never;
    session.factorSetup = true;
    render(FactorSetupPage);
    expect(screen.getByRole('heading', { name: '设置两步验证', level: 1 })).toBeTruthy();
    expect(screen.getByText(/你拥有的某个角色要求使用第二重因素登录/)).toBeTruthy();
    expect(screen.getByRole('button', { name: '退出登录' })).toBeTruthy();

    await fireEvent.click(await screen.findByRole('button', { name: '设置验证器应用' }));
    await fireEvent.input(await screen.findByLabelText('验证器应用中的验证码'), { target: { value: '123456' } });
    await fireEvent.click(screen.getByRole('button', { name: '开启' }));
    await screen.findByRole('heading', { name: '你的恢复码' });
    // Held until the codes are put away, so they are not lost.
    expect(session.factorSetup).toBe(true);
    await fireEvent.click(screen.getByRole('button', { name: '我已保存' }));
    await vi.waitFor(() => expect(session.factorSetup).toBe(false));
  });
});
