import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import InstalledAppPage from './InstalledAppPage.svelte';
import { fakeApi } from '../../test/fetch';
import { session } from '../../lib/session.svelte';
import type { AppSettings } from '../../lib/install/app.svelte';

const settings: AppSettings = {
  name: '',
  short_name: '',
  theme_color: '#faf7f0',
  theme_color_dark: '#0b0b0a',
  background_color: '#faf7f0',
  icon_image_id: '',
  instance_name: 'Cambridge Hackspace',
};

const offlineDefaults = { enabled: true, refresh_minutes: 60, thumbnails: true };

beforeEach(() => {
  session.permissions = ['settings.manage', 'assets.read'];
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('InstalledAppPage', () => {
  it("names the app after the instance until it is given a name, and saves what is chosen", async () => {
    const { sent } = fakeApi({
      'GET /settings/app': () => settings,
      'GET /images': () => ({ images: [{ id: 'img-1', filename: 'logo.png', content_type: 'image/png', width_px: 512, height_px: 512 }] }),
      'PUT /settings/app': (body) => ({ ...settings, ...(body as object) }),
      'GET /settings/offline': () => offlineDefaults,
      'PUT /settings/offline': (body) => body,
    });
    render(InstalledAppPage, { params: {} });
    const name = (await screen.findByRole('textbox', { name: '名称' })) as HTMLInputElement;
    expect(name.placeholder).toBe('Cambridge Hackspace');
    expect(screen.getByText(/留空则使用实例名称/).textContent).toContain('Cambridge Hackspace');
    expect(screen.getByRole('option', { name: 'logo.png' })).toBeTruthy();

    await fireEvent.input(screen.getByLabelText('短名称'), { target: { value: 'Stores' } });
    await fireEvent.change(screen.getByLabelText('图标来源'), { target: { value: 'img-1' } });
    await fireEvent.input(screen.getByLabelText('应用顶部栏（浅色）'), { target: { value: '#d41920' } });
    // How often copies refresh, and whether thumbnails are kept, are the instance's to choose.
    expect((screen.getByLabelText('保留副本以供离线使用') as HTMLInputElement).checked).toBe(true);
    await fireEvent.input(screen.getByLabelText('每隔多少分钟刷新一次副本'), { target: { value: '15' } });
    await fireEvent.click(screen.getByLabelText('允许人们在副本中保留照片缩略图'));
    await fireEvent.click(screen.getByRole('button', { name: '保存' }));
    await screen.findByText(/已保存/);
    expect(sent.find((r) => r.method === 'PUT' && r.path === '/settings/offline')?.body).toEqual({ enabled: true, refresh_minutes: 15, thumbnails: false });
    expect(sent.find((r) => r.method === 'PUT')?.body).toEqual({
      name: '',
      short_name: 'Stores',
      theme_color: '#d41920',
      theme_color_dark: '#0b0b0a',
      background_color: '#faf7f0',
      icon_image_id: 'img-1',
    });
  });

  it("puts BAM!'s colors back", async () => {
    fakeApi({
      'GET /settings/app': () => ({ ...settings, theme_color: '#000000', background_color: '#123456' }),
      'GET /settings/offline': () => offlineDefaults,
      'GET /images': () => ({ images: [] }),
    });
    render(InstalledAppPage, { params: {} });
    const light = (await screen.findByLabelText('应用顶部栏（浅色）')) as HTMLInputElement;
    expect(light.value).toBe('#000000');
    await fireEvent.click(screen.getByRole('button', { name: 'BAM! 的默认颜色' }));
    expect(light.value).toBe('#faf7f0');
    expect((screen.getByLabelText('图标背后及启动时的背景色') as HTMLInputElement).value).toBe('#faf7f0');
  });
});
