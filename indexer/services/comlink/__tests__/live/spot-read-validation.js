/* eslint-disable no-new */
/* eslint-disable max-len, import/no-dynamic-require, import/order */
/* eslint-disable no-console, global-require */
const assert = require('assert');
const crypto = require('crypto');
const fs = require('fs');
const http = require('http');
const os = require('os');
const path = require('path');

const pg = require('@dydxprotocol-indexer/postgres');
const express = require('express');
const knex = require('@dydxprotocol-indexer/postgres/build/src/helpers/knex').knexPrimary;

const router = require('../../build/src/controllers/api/v4/spot-controller').default;

const socksRoot = path.resolve(__dirname, '../../../socks');
const WebSocket = require(require.resolve('ws', { paths: [socksRoot] }));
assert.equal(process.env.NAXA_D8_T03_READ_VALIDATION, '1');
assert(/^naxa_d8_t02_/.test(process.env.DB_NAME));
const out = process.env.NAXA_D8_T03_EVIDENCE;
const rows = async (sql) => (await pg.storeHelpers.rawQuery(sql, {})).rows;
const result = {};
async function main() {
  const state = (await rows('select * from indexer_sync_state'))[0];
  const chainId = state.chainId;
  const accounts = await rows('select * from spot_accounts order by owner,number');
  const fills = await rows('select * from spot_fills');
  const transfers = await rows('select * from spot_transfers');
  const withdrawal = (await rows('select * from btc_withdrawals'))[0];
  const deposit = (await rows('select * from btc_deposits where "creditPresent"=true'))[0];
  assert(accounts.length && fills.length && withdrawal && deposit);
  const scope = {
    chainId, owner: accounts[0].owner, number: String(accounts[0].number), targetHeight: String(state.projectedHeight),
  };
  const app = express(); app.use('/v4/spot', router);
  const server = http.createServer(app);
  const wss = new WebSocket.Server({ server });
  const { Index } = require(path.join(socksRoot, 'build/src/websocket'));
  const { Subscriptions } = require(path.join(socksRoot, 'build/src/lib/subscription'));
  new Index({
    onConnection: (callback) => wss.on('connection', callback),
    close: () => new Promise((resolve) => wss.close(resolve)),
  }, new Subscriptions());
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const base = `http://127.0.0.1:${server.address().port}`;
  const get = async (resource, query = scope, status = 200) => {
    const response = await fetch(`${base}/v4/spot/${resource}?${new URLSearchParams(query)}`);
    const body = await response.json(); assert.equal(response.status, status, JSON.stringify(body)); return body;
  };
  const record = (id, data) => {
    result[id] = {
      kind: 'retained T02 projection / real HTTP / no new chain transaction', exit: 0, height: String(state.projectedHeight), ...data,
    };
    fs.writeFileSync(path.join(out, `${id}-read-evidence.json.txt`), JSON.stringify(result[id], null, 2));
  };
  try {
    const accountResult = await get('accounts');
    const balanceResult = await get('balances');
    assert(accountResult.data.length); assert.equal(balanceResult.unavailable.bankBalance, true);
    record('C01', { accounts: accountResult, balances: balanceResult, live: 'NOT_RUN: no live node or signed funding transactions supplied' });
    const orderScope = await rows('select owner,number from spot_orders limit 1');
    const orders = await get('orders', { ...scope, ...orderScope[0], number: String(orderScope[0].number) });
    assert(orders.data.length);
    for (const order of orders.data) if (!order.snapshotAvailable) assert.equal(order.quantums, null);
    record('C02', { orders, live: 'NOT_RUN: no new long/short order submission' });
    const market = String(fills[0].makerOrder.clobPairId);
    const fillResult = await get('fills', { chainId, clobPairId: market });
    assert.equal(fillResult.data.length, fills.length);
    assert.equal(typeof fillResult.data[0].baseQuantums, 'string');
    record('C03', {
      fills: fillResult, count: fills.length, feeRule: 'return separately; never sum fill and transfer', live: 'NOT_RUN: no new matching transaction',
    });
    const skips = await get('operation-skips');
    record('C04', { skips, orders, live: 'NOT_RUN: no new cancellation; eight reasons displayed using synthetic query rows; not new chain skip execution' });
    const transferResult = await get('transfers');
    record('C05', { transfers: transferResult, totalRetainedTransfers: transfers.length, live: 'NOT_RUN: node bank query and new exit transaction unavailable' });
    const address = await get('btc/addresses', { chainId, owner: deposit.recipient });
    const dep = await get('btc/deposits', {
      chainId, genesisHash: deposit.genesisHash, txid: deposit.txid, vout: String(deposit.vout),
    });
    const withdrawals = await get('btc/withdrawals', { chainId, requestId: withdrawal.requestId });
    const events = await get('btc/withdrawals', { chainId, requestId: withdrawal.requestId, view: 'events' });
    const burn = events.data.reduce((sum, e) => sum + BigInt(e.burnDeltaSat), 0n);
    assert.equal(burn, 3000n);
    assert.equal(dep.data[0].creditPresent, true);
    record('C06', {
      addresses: address, deposit: dep, withdrawal: withdrawals, events, burn: String(burn), live: 'NOT_RUN: new K-1/K/K+1/duplicate proof not executed; existing T02 projection only',
    });
    const subscribe = (channel = 'naxa_spot_account', query = scope) => new Promise((resolve, reject) => {
      const socket = new WebSocket(base.replace('http:', 'ws:'));
      const timer = setTimeout(() => { socket.terminate(); reject(Error('ws timeout')); }, 5000);
      socket.on('open', () => socket.send(JSON.stringify({ type: 'subscribe', channel, id: JSON.stringify(query) })));
      socket.on('message', (data) => {
        const message = JSON.parse(String(data));
        if (message.type === 'error') { clearTimeout(timer); socket.terminate(); reject(Error(JSON.stringify(message))); }
        if (message.type === 'subscribed') { clearTimeout(timer); socket.close(); resolve(message); }
      });
    });
    const first = await subscribe(); const second = await subscribe();
    const btcChannel = await subscribe('naxa_btc_account', { chainId, owner: deposit.recipient });
    const syncChannel = await subscribe('naxa_projection_sync', { chainId });
    assert.equal(btcChannel.channel, 'naxa_btc_account');
    assert.equal(syncChannel.channel, 'naxa_projection_sync');
    assert(first.contents.resnapshotRequired && second.contents.resnapshotRequired);
    const reread = await get('balances'); assert.deepStrictEqual(reread.data, balanceResult.data);
    record('C07', {
      first, reconnected: second, btcChannel, syncChannel, reread, boundary: 'real HTTP+WS reconnect against stable retained projection, not a new chain race',
    });
    await get('accounts', { chainId }, 400);
    await get('accounts', { ...scope, limit: '101' }, 400);
    await get('accounts', { ...scope, number: '9007199254740993' }, 400);
    await get('accounts', { ...scope, cursor: 'bad' }, 400);
    await get('accounts', { ...scope, chainId: 'different-chain' }, 503);
    const lag = await get('sync', { chainId, targetHeight: (BigInt(state.projectedHeight) + 1n).toString() });
    assert.equal(lag.syncing, true);
    const catalog = await get('catalog', { chainId, clobPairId: market });
    assert.equal(catalog.data.genesis.available, false);
    const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'naxa-t03-genesis-'));
    try {
      const genesis = Buffer.from(JSON.stringify({ chain_id: chainId, initial_height: '1', app_state: { clob: { clob_pairs: [{ id: market, spot_clob_metadata: { base_asset_id: '2', quote_asset_id: '0' } }] }, assets: { assets: [{ id: '2', denom: 'naxabtc', denom_exponent: '-8' }, { id: '0', denom: 'usdc', denom_exponent: '-6' }] } } }));
      process.env.NAXA_SPOT_GENESIS_FILE = path.join(temp, 'genesis.json'); fs.writeFileSync(process.env.NAXA_SPOT_GENESIS_FILE, genesis);
      process.env.NAXA_SPOT_GENESIS_SHA256 = crypto.createHash('sha256').update(genesis).digest('hex');
      assert.equal((await get('catalog', { chainId, clobPairId: market })).data.genesis.available, true);
      process.env.NAXA_SPOT_GENESIS_SHA256 = 'wrong';
      assert.equal((await get('catalog', { chainId, clobPairId: market })).data.genesis.available, false);
    } finally { fs.rmSync(temp, { recursive: true }); delete process.env.NAXA_SPOT_GENESIS_FILE; delete process.env.NAXA_SPOT_GENESIS_SHA256; }
    record('C08', {
      invalidQueriesRejected: true, lag, catalog, catalogFixture: 'synthetic genesis, verified hash; not real chain provenance acceptance',
    });
    const oldIndex = fs.readFileSync(path.resolve(__dirname, '../../src/controllers/api/index-v4.ts'), 'utf8');
    for (const route of ['orders', 'fills', 'transfers']) assert(oldIndex.includes(`router.use('/${route}'`));
    record('C09', { legacyRoutesPreserved: true, perpetualFills: (await rows('select count(*)::text n from fills'))[0].n, boundary: 'static route preservation and actual DB isolation; full legacy suites separate' });
    fs.writeFileSync(path.join(out, 'read-validation-summary.json.txt'), JSON.stringify(result, null, 2));
    console.log(JSON.stringify({ exit: 0, cases: Object.keys(result), height: state.projectedHeight }));
  } finally {
    for (const client of wss.clients) client.terminate();
    await new Promise((resolve) => wss.close(resolve)); await new Promise((resolve) => server.close(resolve));
  }
}
main().then(() => knex.destroy()).catch(async (error) => { console.error(error); await knex.destroy(); process.exitCode = 1; });
