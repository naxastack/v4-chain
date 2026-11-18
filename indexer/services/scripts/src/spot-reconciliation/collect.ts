import { execFileSync } from 'child_process';
import { createHash } from 'crypto';
import { readFileSync, statSync } from 'fs';
import http from 'http';

import * as pg from '@dydxprotocol-indexer/postgres';
import { PUBLIC_PROJECTION_KEYS } from '@dydxprotocol-indexer/postgres/build/src/models/public-projection-model';

import { normalizeRow, parseInteger } from './normalize';
import { AuditError, Row } from './types';

export const projectionKeys = PUBLIC_PROJECTION_KEYS;
export async function collectProjection(height: string): Promise<Row> {
  const txId = await pg.Transaction.start(); const tables: Row = {};
  try {
    await pg.storeHelpers.rawQuery('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY', { txId });
    await pg.storeHelpers.rawQuery("SET LOCAL statement_timeout='5s'", { txId });
    const state = (await pg.storeHelpers.rawQuery('SELECT * FROM indexer_sync_state WHERE id=1', { txId })).rows[0];
    if (!state || String(state.projectedHeight) !== height) throw new AuditError('WATERMARK', 'WATERMARK: projection not frozen', 3);
    const end = Date.now() + 120000;
    for (const table of Object.keys(projectionKeys)) {
      const rows: Row[] = []; let after = ''; const keys = projectionKeys[table as keyof typeof projectionKeys];
      const expression = `jsonb_build_array(${keys.map((k) => (k === 'eventId' ? "encode(t.\"eventId\",'hex')" : `t."${k}"::text`)).join(',')})::text`;
      for (;;) {
        if (Date.now() > end) throw new AuditError('TIMEOUT', 'TIMEOUT: read transaction budget', 3);
        const page = (await pg.storeHelpers.rawQuery(`SELECT t.*,${expression} AS "__key" FROM "${table}" t WHERE ${expression}>? ORDER BY ${expression} LIMIT 128`, { txId, bindings: [after] })).rows;
        for (const row of page) {
          after = row.__key;
          delete row.__key;
          rows.push(normalizeRow(row) as Row);
        }
        if (rows.length > 100000) throw new AuditError('BUDGET', 'BUDGET: projection row count', 4);
        if (page.length < 128) break;
      }
      tables[table] = rows;
    }
    return { sync: normalizeRow(state), tables };
  } finally { await pg.Transaction.rollback(txId); }
}
export async function readHTTP(url: string): Promise<{ status: number, body: Row }> {
  const target = new URL(url);
  if (target.protocol !== 'http:' || !['localhost', '127.0.0.1'].includes(target.hostname)) throw new AuditError('CONFIG', 'CONFIG: isolated HTTP only', 2);
  return new Promise((resolve, reject) => {
    const req = http.get(target, (res) => {
      let size = 0; const chunks: Buffer[] = [];
      res.on('data', (b: Buffer) => { size += b.length; if (size > 1024 * 1024) req.destroy(new Error('response budget')); else chunks.push(b); });
      res.on('error', reject); res.on('end', () => { try { resolve({ status: res.statusCode || 0, body: JSON.parse(Buffer.concat(chunks).toString()) }); } catch (e) { reject(e); } });
    });
    req.setTimeout(5000, () => req.destroy(new Error('HTTP timeout'))); req.on('error', reject);
  });
}
export async function collectHttpPages(
  base: string, resource: string, scope: Record<string, string>, height: string,
  onPage?: (page: Row) => void,
): Promise<Row[]> {
  const rows: Row[] = []; const cursors = new Set<string>(); let cursor = '';
  for (;;) {
    const query = {
      ...scope, targetHeight: height, limit: '100', ...(cursor ? { cursor } : {}),
    };
    const reply = await readHTTP(`${base}/v4/spot/${resource}?${new URLSearchParams(query)}`);
    onPage?.({
      resource, query, status: reply.status, body: reply.body,
    });
    if (reply.status !== 200 || (reply.body.sync as Row)?.projectedHeight !== height) throw new AuditError('WATERMARK', `WATERMARK: HTTP ${reply.status}`, 3);
    rows.push(...reply.body.data as Row[]);
    if (rows.length > 100000) throw new AuditError('BUDGET', 'BUDGET: HTTP row count', 4);
    if (!reply.body.nextCursor) return rows;
    cursor = String(reply.body.nextCursor);
    if (cursors.has(cursor)) throw new AuditError('CURSOR', 'CURSOR: duplicate page', 4); cursors.add(cursor);
  }
}
export function collectLedger(binary: string, file: string): Row {
  if (statSync(file).size > 128 * 1024 * 1024) throw new AuditError('BUDGET', 'BUDGET: ledger bytes', 4);
  const raw = readFileSync(file); const lines = raw.toString().trimEnd().split('\n');
  if (lines.length > 100002 || lines.some((line) => Buffer.byteLength(line) > 1024 * 1024)) throw new AuditError('BUDGET', 'BUDGET: ledger rows or line', 4);
  const footer = JSON.parse(lines[lines.length - 1]);
  const prefix = `${lines.slice(0, -1).join('\n')}\n`;
  if (footer.Kind !== 'footer' || String(footer.Count) !== String(lines.length - 2) || footer.Digest !== createHash('sha256').update(prefix).digest('hex')) throw new AuditError('EVIDENCE', 'EVIDENCE: invalid ledger footer', 4);
  const report = JSON.parse(execFileSync(binary, ['verify-btc-ledger-audit', file], { encoding: 'utf8', timeout: 90000, maxBuffer: 4 * 1024 * 1024 }));
  if (statSync(file).size > 128 * 1024 * 1024 || !readFileSync(file).equals(raw)) throw new AuditError('EVIDENCE', 'EVIDENCE: ledger changed during verification', 4);
  return {
    header: JSON.parse(lines[0]).Value, rows: lines.slice(1, -1).map((s) => JSON.parse(s)), report, sha256: createHash('sha256').update(raw).digest('hex'),
  };
}
export function collectBitcoinView(
  helper: string, binary: string, datadir: string, hashes: string[],
): Row[] {
  if (hashes.length > 1000) throw new AuditError('BUDGET', 'BUDGET: Bitcoin blocks', 4);
  return hashes.map((hash) => {
    if (!/^[a-f0-9]{64}$/i.test(hash)) throw new AuditError('HASH', 'HASH: invalid Bitcoin block', 4);
    return JSON.parse(execFileSync('python3', [helper, '--core-cli', binary, '--datadir', datadir, '--hash', hash], { encoding: 'utf8', timeout: 10000, maxBuffer: 128 * 1024 * 1024 }));
  });
}
export function amountSat(value: string): string {
  if (!/^(0|[1-9][0-9]*)(\.[0-9]{1,8})?$/.test(value)) throw new AuditError('PRECISION', 'PRECISION: invalid Bitcoin decimal');
  const [whole, fraction = ''] = value.split('.'); const sat = parseInteger(whole) * 100000000n + BigInt(fraction.padEnd(8, '0'));
  if (sat > 2100000000000000n) throw new AuditError('PRECISION', 'PRECISION: Bitcoin money range');
  return sat.toString();
}
