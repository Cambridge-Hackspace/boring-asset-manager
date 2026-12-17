import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import SignInPage from './SignInPage.svelte';
import IdentitiesSection from '../IdentitiesSection.svelte';
import { fakeApi } from '../../test/fetch';
import { navigate } from '../../lib/router.svelte';
import type { Provider } from '../../lib/models';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const protocols = [
  {
    name: 'oidc',
    label: 'OpenID Connect',
    fields: [
      { name: 'issuer', label: 'Issuer', required: true, secret: false },
      { name: 'client_secret', label: 'Client secret', required: true, secret: true },
    ],
  },
];
const roles = [
  { id: 'r-members', name: 'Members' },
  { id: 'r-admins', name: 'Admins' },
];
const provider = (over: Partial<Provider> = {}): Provider => ({
  id: 'p1',
  key: 'hackspace',
  name: 'Hackspace',
  protocol: 'oidc',
  settings: { issuer: 'https://id.example' },
  secrets_set: { client_secret: true },
  callback_url: 'https://bam.example/api/v1/auth/providers/hackspace/callback',
  button_label: 'Sign in with Hackspace',
  icon: '',
  enabled: true,
  position: 0,
  provision: false,
  default_role_ids: [],
  allowed_domains: [],
  allowed_groups: [],
  link_by_email: false,
  trust_email: false,
  mfa_amr: ['mfa', 'otp', 'hwk', 'swk', 'fpt'],
  mfa_acr: [],
  mfa_fallback: false,
  mfa_always_local: false,
  from_config: false,
  rules: [],
  ...over,
});

