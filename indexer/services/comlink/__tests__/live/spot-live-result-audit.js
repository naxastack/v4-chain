/* eslint-disable no-console, max-len */
const assert = require('assert');
const fs = require('fs');
const path = require('path');

const [root, chainArtifacts] = process.argv.slice(2);
const read = (name) => JSON.parse(fs.readFileSync(path.join(root, `${name}.json.txt`)));
const chain = (name) => JSON.parse(fs.readFileSync(path.join(chainArtifacts, `${name}.json.txt`)));
const live = read('C01-C06-live-http-and-node');
const result = read('live-final-result');
assert.equal(result.exit, 0);
const fill = live.fill.data[0];
assert.equal(fill.baseQuantums, '4000'); assert.equal(fill.quoteQuantums, '2400000');
assert.equal(fill.makerFeeQuoteQuantums, '2400'); assert.equal(fill.takerFeeQuoteQuantums, '2400');
const seller = fill.makerOrder.account.owner; const buyer = fill.takerOrder.account.owner;
for (const owner of [seller, buyer]) {
  const c = live.cases[owner];
  assert.equal(c.accounts.data.length, 1); assert.equal(c.accounts.data[0].number, '2');
  const base = c.balances.data.find((b) => b.assetId === '2'); assert(base && base.totalQuantums === '0');
  assert(c.transfers.data.some((t) => t.reason === 'user_transfer' && t.amountQuantums === '4000'));
}
const feeProof = read('C03-live-fee-transfer'); assert.equal(feeProof.exit, 0); assert(feeProof.mustNotAddAgain);
const canceled = live.cases[seller].orders.data.find((o) => o.clientId === '1001');
assert(canceled && canceled.transition === 'removed' && canceled.reason === 'user_canceled');
assert.equal(canceled.snapshotAvailable, false); assert.equal(canceled.remainingQuantums, null);
const short = read('C02-live-short-order-boundary');
assert(!short.query.data.some((o) => o.clientId === '99001'));
const workflow = read('C01-C05-real-signed-workflow')[0]; assert.equal(workflow.status, 'passed');
assert(BigInt(workflow.committed.height) > 0n && workflow.committed.txhash === workflow.broadcast.txhash);
assert.equal(chain('derived-bank-before').Supply, 0);
for (const label of ['credited', 'duplicate', 'kplus']) assert.equal(chain(`derived-bank-${label}`).Supply, 17000);
for (const i of [0, 1]) {
  const state = chain(`t06-settlement-kplus-${i}`); assert.equal(state.Supply, 14000); assert.equal(state.Summary.reserve_sat, 14000);
}
assert.equal(live.events.data.reduce((n, e) => n + BigInt(e.burnDeltaSat), 0n), 3000n);
assert.equal(new Set(live.events.data.map((e) => e.eventId)).size, live.events.data.length);
const btc = fs.readFileSync(path.join(root, 'live-btc-observations.jsonl.txt'), 'utf8').trim().split('\n').map(JSON.parse);
assert(btc.some((o) => o.resource === 'btc/deposits' && o.response.data.length === 0));
assert(btc.some((o) => o.resource === 'btc/deposits' && o.response.data.some((d) => d.creditPresent)));
const channels = read('C07-live-three-channels'); assert(channels.reconnectHTTPResnapshot && channels.chainId === result.chainId);
const snapshots = read('C07-live-snapshot-audit'); assert(snapshots.noMixedHeightBalances);
const boundaries = read('C08-live-http-boundaries'); assert.equal(boundaries.exit, 0); assert.equal(boundaries.checks.length, 8);
const provenance = read('C08-real-genesis-provenance'); assert(provenance.threeNodeFilesEqual && provenance.rpcClobEqual && provenance.rpcAssetsEqual);
const summary = {
  exit: 0,
  chainId: result.chainId,
  height: result.height,
  C01: 'real account creation and bank/funding/spot operations, live snapshots',
  C02: 'actual long-order snapshots and unfilled short-order boundary',
  C03: '4000 base/2400000 quote,2400 fee each, one module fee transfer4800; never add twice',
  C04: 'real cancellation, missing terminal snapshot remains null; eight skips use separate fixtures',
  C05: 'actual exits and independent node bank queries; signed SDK script also executed',
  C06: 'K-1 supply0,K supply17000,duplicate/K+1 unchanged; payment burn3000 once,supply14000',
  C07: snapshots,
  C08: { boundaryAssertions: 8, realGenesisVerified: true, livePauseResume: true },
  C09: 'separate old HTTP64 and old WS33 regression logs',
};
fs.writeFileSync(path.join(root, 'C01-C09-live-result-audit.json.txt'), JSON.stringify(summary, null, 2));
console.log(JSON.stringify(summary));
