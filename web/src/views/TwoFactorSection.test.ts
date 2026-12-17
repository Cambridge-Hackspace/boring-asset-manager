import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import TwoFactorSection from './TwoFactorSection.svelte';
import { fakeApi } from '../test/fetch';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  Object.defineProperty(navigator, 'credentials', { value: undefined, configurable: true });
});

const bytes = (...b: number[]) => new Uint8Array(b).buffer;

// A browser with passkeys: one made answers with bytes 1 to 4, one asked
// with bytes 5 to 13.
function stubPasskeys() {
  const create = vi.fn().mockResolvedValue({ response: { clientDataJSON: bytes(1, 2), attestationObject: bytes(3, 4) } });
  const get = vi.fn().mockResolvedValue({
    rawId: bytes(5, 6, 7),
    response: { clientDataJSON: bytes(8, 9), authenticatorData: bytes(10, 11), signature: bytes(12, 13) },
  });
  vi.stubGlobal('PublicKeyCredential', class {});
  Object.defineProperty(navigator, 'credentials', { value: { create, get }, configurable: true });
  return { create, get };
}

const passkey = (id: string, name: string, rp_id = 'localhost') => ({
  id,
  kind: 'passkey',
  name,
  rp_id,
  created_at: '2026-11-01T00:00:00Z',
  confirmed_at: '2026-11-01T00:00:00Z',
});

const app = { id: 'f1', kind: 'totp', created_at: '2026-11-01T00:00:00Z', confirmed_at: '2026-11-01T00:00:00Z' };
const codes = ['4f8kq-29xmd', 'a1b2c-d3e4f', 'zz9yy-8xx7w', '00000-11111', '22222-33333', '44444-55555', '66666-77777', '88888-99999', 'abcde-fghjk', 'mnpqr-stvwx'];

