import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import TimeZoneSettings from './TimeZoneSettings.svelte';
import { fakeApi } from '../../test/fetch';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('Time zone settings', () => {
  it('shows the zone kept and the time there, and saves another', async () => {
    const { sent } = fakeApi({
      'GET /settings/time': () => ({ time_zone: 'UTC', today: '2026-12-16', now: '2026-12-16 00:29' }),
      'PUT /settings/time': (body) => ({ time_zone: (body as { time_zone: string }).time_zone, today: '2026-12-15', now: '2026-12-15 18:29' }),
    });
    render(TimeZoneSettings);
    const section = await screen.findByRole('region', { name: 'Time zone' });
    const save = within(section).getByRole('button', { name: 'Set time zone' }) as HTMLButtonElement;
    await vi.waitFor(() => expect(save.disabled).toBe(false));
    const input = within(section).getByLabelText('Time zone') as HTMLInputElement;
    expect(input.value).toBe('UTC');
    expect(within(section).getByText(/In UTC it is now 2026-12-16 00:29\./)).toBeTruthy();

    await fireEvent.input(input, { target: { value: ' America/Chicago ' } });
    await fireEvent.click(save);
    expect(await within(section).findByText('Saved.')).toBeTruthy();
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ time_zone: 'America/Chicago' });
    // What the server kept, and the time there, replace what was shown.
    expect(input.value).toBe('America/Chicago');
    expect(within(section).getByText(/In America\/Chicago it is now 2026-12-15 18:29\./)).toBeTruthy();
  });

  it('says why the server refused a name, and keeps showing what is kept', async () => {
    fakeApi({
      'GET /settings/time': () => ({ time_zone: 'Europe/London', today: '2026-12-16', now: '2026-12-16 00:29' }),
      'PUT /settings/time': () => ({ status: 400, body: { error: 'That is not a time zone BAM! knows.' } }),
    });
    render(TimeZoneSettings);
    const section = await screen.findByRole('region', { name: 'Time zone' });
    const save = within(section).getByRole('button', { name: 'Set time zone' }) as HTMLButtonElement;
    await vi.waitFor(() => expect(save.disabled).toBe(false));
    await fireEvent.input(within(section).getByLabelText('Time zone'), { target: { value: 'Nowhere/Land' } });
    await fireEvent.click(save);
    expect(await within(section).findByText(/not a time zone BAM! knows/)).toBeTruthy();
    expect(within(section).queryByText('Saved.')).toBeNull();
    expect(within(section).getByText(/In Europe\/London it is now/)).toBeTruthy();
  });

  it('offers the zone this browser is in', async () => {
    fakeApi({ 'GET /settings/time': () => ({ time_zone: 'UTC', today: '2026-12-16', now: '2026-12-16 00:29' }) });
    const here = Intl.DateTimeFormat().resolvedOptions().timeZone;
    render(TimeZoneSettings);
    const section = await screen.findByRole('region', { name: 'Time zone' });
    const input = within(section).getByLabelText('Time zone') as HTMLInputElement;
    await vi.waitFor(() => expect(input.disabled).toBe(false));
    if (here && here !== 'UTC') {
      await fireEvent.click(within(section).getByRole('button', { name: `Use ${here}` }));
      expect(input.value).toBe(here);
      expect(within(section).queryByRole('button', { name: `Use ${here}` })).toBeNull();
    } else {
      expect(within(section).queryByRole('button', { name: /^Use / })).toBeNull();
    }
  });
});
