import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, render, screen } from '@testing-library/svelte';
import HelpPage from './HelpPage.svelte';

afterEach(cleanup);

describe('HelpPage', () => {
  it('shows a topic, with the others to choose from', () => {
    render(HelpPage, { params: { topic: 'stock' } });
    expect(screen.getByRole('heading', { level: 1, name: '库存' })).toBeTruthy();
    expect(screen.getByRole('link', { name: '库存' }).getAttribute('aria-current')).toBe('page');
    expect(screen.getByRole('link', { name: '扫码' }).getAttribute('href')).toBe('/help/scanning');
    expect(screen.getByText(/标记为已补货/)).toBeTruthy();
  });

  it('starts at getting started, and says when a topic is missing', () => {
    render(HelpPage, { params: {} });
    expect(screen.getByRole('heading', { level: 1, name: '入门指南' })).toBeTruthy();
    cleanup();
    render(HelpPage, { params: { topic: 'nope' } });
    expect(screen.getByRole('heading', { level: 1, name: '找不到此帮助' })).toBeTruthy();
  });
});
