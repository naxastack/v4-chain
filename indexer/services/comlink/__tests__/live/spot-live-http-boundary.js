/* eslint-disable no-console, max-len */
const assert = require('assert');
const fs = require('fs');
const path = require('path');

const [root, base] = process.argv.slice(2);
const genesis = JSON.parse(fs.readFileSync(path.join(root, 'actual-genesis.json.txt')));
async function main() {
  const chainId = genesis.chain_id;
  const owner = genesis.app_state.auth.accounts[0].address;
  const checks = [];
  const query = async (resource, fields, expectedStatus) => {
    const response = await fetch(`${base}/v4/spot/${resource}?${new URLSearchParams({ chainId, ...fields })}`, { signal: AbortSignal.timeout(5000) });
    const body = await response.json(); assert.equal(response.status, expectedStatus, JSON.stringify(body));
    checks.push({
      resource, fields, status: response.status, body,
    }); return body;
  };
  await query('balances', {}, 400);
  await query('balances', { owner, number: '2', limit: '101' }, 400);
  await query('balances', { owner, number: '2', numberBad: '1' }, 400);
  await query('balances', { owner, number: '2', chainId: 'wrong-chain' }, 503);
  await query('balances', { owner, number: '2', cursor: 'not-a-cursor' }, 400);
  const lag = await query('sync', { targetHeight: '9007199254740993123456789' }, 200);
  assert(lag.syncing && lag.unavailable.bankBalance && lag.unavailable.bitcoinConfirmations);
  const deadline = Date.now() + 90 * 60 * 1000;
  let first;
  while (Date.now() < deadline) {
    const response = await fetch(`${base}/v4/spot/transfers?${new URLSearchParams({
      chainId, owner, number: '2', limit: '1',
    })}`);
    const body = await response.json();
    if (response.status === 200 && body.nextCursor) { first = body; break; }
    await new Promise((resolve) => setTimeout(resolve, 2000));
  }
  assert(first, 'need actual paginated live transfers');
  await new Promise((resolve) => setTimeout(resolve, 3500));
  await query('transfers', {
    owner, number: '2', limit: '1', cursor: first.nextCursor,
  }, 409);
  await query('transfers', {
    owner, number: '1', limit: '1', cursor: first.nextCursor,
  }, 400);
  fs.writeFileSync(path.join(root, 'C08-live-http-boundaries.json.txt'), JSON.stringify({ exit: 0, first, checks }, null, 2));
  console.log(JSON.stringify({ exit: 0, assertions: checks.length, source: 'actual running HTTP API' }));
}
main().catch((error) => { console.error(error); process.exitCode = 1; });