describe('SignInPage', () => {
  it('says which host passkeys are bound to, and how many were added at another', async () => {
    fakeApi({
      'GET /auth/providers': () => ({
        providers: [],
        protocols,
        roles,
        scopes: [],
        local_passwords: true,
        secret_key: true,
        passkey_host: 'bam.example.org',
        passkeys_elsewhere: 2,
      }),
    });
    render(SignInPage);
    const section = await screen.findByRole('region', { name: '通行密钥' });
    expect(await within(section).findByText('bam.example.org')).toBeTruthy();
    expect(within(section).getByRole('status').textContent).toMatch(/2 个通行密钥是在另一主机上添加的/);
  });

  it('adds a provider with its settings, secret and a rule', async () => {
    let list: Provider[] = [];
    const { sent } = fakeApi({
      'GET /auth/providers': () => ({ providers: list, protocols, roles, scopes: [], local_passwords: true, secret_key: true }),
      'POST /auth/providers': (body) => {
        list = [provider()];
        return { status: 201, body: { provider: { ...provider(), ...(body as object) } } };
      },
    });
    render(SignInPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '新建提供商' }));
    const form = screen.getByRole('form', { name: '新建身份提供商' });
    await fireEvent.input(within(form).getByLabelText('名称'), { target: { value: 'Hackspace' } });
    await fireEvent.input(within(form).getByLabelText('Issuer'), { target: { value: 'https://id.example' } });
    await fireEvent.input(within(form).getByLabelText('Client secret'), { target: { value: 's3cret' } });
    await fireEvent.click(within(form).getByLabelText(/为它所担保且 BAM! 从未见过的人创建账户/));
    await fireEvent.click(within(form).getByLabelText('Members'));
    await fireEvent.click(within(form).getByRole('button', { name: '添加规则' }));
    await fireEvent.input(within(form).getByLabelText('包含值'), { target: { value: 'makerspace-admins' } });
    await fireEvent.change(within(form).getByLabelText('授予角色'), { target: { value: 'r-admins' } });
    await fireEvent.input(within(form).getByLabelText(/他们的登录方式（amr）/), { target: { value: 'mfa, hwk' } });
    await fireEvent.click(within(form).getByLabelText(/当它未声明时，要求使用 BAM! 自己的第二因素/));
    await fireEvent.click(within(form).getByRole('button', { name: '添加提供商' }));

    expect(await screen.findByText('已保存提供商。')).toBeTruthy();
    expect(sent.find((r) => r.path === '/auth/providers' && r.method === 'POST')!.body).toMatchObject({
      key: 'hackspace',
      name: 'Hackspace',
      protocol: 'oidc',
      settings: { issuer: 'https://id.example' },
      secrets: { client_secret: 's3cret' },
      provision: true,
      default_role_ids: ['r-members'],
      rules: [{ claim: 'groups', value: 'makerspace-admins', role_id: 'r-admins', scope_ids: [] }],
      mfa_amr: ['mfa', 'hwk'],
      mfa_acr: [],
      mfa_fallback: true,
      mfa_always_local: false,
    });
    expect(await screen.findByRole('heading', { name: 'Hackspace' })).toBeTruthy();
  });

  it('keeps a stored secret when left blank, and shows where the provider sends people back', async () => {
    const { sent } = fakeApi({
      'GET /auth/providers': () => ({ providers: [provider()], protocols, roles, scopes: [], local_passwords: true, secret_key: true }),
      'PUT /auth/providers/p1': () => ({ provider: provider() }),
    });
    render(SignInPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '编辑 Hackspace' }));
    const form = screen.getByRole('form', { name: '编辑 Hackspace' });
    expect(within(form).getByText('https://bam.example/api/v1/auth/providers/hackspace/callback')).toBeTruthy();
    const secret = within(form).getByLabelText('Client secret') as HTMLInputElement;
    expect(secret.placeholder).toBe('已设置；留空以保留');
    expect(secret.required).toBe(false);
    await fireEvent.click(within(form).getByRole('button', { name: '保存提供商' }));
    await screen.findByText('已保存提供商。');
    expect((sent.find((r) => r.method === 'PUT')!.body as { secrets: object }).secrets).toEqual({});
  });

  it("shows a SAML provider's metadata, takes pasted XML on several lines, and makes a new key when asked", async () => {
    const saml = {
      name: 'saml',
      label: 'SAML 2.0',
      renewable: true,
      fields: [
        { name: 'metadata', label: 'Metadata XML', required: false, secret: false, multiline: true },
        { name: 'sp_key', label: 'Service provider key', required: false, secret: true },
      ],
    };
    const corp = provider({
      key: 'corp',
      name: 'Corp',
      protocol: 'saml',
      settings: { metadata: '<EntityDescriptor/>' },
      secrets_set: { sp_key: true },
      callback_url: 'https://bam.example/api/v1/auth/providers/corp/callback',
      sp_metadata_url: 'https://bam.example/auth/saml/corp/metadata',
    });
    const { sent } = fakeApi({
      'GET /auth/providers': () => ({ providers: [corp], protocols: [...protocols, saml], roles, scopes: [], local_passwords: true, secret_key: true }),
      'PUT /auth/providers/p1': () => ({ provider: corp }),
    });
    render(SignInPage, { params: {} });
    await fireEvent.click(await screen.findByRole('button', { name: '编辑 Corp' }));
    const form = screen.getByRole('form', { name: '编辑 Corp' });
    expect(within(form).getByText('https://bam.example/auth/saml/corp/metadata')).toBeTruthy();
    expect(within(form).getByLabelText('Metadata XML（可选）').tagName).toBe('TEXTAREA');

    await fireEvent.click(within(form).getByRole('button', { name: '保存提供商' }));
    await screen.findByText('已保存提供商。');
    expect((sent.find((r) => r.method === 'PUT')!.body as { renew_keys: boolean }).renew_keys).toBe(false);

    await fireEvent.click(await screen.findByRole('button', { name: '编辑 Corp' }));
    const again = screen.getByRole('form', { name: '编辑 Corp' });
    await fireEvent.click(within(again).getByRole('checkbox', { name: /为此提供商生成新的密钥和证书/ }));
    await fireEvent.click(within(again).getByRole('button', { name: '保存提供商' }));
    await screen.findByText('已保存提供商。');
    expect((sent.filter((r) => r.method === 'PUT').at(-1)!.body as { renew_keys: boolean }).renew_keys).toBe(true);
  });

  it('turns passwords off, and shows a provider from the configuration read-only', async () => {
    const { sent } = fakeApi({
      'GET /auth/providers': () => ({ providers: [provider({ from_config: true })], protocols, roles, scopes: [], local_passwords: true, secret_key: true }),
      'PUT /auth/settings': () => ({ local_passwords: false }),
    });
    render(SignInPage, { params: {} });
    expect(await screen.findByText('在配置文件中设置：请在那里更改。')).toBeTruthy();
    expect(screen.queryByRole('button', { name: '编辑 Hackspace' })).toBeNull();
    await fireEvent.click(screen.getByLabelText('人们可以使用密码登录'));
    expect(await screen.findByText('已关闭使用密码登录。')).toBeTruthy();
    expect(sent.find((r) => r.path === '/auth/settings')!.body).toEqual({ local_passwords: false });
  });

  it('turns account emails on, only once links can be emailed', async () => {
    let mails = { password_reset: false, factor_recovery_email: false, factor_recovery_email_required: false, can_email_links: false };
    const { sent } = fakeApi({
      'GET /auth/providers': () => ({ providers: [], protocols, roles, scopes: [], local_passwords: true, secret_key: true, account_emails: mails }),
      'PUT /auth/settings': (body) => {
        mails = { ...mails, ...(body as object) };
        return { local_passwords: true, account_emails: mails };
      },
    });
    render(SignInPage, { params: {} });
    const reset = (await screen.findByLabelText(/在登录页面提供忘记密码/)) as HTMLInputElement;
    expect(reset.disabled).toBe(true);
    expect(screen.getByText(/在此之前无法发送邀请/)).toBeTruthy();
    cleanup();

    mails.can_email_links = true;
    render(SignInPage, { params: {} });
    await fireEvent.click(await screen.findByLabelText(/在登录页面提供忘记密码/));
    expect(await screen.findByText('已提供忘记密码。')).toBeTruthy();
    await fireEvent.click(screen.getByLabelText(/允许丢失第二因素的人通过电子邮件移除它/));
    await fireEvent.click(await screen.findByLabelText(/同样适用于角色要求双因素登录的人/));
    const puts = sent.filter((r) => r.path === '/auth/settings').map((r) => r.body);
    expect(puts).toEqual([{ password_reset: true }, { factor_recovery_email: true }, { factor_recovery_email_required: true }]);
  });
});