describe('TwoFactorSection', () => {
  it('shows the recovery codes once, as the app is turned on', async () => {
    let on = false;
    fakeApi({
      'GET /auth/me/factors': () => ({ factors: on ? [app] : [], available: true, recovery_codes_left: on ? 10 : 0 }),
      'POST /auth/me/factors/totp': () => ({ qr_svg: '<svg/>', secret: 'ABCD EFGH' }),
      'POST /auth/me/factors/totp/confirm': () => {
        on = true;
        return { factor: app, recovery_codes: codes };
      },
    });
    render(TwoFactorSection);
    await fireEvent.click(await screen.findByRole('button', { name: '设置验证器应用' }));
    await fireEvent.input(await screen.findByLabelText('验证器应用中的验证码'), { target: { value: '123456' } });
    await fireEvent.click(screen.getByRole('button', { name: '开启' }));

    const heading = await screen.findByRole('heading', { name: '你的恢复码' });
    await vi.waitFor(() => expect(document.activeElement).toBe(heading));
    const list = screen.getByRole('list', { name: '恢复码' });
    expect(within(list).getAllByRole('listitem').map((li) => li.textContent)).toEqual(codes);
    const download = screen.getByRole('link', { name: '下载' });
    expect(download.getAttribute('download')).toBe('bam-recovery-codes.txt');
    expect(decodeURIComponent(download.getAttribute('href')!)).toContain(codes.join('\n'));

    // Put away, they are gone for good; the count stays.
    await fireEvent.click(screen.getByRole('button', { name: '我已保存' }));
    expect(screen.queryByText('4f8kq-29xmd')).toBeNull();
    expect(screen.getByText(/剩余 10 个/)).toBeTruthy();
    expect(screen.queryByText(/恢复码不多了/)).toBeNull();
  });

  it('warns when few are left, and makes new ones with a code from the app', async () => {
    let left = 2;
    const { sent } = fakeApi({
      'GET /auth/me/factors': () => ({ factors: [app], available: true, recovery_codes_left: left }),
      'POST /auth/me/factors/recovery': () => {
        left = 10;
        return { recovery_codes: codes };
      },
    });
    render(TwoFactorSection);
    expect(await screen.findByText(/恢复码不多了：请生成新的恢复码/)).toBeTruthy();
    expect(screen.getByText(/剩余 2 个/)).toBeTruthy();

    await fireEvent.click(screen.getByRole('button', { name: '生成新的恢复码…' }));
    await fireEvent.input(screen.getByLabelText('验证器应用中的验证码'), { target: { value: '654321' } });
    await fireEvent.click(screen.getByRole('button', { name: '生成新恢复码' }));
    expect(await screen.findByRole('heading', { name: '你的恢复码' })).toBeTruthy();
    expect(sent.find((r) => r.path === '/auth/me/factors/recovery')!.body).toEqual({ code: '654321' });
    await fireEvent.click(screen.getByRole('button', { name: '我已保存' }));
    expect(screen.getByText(/剩余 10 个/)).toBeTruthy();
    expect(screen.queryByText(/恢复码不多了/)).toBeNull();
  });

  it('adds a passkey, named, with recovery codes as the first factor', async () => {
    const { create } = stubPasskeys();
    let on = false;
    const { sent } = fakeApi({
      'GET /auth/me/factors': () => ({ factors: on ? [passkey('p1', 'YubiKey')] : [], available: false, passkeys: true, recovery_codes_left: on ? 10 : 0 }),
      'POST /auth/me/factors/passkey': () => ({
        public_key: { challenge: 'AQID', user: { id: 'dTE', name: 'ada@hackspace.org', displayName: 'Ada' }, excludeCredentials: [] },
      }),
      'POST /auth/me/factors/passkey/confirm': () => {
        on = true;
        return { factor: passkey('p1', 'YubiKey'), recovery_codes: codes };
      },
    });
    render(TwoFactorSection);
    // No secret key, so no app; a passkey still.
    expect(screen.queryByRole('button', { name: '设置验证器应用' })).toBeNull();
    await fireEvent.click(await screen.findByRole('button', { name: '添加通行密钥' }));
    const name = screen.getByLabelText('为这把通行密钥命名');
    await vi.waitFor(() => expect(document.activeElement).toBe(name));
    await fireEvent.input(name, { target: { value: 'YubiKey' } });
    await fireEvent.click(screen.getByRole('button', { name: '添加通行密钥' }));

    expect(await screen.findByRole('heading', { name: '你的恢复码' })).toBeTruthy();
    expect(Array.from(new Uint8Array(create.mock.calls[0]![0].publicKey.user.id))).toEqual([117, 49]); // u1
    expect(sent.find((r) => r.path === '/auth/me/factors/passkey/confirm')!.body).toEqual({
      name: 'YubiKey',
      client_data_json: 'AQI',
      attestation_object: 'AwQ',
    });
    await fireEvent.click(screen.getByRole('button', { name: '我已保存' }));
    expect(within(screen.getByRole('list', { name: '两步验证方式' })).getByText(/通行密钥“YubiKey”/)).toBeTruthy();
  });

  it('removes a passkey with the password and another passkey', async () => {
    stubPasskeys();
    let factors = [passkey('p1', 'YubiKey'), passkey('p2', 'Phone')];
    const { sent } = fakeApi({
      'GET /auth/me/factors': () => ({ factors, available: false, passkeys: true, recovery_codes_left: 10 }),
      'POST /auth/me/factors/passkey/challenge': () => ({ public_key: { challenge: 'AQID', allowCredentials: [] } }),
      'DELETE /auth/me/factors/p1': () => {
        factors = factors.slice(1);
        return { status: 204 };
      },
    });
    render(TwoFactorSection);
    await fireEvent.click(await screen.findByRole('button', { name: '移除通行密钥 YubiKey' }));
    // With no app, there is no code to type.
    expect(screen.queryByLabelText('验证器应用中的验证码')).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: '使用通行密钥移除' }));
    expect(await screen.findByText('请输入你的密码。')).toBeTruthy();
    await fireEvent.input(screen.getByLabelText('你的密码'), { target: { value: 'secret' } });
    await fireEvent.click(screen.getByRole('button', { name: '使用通行密钥移除' }));
    expect(await screen.findByText('已移除。')).toBeTruthy();
    expect(sent.find((r) => r.method === 'DELETE')!.body).toEqual({
      password: 'secret',
      passkey: { id: 'BQYH', client_data_json: 'CAk', authenticator_data: 'Cgs', signature: 'DA0' },
    });
    expect(screen.queryByText(/YubiKey/)).toBeNull();
  });

  it('says which passkeys were added at another host', async () => {
    fakeApi({ 'GET /auth/me/factors': () => ({ factors: [passkey('p1', 'YubiKey', 'old.example.org')], available: true, recovery_codes_left: 10 }) });
    render(TwoFactorSection);
    expect(await screen.findByText('它添加于 old.example.org，因此无法在此处使用。')).toBeTruthy();
  });

  it('says when none are left', async () => {
    fakeApi({ 'GET /auth/me/factors': () => ({ factors: [app], available: true, recovery_codes_left: 0 }) });
    render(TwoFactorSection);
    expect(await screen.findByText(/已没有恢复码：请生成新的恢复码/)).toBeTruthy();
  });
});
