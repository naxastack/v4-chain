/* eslint-disable no-console, global-require */
// Validation only: replay public records without Bitcoin, TSS, or a live node.
const assert = require('assert');
const crypto = require('crypto');
const fs = require('fs');
const http = require('http');
const os = require('os');
const path = require('path');

assert.equal(process.env.NAXA_D8_CAPTURE_REPLAY, '1');
const mode = process.argv[2];
const config = JSON.parse(fs.readFileSync(process.argv[3], 'utf8'));
const pg = require('@dydxprotocol-indexer/postgres');
const knex = require('@dydxprotocol-indexer/postgres/build/src/helpers/knex').knexPrimary;

const tables = [
  'spot_accounts', 'spot_asset_positions', 'spot_orders', 'spot_markets',
  'spot_asset_policies', 'spot_fills', 'spot_transfers', 'spot_operation_skips',
  'btc_addresses', 'btc_deposits', 'btc_deposit_events', 'btc_withdrawals',
  'btc_withdrawal_events', 'btc_bridge_summaries', 'btc_bridge_summary_current',
];
async function snapshot(txId) {
  const result = {};
  for (const table of tables) {
    const rows = (await pg.storeHelpers.rawQuery('select * from ??', {
      txId, bindings: [table],
    })).rows;
    result[table] = rows.map((r) => JSON.stringify(r)).sort();
  }
  return result;
}
async function main() {
  if (mode === 'snapshot') {
    assert(/^naxa_d8_t02_live/.test(process.env.DB_NAME));
    const txId = await pg.Transaction.start();
    try {
      await pg.storeHelpers.rawQuery(
        'set transaction isolation level repeatable read, read only',
        { txId },
      );
      const state = (await pg.storeHelpers.rawQuery('select * from indexer_sync_state', { txId })).rows[0];
      const data = {
        height: Number(state.projectedHeight),
        chain: state.chainId,
        tables: await snapshot(txId),
      };
      fs.writeFileSync(config.baseline, JSON.stringify(data), { mode: 0o600 });
      console.log(JSON.stringify({ capturedProjectionHeight: data.height, chain: data.chain }));
    } finally { await pg.Transaction.rollback(txId); }
    return;
  }
  assert(['replay', 'audit', 'measure', 'resume'].includes(mode));
  assert(/^naxa_d8_t02_replay/.test(process.env.DB_NAME));
  const baseline = JSON.parse(fs.readFileSync(config.baseline, 'utf8'));
  const height = baseline.height;
  assert(Number.isInteger(height) && height >= 0 && height < 16384);
  assert(fs.statSync(config.capture).size <= 64 * 1024 * 1024);
  let text = fs.readFileSync(config.capture, 'utf8');
  text = text.slice(0, text.lastIndexOf('\n') + 1);
  const lines = text.split('\n').filter(Boolean);
  const chain = baseline.chain || JSON.parse(lines[0]).chain;
  const records = new Map();
  for (const line of lines) {
    const record = JSON.parse(line);
    if (record.height > height && mode !== 'resume') continue;
    assert.equal(record.chain, chain);
    const digest = crypto.createHash('sha256').update(Buffer.from(record.payload, 'base64')).digest('hex');
    assert.equal(record.digest, digest);
    if (records.has(record.height)) assert.deepStrictEqual(records.get(record.height), record);
    records.set(record.height, record);
  }
  for (let h = 0; h <= height; h += 1) assert(records.has(h), `missing original public record ${h}`);
  if (mode === 'audit') {
    const proto = require('@dydxprotocol-indexer/v4-protos');
    const countTable = {
      spot_fill: 'spot_fills',
      spot_transfer: 'spot_transfers',
      spot_operation_skipped: 'spot_operation_skips',
      btc_deposit: 'btc_deposit_events',
      btc_withdrawal: 'btc_withdrawal_events',
    };
    const counts = Object.fromEntries(Object.values(countTable).map((name) => [name, 0]));
    const balances = new Map();
    for (let h = 0; h <= height; h += 1) {
      const block = proto.IndexerTendermintBlock.decode(Buffer.from(records.get(h).payload, 'base64'));
      assert.equal(block.height, h);
      for (const event of block.events) {
        if (countTable[event.subtype]) counts[countTable[event.subtype]] += 1;
        if (event.subtype === 'spot_balance') {
          const b = proto.decodePublicEvent(event.subtype, event.version, event.dataBytes);
          balances.set(`${b.account.owner}/${b.account.number}/${b.assetId}`, b);
        }
      }
    }
    for (const [table, count] of Object.entries(counts)) {
      assert.equal(baseline.tables[table].length, count, `original flow count ${table}`);
    }
    for (const row of baseline.tables.spot_asset_positions) {
      const b = JSON.parse(row);
      const expected = balances.get(`${b.owner}/${b.number}/${b.assetId}`);
      assert(expected, 'unexpected balance row');
      assert.equal(b.totalQuantums, expected.totalQuantums);
      assert.equal(b.statefulReservedQuantums, expected.statefulReservedQuantums);
      assert.equal(b.orderEpoch, expected.orderEpoch.toString());
    }
    assert.equal(baseline.tables.spot_asset_positions.length, balances.size);
    const summary = JSON.parse(baseline.tables.btc_bridge_summary_current[0]);
    assert.equal(summary.reserveSat, '14000'); assert.equal(summary.supplySat, '14000');
    const burn = baseline.tables.btc_withdrawal_events.reduce(
      (sum, row) => sum + BigInt(JSON.parse(row).burnDeltaSat), 0n,
    );
    assert.equal(burn.toString(), '3000');
    assert(counts.spot_fills > 0 && counts.spot_transfers > 0);
    const result = {
      source: 'original public records versus first real-node projection',
      height,
      records: records.size,
      sourceEvents: counts,
      balanceRows: balances.size,
      reserveSat: summary.reserveSat,
      supplySat: summary.supplySat,
      burnSat: burn.toString(),
      rowCounts: Object.fromEntries(
        Object.entries(baseline.tables).map(([name, rows]) => [name, rows.length]),
      ),
    };
    fs.writeFileSync(config.auditResult, JSON.stringify(result, null, 2));
    console.log(JSON.stringify(result)); return;
  }
  if (mode === 'measure') {
    process.env.INDEXER_CHAIN_ID = chain;
    const recovery = require('../../build/src/lib/reliable-consumer');
    const caches = require('../../build/src/caches/block-cache');
    const database = require('../../build/src/helpers/postgres/postgres-functions');
    const redis = require('../../build/src/helpers/redis/redis-controller');
    const { Kafka } = require('kafkajs');
    await redis.connect();
    try {
      await pg.dbHelpers.clearSchema(); await pg.dbHelpers.migrate();
      await database.createPostgresFunctions(); await caches.initializeAllCaches();
      caches.updateBlockCache('-1');
      const sizeQuery = 'select pg_database_size(current_database())::text bytes';
      const before = (await pg.storeHelpers.rawQuery(sizeQuery, {})).rows[0].bytes;
      const times = []; const begin = Date.now();
      for (let h = 0; h <= height; h += 1) {
        const started = process.hrtime.bigint();
        await recovery.acceptIndexerMessage(recovery.recoveryMessage(records.get(h)), chain);
        times.push(Number(process.hrtime.bigint() - started) / 1000000);
      }
      const state = await pg.IndexerInboxTable.state();
      assert.equal(state.projectedHeight, String(height));
      assert.deepStrictEqual(await snapshot(), baseline.tables);
      const millis = Date.now() - begin;
      const after = (await pg.storeHelpers.rawQuery(sizeQuery, {})).rows[0].bytes;
      const broker = new Kafka({
        clientId: 'naxa-t02-measure',
        brokers: ['127.0.0.1:9092'],
        logLevel: 1,
      });
      const admin = broker.admin(); await admin.connect();
      let high; let offsets;
      try {
        high = await admin.fetchTopicOffsets('to-ender');
        offsets = await admin.fetchOffsets({ groupId: config.group, topics: ['to-ender'] });
      } finally { await admin.disconnect(); }
      const group = offsets.find((item) => item.topic === 'to-ender');
      const lag = high.map((item) => {
        const partition = group.partitions.find((part) => part.partition === item.partition);
        const committed = BigInt(partition.offset);
        const effective = committed >= BigInt(item.low) ? committed : BigInt(item.low);
        return {
          partition: item.partition,
          low: item.low,
          high: item.offset,
          committed: partition.offset,
          effective: effective.toString(),
          lag: (BigInt(item.offset) - effective).toString(),
        };
      });
      times.sort((a, b) => a - b);
      const result = {
        source: 'same original 3345 regtest blocks, fresh dedicated database',
        height,
        records: records.size,
        rowSetEqual: true,
        replayMillis: millis,
        databaseBeforeBytes: before,
        databaseAfterBytes: after,
        databaseGrowthBytes: (BigInt(after) - BigInt(before)).toString(),
        blockLatencyMillis: {
          samples: times.length,
          p50: times[Math.floor(times.length * 0.5)],
          p95: times[Math.floor(times.length * 0.95)],
          max: times[times.length - 1],
        },
        kafkaGroup: config.group,
        kafkaLag: lag,
      };
      fs.writeFileSync(config.measureResult, JSON.stringify(result, null, 2));
      console.log(JSON.stringify(result));
    } finally { await new Promise((resolve) => redis.redisClient.quit(resolve)); }
    return;
  }
  process.env.INDEXER_CHAIN_ID = chain;
  const temporary = fs.mkdtempSync(path.join(os.tmpdir(), 'naxa-indexer-replay-'));
  const token = crypto.randomBytes(32).toString('hex');
  const tokenFile = path.join(temporary, 'token');
  fs.writeFileSync(tokenFile, token, { mode: 0o600 });
  let recovered = 0;
  const server = http.createServer((request, response) => {
    if (request.headers.authorization !== `Bearer ${token}`) {
      response.writeHead(401).end(); return;
    }
    const requested = Number(new URL(request.url, 'http://localhost').searchParams.get('height'));
    const record = records.get(requested);
    if (!record) { response.writeHead(404).end(); return; }
    recovered += 1;
    response.setHeader('Content-Type', 'application/json');
    response.end(JSON.stringify(record));
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  process.env.INDEXER_RECOVERY_URL = `http://127.0.0.1:${server.address().port}/naxa/indexer/block`;
  process.env.INDEXER_RECOVERY_TOKEN_FILE = tokenFile;
  const recovery = require('../../build/src/lib/reliable-consumer');
  const caches = require('../../build/src/caches/block-cache');
  const database = require('../../build/src/helpers/postgres/postgres-functions');
  const redis = require('../../build/src/helpers/redis/redis-controller');
  await redis.connect();
  if (mode === 'resume') {
    const connection = require('../../build/src/helpers/kafka/kafka-controller');
    const kafka = require('@dydxprotocol-indexer/kafka');
    const { Kafka } = require('kafkajs');
    const broker = new Kafka({ clientId: 'naxa-t02-resume', brokers: ['127.0.0.1:9092'], logLevel: 1 });
    const admin = broker.admin(); await admin.connect();
    const begin = Date.now();
    try {
      await pg.dbHelpers.clearSchema(); await pg.dbHelpers.migrate();
      await database.createPostgresFunctions(); await caches.initializeAllCaches();
      await connection.connect(); await kafka.startConsumer();
      const deadline = Date.now() + 20 * 60 * 1000;
      let state; let lag; let done = false;
      while (Date.now() < deadline) {
        state = await pg.IndexerInboxTable.state();
        const high = await admin.fetchTopicOffsets('to-ender');
        const offsets = await admin.fetchOffsets({ groupId: process.env.SERVICE_NAME, topics: ['to-ender'] });
        lag = high.map((item) => {
          const partition = offsets[0].partitions.find((part) => part.partition === item.partition);
          const committed = BigInt(partition.offset);
          const effective = committed >= BigInt(item.low) ? committed : BigInt(item.low);
          return {
            partition: item.partition,
            low: item.low,
            high: item.offset,
            committed: partition.offset,
            lag: (BigInt(item.offset) - effective).toString(),
          };
        });
        if (state && BigInt(state.projectedHeight) >= BigInt(height) &&
          state.pendingCount === 0 && lag.every((item) => item.lag === '0')) {
          done = true; break;
        }
        await new Promise((resolve) => setTimeout(resolve, 1000));
      }
      assert(done, 'actual Kafka resume and history recovery did not converge');
      await recovery.stopRecoveryLoop(); await kafka.stopConsumer();
      assert.deepStrictEqual(await snapshot(), baseline.tables);
      const result = {
        source: 'original retained Kafka plus captured authenticated history',
        checkpointHeight: height,
        projectedHeight: state.projectedHeight,
        rowSetEqual: true,
        group: process.env.SERVICE_NAME,
        kafkaLag: lag,
        recovered,
        replayMillis: Date.now() - begin,
      };
      fs.writeFileSync(config.resumeResult, JSON.stringify(result, null, 2));
      console.log(JSON.stringify(result));
    } finally {
      await recovery.stopRecoveryLoop(); await kafka.stopConsumer();
      await kafka.producer.disconnect(); await admin.disconnect();
      await new Promise((resolve) => server.close(resolve));
      fs.unlinkSync(tokenFile); fs.rmdirSync(temporary);
      await new Promise((resolve) => redis.redisClient.quit(resolve));
    }
    return;
  }
  const begin = Date.now();
  const roundMillis = [];
  const initialSize = (await pg.storeHelpers.rawQuery('select pg_database_size(current_database())::text bytes', {})).rows[0].bytes;
  const fingerprint = (data) => crypto.createHash('sha256').update(JSON.stringify(data)).digest('hex');
  try {
    for (let round = 0; round < 2; round += 1) {
      const roundBegin = Date.now();
      await pg.dbHelpers.clearSchema();
      await pg.dbHelpers.migrate();
      await database.createPostgresFunctions();
      await caches.initializeAllCaches();
      caches.updateBlockCache('-1');
      if (round === 0) {
        // No queue message is needed: the production timer bootstraps height zero.
        recovery.startRecoveryLoop();
        const deadline = Date.now() + 20 * 60 * 1000;
        let projected = '-1';
        while (Date.now() < deadline) {
          const state = await pg.IndexerInboxTable.state();
          if (state) projected = state.projectedHeight;
          if (projected === String(height)) break;
          await new Promise((resolve) => setTimeout(resolve, 100));
        }
        await recovery.stopRecoveryLoop();
        assert.equal(projected, String(height), 'authenticated history bootstrap stalled');
      } else {
        // Restart the loop to clear its cancellation flag, then feed saved deliveries.
        recovery.startRecoveryLoop();
        for (let h = 0; h <= height; h += 1) {
          await recovery.acceptIndexerMessage(recovery.recoveryMessage(records.get(h)), chain);
          const state = await pg.IndexerInboxTable.state();
          assert(BigInt(state.projectedHeight) >= BigInt(h),
            `replay blocked at ${h}: ${state.reason}`);
        }
        await recovery.stopRecoveryLoop();
      }
      roundMillis.push(Date.now() - roundBegin);
      assert.equal(fingerprint(await snapshot()), fingerprint(baseline.tables), 'financial row set differs');
      for (const h of [0, Math.floor(height / 2), height]) {
        await recovery.acceptIndexerMessage(recovery.recoveryMessage(records.get(h)), chain);
      }
      assert.equal(fingerprint(await snapshot()), fingerprint(baseline.tables), 'duplicate changed financial rows');
      console.log(JSON.stringify({
        round, height, rowSetEqual: true, duplicateUnchanged: true, millis: roundMillis[round],
      }));
    }
    const result = {
      source: 'captured original regtest Indexer records', height, records: records.size, rounds: 2, authenticatedHistoryRequests: recovered, roundMillis, initialDatabaseBytes: initialSize, finalDatabaseBytes: (await pg.storeHelpers.rawQuery('select pg_database_size(current_database())::text bytes', {})).rows[0].bytes, rowSetEqual: true, duplicateUnchanged: true, replayMillis: Date.now() - begin,
    };
    fs.writeFileSync(config.result, JSON.stringify(result, null, 2), { mode: 0o600 });
    console.log(JSON.stringify(result));
  } finally {
    await recovery.stopRecoveryLoop();
    await new Promise((resolve) => server.close(resolve));
    fs.unlinkSync(tokenFile); fs.rmdirSync(temporary);
    await new Promise((resolve) => redis.redisClient.quit(resolve));
  }
}
main().then(() => knex.destroy()).then(() => console.log('EXIT=0')).catch(async (error) => {
  console.error(error);
  try { await knex.destroy(); } finally { process.exit(1); }
});
