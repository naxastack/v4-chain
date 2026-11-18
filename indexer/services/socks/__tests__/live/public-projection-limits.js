/* eslint-disable @typescript-eslint/require-await, no-plusplus */
/* eslint-disable max-len, import/no-dynamic-require, import/order */
/* eslint-disable no-console, global-require */
const assert = require('assert');
const fs = require('fs');
const path = require('path');

const pg = require('@dydxprotocol-indexer/postgres');

const { PublicProjectionSubscriptions } = require('../../build/src/lib/public-projection-subscription');

const out = process.env.NAXA_D8_T03_EVIDENCE;
assert(out);
const tick = () => new Promise((resolve) => setImmediate(resolve));
async function main() {
  const originalRead = pg.PublicReadStore.readSnapshot;
  const originalSet = global.setInterval;
  const originalClear = global.clearInterval;
  const timers = [];
  global.setInterval = (fn) => { timers.push(fn); return timers.length; };
  global.clearInterval = () => {};
  let version = 0;
  pg.PublicReadStore.readSnapshot = async () => ({ sync: { projectedHeight: String(++version) }, syncing: false });
  const socket = () => ({
    readyState: 1,
    bufferedAmount: 0,
    events: [],
    once() {},
    close() { this.readyState = 3; },
    send(raw, callback) { this.events.push(JSON.parse(raw)); if (this.ack && callback) callback(); },
  });
  const service = new PublicProjectionSubscriptions();
  try {
    const ws = socket(); ws.ack = true;
    for (let i = 0; i < 5; i++) {
      service.handle(ws, {
        type: 'subscribe',
        channel: 'naxa_spot_account',
        id: JSON.stringify({ chainId: 'test', owner: 'alice', number: String(i) }),
      });
    }
    await tick(); assert.equal(service.count(ws), 4);
    assert(ws.events.some((x) => x.error === 'SUBSCRIPTION_LIMIT')); service.remove(ws);
    const backpressure = socket();
    service.handle(backpressure, { type: 'subscribe', channel: 'naxa_projection_sync', id: '{"chainId":"test"}' });
    await tick();
    const poll = timers[timers.length - 1];
    for (let i = 0; i < 130; i++) { poll(); await tick(); }
    assert(backpressure.events.some((x) => x.error === 'RESNAPSHOT_REQUIRED'));
    assert.equal(service.count(backpressure), 0);
    const shared = socket();
    for (let i = 0; i < 4; i++) {
      service.handle(shared, {
        type: 'subscribe',
        channel: 'naxa_spot_account',
        id: JSON.stringify({ chainId: 'test', owner: 'alice', number: String(i) }),
      });
    }
    await tick();
    const sharedPolls = timers.slice(-4);
    for (let i = 0; i < 34; i++) {
      for (const callback of sharedPolls) { callback(); await tick(); }
    }
    assert.equal(service.count(shared), 0);
    assert(shared.events.some((x) => x.error === 'RESNAPSHOT_REQUIRED'));
    assert(shared.events.filter((x) => !x.error).length <= 128);
    const oversized = socket();
    pg.PublicReadStore.readSnapshot = async () => ({ sync: 'x'.repeat(1024 * 1024) });
    service.handle(oversized, { type: 'subscribe', channel: 'naxa_projection_sync', id: '{"chainId":"test"}' });
    await tick(); assert(oversized.events.some((x) => x.error === 'SNAPSHOT_LIMIT'));
    const cancelled = socket(); let resolve;
    pg.PublicReadStore.readSnapshot = () => new Promise((r) => { resolve = r; });
    service.handle(cancelled, { type: 'subscribe', channel: 'naxa_projection_sync', id: '{"chainId":"test"}' });
    service.remove(cancelled); resolve({ sync: { projectedHeight: '1' } }); await tick();
    assert.equal(cancelled.events.length, 0);
    const failures = [];
    for (const q of [{
      chainId: 'x', owner: 'a', number: '0', requestId: 'bad',
    },
    {
      chainId: 'x', owner: 'a', number: '0', limit: '101',
    },
    {
      chainId: 'x', owner: 'a', number: '0', numberTypo: '1',
    }]) {
      assert.throws(() => pg.PublicReadStore.validateScope('accounts', q)); failures.push(q);
    }
    const result = {
      exit: 0,
      subscriptionLimit: 4,
      pendingLimit: 128,
      initialBytes: 1048576,
      lateCancelledResultSuppressed: true,
      connectionWideBudget: true,
      invalidQueryCases: failures.length,
    };
    fs.writeFileSync(path.join(out, 'C07-C08-limits-unit.json.txt'), JSON.stringify(result, null, 2));
    console.log(JSON.stringify(result));
  } finally {
    pg.PublicReadStore.readSnapshot = originalRead; global.setInterval = originalSet; global.clearInterval = originalClear;
  }
}
main().then(() => require('@dydxprotocol-indexer/postgres/build/src/helpers/knex').knexPrimary.destroy())
  .catch((error) => { console.error(error); process.exitCode = 1; });
