/* eslint-disable no-console, global-require */
// Reuses production Ender entry points against an explicitly isolated regtest fixture.

const assert = require('assert');
const crypto = require('crypto');
const fs = require('fs');
const { performance } = require('perf_hooks');

const mode = process.argv[2];
const config = process.argv[3] ? JSON.parse(fs.readFileSync(process.argv[3], 'utf8')) : {};
assert.equal(process.env.NAXA_D8_INDEXER_LIVE, '1');
assert.equal(process.env.KAFKA_BROKER_URLS, '127.0.0.1:9092');
assert(/^naxa_d8_t02_live/.test(process.env.DB_NAME));
const pg = require('@dydxprotocol-indexer/postgres');
const knex = require('@dydxprotocol-indexer/postgres/build/src/helpers/knex').knexPrimary;
const { Kafka, ConfigResourceTypes } = require('kafkajs');

const broker = new Kafka({ clientId: 'naxa-t02-validation', brokers: ['127.0.0.1:9092'], logLevel: 1 });

async function sql(query, bindings = []) {
  return (await pg.storeHelpers.rawQuery(query, { bindings })).rows;
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function adminRun(fn) {
  const admin = broker.admin();
  await admin.connect();
  try { return await fn(admin); } finally { await admin.disconnect(); }
}
async function snapshot() {
  const tables = ['spot_accounts', 'spot_asset_positions', 'spot_orders', 'spot_markets', 'spot_asset_policies', 'spot_fills', 'spot_transfers', 'spot_operation_skips', 'btc_addresses', 'btc_deposits', 'btc_deposit_events', 'btc_withdrawals', 'btc_withdrawal_events', 'btc_bridge_summaries', 'btc_bridge_summary_current'];
  const result = {};
  for (const table of tables) result[table] = (await sql('select * from ??', [table])).map((r) => JSON.stringify(r)).sort();
  return result;
}
async function main() {
  if (mode === 'prepare') {
    await adminRun(async (admin) => {
      // Topic deletion is asynchronous in Kafka 2.6. Keep the dedicated topic
      // and truncate records instead of racing deletion against auto-creation.
      let metadata;
      const deadline = Date.now() + 90000;
      while (Date.now() < deadline) {
        try {
          if (!(await admin.listTopics()).includes('to-ender')) {
            await admin.createTopics({
              waitForLeaders: true,
              topics: [{
                topic: 'to-ender', numPartitions: 2, replicationFactor: 1,
              }],
            });
          }
          metadata = await admin.fetchTopicMetadata({ topics: ['to-ender'] });
          if (metadata.topics[0].partitions.length > 0) break;
        } catch (error) { metadata = undefined; }
        await sleep(500);
      }
      assert(metadata, 'isolated Kafka topic did not become ready');
      if (metadata.topics[0].partitions.length < 2) {
        await admin.createPartitions({ topicPartitions: [{ topic: 'to-ender', count: 2 }] });
      }
      const offsets = await admin.fetchTopicOffsets('to-ender');
      await admin.deleteTopicRecords({
        topic: 'to-ender',
        partitions: offsets.map((x) => ({
          partition: x.partition, offset: x.offset,
        })),
      });
      await admin.alterConfigs({
        resources: [{
          type: ConfigResourceTypes.TOPIC,
          name: 'to-ender',
          configEntries: [{ name: 'max.message.bytes', value: '4194304' }],
        }],
      });
    });
    await pg.dbHelpers.clearSchema(); await pg.dbHelpers.migrate();
    console.log('PREPARE_EXIT=0'); return;
  }
  if (mode === 'purge') {
    const result = await adminRun(async (admin) => {
      const offsets = await admin.fetchTopicOffsets('to-ender');
      await admin.deleteTopicRecords({ topic: 'to-ender', partitions: offsets.map((x) => ({ partition: x.partition, offset: x.offset })) });
      return offsets;
    }); console.log(JSON.stringify({ purgedOffsets: result })); return;
  }
  assert.equal(mode, 'consume');
  Object.assign(process.env, { INDEXER_CHAIN_ID: config.chain, INDEXER_RECOVERY_URL: `${config.api}/naxa/indexer/block`, INDEXER_RECOVERY_TOKEN_FILE: config.tokenFile });
  // These modules are loaded only after the per-chain recovery configuration.
  const redis = require('../../build/src/helpers/redis/redis-controller');
  const database = require('../../build/src/helpers/postgres/postgres-functions');
  const caches = require('../../build/src/caches/block-cache');
  const connection = require('../../build/src/helpers/kafka/kafka-controller');
  const recovery = require('../../build/src/lib/reliable-consumer');
  const kafka = require('@dydxprotocol-indexer/kafka');
  const proto = require('@dydxprotocol-indexer/v4-protos');
  const blockTimes = [];
  const saved = new Map();
  let capturedBytes = 0;
  const onMessageModule = require('../../build/src/lib/on-message');
  const originalOnMessage = onMessageModule.onMessage;
  onMessageModule.onMessage = async (...args) => {
    const start = performance.now();
    const message = args[0];
    const block = proto.IndexerTendermintBlock.decode(message.value);
    const header = (name) => message.headers[name].toString();
    const digest = header('Naxa-Payload-Sha256');
    if (saved.has(block.height)) assert.equal(saved.get(block.height), digest);
    else {
      const record = {
        chain: header('Naxa-Chain-Id'),
        height: block.height,
        blockHash: header('Naxa-Block-Hash'),
        digest,
        payload: message.value.toString('base64'),
      };
      const line = `${JSON.stringify(record)}\n`;
      capturedBytes += Buffer.byteLength(line);
      assert(capturedBytes <= 64 * 1024 * 1024, 'public capture limit');
      fs.appendFileSync(config.records, line, { mode: 0o600 });
      saved.set(block.height, digest);
    }
    try { return await originalOnMessage(...args); } finally {
      if (blockTimes.length < 100000) blockTimes.push(performance.now() - start);
    }
  };
  const initialDbBytes = BigInt((await sql('select pg_database_size(current_database())::text bytes'))[0].bytes);
  await database.createPostgresFunctions(); await redis.connect();
  await caches.initializeAllCaches(); await connection.connect(); await kafka.startConsumer();
  const begin = performance.now();
  fs.writeFileSync(config.ready, 'ready', { mode: 0o600 });
  let final;
  for (let i = 0; i < 5400; i += 1) {
    if (fs.existsSync(config.finish)) { final = JSON.parse(fs.readFileSync(config.finish, 'utf8')); break; }
    await sleep(1000);
  }
  assert(final, 'driver did not supply a completion checkpoint');
  async function awaitHeight(target) {
    for (let i = 0; i < 1200; i += 1) {
      const s = await pg.IndexerInboxTable.state();
      if (s && BigInt(s.projectedHeight) >= BigInt(target)) return s;
      await sleep(1000);
    } throw new Error('projection did not reach the fixed regtest checkpoint');
  }
  const state = await awaitHeight(final.height);
  const before = await snapshot();
  fs.writeFileSync(config.baseline, JSON.stringify({ height: final.height, tables: before }),
    { mode: 0o600 });
  const summary = (await sql('select * from btc_bridge_summary_current'))[0];
  assert.equal(summary.supplySat, '14000'); assert.equal(summary.reserveSat, '14000');
  const burn = (await sql('select coalesce(sum("burnDeltaSat"),0)::text AS burn from btc_withdrawal_events'))[0].burn;
  assert.equal(burn, '3000');
  assert((await sql('select count(*)::int n from spot_fills'))[0].n > 0);
  assert((await sql('select count(*)::int n from spot_transfers'))[0].n > 0);
  assert.equal((await sql('select count(*)::int n from fills'))[0].n, 0);
  assert.equal((await sql('select count(*)::int n from perpetual_positions'))[0].n, 0);
  const expectedBalances = new Map();
  const flowCounts = {
    spot_fills: 0,
    spot_transfers: 0,
    spot_operation_skips: 0,
    btc_deposit_events: 0,
    btc_withdrawal_events: 0,
  };
  const tableFor = {
    spot_fill: 'spot_fills', spot_transfer: 'spot_transfers', spot_operation_skipped: 'spot_operation_skips', btc_deposit: 'btc_deposit_events', btc_withdrawal: 'btc_withdrawal_events',
  };
  for (let h = 0; h <= final.height; h++) {
    const record = await recovery.recoverFromNode(h); assert(record, 'canonical event record missing');
    const raw = Buffer.from(record.payload, 'base64'); assert.equal(crypto.createHash('sha256').update(raw).digest('hex'), record.digest);
    const block = proto.IndexerTendermintBlock.decode(raw);
    for (const event of block.events) {
      if (tableFor[event.subtype]) flowCounts[tableFor[event.subtype]] += 1;
      if (event.subtype === 'spot_balance') {
        const b = proto.decodePublicEvent(
          event.subtype, event.version, event.dataBytes,
        );
        expectedBalances.set(`${b.account.owner}/${b.account.number}/${b.assetId}`, b);
      }
    }
  }
  for (const [table, count] of Object.entries(flowCounts))assert.equal((await sql('select count(*)::int n from ??', [table]))[0].n, count, `canonical flow count ${table}`);
  for (const b of await sql('select * from spot_asset_positions')) {
    const expected = expectedBalances.get(`${b.owner}/${b.number}/${b.assetId}`); assert(expected, 'unexpected balance row');
    assert.equal(b.totalQuantums, expected.totalQuantums);
    assert.equal(b.statefulReservedQuantums, expected.statefulReservedQuantums);
    assert.equal(b.orderEpoch, expected.orderEpoch.toString());
  }
  const firstMillis = performance.now() - begin;
  const size = (await sql('select pg_database_size(current_database())::text bytes'))[0].bytes;
  const high = await adminRun((admin) => admin.fetchTopicOffsets('to-ender'));
  const committed = await adminRun((admin) => admin.fetchOffsets({ groupId: process.env.SERVICE_NAME, topics: ['to-ender'] }));
  const kafkaLag = high.map((h) => {
    const group = committed.find((g) => g.topic === 'to-ender');
    const c = group?.partitions.find((p) => p.partition === h.partition);
    const offset = c && BigInt(c.offset) >= 0 ? BigInt(c.offset) : BigInt(h.low);
    return {
      partition: h.partition, high: h.offset, committed: c?.offset ?? '-1', lag: (BigInt(h.offset) - offset).toString(),
    };
  });
  const sortedTimes = [...blockTimes].sort((a, b) => a - b);
  const blockLatencyMillis = {
    samples: sortedTimes.length,
    p50: sortedTimes[Math.floor(sortedTimes.length * 0.5)],
    p95: sortedTimes[Math.floor(sortedTimes.length * 0.95)],
    max: sortedTimes[sortedTimes.length - 1],
  };
  await recovery.stopRecoveryLoop(); await kafka.stopConsumer();
  await pg.dbHelpers.clearSchema();
  await pg.dbHelpers.migrate();
  await database.createPostgresFunctions();
  await caches.initializeAllCaches(); await connection.connect(); await kafka.startConsumer();
  const replayBegin = performance.now(); await awaitHeight(final.height);
  const after = await snapshot(); assert.deepStrictEqual(after, before, 'empty-db recovery changed financial projections');
  const result = {
    network: 'isolated Bitcoin regtest + three NAXA validators', checkpointHeight: final.height, projectedHeight: state.projectedHeight, sourceEvents: flowCounts, balanceRows: expectedBalances.size, supplySat: summary.supplySat, reserveSat: summary.reserveSat, burnSat: burn, firstRunMillis: firstMillis, replayMillis: performance.now() - replayBegin, databaseBytes: size, databaseGrowthBytes: (BigInt(size) - initialDbBytes).toString(), blockLatencyMillis, kafkaHighWatermarks: high, kafkaLag, emptyDbReplayEqual: true,
  };
  fs.writeFileSync(config.result, JSON.stringify(result, null, 2), { mode: 0o600 });
  console.log(JSON.stringify(result));
  await recovery.stopRecoveryLoop(); await kafka.stopConsumer();
  await new Promise((resolve) => redis.redisClient.quit(resolve));
  await kafka.producer.disconnect();
  console.log('LIVE_INDEXER_EXIT=0');
}
main().then(() => knex.destroy()).catch(async (e) => {
  console.error(e);
  try { await knex.destroy(); } finally { process.exit(1); }
});
