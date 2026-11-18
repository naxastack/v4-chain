/* eslint-disable no-console, max-len */
const assert = require('assert');
const fs = require('fs');
const path = require('path');

const proto = require('@dydxprotocol-indexer/v4-protos');

const [root, base, records] = process.argv.slice(2);
const chainId = JSON.parse(fs.readFileSync(path.join(root, 'actual-genesis.json.txt'))).chain_id;
async function main() {
  const deadline = Date.now() + 90 * 60 * 1000;
  while (Date.now() < deadline) {
    // Public fixture capture only discovers the exact scope; assertions use HTTP.
    const lines = fs.readFileSync(records, 'utf8').split('\n').filter(Boolean);
    let fee;
    for (const line of lines) {
      const record = JSON.parse(line); assert.equal(record.chain, chainId);
      const block = proto.IndexerTendermintBlock.decode(Buffer.from(record.payload, 'base64'));
      for (const event of block.events) {
        if (event.subtype === 'spot_transfer') {
          const value = proto.decodePublicEvent(event.subtype, event.version, event.dataBytes);
          if (value.reason === 'fee') fee = { ...value, height: record.height };
        }
      }
      if (fee) break;
    }
    if (fee) {
      const query = {
        chainId, owner: fee.sender.owner, number: String(fee.sender.number), targetHeight: String(fee.height),
      };
      const response = await fetch(`${base}/v4/spot/transfers?${new URLSearchParams(query)}`);
      const transfers = await response.json(); assert.equal(response.status, 200);
      if (!transfers.syncing) {
        const fills = await (await fetch(`${base}/v4/spot/fills?${new URLSearchParams({ chainId, clobPairId: '100', targetHeight: String(fee.height) })}`)).json();
        assert.equal(fills.data.length, 1);
        const row = transfers.data.filter((t) => t.reason === 'fee'); assert.equal(row.length, 1);
        assert.equal(row[0].sender.endpointKind, 'module'); assert.equal(row[0].amountQuantums, '4800');
        assert.equal(fills.data[0].makerFeeQuoteQuantums, '2400'); assert.equal(fills.data[0].takerFeeQuoteQuantums, '2400');
        const result = {
          exit: 0, query, transfers, fills, totalTradingFee: '4800', feeTransferIsSamePayment: true, mustNotAddAgain: true,
        };
        fs.writeFileSync(path.join(root, 'C03-live-fee-transfer.json.txt'), JSON.stringify(result, null, 2));
        console.log(JSON.stringify({ exit: 0, height: fee.height, fee: '4800' })); return;
      }
    }
    await new Promise((resolve) => setTimeout(resolve, 5000));
  }
  throw Error('live fee event not observed');
}
main().catch((error) => { console.error(error); process.exitCode = 1; });
