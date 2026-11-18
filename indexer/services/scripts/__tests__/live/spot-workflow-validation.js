/* eslint-disable max-len, import/no-dynamic-require, import/order */
/* eslint-disable no-console, global-require */
const assert = require('assert');
const fs = require('fs');
const http = require('http');
const os = require('os');
const path = require('path');

const { runWorkflow } = require('../../build/src/spot-client-workflow');

const out = process.env.NAXA_D8_T03_EVIDENCE;
async function main() {
  const temporary = fs.mkdtempSync(path.join(os.tmpdir(), 'naxa-t03-workflow-'));
  const binary = path.join(temporary, 'node-fixture');
  // An explicit CLI fixture, not a Bitcoin or NAXA node.
  fs.writeFileSync(binary, '#!/usr/bin/env python3\nimport json,sys\nprint(json.dumps({"txhash":"ABCD","code":0,"height":"3633"} if sys.argv[1:3]==["tx","broadcast"] else {"height":"3633","code":0,"balances":[{"denom":"naxabtc","amount":"1000"}]}))\n', { mode: 0o700 });
  const socksRoot = path.resolve(__dirname, '../../../socks');
  const WebSocket = require(require.resolve('ws', { paths: [socksRoot] }));
  let conflicting = false;
  const app = http.createServer((req, res) => {
    res.setHeader('content-type', 'application/json');
    if (req.url.startsWith('/v4/spot/sync')) res.end(JSON.stringify({ syncing: false, sync: { projectedHeight: '3633' } }));
    else res.end(JSON.stringify({ data: [{ totalQuantums: conflicting ? '999' : '1000' }], sync: { projectedHeight: '3633' } }));
  });
  const wss = new WebSocket.Server({ server: app });
  wss.on('connection', (ws) => ws.on('message', () => {
    ws.send(JSON.stringify({ type: 'subscribed', channel: 'naxa_projection_sync', contents: { invalidated: true } }));
  }));
  await new Promise((resolve) => app.listen(0, '127.0.0.1', resolve));
  const url = `http://127.0.0.1:${app.address().port}`;
  const signed = path.join(temporary, 'signed.json'); fs.writeFileSync(signed, '{}');
  const config = {
    nodeBinary: binary,
    node: 'fixture-only',
    chainId: 'fixture-chain',
    http: url,
    ws: url.replace('http:', 'ws:'),
    evidence: path.join(out, 'C01-C05-workflow-fixture.json.txt'),
    steps: [{
      name: 'mocked-cli-submit-and-bank',
      signedFile: signed,
      queries: [{ path: '/v4/spot/balances', query: { owner: 'alice', number: '0' }, expected: [{ totalQuantums: '1000' }] }],
      bankArgs: ['query', 'bank', 'balances', 'alice'],
      bankExpected: { balances: [{ denom: 'naxabtc', amount: '1000' }] },
    }],
  };
  try {
    await runWorkflow(config);
    assert.equal(JSON.parse(fs.readFileSync(config.evidence))[0].status, 'passed');
    conflicting = true; config.evidence = path.join(out, 'C08-workflow-rejection-fixture.json.txt');
    await assert.rejects(runWorkflow(config), /HTTP_ASSERTION_FAILED/);
    console.log(JSON.stringify({
      exit: 0,
      fixtureOnly: true,
      signedBroadcastCommitWaitHTTPWSAndBankAssertions: true,
      rejectedWrongAmount: true,
      realChainWorkflow: 'NOT_RUN',
    }));
  } finally {
    for (const ws of wss.clients) ws.terminate();
    await new Promise((resolve) => wss.close(resolve)); await new Promise((resolve) => app.close(resolve));
    fs.rmSync(temporary, { recursive: true });
  }
}
main().catch((error) => { console.error(error); process.exitCode = 1; });
