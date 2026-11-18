import Long from 'long';

import { AuditError, Row } from './types';

export function parseInteger(value: unknown): bigint {
  if (typeof value !== 'string' || !/^(0|[1-9][0-9]*)$/.test(value) || value.length > 78) throw new AuditError('INTEGER', 'INTEGER: canonical unsigned string required');
  return BigInt(value);
}
export function normalizeRow(value: unknown): unknown {
  if (Long.isLong(value)) return value.toString();
  if (Buffer.isBuffer(value)) return value.toString('hex');
  if (value instanceof Date) return value.toISOString();
  if (Array.isArray(value)) return value.map(normalizeRow);
  if (typeof value === 'bigint') return value.toString();
  if (typeof value === 'number') {
    if (!Number.isSafeInteger(value)) throw new AuditError('INTEGER', 'INTEGER: unsafe numeric input');
    return String(value);
  }
  if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).sort(([a], [b]) => a.localeCompare(b)).map(([k, v]) => [k, normalizeRow(v)]));
  return value;
}
export function canonicalKey(row: Row, keys: string[]): string {
  if (!keys.length || keys.some((k) => row[k] === undefined || row[k] === null)) throw new AuditError('KEY', 'KEY: incomplete identity');
  return JSON.stringify(keys.map((k) => normalizeRow(row[k])));
}
export function convertExact(value: string, numerator: string, denominator: string): string {
  const n = parseInteger(value) * parseInteger(numerator); const d = parseInteger(denominator);
  if (d === 0n || n % d !== 0n) throw new AuditError('PRECISION', 'PRECISION: non-integral conversion');
  return (n / d).toString();
}

// Normalize the representations used by the public Go audit records.
export function bitcoinHash(value: unknown): string {
  if (typeof value === 'string' && /^[a-f0-9]{64}$/i.test(value)) return value.toLowerCase();
  let bytes: Buffer | undefined;
  if (
    Array.isArray(value) &&
    value.length === 32 &&
    value.every((b) => Number.isInteger(b) && b >= 0 && b <= 255)
  ) {
    bytes = Buffer.from(value);
  } else if (typeof value === 'string' && value.length === 44) {
    const decoded = Buffer.from(value, 'base64');
    if (decoded.length === 32 && decoded.toString('base64') === value) bytes = decoded;
  }
  if (!bytes) throw new AuditError('HASH', 'HASH: canonical 32-byte Bitcoin hash required');
  return bytes.reverse().toString('hex');
}
