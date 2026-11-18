import { execFileSync } from 'child_process';
import { createHash } from 'crypto';
import { readFileSync } from 'fs';
import { resolve, sep } from 'path';

import { AuditError, Row } from './types';

export function validateAuditConfig(c: Row): void {
  for (const key of ['expectedChainId', 'sourceRoot', 'sourceManifest', 'artifactDir', 'dbName']) if (typeof c[key] !== 'string' || !c[key]) throw new AuditError('CONFIG', `CONFIG: missing ${key}`, 2);
  if (!['naxa_d8_t02_live', 'naxa_d8_t02_final'].includes(String(c.dbName))) throw new AuditError('CONFIG', 'CONFIG: database is not allowlisted', 2);
}
export function verifySourceManifest(root: string, file: string, allowed: string[] = []): Row {
  const manifest = JSON.parse(readFileSync(file, 'utf8')); const mismatches: string[] = [];
  for (const f of manifest.files) {
    const path = resolve(root, f.path);
    if (!path.startsWith(resolve(root) + sep)) throw new AuditError('MANIFEST', 'MANIFEST: escaped source root', 4);
    if (createHash('sha256').update(readFileSync(path)).digest('hex') !== f.sha256 && !allowed.includes(f.path)) mismatches.push(f.path);
  }
  if (mismatches.length) throw new AuditError('MANIFEST', `MANIFEST: changed baseline ${mismatches.join(',')}`, 4);
  return { files: String(manifest.files.length), mismatches, allowedChanges: allowed };
}
export function preflightEnvironment(c: Row): Row {
  validateAuditConfig(c);
  const free = execFileSync('df', ['-B1', '--output=avail', String(c.sourceRoot)], { encoding: 'utf8' }).trim().split(/\s+/).pop()!;
  if (BigInt(free) < 15n * 1024n ** 3n) throw new AuditError('DISK', 'DISK: less than 15 GiB free', 2);
  return { status: 'READY_FOR_READ_ONLY_TOOLS', source: verifySourceManifest(String(c.sourceRoot), String(c.sourceManifest), (c.allowedChanges || []) as string[]), liveAdmission: 'separate service, quota and backup checks required' };
}
