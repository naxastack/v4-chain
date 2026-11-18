import { mkdtempSync, writeFileSync, rmSync } from 'fs';
import { tmpdir } from 'os';
import { join } from 'path';
import { execFileSync } from 'child_process';
import { collectLedger, amountSat } from '../src/spot-reconciliation/collect';
import { assertCheckpointMessage } from '../src/spot-reconciliation/watermark';
import {
  compareSets, compareAccounting, assertWatermark, requireComplete,
} from '../src/spot-reconciliation/compare';
import { parseInteger, convertExact, normalizeRow } from '../src/spot-reconciliation/normalize';
import { Accounting, Watermark } from '../src/spot-reconciliation/types';

const water: Watermark = {
  chainId: 'test', height: '42', blockHashH: 'ab'.repeat(32), appHashH: 'cd'.repeat(32), bitcoinGenesis: 'ef'.repeat(32), bitcoinHeight: '120', bitcoinBlockHash: '01'.repeat(32),
};
const healthy: Accounting = {
  reserve: '10', supply: '10', unissued: '0', deficit: '0', grossIssued: '13', burned: '3', paused: false, locked: '3', escrow: '3', banks: ['3', '7'], positions: ['7'], pool: '7',
};
describe('T04 independent reconciliation rejection contracts', () => {
  it('R01 detects row omissions even when totals still match', () => {
    expect(compareSets([{ id: 'a', amount: '5' }, { id: 'b', amount: '5' }], [{ id: 'b', amount: '10' }], ['id']).count).toBe('2');
  });
  it('R02 rejects duplicate keys but compares equal sets independent of order', () => {
    expect(() => compareSets([{ id: 'a' }, { id: 'a' }], [], ['id'])).toThrow('DUPLICATE_KEY');
    expect(compareSets([{ id: 'a' }, { id: 'b' }], [{ id: 'b' }, { id: 'a' }], ['id']).count).toBe('0');
  });
  it('R03 rejects wrong chain, block and post-execution AppHash', () => {
    expect(() => assertWatermark(water, water)).not.toThrow();
    for (const field of ['chainId', 'bitcoinBlockHash', 'appHashH']) expect(() => assertWatermark(water, { ...water, [field]: 'wrong' })).toThrow('WATERMARK');
  });
  it('R04 rejects mixed-height pages', () => expect(() => assertWatermark(water, { ...water, height: '43' })).toThrow('WATERMARK'));
  it('R05 preserves integers above 2^53 and rejects lossy or fractional inputs', () => {
    expect(parseInteger('9007199254740993').toString()).toBe('9007199254740993');
    expect(() => parseInteger(9007199254740992)).toThrow('INTEGER');
    expect(convertExact('100', '1', '10')).toBe('10');
    expect(() => convertExact('101', '1', '10')).toThrow('PRECISION');
  });
  it('R06 detects double fees or double-counting pool liabilities', () => {
    expect(() => compareAccounting(healthy)).not.toThrow();
    expect(() => compareAccounting({ ...healthy, banks: ['3', '7', '7'] })).toThrow('BANK_SUPPLY');
  });
  it('R07 rejects a second burn and extra change mint', () => {
    expect(() => compareAccounting({ ...healthy, burned: '6' })).toThrow('ISSUANCE');
    expect(() => compareAccounting({ ...healthy, reserve: '17' })).toThrow('RESERVE');
  });
  it('R08 refuses missing mandatory evidence', () => {
    expect(() => requireComplete({ A01: 'PASS' }, ['A01', 'A02'])).toThrow('INCOMPLETE');
  });
  it('R09 preserves null terminal snapshots and detects missing empty accounts', () => {
    expect(normalizeRow({ quantums: null })).toEqual({ quantums: null });
    expect(compareSets([{ id: 'empty' }], [], ['id']).count).toBe('1');
  });
  it('R10 cannot accept SKIP or blocked required cases', () => {
    expect(() => requireComplete({ A01: 'SKIP' }, ['A01'])).toThrow('INCOMPLETE');
    expect(() => requireComplete({ A01: 'PASS' }, ['A01'])).not.toThrow();
  });
  it('reports expected paused deficits without inventing a refund', () => {
    expect(() => compareAccounting({
      ...healthy, reserve: '7', deficit: '3', paused: true,
    })).not.toThrow();
    expect(() => compareAccounting({
      ...healthy, reserve: '7', deficit: '3', paused: false,
    })).toThrow('RESERVE');
  });
});

describe('T04 real evidence boundaries', () => {
  it('R08 rejects a truncated ledger before invoking the verifier', () => {
    const dir = mkdtempSync(join(tmpdir(), 'naxa-t04-evidence-'));
    try {
      const file = join(dir, 'broken.jsonl'); writeFileSync(file, `${JSON.stringify({ Kind: 'header', Value: {} })}\n`);
      expect(() => collectLedger('/does/not/exist', file)).toThrow('EVIDENCE');
    } finally { rmSync(dir, { recursive: true }); }
  });
  it('rejects stale sequence, run identity and incorrect SDK height', () => {
    expect(() => assertCheckpointMessage({ runId: 'run', sequence: '1', height: '9' }, 'run', '1', '9')).not.toThrow();
    expect(() => assertCheckpointMessage({ runId: 'old', sequence: '1' }, 'run', '1')).toThrow('WATERMARK');
    expect(() => assertCheckpointMessage({ runId: 'run', sequence: '2' }, 'run', '1')).toThrow('WATERMARK');
    expect(() => assertCheckpointMessage({ runId: 'run', sequence: '1', height: '10' }, 'run', '1', '9')).toThrow('WATERMARK');
  });
  it('parses Bitcoin JSON decimals before JavaScript can round them', () => {
    const helper = join(process.cwd(), 'scripts/bitcoin-audit-json.py');
    const exact = JSON.parse(execFileSync('python3', [helper, '--stdin'], { encoding: 'utf8', input: '{"value":0.00000001,"other":0.1,"max":21000000.00000000,"scientific":1e-8,"large":9007199254740993}' }));
    expect(exact.value).toBe('0.00000001'); expect(exact.other).toBe('0.1'); expect(exact.large).toBe('9007199254740993');
    expect(amountSat(exact.value)).toBe('1'); expect(amountSat(exact.scientific)).toBe('1'); expect(amountSat(exact.max)).toBe('2100000000000000');
    expect(() => amountSat('0.000000001')).toThrow('PRECISION');
  });
});
