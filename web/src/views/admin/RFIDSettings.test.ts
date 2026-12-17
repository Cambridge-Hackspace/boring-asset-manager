import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/svelte';
import RFIDSettings from './RFIDSettings.svelte';
import { fakeApi } from '../../test/fetch';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('RFID settings', () => {
  it('asks for a company prefix and filter only for GIAI, and saves them', async () => {
    const { sent } = fakeApi({
      'GET /settings/rfid': () => ({ scheme: 'text', company_prefix: '', filter: 0, code_type: '' }),
      'PUT /settings/rfid': (body) => body,
    });
    render(RFIDSettings);
    const section = await screen.findByRole('region', { name: 'RFID 标签' });
    const save = within(section).getByRole('button', { name: '保存标签设置' }) as HTMLButtonElement;
    await vi.waitFor(() => expect(save.disabled).toBe(false));
    expect(within(section).queryByLabelText('GS1 公司前缀')).toBeNull();

    await fireEvent.change(within(section).getByLabelText('方案'), { target: { value: 'giai-96' } });
    await fireEvent.input(within(section).getByLabelText('GS1 公司前缀'), { target: { value: '0614141' } });
    await fireEvent.input(within(section).getByLabelText('过滤器'), { target: { value: '3' } });
    await fireEvent.change(within(section).getByLabelText('标签保存的代码'), { target: { value: 'code128' } });
    await fireEvent.click(save);
    expect(await within(section).findByText('已保存。')).toBeTruthy();
    expect(sent.find((r) => r.method === 'PUT')!.body).toEqual({ scheme: 'giai-96', company_prefix: '0614141', filter: 3, code_type: 'code128' });
  });

  it('says why the server refused them', async () => {
    fakeApi({
      'GET /settings/rfid': () => ({ scheme: 'giai-202', company_prefix: '0614141', filter: 3, code_type: '' }),
      'PUT /settings/rfid': () => ({ status: 400, body: { error: 'invalid setting: GIAI needs a GS1 company prefix of 6 to 12 digits' } }),
    });
    render(RFIDSettings);
    const section = await screen.findByRole('region', { name: 'RFID 标签' });
    const save = within(section).getByRole('button', { name: '保存标签设置' }) as HTMLButtonElement;
    await vi.waitFor(() => expect(save.disabled).toBe(false));
    expect((within(section).getByLabelText('GS1 公司前缀') as HTMLInputElement).value).toBe('0614141');
    await fireEvent.click(save);
    expect(await within(section).findByText(/GIAI needs a GS1 company prefix/)).toBeTruthy();
  });
});
