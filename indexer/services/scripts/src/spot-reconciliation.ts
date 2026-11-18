import { readFileSync, mkdirSync } from 'fs';
import { join, resolve } from 'path';

import { compareSets } from './spot-reconciliation/compare';
import { preflightEnvironment, validateAuditConfig } from './spot-reconciliation/preflight';
import { AuditError, Row } from './spot-reconciliation/types';
import { writeAtomic } from './spot-reconciliation/watermark';

async function main(): Promise<void> {
  const args = process.argv.slice(2); const configAt = args.indexOf('--config');
  if (configAt < 0 || !args[configAt + 1]) throw new AuditError('CONFIG', 'CONFIG: --config required', 2);
  const config: Row = JSON.parse(readFileSync(resolve(args[configAt + 1]), 'utf8')); validateAuditConfig(config);
  mkdirSync(String(config.artifactDir), { recursive: true, mode: 0o700 });
  if (args[0] === 'preflight') { const report = preflightEnvironment(config); writeAtomic(join(String(config.artifactDir), 'preflight.json.txt'), report); return; }
  process.env.DB_NAME = String(config.dbName); process.env.SERVICE_NAME = process.env.SERVICE_NAME || 'naxa-t04-audit';
  const collect = await import('./spot-reconciliation/collect');
  const knex = (await import('@dydxprotocol-indexer/postgres/build/src/helpers/knex')).knexPrimary;
  try {
    const height = String(config.height || '');
    if (args[0] === 'collect') {
      const result = await collect.collectProjection(height); writeAtomic(join(String(config.artifactDir), 'projection.json.txt'), result); return;
    }
    if (args[0] !== 'compare') throw new AuditError('CONFIG', 'CONFIG: expected preflight, collect or compare', 2);
    const expected = JSON.parse(readFileSync(String(config.expectedProjection), 'utf8'));
    const actual = JSON.parse(readFileSync(join(String(config.artifactDir), 'projection.json.txt'), 'utf8'));
    if (String(actual.sync.projectedHeight) !== height || actual.sync.chainId !== config.expectedChainId) throw new AuditError('WATERMARK', 'WATERMARK: snapshot mismatch', 3);
    const reports = Object.fromEntries(Object.entries(collect.projectionKeys).map(
      ([table, keys]) => [
        table, compareSets(expected[table], actual.tables[table], [...keys]),
      ],
    ));
    writeAtomic(join(String(config.artifactDir), 'differences.json.txt'), reports);
    if (Object.values(reports).some((report) => report.status !== 'PASS')) throw new AuditError('DIFFERENCE', 'DIFFERENCE: projection differs');
  } finally { await knex.destroy(); }
}
main().then(() => { process.stdout.write('COMMAND_EXIT=0; task acceptance requires the complete integration matrix\n'); }).catch((e) => { process.stderr.write(`${e instanceof Error ? e.message : String(e)}\n`); process.exitCode = e instanceof AuditError ? e.exitCode : 2; });
