import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import InstallApp from './InstallApp.svelte';
import UpdatePrompt from './UpdatePrompt.svelte';
import { installedApp } from '../lib/install/app.svelte';

afterEach(() => {
  cleanup();
  installedApp.installable = installedApp.ios = installedApp.standalone = false;
  installedApp.waiting = null;
});

describe('InstallApp', () => {
  it('shows nothing where the browser cannot install it', () => {
    render(InstallApp);
    expect(screen.queryByRole('heading', { name: '安装 BAM!' })).toBeNull();
  });

  it('offers to install where the browser allows, as Chrome on Android does', async () => {
    installedApp.installable = true;
    const install = vi.spyOn(installedApp, 'install').mockResolvedValue(true);
    render(InstallApp);
    await fireEvent.click(screen.getByRole('button', { name: '安装' }));
    expect(install).toHaveBeenCalled();
    install.mockRestore();
  });

  it('says how on an iPhone, where no browser offers to', () => {
    installedApp.ios = true;
    render(InstallApp);
    const how = screen.getByText(/要把 BAM! 添加到主屏幕/);
    expect(how.textContent).toContain('分享');
    expect(how.textContent).toContain('添加到主屏幕');
    expect(screen.queryByRole('button', { name: '安装' })).toBeNull();
  });

  it('shows nothing once installed', () => {
    installedApp.installable = installedApp.standalone = true;
    render(InstallApp);
    expect(screen.queryByRole('heading', { name: '安装 BAM!' })).toBeNull();
  });
});

describe('UpdatePrompt', () => {
  it('appears when a new release waits, and reloads to it when asked', async () => {
    const { rerender } = render(UpdatePrompt);
    expect(screen.queryByRole('button', { name: '重新加载以更新' })).toBeNull();
    installedApp.waiting = {} as ServiceWorker;
    await rerender({});
    const update = vi.spyOn(installedApp, 'update').mockImplementation(() => {});
    await fireEvent.click(await screen.findByRole('button', { name: '重新加载以更新' }));
    expect(update).toHaveBeenCalled();
    update.mockRestore();
  });
});
