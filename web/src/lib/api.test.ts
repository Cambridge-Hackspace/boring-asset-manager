import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, request, requestDownload, setUnauthorizedHandler } from './api';

function respond(status: number, body: unknown, contentType = 'application/json') {
  const text = typeof body === 'string' ? body : JSON.stringify(body);
  return vi.fn().mockResolvedValue(new Response(status === 204 ? null : text, { status, headers: { 'Content-Type': contentType } }));
}

afterEach(() => {
  vi.unstubAllGlobals();
  setUnauthorizedHandler(() => {});
});

describe('request', () => {
  it('sends JSON and decodes the answer', async () => {
    const fetchMock = respond(200, { ok: true });
    vi.stubGlobal('fetch', fetchMock);
    expect(await request('POST', '/things', { a: 1 })).toEqual({ ok: true });
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe('/api/v1/things');
    expect(init.method).toBe('POST');
    expect(init.body).toBe('{"a":1}');
    expect(init.headers['Content-Type']).toBe('application/json');
    expect(init.credentials).toBe('same-origin');
  });

  it('sends a file as it is', async () => {
    const fetchMock = respond(200, { cached: true });
    vi.stubGlobal('fetch', fetchMock);
    const file = new File([new Uint8Array([0x1f, 0x8b, 0])], 'wn3.1.dict.tar.gz');
    await request('PUT', '/terms/wordnet/file', file);
    const [, init] = fetchMock.mock.calls[0]!;
    expect(init.body).toBe(file);
    expect(init.headers['Content-Type']).toBe('application/octet-stream');
  });

  it('turns error responses into ApiError with details', async () => {
    vi.stubGlobal('fetch', respond(400, { error: 'Invalid template', details: [{ path: 'elements[0].x', message: 'too big' }] }));
    const err = (await request('PUT', '/templates/x', {}).catch((e) => e)) as ApiError;
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(400);
    expect(err.message).toBe('Invalid template');
    expect(err.details).toEqual([{ path: 'elements[0].x', message: 'too big' }]);
  });

  it('keeps the status line when the error is not JSON', async () => {
    vi.stubGlobal('fetch', respond(502, 'upstream down', 'text/plain'));
    const err = (await request('GET', '/x').catch((e) => e)) as ApiError;
    expect(err.status).toBe(502);
    expect(err.message).toBe('请求失败（502）');
  });

  it('reports lost sessions, but not failed sign-ins', async () => {
    const lost = vi.fn();
    setUnauthorizedHandler(lost);
    vi.stubGlobal('fetch', respond(401, { error: 'Authentication required' }));
    await request('GET', '/assets').catch(() => {});
    expect(lost).toHaveBeenCalledTimes(1);
    await request('POST', '/auth/login', {}).catch(() => {});
    expect(lost).toHaveBeenCalledTimes(1);
  });
});

describe('requestDownload', () => {
  it('names the file as the server does, or falls back', async () => {
    const pdf = (disposition?: string) =>
      vi.fn().mockResolvedValue(new Response('%PDF-', { status: 200, headers: disposition ? { 'Content-Disposition': disposition } : {} }));
    vi.stubGlobal('fetch', pdf('attachment; filename="labels-Shelf-tag.pdf"'));
    const named = await requestDownload('POST', '/labels/export', {}, 'labels.pdf');
    expect(named.filename).toBe('labels-Shelf-tag.pdf');
    expect(await named.blob.text()).toBe('%PDF-');

    vi.stubGlobal('fetch', pdf());
    expect((await requestDownload('POST', '/labels/export', {}, 'labels.pdf')).filename).toBe('labels.pdf');
  });
});
