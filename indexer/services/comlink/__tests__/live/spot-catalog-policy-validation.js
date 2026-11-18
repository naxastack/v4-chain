/* eslint-disable no-console, max-len */
const assert = require('assert');
const crypto = require('crypto');
const fs = require('fs');
const http = require('http');
const os = require('os');
const path = require('path');

const knex = require('@dydxprotocol-indexer/postgres/build/src/helpers/knex').knexPrimary;
const helper = require('@dydxprotocol-indexer/postgres/build/src/helpers/stores-helpers');
const Transaction = require('@dydxprotocol-indexer/postgres/build/src/helpers/transaction').default;
const { readSnapshot } = require('@dydxprotocol-indexer/postgres/build/src/stores/public-read-store');
const express = require('express');
require('@dydxprotocol-indexer/postgres');

const root = process.argv[2];
async function main() {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'naxa-catalog-policy-'));
  const previous = {
    query: helper.rawQuery, start: Transaction.start, rollback: Transaction.rollback, file: process.env.NAXA_SPOT_GENESIS_FILE, hash: process.env.NAXA_SPOT_GENESIS_SHA256,
  };
  const genesis = Buffer.from(JSON.stringify({ chain_id: 'catalog-fixture', initial_height: '1', app_state: { clob: { clob_pairs: [{ id: '100', spot_clob_metadata: { base_asset_id: '2', quote_asset_id: '0' } }] }, assets: { assets: [] } } }));
  let markets = [];
  try {
    process.env.NAXA_SPOT_GENESIS_FILE = path.join(temp, 'genesis.json'); fs.writeFileSync(process.env.NAXA_SPOT_GENESIS_FILE, genesis);
    process.env.NAXA_SPOT_GENESIS_SHA256 = crypto.createHash('sha256').update(genesis).digest('hex');
    Transaction.start = () => Promise.resolve(1); Transaction.rollback = () => Promise.resolve();
    helper.rawQuery = async (sql, options) => {
      await Promise.resolve();
      if (sql.includes('indexer_sync_state')) return { rows: [{ chainId: 'catalog-fixture', projectedHeight: '1', reason: 'awaiting_source' }] };
      if (sql.includes('spot_asset_policies')) return { rows: [{ assetId: '2', spotTradingEnabled: false }].filter((a) => (options.bindings || []).includes(a.assetId)) };
      if (sql.includes('spot_markets')) return { rows: markets };
      return { rows: [] };
    };
    const query = { chainId: 'catalog-fixture', clobPairId: '100' };
    const first = await readSnapshot('catalog', query);
    assert.deepStrictEqual(first.data.eventPolicies, [{ assetId: '2', spotTradingEnabled: false }], 'genesis-only market must expose a later asset policy');
    process.env.NAXA_SPOT_GENESIS_SHA256 = 'wrong';
    const unverified = await readSnapshot('catalog', query); assert.deepStrictEqual(unverified.data.eventPolicies, []);
    markets = [{ clobPairId: '100', baseAssetId: '2', quoteAssetId: '0' }];
    const current = await readSnapshot('catalog', query); assert.equal(current.data.eventPolicies.length, 1);
    fs.writeFileSync(path.join(root, 'C08-catalog-policy-fixture.json.txt'), JSON.stringify({
      exit: 0, syntheticOnly: true, first, unverified, current,
    }, null, 2));
  } finally {
    helper.rawQuery = previous.query; Transaction.start = previous.start; Transaction.rollback = previous.rollback;
    if (previous.file) process.env.NAXA_SPOT_GENESIS_FILE = previous.file; else delete process.env.NAXA_SPOT_GENESIS_FILE;
    if (previous.hash) process.env.NAXA_SPOT_GENESIS_SHA256 = previous.hash; else delete process.env.NAXA_SPOT_GENESIS_SHA256;
    fs.rmSync(temp, { recursive: true });
  }
  const provenance = JSON.parse(fs.readFileSync(path.join(root, 'C08-real-genesis-provenance.json.txt')));
  process.env.NAXA_SPOT_GENESIS_FILE = path.join(root, 'actual-genesis.json.txt'); process.env.NAXA_SPOT_GENESIS_SHA256 = provenance.sha256;
  const app = express(); app.use('/v4/spot', require('../../build/src/controllers/api/v4/spot-controller').default);
  const server = http.createServer(app); await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  try {
    const url = `http://127.0.0.1:${server.address().port}/v4/spot/catalog?${new URLSearchParams({ chainId: provenance.chainId, clobPairId: '100' })}`;
    const response = await fetch(url); const result = await response.json(); assert.equal(response.status, 503); assert(JSON.stringify(result).includes('PROJECTION_UNAVAILABLE')); /* Original database restored: reject the completed test chain. */

    fs.writeFileSync(path.join(root, 'C08-live-catalog-latest-code.json.txt'), JSON.stringify({ exit: 0, url, result }, null, 2));
    console.log(JSON.stringify({ exit: 0, syntheticPolicyCases: 3, restoredDatabaseRejectsCompletedChain: true }));
  } finally { await new Promise((resolve) => server.close(resolve)); }
}
main().then(() => knex.destroy()).catch(async (error) => { console.error(error); await knex.destroy(); process.exitCode = 1; });
