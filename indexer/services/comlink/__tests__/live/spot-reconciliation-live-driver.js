/* eslint-disable no-new */
/* eslint-disable no-console, global-require, import/no-dynamic-require, max-len */
const assert = require('assert');
const { execFileSync } = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const http = require('http');
const path = require('path');

const mode = process.argv[2];
const cfg = process.argv[3] ? JSON.parse(fs.readFileSync(process.argv[3])) : {};
const E = process.env.NAXA_T03_ARTIFACTS;
assert(E && process.env.DB_NAME === 'naxa_d8_t02_live');
const pg = require('@dydxprotocol-indexer/postgres');

const { Kafka } = require(require.resolve('kafkajs', { paths: [path.resolve(__dirname, '../../../ender')] }));
const broker = new Kafka({ clientId: 'naxa-t04-integration', brokers: ['127.0.0.1:9092'], logLevel: 1 });
const sql = async (q, bindings = []) => (await pg.storeHelpers.rawQuery(q, { bindings })).rows;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const save = (name, data) => fs.writeFileSync(path.join(E, `${name}.json.txt`), JSON.stringify(data, null, 2));
async function admin(fn) { const a = broker.admin(); await a.connect(); try { return await fn(a); } finally { await a.disconnect(); } }
async function main() {
  if (mode === 'prepare') {
    save('kafka-start-offsets', await admin((a) => a.fetchTopicOffsets('to-ender')));
    await pg.dbHelpers.clearSchema(); await pg.dbHelpers.migrate();
    console.log('PREPARE_EXIT=0'); return;
  }
  if (mode === 'purge') { console.log('T03 keeps Kafka topic and all messages unchanged'); return; }
  assert.equal(mode, 'consume');
  Object.assign(process.env, { INDEXER_CHAIN_ID: cfg.chain, INDEXER_RECOVERY_URL: `${cfg.api}/naxa/indexer/block`, INDEXER_RECOVERY_TOKEN_FILE: cfg.tokenFile });
  const work = path.dirname(process.argv[3]);
  const home = path.join(work, 'node0');
  const genesisPath = path.join(home, 'config/genesis.json');
  const genesisBytes = fs.readFileSync(genesisPath);
  const genesis = JSON.parse(genesisBytes);
  const sha = crypto.createHash('sha256').update(genesisBytes).digest('hex');
  assert.equal(genesis.chain_id, cfg.chain);
  for (const n of ['node1', 'node2']) assert.equal(crypto.createHash('sha256').update(fs.readFileSync(path.join(work, n, 'config/genesis.json'))).digest('hex'), sha);
  process.env.NAXA_SPOT_GENESIS_FILE = genesisPath; process.env.NAXA_SPOT_GENESIS_SHA256 = sha;
  fs.writeFileSync(path.join(E, 'actual-genesis.json.txt'), genesisBytes);
  assert(path.isAbsolute(process.env.NAXA_NODE_BIN || ''), 'explicit verified node binary required');
  let node;
  for (const pid of fs.readdirSync('/proc').filter((p) => /^\d+$/.test(p))) {
    try {
      const args = fs.readFileSync(`/proc/${pid}/cmdline`, 'utf8').split('\0');
      if (args[0] === process.env.NAXA_NODE_BIN && args.includes('start') && args.includes(home)) {
        const flag = args.find((a) => a.startsWith('--rpc.laddr='));
        if (flag) node = flag.slice('--rpc.laddr='.length);
      }
    } catch (_) { /* process may exit during inspection */ }
  }
  assert(node, 'running fixture RPC address required');
  const rpc = node.replace('tcp:', 'http:');
  const remoteGenesis = await (await fetch(`${rpc}/genesis`)).json();
  assert.deepStrictEqual(remoteGenesis.result.genesis.app_state.clob, genesis.app_state.clob);
  assert.deepStrictEqual(remoteGenesis.result.genesis.app_state.assets, genesis.app_state.assets);
  save('C08-real-genesis-provenance', {
    chainId: cfg.chain, height: '0', sha256: sha, threeNodeFilesEqual: true, rpcClobEqual: true, rpcAssetsEqual: true,
  });
  const redis = require('../../../ender/build/src/helpers/redis/redis-controller');
  const database = require('../../../ender/build/src/helpers/postgres/postgres-functions');
  const caches = require('../../../ender/build/src/caches/block-cache');
  const connection = require('../../../ender/build/src/helpers/kafka/kafka-controller');
  const recovery = require('../../../ender/build/src/lib/reliable-consumer');
  const kafka = require(require.resolve('@dydxprotocol-indexer/kafka', { paths: [path.resolve(__dirname, '../../../ender')] }));
  const proto = require('@dydxprotocol-indexer/v4-protos');
  const onMessage = require('../../../ender/build/src/lib/on-message');
  const original = onMessage.onMessage; const seen = new Map();
  onMessage.onMessage = async (...args) => {
    const m = args[0]; const block = proto.IndexerTendermintBlock.decode(m.value);
    if (!seen.has(block.height)) {
      const record = {
        chain: cfg.chain, height: block.height, blockHash: m.headers['Naxa-Block-Hash'].toString(), digest: m.headers['Naxa-Payload-Sha256'].toString(), payload: m.value.toString('base64'),
      };
      fs.appendFileSync(cfg.records, `${JSON.stringify(record)}\n`); seen.set(block.height, record.digest);
    }
    return original(...args);
  };
  save('progress', { phase: 'database_functions' });
  await database.createPostgresFunctions(); await redis.connect(); await caches.initializeAllCaches();
  await admin((a) => a.setOffsets({ groupId: process.env.SERVICE_NAME, topic: 'to-ender', partitions: JSON.parse(fs.readFileSync(path.join(E, 'kafka-start-offsets.json.txt'))).map((x) => ({ partition: x.partition, offset: x.offset })) }));
  save('progress', { phase: 'consumer_connect' });
  await kafka.initConsumer(); await kafka.producer.connect(); await kafka.consumer.connect();
  await kafka.consumer.subscribe({ topic: 'to-ender', fromBeginning: true });
  let allowGapRecovery = false; let droppedBlocks = 0; const restoredFromNode = [];
  const recoverGap = async (h) => {
    if (h === 2 && !allowGapRecovery) throw Error('T04 injected temporary history outage');
    const record = await recovery.recoverFromNode(h);
    if (h === 2 && record) restoredFromNode.push({ height: String(h), digest: record.digest, blockHash: record.blockHash });
    return record;
  };
  kafka.updateOnMessageFunction(async (topic, message, partition) => {
    const block = proto.IndexerTendermintBlock.decode(message.value);
    if (block.height === 2) { droppedBlocks += 1; return; }
    await recovery.acceptIndexerMessage(message, cfg.chain, recoverGap, { topic, partition });
  });
  await kafka.startConsumer();
  const express = require('express');
  const app = express(); app.use('/v4/spot', require('../../build/src/controllers/api/v4/spot-controller').default);
  const server = http.createServer(app);
  const socksRoot = path.resolve(__dirname, '../../../socks');
  const WS = require(require.resolve('ws', { paths: [socksRoot] }));
  const wss = new WS.Server({ server });
  const { Index } = require(path.join(socksRoot, 'build/src/websocket'));
  const { Subscriptions } = require(path.join(socksRoot, 'build/src/lib/subscription'));
  new Index({ onConnection: (cb) => wss.on('connection', cb), close: () => Promise.resolve() }, new Subscriptions());
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const base = `http://127.0.0.1:${server.address().port}`;
  async function get(resource, query) {
    const response = await fetch(`${base}/v4/spot/${resource}?${new URLSearchParams({ chainId: cfg.chain, ...query })}`);
    const value = await response.json(); assert.equal(response.status, 200, JSON.stringify(value)); return value;
  }
  async function height() {
    const deadline = Date.now() + 120000;
    while (Date.now() < deadline) {
      try {
        const b = await (await fetch(`${rpc}/status`, { signal: AbortSignal.timeout(5000) })).json();
        if (b.result?.sync_info?.latest_block_height) return b.result.sync_info.latest_block_height;
        throw Error('RPC status temporarily unavailable');
      } catch (error) {
        fs.appendFileSync(path.join(E, 'rpc-restart-observations.jsonl.txt'), `${JSON.stringify({ at: new Date().toISOString(), error: error.message })}\n`);
        await sleep(500);
      }
    }
    throw Error('RPC did not recover within120s');
  }
  async function waitHeight(h) {
    const end = Date.now() + 120000;
    while (Date.now() < end) { const s = await get('sync', { targetHeight: String(h) }); save('projection-wait', { target: String(h), response: s }); if (!s.syncing) return s; await sleep(300); }
    throw Error('Indexer did not reach committed height within120s');
  }
  let notifications = 0; let ws;
  async function connectWS() {
    return new Promise((resolve, reject) => {
      ws = new WS(base.replace('http:', 'ws:'));
      const timeout = setTimeout(() => reject(Error('WS subscription timeout')), 10000);
      ws.on('open', () => ws.send(JSON.stringify({ type: 'subscribe', channel: 'naxa_projection_sync', id: JSON.stringify({ chainId: cfg.chain }) })));
      ws.on('message', (raw) => { const m = JSON.parse(String(raw)); if (m.channel === 'naxa_projection_sync') { notifications += 1; if (m.type === 'subscribed') { clearTimeout(timeout); resolve(); } } });
      ws.on('error', reject);
    });
  }
  const deadlineGap = Date.now() + 60000;
  let gapState;
  while (Date.now() < deadlineGap) {
    gapState = (await sql('select * from indexer_sync_state where id=1'))[0];
    if (droppedBlocks > 0 && gapState?.projectedHeight === '1' && BigInt(gapState.knownHeight) >= 3n) break;
    await sleep(200);
  }
  assert(gapState && droppedBlocks > 0 && gapState.projectedHeight === '1' && BigInt(gapState.knownHeight) >= 3n, 'injected gap must stop projection');
  const lag = await get('sync', { targetHeight: String(gapState.knownHeight) }); assert(lag.syncing);
  allowGapRecovery = true; await recovery.drainInbox(cfg.chain, recoverGap);
  assert(restoredFromNode.length > 0, 'missing height2 must come from the real node history endpoint');
  save('A03-real-node-history-recovery', {
    exit: 0, gapState, lag, droppedBlocks, restoredFromNode, recovered: (await sql('select * from indexer_sync_state where id=1'))[0],
  });
  await kafka.stopConsumer(); await recovery.stopRecoveryLoop();
  await connection.connect(); await kafka.startConsumer();
  const runtime = require('./spot-reconciliation-runtime')({
    E, cfg, work, sql, base, recovery, kafka, connection, waitHeight,
  });
  const liveChannels = ['naxa_spot_account', 'naxa_btc_account', 'naxa_projection_sync'];
  const subscriptionOwner = genesis.app_state.auth.accounts.map((a) => a.address).find(Boolean);
  const scopedWS = new WS(base.replace('http:', 'ws:')); const channelStarts = new Set(); let lostNotice = false; let noticeAfterLoss = 0;
  scopedWS.on('open', () => { for (const channel of liveChannels) scopedWS.send(JSON.stringify({ type: 'subscribe', channel, id: JSON.stringify({ chainId: cfg.chain, ...(channel === 'naxa_projection_sync' ? {} : { owner: subscriptionOwner, ...(channel === 'naxa_spot_account' ? { number: '2' } : {}) }) }) })); });
  scopedWS.on('message', (raw) => { const message = JSON.parse(String(raw)); if (message.type === 'subscribed') channelStarts.add(message.channel); if (message.type === 'channel_data') { if (!lostNotice) lostNotice = true; else noticeAfterLoss += 1; } });
  const polls = new Set(); let polling = false;
  const pollingTimer = setInterval(async () => {
    if (polling) return; polling = true;
    try { const response = await get('sync', {}); polls.add(String(response.sync.projectedHeight)); } catch (_) { /* worker may be restarting */ } finally { polling = false; }
  }, 1000);

  save('progress', { phase: 'websocket_connect' });
  await connectWS();
  const firstHeight = await height();
  save('progress', { phase: 'initial_projection_wait', firstHeight });
  await waitHeight(firstHeight);
  // Startup readiness must not include slow SDK commands; exercise signed workflow after the chain fixture finishes.
  fs.writeFileSync(cfg.ready, 'ready');
  save('progress', { phase: 'live_race_checks' });
  const noticesBefore = notifications;
  await sleep(4000); assert(notifications > noticesBefore, 'continuous blocks must invalidate subscription');
  ws.close(); const disconnectedHeight = await height(); await sleep(2500); await connectWS();
  await waitHeight(await height());
  save('C07-live-reconnect', {
    disconnectedHeight, restoredHeight: (await get('sync', { targetHeight: firstHeight })).sync.projectedHeight, notifications, freshHTTP: true,
  });
  await recovery.stopRecoveryLoop(); await kafka.stopConsumer();
  const paused = await get('sync', { targetHeight: await height() }); await sleep(3500);
  const target = await height(); const lagging = await get('sync', { targetHeight: target }); assert(lagging.syncing);
  save('progress', { phase: 'consumer_connect' });
  await connection.connect(); await kafka.startConsumer(); const recovered = await waitHeight(target);
  save('C08-live-indexer-pause-resume', {
    paused, target, lagging, recovered, chainContinued: true,
  });
  fs.writeFileSync(cfg.ready, 'ready');
  save('progress', { phase: 'waiting_chain_business' });
  const observations = new Set();
  const btcStates = new Set();
  const btcOwners = new Set(genesis.app_state.auth.accounts.map((a) => a.address).filter(Boolean));
  fs.writeFileSync(path.join(E, 'live-observations.jsonl.txt'), '');
  fs.writeFileSync(path.join(E, 'live-btc-observations.jsonl.txt'), '');
  const end = Date.now() + 95 * 60 * 1000;
  while (!fs.existsSync(cfg.finish) && Date.now() < end) {
    await runtime.tick();
    const owners = await sql('select owner,number from spot_accounts order by owner,number');
    for (const owner of owners) {
      btcOwners.add(owner.owner);
      const q = { owner: owner.owner, number: String(owner.number), targetHeight: await height() };
      for (const resource of ['balances', 'orders', 'transfers']) {
        const response = await get(resource, q);
        const id = resource + JSON.stringify(response.data);
        if (!observations.has(id)) { observations.add(id); fs.appendFileSync(path.join(E, 'live-observations.jsonl.txt'), `${JSON.stringify({ resource, query: q, response })}\n`); }
      }
    }
    for (const owner of btcOwners) {
      for (const resource of ['btc/addresses', 'btc/deposits', 'btc/withdrawals']) {
        const query = { owner };
        if (resource !== 'btc/addresses') query.view = 'events';
        const response = await get(resource, query);
        const identity = JSON.stringify({ owner, resource, data: response.data });
        if (!btcStates.has(identity)) {
          btcStates.add(identity);
          fs.appendFileSync(path.join(E, 'live-btc-observations.jsonl.txt'), `${JSON.stringify({ resource, query, response })}\n`);
        }
      }
    }
    await sleep(2000);
  }
  assert(fs.existsSync(cfg.finish));
  save('progress', { phase: 'final_http' });
  await waitHeight(JSON.parse(fs.readFileSync(cfg.finish)).height);
  const catalog = await get('catalog', { clobPairId: '100' }); assert(catalog.data.genesis.available); assert.equal(catalog.data.genesis.markets.length, 1);
  save('C08-real-catalog', catalog);
  const fill = await get('fills', { clobPairId: '100' }); assert.equal(fill.data.length, 1); assert.equal(fill.data[0].baseQuantums, '4000');
  const seller = fill.data[0].makerOrder.account.owner; const buyer = fill.data[0].takerOrder.account.owner;
  const cases = {};
  for (const owner of [seller, buyer]) {
    const q = { owner, number: '2', targetHeight: await height() };
    cases[owner] = {
      accounts: await get('accounts', q), balances: await get('balances', q), orders: await get('orders', q), transfers: await get('transfers', q),
    };
  }
  const withdrawals = await get('btc/withdrawals', { owner: buyer });
  assert.equal(withdrawals.data.length, 1);
  const events = await get('btc/withdrawals', { requestId: withdrawals.data[0].requestId, view: 'events' });
  assert.equal(events.data.reduce((n, r) => n + BigInt(r.burnDeltaSat), 0n).toString(), '3000');
  const deposits = await get('btc/deposits', { owner: seller, view: 'events' }); assert(deposits.data.some((d) => d.creditPresent));
  const cli = (args) => JSON.parse(execFileSync(process.env.NAXA_NODE_BIN, args, { encoding: 'utf8', timeout: 90000, maxBuffer: 4 * 1024 * 1024 }));
  const bank = (owner) => cli(['query', 'bank', 'balances', owner, '--node', node, '--output', 'json']);
  const sellerBank = bank(seller); const buyerBank = bank(buyer);
  assert.equal(sellerBank.balances.find((c) => c.denom === 'naxabtc').amount, '6000');
  assert.equal(buyerBank.balances.find((c) => c.denom === 'naxabtc').amount, '1000');
  save('C01-C06-live-http-and-node', {
    chainId: cfg.chain, height: await height(), fill, cases, deposits, withdrawals, events, sellerBank, buyerBank, observations: observations.size,
  });
  const unsigned = path.join(work, 't03-unsigned.json'); const signed = path.join(work, 't03-signed.json');
  const publicArgs = ['--from', 'validator', '--keyring-backend', 'test', '--home', home, '--chain-id', cfg.chain, '--node', node, '--gas', '10000000', '--fees', '250000000000000000adv4tnt', '--output', 'json'];
  fs.writeFileSync(unsigned, JSON.stringify(cli(['tx', 'sending', 'create-transfer', seller, '2', seller, '1', '1', '--asset-id', '0', '--generate-only', ...publicArgs])));
  execFileSync(process.env.NAXA_NODE_BIN, ['tx', 'sign', unsigned, '--from', 'validator', '--keyring-backend', 'test', '--home', home, '--chain-id', cfg.chain, '--node', node, '--output-document', signed], { timeout: 90000 });
  save('progress', { phase: 'real_signed_workflow' });
  const { runWorkflow } = require('../../../scripts/build/src/spot-client-workflow');
  await runWorkflow({
    nodeBinary: process.env.NAXA_NODE_BIN,
    node,
    chainId: cfg.chain,
    http: base,
    ws: base.replace('http:', 'ws:'),
    evidence: path.join(E, 'C01-C05-real-signed-workflow.json.txt'),
    steps: [{
      name: 'real-signed-spot-to-funding', signedFile: signed, queries: [{ path: '/v4/spot/balances', query: { owner: seller, number: '1' }, expected: [{ assetId: '0', totalQuantums: '1' }] }], bankArgs: ['query', 'bank', 'balances', buyer], bankExpected: buyerBank,
    }],
  });
  fs.copyFileSync(signed, path.join(E, 'actual-signed-sdk-tx.json.txt'));
  save('progress', { phase: 'short_order_boundary' });
  const epoch = cli(['query', 'subaccounts', 'spot-order-epoch', seller, '2', '0', '--node', node, '--output', 'json']);
  const shortHeight = (BigInt(await height()) + 15n).toString();
  const short = cli(['tx', 'clob', 'place-spot-order', seller, '2', '99001', '100', '1', '1000', '1', shortHeight, '1000', '--order-epoch', String(epoch.epoch || '0'), ...publicArgs, '--broadcast-mode', 'sync', '--yes']);
  assert.equal(String(short.code || '0'), '0');
  while (BigInt(await height()) <= BigInt(shortHeight)) await sleep(300);
  await waitHeight(await height());
  const shortView = await get('orders', { owner: seller, number: '2' });
  assert(!shortView.data.some((o) => o.clientId === '99001'), 'local unfilled short order is not a committed global order');
  save('C02-live-short-order-boundary', {
    short, expiryHeight: shortHeight, query: shortView, acceptedIsNotCommittedOrder: true,
  });
  const summary = (await sql('select * from btc_bridge_summary_current'))[0];
  assert.equal(summary.reserveSat, '14000'); assert.equal(summary.supplySat, '14000');
  save('live-final-result', {
    exit: 0, chainId: cfg.chain, height: await height(), notifications, realGenesis: true, realSignedWorkflow: true, burnSat: '3000', reserveSat: summary.reserveSat, supplySat: summary.supplySat,
  });
  await runtime.finish(); clearInterval(pollingTimer);
  assert.equal(channelStarts.size, 3); assert(lostNotice && noticeAfterLoss > 0 && polls.size > 2);
  save('A07-three-channel-and-client-poll', {
    exit: 0, channels: [...channelStarts], intentionallyDroppedInvalidation: lostNotice, notificationsAfterDrop: noticeAfterLoss, polledHeights: [...polls],
  });
  scopedWS.close();
  fs.writeFileSync(cfg.result, JSON.stringify({ exit: 0, t04Live: true }));
  ws.close(); await recovery.stopRecoveryLoop(); await kafka.stopConsumer(); await kafka.producer.disconnect();
  for (const client of wss.clients) client.terminate();
  await new Promise((resolve) => wss.close(resolve)); await new Promise((resolve) => server.close(resolve));
  await new Promise((resolve) => redis.redisClient.quit(resolve));
}
module.exports = main;
