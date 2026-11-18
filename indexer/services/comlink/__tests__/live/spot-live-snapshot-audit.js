/* eslint-disable no-console, max-len */
const assert = require('assert');
const fs = require('fs');
const path = require('path');

const proto = require('@dydxprotocol-indexer/v4-protos');

const root = process.argv[2];
const capture = process.argv[3];
const records = fs.readFileSync(capture, 'utf8').trim().split('\n').map(JSON.parse)
  .sort((a, b) => a.height - b.height);
const observations = fs.readFileSync(path.join(root, 'live-observations.jsonl.txt'), 'utf8').trim()
  .split('\n').map(JSON.parse)
  .filter((o) => o.resource === 'balances')
  .sort((a, b) => (BigInt(a.response.sync.projectedHeight) < BigInt(b.response.sync.projectedHeight) ? -1 : 1));
const state = new Map(); const watermarks = new Set(); let at = 0; let checkedRows = 0;
for (const o of observations) {
  const height = BigInt(o.response.sync.projectedHeight);
  while (at < records.length && BigInt(records[at].height) <= height) {
    const b = proto.IndexerTendermintBlock.decode(Buffer.from(records[at].payload, 'base64'));
    for (const event of b.events) {
      if (event.subtype === 'spot_balance') {
        const e = proto.decodePublicEvent(event.subtype, event.version, event.dataBytes);
        state.set(`${e.account.owner}/${e.account.number}/${e.assetId}`, e);
      }
    }
    at += 1;
  }
  const expected = [...state.values()].filter((e) => e.account.owner === o.query.owner && String(e.account.number) === o.query.number);
  assert.equal(o.response.data.length, expected.length, `row set at watermark ${height}`);
  for (const row of o.response.data) {
    const e = state.get(`${row.owner}/${row.number}/${row.assetId}`); assert(e);
    assert.equal(row.totalQuantums, e.totalQuantums);
    assert.equal(row.statefulReservedQuantums, e.statefulReservedQuantums);
    assert.equal(row.orderEpoch, e.orderEpoch.toString());
    checkedRows += 1;
  }
  watermarks.add(height.toString());
}
assert(observations.length > 5 && watermarks.size > 2 && checkedRows > 5);
const result = {
  exit: 0,
  source: 'new live HTTP snapshots versus original committed event history at each response watermark',
  observations: observations.length,
  distinctWatermarks: watermarks.size,
  rowsChecked: checkedRows,
  noMixedHeightBalances: true,
};
fs.writeFileSync(path.join(root, 'C07-live-snapshot-audit.json.txt'), JSON.stringify(result, null, 2));
console.log(JSON.stringify(result));
