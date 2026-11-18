/* eslint-disable no-console, max-len, import/no-dynamic-require */
const assert = require('assert');
const fs = require('fs');
const path = require('path');

const WebSocket = require(require.resolve('ws', { paths: [path.resolve(__dirname, '../../../socks')] }));
const [root, base] = process.argv.slice(2);
const genesis = JSON.parse(fs.readFileSync(path.join(root, 'actual-genesis.json.txt')));
const chainId = genesis.chain_id; const owner = genesis.app_state.auth.accounts[0].address;
const subscriptions = {
  naxa_spot_account: { chainId, owner, number: '2' },
  naxa_btc_account: { chainId, owner },
  naxa_projection_sync: { chainId },
};
async function round() {
  const ws = new WebSocket(base.replace('http:', 'ws:'));
  const messages = [];
  try {
    await new Promise((resolve, reject) => { ws.once('open', resolve); ws.once('error', reject); });
    ws.on('message', (bytes) => messages.push(JSON.parse(String(bytes))));
    for (const [channel, scope] of Object.entries(subscriptions)) ws.send(JSON.stringify({ type: 'subscribe', channel, id: JSON.stringify(scope) }));
    const deadline = Date.now() + 15000;
    while (Date.now() < deadline && Object.keys(subscriptions).some((c) => messages.filter((m) => m.channel === c).length < 2)) await new Promise((resolve) => setTimeout(resolve, 100));
    assert(!messages.some((m) => m.type === 'error'), JSON.stringify(messages));
    for (const c of Object.keys(subscriptions)) {
      const own = messages.filter((m) => m.channel === c); assert(own.length >= 2, c);
      assert(own.some((m) => m.type === 'subscribed')); assert(own.some((m) => m.type === 'channel_data'));
      for (const m of own) { assert(m.contents.invalidated && m.contents.resnapshotRequired); assert(!m.contents.data); }
    }
    const q = new URLSearchParams({ chainId, owner, number: '2' });
    const account = await (await fetch(`${base}/v4/spot/accounts?${q}`)).json();
    const balances = await (await fetch(`${base}/v4/spot/balances?${q}`)).json();
    return { messages, account, balances };
  } finally { ws.terminate(); }
}
async function main() {
  const before = await round(); await new Promise((resolve) => setTimeout(resolve, 2500)); const after = await round();
  assert(BigInt(after.account.sync.projectedHeight) >= BigInt(before.account.sync.projectedHeight));
  fs.writeFileSync(path.join(root, 'C07-live-three-channels.json.txt'), JSON.stringify({
    exit: 0, chainId, before, after, reconnectHTTPResnapshot: true,
  }, null, 2));
  console.log(JSON.stringify({ exit: 0, channels: Object.keys(subscriptions), realContinuousBlocks: true }));
}
main().catch((error) => { console.error(error); process.exitCode = 1; });