describe('IdentitiesSection', () => {
  it('lists, links and unlinks one’s identities', async () => {
    navigate('/account?linked=Hackspace', true);
    let identities = [
      { id: 'i1', user_id: 'u1', provider_id: 'p1', provider_key: 'hackspace', provider_name: 'Hackspace', subject: 's', email: 'ada@hackspace.org', created_at: '' },
    ];
    const { sent } = fakeApi({
      'GET /auth/me/identities': () => ({ identities }),
      'GET /auth/providers/public': () => ({
        providers: [
          { key: 'hackspace', label: 'Sign in with Hackspace' },
          { key: 'github', label: 'Sign in with GitHub' },
        ],
        local_passwords: true,
      }),
      'DELETE /auth/me/identities/i1': () => {
        identities = [];
        return { status: 204 };
      },
    });
    render(IdentitiesSection);
    expect(await screen.findByText('已关联你的 Hackspace 账号。')).toBeTruthy();
    expect(screen.getByText('Hackspace')).toBeTruthy();
    // Only the providers not linked yet offer a link.
    expect(screen.getByRole('link', { name: '关联 GitHub' }).getAttribute('href')).toBe('/api/v1/auth/providers/github/start?link=1');
    expect(screen.queryByRole('link', { name: '关联 Hackspace' })).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: '取消关联' }));
    const confirm = await screen.findByRole('group', { name: '取消关联你的 Hackspace 账号？之后你将无法通过它登录。' });
    await fireEvent.click(within(confirm).getByRole('button', { name: '取消关联' }));
    expect(await screen.findByText('已取消关联你的 Hackspace 账号。')).toBeTruthy();
    expect(sent.some((r) => r.method === 'DELETE' && r.path === '/auth/me/identities/i1')).toBe(true);
    navigate('/', true);
  });
});
