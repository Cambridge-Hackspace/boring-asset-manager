// @vitest-environment node

// The end-to-end tests measure elements on the screen, and a bare
// boundingBox() answers null for an element not yet laid out: a test that
// measured too early crashed on reading null's x (editor-hunt test 23,
// 2026-12-30). e2e/fixtures.ts's boxOf() retries the read until it answers a
// box -- not until toBeVisible(), which never holds for an element with no
// area, such as a guide line -- and every measurement goes through it. This holds the e2e files to that; Playwright
// itself does not run under vitest.
import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

const e2e = fileURLToPath(new URL('../e2e/', import.meta.url));

// A read inside expect.poll is retried until it answers, so it may be bare.
const allowed = new Set(['fixtures.ts: await expect.poll(async () => (seen.box = await l.boundingBox())).not.toBeNull();', 'editor.spec.ts: const after = (await label.boundingBox())!;']);

/** Every line in the e2e files that calls boundingBox(), as "file: line". */
export function measurements(files: Record<string, string>): string[] {
  return Object.entries(files).flatMap(([name, text]) =>
    text
      .split('\n')
      .filter((l) => /\.boundingBox\(\)/.test(l))
      .map((l) => `${name}: ${l.trim()}`),
  );
}

describe('e2e measurements', () => {
  it('go through boxOf, which waits for the element to have a box', () => {
    const files = Object.fromEntries(
      readdirSync(e2e)
        .filter((f) => f.endsWith('.ts'))
        .map((f) => [f, readFileSync(e2e + f, 'utf8')]),
    );
    expect(Object.keys(files)).toContain('fixtures.ts');
    // boxOf retries its one read until it is a box, and waits on nothing else:
    // toBeVisible() never holds for a zero-area element (editor.spec's guides).
    const body = (files['fixtures.ts'] ?? '').split('export async function boxOf(')[1]?.split('\n}')[0] ?? '';
    const reads = body.split('\n').filter((l) => l.includes('.boundingBox()'));
    expect(reads).toEqual(['  await expect.poll(async () => (seen.box = await l.boundingBox())).not.toBeNull();']);
    expect(body).not.toContain('toBeVisible');
    expect(measurements(files).filter((m) => !allowed.has(m))).toEqual([]);
  });

  it('finds a bare measurement when there is one', () => {
    const found = measurements({ 'x.spec.ts': "  const r = (await page.getByRole('img').boundingBox())!;\n  ok();" });
    expect(found).toEqual(["x.spec.ts: const r = (await page.getByRole('img').boundingBox())!;"]);
  });
});
