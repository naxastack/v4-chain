/* eslint-disable no-console, max-len, global-require, import/no-dynamic-require */
const assert = require('assert');
const crypto = require('crypto');
const fs = require('fs');
const path = require('path');

const pg = require('@dydxprotocol-indexer/postgres');
const knex = require('@dydxprotocol-indexer/postgres/build/src/helpers/knex').knexPrimary;

const tools = path.resolve(__dirname, '../../../scripts/build/src/spot-reconciliation');
const { referenceProjection } = require(path.join(tools, 'reference'));
const { compareSets } = require(path.join(tools, 'compare'));
const { collectProjection, projectionKeys } = require(path.join(tools, 'collect'));
const configFile = process.argv[3];
const config = configFile ? JSON.parse(fs.readFileSync(configFile)) : {};
const mode = process.argv[2];
const sql = async (query, bindings = []) => (await pg.storeHelpers.rawQuery(query, { bindings })).rows;
function save(name, value) { fs.writeFileSync(path.join(config.artifactDir, `${name}.json.txt`), JSON.stringify(value, null, 2)); }
async function schema() {
  const rows = await sql('SELECT table_name,column_name FROM information_schema.columns WHERE table_schema=\'public\' ORDER BY ordinal_position');
  return Object.fromEntries(Object.keys(projectionKeys).map((table) => [table, rows.filter((r) => r.table_name === table).map((r) => r.column_name)]));
}
function source() {
  const raw = fs.readFileSync(config.records);
  assert(raw.length <= 128 * 1024 * 1024);
  const rows = raw.toString().trim().split('\n').map(JSON.parse)
    .filter((r) => BigInt(r.height) <= BigInt(config.height));
  assert(rows.length > 0); return rows;
}
async function material() {
  const columns = await schema(); const rows = source();
  const reference = referenceProjection(rows, config.expectedChainId, config.height, columns);
  save('reference-projection', reference);
  save('reference-manifest', {
    commandExit: 0, historicalMaterialOnly: true, chainId: config.expectedChainId, height: config.height, sha256: crypto.createHash('sha256').update(fs.readFileSync(config.records)).digest('hex'), tables: Object.fromEntries(Object.entries(reference).map(([k, v]) => [k, String(v.length)])),
  });
}
async function historicalHTTP() {
  const columns = await schema(); const records = source(); const cache = new Map(); const reports = [];
  const observations = fs.readFileSync(config.observations, 'utf8').trim().split('\n').map(JSON.parse);
  const mapping = {
    balances: 'spot_asset_positions', orders: 'spot_orders', transfers: 'spot_transfers', accounts: 'spot_accounts',
  };
  for (const observation of observations) {
    const table = mapping[observation.resource]; if (!table) continue;
    const height = String(observation.response.sync.projectedHeight);
    if (!cache.has(height)) cache.set(height, referenceProjection(records, config.expectedChainId, height, columns));
    let expected = cache.get(height)[table]; const q = observation.query;
    expected = expected.filter((row) => (table === 'spot_transfers'
      ? [row.sender, row.recipient].some((ref) => ref && ref.owner === q.owner && String(ref.number) === q.number)
      : row.owner === q.owner && String(row.number) === q.number));
    if (table === 'spot_orders') {
      expected = expected.map((row) => (row.snapshotAvailable ? row : {
        ...row, quantums: null, subticks: null, totalFilled: null, remainingQuantums: null,
      }));
    }
    assert(!observation.response.nextCursor, 'historical captured page is incomplete');
    const report = compareSets(expected, observation.response.data, projectionKeys[table]);
    reports.push({
      resource: observation.resource, height, owner: q.owner, ...report,
    });
  }
  save('historical-http-reference', { historicalOnly: true, reports });
  assert(reports.length > 5); assert(reports.every((r) => r.status === 'PASS'), 'historical HTTP differs from independent reference');
}
async function offlineReplay() {
  assert.equal(process.env.DB_NAME, 'naxa_d8_t02_live');
  assert.equal(process.env.REDIS_URL, 'redis://127.0.0.1:6387');
  assert.equal(crypto.createHash('sha256').update(fs.readFileSync(config.backupFile)).digest('hex'), config.backupSha256);
  assert(config.exclusive === true);
  const phase = config.phase;
  const records = source().sort((a, b) => a.height - b.height);
  const recovery = require('../../../ender/build/src/lib/reliable-consumer');
  const redis = require('../../../ender/build/src/helpers/redis/redis-controller');
  const caches = require('../../../ender/build/src/caches/block-cache');
  const functions = require('../../../ender/build/src/helpers/postgres/postgres-functions');
  const reset = async () => { await pg.dbHelpers.clearSchema(); await pg.dbHelpers.migrate(); await functions.createPostgresFunctions(); await caches.initializeAllCaches(); };
  await redis.connect();
  try {
    if (phase !== 'recover') await reset(); else await caches.initializeAllCaches();
    const columns = await schema(); const expected = referenceProjection(records, config.expectedChainId, config.height, columns);
    if (phase === 'recover') {
      const before = (await sql('select * from indexer_sync_state where id=1'))[0];
      assert.equal(before.projectedHeight, String(BigInt(config.height) - 1n));
      await recovery.drainInbox(config.expectedChainId);
    } else {
      let ordered = records;
      if (phase === 'reordered') {
        ordered = [...records];
        for (let i = 1; i + 1 < ordered.length; i += 2) [ordered[i], ordered[i + 1]] = [ordered[i + 1], ordered[i]];
      }
      for (const record of ordered) {
        const message = recovery.recoveryMessage(record);
        if (phase === 'crash' && String(record.height) === config.height) {
          await pg.IndexerInboxTable.receive({
            chainId: record.chain, height: String(record.height), blockHash: record.blockHash, digest: record.digest, payload: message.value, sourceOffset: '-1',
          });
          save('receipt-before-crash', { persistedHeight: String(record.height), projected: (await sql('select * from indexer_sync_state where id=1'))[0] });
          process.exit(72); // Deliberate worker death after the durable receipt, before projection.
        }
        await recovery.acceptIndexerMessage(message, config.expectedChainId);
      }
    }
    const actual = await collectProjection(config.height);
    const reports = Object.fromEntries(Object.entries(projectionKeys).map(([table, keys]) => [table, compareSets(expected[table], actual.tables[table], keys)]));
    save(`replay-${phase}`, { phase, source: 'retained actual committed chain blocks, newly executed database projection', reports });
    assert(Object.values(reports).every((r) => r.status === 'PASS'), `independent projection mismatch in ${phase}`);
    if (phase === 'baseline') {
      const codecs = require('@dydxprotocol-indexer/v4-protos');
      const businessRecords = records.filter((record) => codecs.IndexerTendermintBlock.decode(Buffer.from(record.payload, 'base64')).events.some((event) => event.subtype.startsWith('spot_') || event.subtype.startsWith('btc_')));
      assert(businessRecords.length > 0, 'duplicates must contain business facts, not only empty blocks');
      for (const record of businessRecords) for (let i = 0; i < 3; i += 1) await recovery.acceptIndexerMessage(recovery.recoveryMessage(record), config.expectedChainId);
      const repeated = await collectProjection(config.height);
      for (const [table, keys] of Object.entries(projectionKeys)) assert.equal(compareSets(actual.tables[table], repeated.tables[table], keys).count, '0');
      save('duplicates-after-projection', {
        exit: 0, repeats: businessRecords.length * 3, businessHeights: businessRecords.map((r) => String(r.height)), tables: 15,
      });
    }
  } finally {
    await recovery.stopRecoveryLoop();
    await new Promise((resolve) => redis.redisClient.quit(resolve));
  }
}
async function main() {
  if (['prepare', 'purge', 'consume'].includes(mode)) { await require('./spot-reconciliation-live-driver')(); return; }
  assert(config.artifactDir && config.expectedChainId);
  fs.mkdirSync(config.artifactDir, { recursive: true });
  if (mode === 'offline-replay') { await offlineReplay(); return; }
  if (mode === 'material') { await material(); return; }
  if (mode === 'historical-http') { await historicalHTTP(); return; }
  throw new Error('unsupported T04 phase; live fixture admission is separate');
}
main().then(() => knex.destroy()).then(() => console.log('T04_COMMAND_EXIT=0; not whole-stage acceptance')).catch(async (error) => { console.error(error); await knex.destroy(); process.exitCode = 1; });
