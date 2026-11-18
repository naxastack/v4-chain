import { readFileSync, renameSync, writeFileSync } from 'fs';

import { assertWatermark } from './compare';
import { AuditError, Row, Watermark } from './types';

export function writeAtomic(file: string, data: unknown): void {
  const temp = `${file}.${process.pid}.tmp`;
  writeFileSync(temp, JSON.stringify(data, null, 2), { mode: 0o600 }); renameSync(temp, file);
}
export function assertCheckpointMessage(
  message: Row, runId: string, sequence: string, height?: string,
): void {
  if (message.runId !== runId || message.sequence !== sequence || (height && message.height !== height)) throw new AuditError('WATERMARK', 'WATERMARK: stale or mismatched checkpoint message', 3);
}
export async function awaitCheckpoint(
  file: string, runId: string, sequence: string, timeoutMs = 300000,
): Promise<Row> {
  const end = Date.now() + timeoutMs;
  while (Date.now() < end) {
    try { const value = JSON.parse(readFileSync(file, 'utf8')); assertCheckpointMessage(value, runId, sequence); return value; } catch (e) { if (e instanceof AuditError || (e as NodeJS.ErrnoException).code !== 'ENOENT') throw e; }
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new AuditError('TIMEOUT', 'TIMEOUT: checkpoint not completed', 3);
}
export function collectNodeAtHeight(file: string, expected: Watermark): Row {
  const value = JSON.parse(readFileSync(file, 'utf8')); assertWatermark(expected, value.watermark); return value;
}
