import { canonicalKey, normalizeRow, parseInteger } from './normalize';
import {
  Accounting, AuditError, AuditReport, Difference, Row, Watermark,
} from './types';

export function compareSets(expected: Row[], actual: Row[], keys: string[]): AuditReport {
  const index = (rows: Row[]): Map<string, string> => {
    const map = new Map<string, string>();
    for (const row of rows) {
      const key = canonicalKey(row, keys);
      if (map.has(key)) throw new AuditError('DUPLICATE_KEY', 'DUPLICATE_KEY: repeated row identity');
      map.set(key, JSON.stringify(normalizeRow(row)));
    }
    return map;
  };
  const a = index(expected);
  const b = index(actual);
  const differences: Difference[] = [];
  let count = 0n;
  for (const key of new Set([...a.keys(), ...b.keys()])) {
    if (a.get(key) !== b.get(key)) {
      count += 1n;
      if (differences.length < 100) {
        let kind = 'changed';
        if (!a.has(key)) kind = 'extra';
        else if (!b.has(key)) kind = 'missing';
        differences.push({
          kind, key, expected: a.get(key), actual: b.get(key),
        });
      }
    }
  }
  return { status: count === 0n ? 'PASS' : 'FAIL', count: count.toString(), differences };
}
export function compareAccounting(a: Accounting): void {
  const n = (k: keyof Accounting): bigint => parseInteger(a[k]);
  const requireEqual = (left: bigint, right: bigint, code: string): void => {
    if (left !== right) throw new AuditError(code, `${code}: accounting mismatch`);
  };
  requireEqual(a.banks.reduce((x, y) => x + parseInteger(y), 0n), n('supply'), 'BANK_SUPPLY');
  requireEqual(a.positions.reduce((x, y) => x + parseInteger(y), 0n), n('pool'), 'POOL');
  requireEqual(n('grossIssued') - n('burned'), n('supply'), 'ISSUANCE');
  requireEqual(n('locked'), n('escrow'), 'ESCROW');
  const gap = n('supply') + n('unissued') - n('reserve');
  requireEqual(gap > 0n ? gap : 0n, n('deficit'), 'DEFICIT');
  if (!a.paused) requireEqual(n('reserve'), n('supply') + n('unissued'), 'RESERVE');
}
export function assertWatermark(a: Watermark, b: Watermark): void {
  if (parseInteger(a.height) === 0n || Object.keys(a).some((key) => a[key as keyof Watermark] !== b[key as keyof Watermark])) throw new AuditError('WATERMARK', 'WATERMARK: identity or height mismatch', 3);
  for (const key of ['blockHashH', 'appHashH', 'bitcoinGenesis', 'bitcoinBlockHash'] as const) if (!/^[a-f0-9]{64}$/i.test(a[key])) throw new AuditError('WATERMARK', 'WATERMARK: malformed digest', 3);
}
export function requireComplete(cases: Record<string, string>, required: string[]): void {
  if (!required.length || required.some((id) => cases[id] !== 'PASS')) throw new AuditError('INCOMPLETE', 'INCOMPLETE: required evidence missing or not passed', 4);
}
