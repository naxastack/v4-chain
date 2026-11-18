import { createHash } from 'crypto';
import {
  mkdtempSync, rmSync, truncateSync, writeFileSync,
} from 'fs';
import { tmpdir } from 'os';
import { join } from 'path';

import { collectLedger } from '../src/spot-reconciliation/collect';
import { validateAuditConfig, verifySourceManifest } from '../src/spot-reconciliation/preflight';

describe('T04 R08 evidence and source admission boundaries', () => {
  let dir: string;
  beforeEach(() => { dir = mkdtempSync(join(tmpdir(), 'naxa-t04-limits-')); });
  afterEach(() => { rmSync(dir, { recursive: true, force: true }); });
  it('rejects an incorrect ledger digest before invoking the verifier', () => {
    const file = join(dir, 'ledger.jsonl');
    const header = JSON.stringify({ Kind: 'header', Value: {} });
    const footer = JSON.stringify({ Kind: 'footer', Count: '0', Digest: '0'.repeat(64) });
    writeFileSync(file, [header, footer, ''].join(String.fromCharCode(10)));
    expect(() => collectLedger('/must-not-be-executed', file)).toThrow('EVIDENCE');
  });
  it('rejects a logically oversized sparse file without reading it into memory', () => {
    const file = join(dir, 'sparse.jsonl'); writeFileSync(file, '');
    truncateSync(file, 128 * 1024 * 1024 + 1);
    expect(() => collectLedger('/must-not-be-executed', file)).toThrow('BUDGET');
  });
  it('rejects an oversized ledger row', () => {
    const file = join(dir, 'long-row.jsonl');
    writeFileSync(file, `${'x'.repeat(1024 * 1024 + 1)}${String.fromCharCode(10)}`);
    expect(() => collectLedger('/must-not-be-executed', file)).toThrow('BUDGET');
  });
  it('rejects too many ledger records', () => {
    const file = join(dir, 'too-many.jsonl');
    writeFileSync(file, `{}${String.fromCharCode(10)}`.repeat(100003));
    expect(() => collectLedger('/must-not-be-executed', file)).toThrow('BUDGET');
  });
  it('accepts the actual source digest and rejects a changed baseline', () => {
    const source = join(dir, 'source.ts'); const manifest = join(dir, 'manifest.json');
    writeFileSync(source, 'initial');
    writeFileSync(manifest, JSON.stringify({
      files: [{
        path: 'source.ts', sha256: createHash('sha256').update('initial').digest('hex'),
      }],
    }));
    expect(verifySourceManifest(dir, manifest).files).toBe('1');
    writeFileSync(source, 'changed');
    expect(() => verifySourceManifest(dir, manifest)).toThrow('MANIFEST');
  });
  it('rejects a manifest path outside the declared source root', () => {
    const manifest = join(dir, 'manifest.json');
    writeFileSync(manifest, JSON.stringify({
      files: [{
        path: '../outside-source.ts', sha256: '0'.repeat(64),
      }],
    }));
    expect(() => verifySourceManifest(dir, manifest)).toThrow('escaped source root');
  });
  it('rejects a database outside the explicit test allowlist', () => {
    expect(() => validateAuditConfig({
      expectedChainId: 'test',
      sourceRoot: dir,
      sourceManifest: join(dir, 'manifest.json'),
      artifactDir: dir,
      dbName: 'production',
    })).toThrow('not allowlisted');
  });
});
