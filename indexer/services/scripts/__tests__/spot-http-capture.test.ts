import { createServer } from 'http';

import { collectHttpPages } from '../src/spot-reconciliation/collect';

async function withServer(
  reply: (cursor: string | null) => { status: number, body: object },
  check: (base: string) => Promise<void>,
): Promise<void> {
  const server = createServer((req, res) => {
    const cursor = new URL(req.url || '/', 'http://localhost').searchParams.get('cursor');
    const page = reply(cursor); res.writeHead(page.status, { 'content-type': 'application/json' });
    res.end(JSON.stringify(page.body));
  });
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
  try {
    const address = server.address(); if (!address || typeof address === 'string') throw Error('test server address');
    await check(`http://127.0.0.1:${address.port}`);
  } finally { await new Promise<void>((resolve) => server.close(() => resolve())); }
}

describe('T04 full HTTP page evidence', () => {
  it('retains both exact pages and integer strings in addition to the comparison hash', async () => {
    const pages: Record<string, unknown>[] = [];
    await withServer((cursor) => ({
      status: 200,
      body: {
        sync: { projectedHeight: '43' }, data: [{ amount: cursor ? '1' : '9007199254740993' }], nextCursor: cursor ? null : 'next',
      },
    }), async (base) => {
      const rows = await collectHttpPages(base, 'balances', { owner: 'test-owner', number: '2' }, '43', (p) => pages.push(p));
      expect(rows).toEqual([{ amount: '9007199254740993' }, { amount: '1' }]);
      expect(pages).toHaveLength(2);
      expect(pages[0].body).toEqual({ sync: { projectedHeight: '43' }, data: [{ amount: '9007199254740993' }], nextCursor: 'next' });
      expect(pages[1].query).toEqual({
        owner: 'test-owner', number: '2', targetHeight: '43', limit: '100', cursor: 'next',
      });
    });
  });
  it('retains a mismatched-height response and still rejects it', async () => {
    const pages: Record<string, unknown>[] = [];
    await withServer(() => ({ status: 200, body: { sync: { projectedHeight: '44' }, data: [] } }), async (base) => {
      await expect(collectHttpPages(base, 'balances', { owner: 'test-owner', number: '2' }, '43', (p) => pages.push(p))).rejects.toThrow('WATERMARK');
      expect(pages).toHaveLength(1); expect(pages[0].body).toEqual({ sync: { projectedHeight: '44' }, data: [] });
    });
  });
  it('retains a 409 response without accepting it as a snapshot', async () => {
    const pages: Record<string, unknown>[] = [];
    await withServer(() => ({ status: 409, body: { error: 'syncing' } }), async (base) => {
      await expect(collectHttpPages(base, 'balances', { owner: 'test-owner', number: '2' }, '43', (p) => pages.push(p))).rejects.toThrow('WATERMARK');
      expect(pages[0].status).toBe(409);
    });
  });
});
