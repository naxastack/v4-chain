/* eslint-disable no-console, max-len */
// Read only the live HTTP API. No database access, signing, or Kafka consumption.
const fs = require('fs');
const path = require('path');

const [root, base] = process.argv.slice(2);
const genesis = JSON.parse(fs.readFileSync(path.join(root, 'actual-genesis.json.txt')));
const owners = new Set(genesis.app_state.auth.accounts.map((a) => a.address).filter(Boolean));
const seen = new Set();
async function main() {
  const deadline = Date.now() + 95 * 60 * 1000;
  let reads = 0;
  while (Date.now() < deadline) {
    try {
      const observations = path.join(root, 'live-observations.jsonl.txt');
      if (fs.existsSync(observations)) for (const line of fs.readFileSync(observations, 'utf8').trim().split('\n').filter(Boolean)) owners.add(JSON.parse(line).query.owner);
      for (const owner of owners) {
        for (const resource of ['btc/addresses', 'btc/deposits', 'btc/withdrawals']) {
          const query = { chainId: genesis.chain_id, owner };
          if (resource !== 'btc/addresses') query.view = 'events';
          const response = await fetch(`${base}/v4/spot/${resource}?${new URLSearchParams(query)}`, { signal: AbortSignal.timeout(5000) });
          if (response.status !== 200) throw Error(`HTTP ${response.status}`);
          const body = await response.json(); reads += 1;
          const identity = JSON.stringify({ owner, resource, data: body.data });
          if (!seen.has(identity)) {
            seen.add(identity);
            fs.appendFileSync(path.join(root, 'live-btc-observations.jsonl.txt'), `${JSON.stringify({ resource, query, response: body })}\n`);
          }
        }
      }
    } catch (error) {
      if (fs.existsSync(path.join(root, 'live-final-result.json.txt'))) break;
      throw error;
    }
    if (fs.existsSync(path.join(root, 'live-final-result.json.txt'))) break;
    await new Promise((resolve) => setTimeout(resolve, 1000));
  }
  console.log(JSON.stringify({
    exit: 0, reads, distinctStates: seen.size, source: 'live HTTP only',
  }));
}
main().catch((error) => { console.error(error); process.exitCode = 1; });
