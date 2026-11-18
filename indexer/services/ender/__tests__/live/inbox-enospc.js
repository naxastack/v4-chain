/* eslint-disable no-console, global-require */
// Isolated validation only. Never point this fixture at a node or production database.

const assert = require('assert');
const { execFileSync } = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const path = require('path');

async function main() {
  assert.equal(process.env.NAXA_T02_PG_ENOSPC_LIVE, '1', 'explicit fault-test admission required');
  const root = fs.realpathSync(process.env.NAXA_T02_ENOSPC_ROOT);
  const volume = fs.statfsSync(root);
  assert.equal(volume.type, 0x01021994, 'dedicated tmpfs required');
  assert(volume.blocks * volume.bsize <= 128 * 1024 * 1024, 'never fill root or a large shared filesystem');
  const work = fs.mkdtempSync(path.join(root, 'd8-t02-pg-'));
  assert(fs.realpathSync(work).startsWith(root + path.sep));
  const pg = process.env.NAXA_T02_POSTGRES_BIN;
  const data = path.join(work, 'data');
  const log = process.env.NAXA_T02_ENOSPC_LOG_FILE;
  assert(log && !path.resolve(log).startsWith(root + path.sep), 'fault log must be outside the full volume');
  const run = (name, args) => execFileSync(path.join(pg, name), args, { encoding: 'utf8', timeout: 30000 });
  let knex;
  let started = false;
  const filler = path.join(work, 'filler');
  try {
    run('initdb', ['-D', data, '-U', 'dydx_test', '-A', 'trust', '--no-locale', '--encoding=UTF8', '--wal-segsize=1']);
    run('pg_ctl', ['-D', data, '-l', log, '-o', '-h 127.0.0.1 -p 5437 -c unix_socket_directories= -c shared_buffers=8MB -c max_connections=10 -c max_wal_size=4MB -c min_wal_size=2MB -c log_min_error_statement=panic', '-w', 'start']);
    started = true;
    run('createdb', ['-h', '127.0.0.1', '-p', '5437', '-U', 'dydx_test', 'dydx_test']);
    Object.assign(process.env, {
      DB_HOSTNAME: '127.0.0.1', DB_READONLY_HOSTNAME: '127.0.0.1', DB_PORT: '5437', DB_NAME: 'dydx_test', DB_USERNAME: 'dydx_test', DB_PASSWORD: '', IS_USING_DB_READONLY: 'false', PG_POOL_MAX: '2', NODE_ENV: 'test',
    });
    const { IndexerInboxTable: inbox, Transaction } = require('@dydxprotocol-indexer/postgres');
    knex = require('@dydxprotocol-indexer/postgres/build/src/helpers/knex').knexPrimary;
    const migration = require('@dydxprotocol-indexer/postgres/build/src/db/migrations/migration_files/20261113000001_create_indexer_inbox');
    await migration.up(knex);
    const make = (height, payload) => ({
      chainId: 'quota-chain', height: String(height), blockHash: 'ab'.repeat(32), digest: crypto.createHash('sha256').update(payload).digest('hex'), payload, sourceOffset: '0',
    });
    await inbox.receive(make(2, Buffer.from('initial transport fixture')));
    const before = await inbox.state();
    const target = make(3, crypto.randomBytes(2 * 1024 * 1024));
    const free = fs.statfsSync(root);
    const available = free.bavail * free.bsize;
    assert(available > 8 * 1024 * 1024, 'insufficient isolated-volume margin');
    execFileSync('fallocate', ['-l', String(available - 1024 * 1024), filler], { timeout: 10000 });
    let failure;
    try { await inbox.receive(target); } catch (e) { failure = e; } finally {
      fs.rmSync(filler, { force: true });
    }
    assert(failure, 'real storage failure required');
    assert.equal(Object.keys(Transaction.transactions).length, 0, 'failed rollback leaked a tracked transaction');
    assert(fs.readFileSync(log, 'utf8').includes('No space left on device'), 'must prove ENOSPC, not an unrelated failure');
    let after;
    for (let attempt = 0; attempt < 15; attempt += 1) {
      try { after = await inbox.state(); break; } catch (e) {
        await new Promise((resolve) => setTimeout(resolve, 1000));
      }
    }
    assert(after, 'database did not recover');
    assert.equal(after.projectedHeight, before.projectedHeight);
    assert.equal(after.pendingCount, before.pendingCount);
    assert.equal(await inbox.find('quota-chain', '3'), undefined, 'failed transaction leaked a receipt');
    await inbox.receive(target);
    assert.equal((await inbox.state()).pendingCount, 2);
    assert.equal((await inbox.find('quota-chain', '3')).digest, target.digest);
    console.log(JSON.stringify({
      test: 'real PostgreSQL inbox ENOSPC', postgres: '12.22', volumeBytes: volume.blocks * volume.bsize, failedReceive: true, failedReceiveAcknowledged: false, projectedHeight: after.projectedHeight, retryStoredOnce: true, error: failure.code || failure.message,
    }));
    console.log('ENOSPC_ASSERTIONS_PASS');
  } finally {
    fs.rmSync(filler, { force: true });
    if (knex) await knex.destroy();
    let stopped = true;
    if (started || fs.existsSync(path.join(data, 'postmaster.pid'))) {
      try { run('pg_ctl', ['-D', data, '-m', 'immediate', '-w', 'stop']); } catch (e) {
        stopped = false;
        console.error('private PostgreSQL stop failed', e);
        process.exitCode = 1;
      }
    }
    if (stopped) {
      assert(fs.realpathSync(work).startsWith(root + path.sep));
      fs.rmSync(work, { recursive: true, force: true });
    }
  }
}
main().catch((e) => { console.error(e); process.exitCode = 1; });
