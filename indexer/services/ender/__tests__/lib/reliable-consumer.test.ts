import { createHash } from 'crypto';
import { dbHelpers, IndexerInboxTable, storeHelpers } from '@dydxprotocol-indexer/postgres';
import { IndexerTendermintBlock } from '@dydxprotocol-indexer/v4-protos';
import { createPostgresFunctions } from '../../src/helpers/postgres/postgres-functions';
import {
  acceptIndexerMessage, drainInbox, recoveryMessage, RecoveryRecord,
} from '../../src/lib/reliable-consumer';
import { shouldSkipBlock, updateBlockCache } from '../../src/caches/block-cache';

jest.mock('../../src/helpers/redis/redis-controller', () => ({ redisClient: {}, connect: jest.fn() }));
const chain = 'test-chain';
function record(height: number): RecoveryRecord {
  const payload = Buffer.from(IndexerTendermintBlock.encode(IndexerTendermintBlock.fromPartial({ height, time: new Date('2026-11-13T00:00:00Z') })).finish());
  return {
    chain, height, blockHash: createHash('sha256').update(String(height)).digest('hex'), digest: createHash('sha256').update(payload).digest('hex'), payload: payload.toString('base64'),
  };
}
async function clean() {
  await storeHelpers.rawQuery('truncate indexer_block_inbox,indexer_sync_state,blocks cascade', {});
}
describe('T02 ordered durable inbox', () => {
  beforeAll(async () => { await dbHelpers.migrate(); await createPostgresFunctions(); });
  beforeEach(async () => { await clean(); updateBlockCache('-1'); });
  afterAll(async () => { await clean(); await dbHelpers.teardown(); });
  it('B02: legacy height check rejects gaps instead of skipping them', async () => {
    updateBlockCache('0'); await expect(shouldSkipBlock('2', false)).rejects.toThrow(/gap/);
    expect(await shouldSkipBlock('0', false)).toBe(true);
  });
  it('R03: 0,2,3,1 persists future blocks then drains all exactly once', async () => {
    await acceptIndexerMessage(recoveryMessage(record(0)), chain);
    await acceptIndexerMessage(recoveryMessage(record(2)), chain);
    await acceptIndexerMessage(recoveryMessage(record(3)), chain);
    expect((await IndexerInboxTable.state())!.projectedHeight).toBe('0');
    expect((await IndexerInboxTable.state())!.reason).toBe('gap');
    expect((await IndexerInboxTable.find(chain, '2'))!.payload).not.toBeNull();
    await acceptIndexerMessage(recoveryMessage(record(1)), chain);
    expect((await IndexerInboxTable.state())!.projectedHeight).toBe('3');
    expect((await IndexerInboxTable.state())!.pendingBytes).toBe('0');
    await acceptIndexerMessage(recoveryMessage(record(1)), chain);
    expect((await storeHelpers.rawQuery('select * from blocks', {})).rows).toHaveLength(4);
  });
  it('R03: offline history cannot block a durably received queue-tail repair', async () => {
    const offline = (): Promise<undefined> => Promise.reject(new Error('history offline'));
    await acceptIndexerMessage(recoveryMessage(record(0)), chain);
    await expect(acceptIndexerMessage(recoveryMessage(record(2)), chain, offline)).resolves
      .toBeUndefined();
    await expect(acceptIndexerMessage(recoveryMessage(record(3)), chain, offline)).resolves
      .toBeUndefined();
    expect((await IndexerInboxTable.state())!.projectedHeight).toBe('0');
    await acceptIndexerMessage(recoveryMessage(record(1)), chain, offline);
    expect((await IndexerInboxTable.state())!.projectedHeight).toBe('3');
    expect((await IndexerInboxTable.state())!.pendingCount).toBe(0);
  });
  it('R04/R05: missing local/queue blocks recover from retained history; missing history stays blocked', async () => {
    await acceptIndexerMessage(recoveryMessage(record(2)), chain);
    const before = (await IndexerInboxTable.state())!; expect(before.projectedHeight).toBe('-1');
    await drainInbox(chain, (h) => Promise.resolve(h < 2 ? record(h) : undefined));
    expect((await IndexerInboxTable.state())!.projectedHeight).toBe('2');
    expect((await storeHelpers.rawQuery('select count(*)::int n from blocks', {})).rows[0].n).toBe(3);
  });
  it('R06: replay and concurrent receivers do not double-project, conflicting content fails', async () => {
    await Promise.all([
      acceptIndexerMessage(recoveryMessage(record(0)), chain),
      acceptIndexerMessage(recoveryMessage(record(0)), chain),
    ]);
    expect((await IndexerInboxTable.state())!.projectedHeight).toBe('0');
    const changed = record(0); changed.blockHash = 'cd'.repeat(32);
    await expect(acceptIndexerMessage(recoveryMessage(changed), chain)).rejects.toThrow(/conflict/);
    expect((await storeHelpers.rawQuery('select * from blocks', {})).rows).toHaveLength(1);
  });
  it('R07: full future-block budget still reserves space for the missing next block', async () => {
    const rec = record(2); const
      msg = recoveryMessage(rec);
    const future = {
      chainId: chain, height: '2', blockHash: rec.blockHash, digest: rec.digest, payload: msg.value!, sourceOffset: '0',
    };
    await IndexerInboxTable.receive(future, msg.value!.length);
    const rec3 = record(3);
    await expect(IndexerInboxTable.receive({
      ...future, height: '3', blockHash: rec3.blockHash, digest: rec3.digest, payload: recoveryMessage(rec3).value!,
    }, msg.value!.length)).rejects.toThrow(/capacity/);
    const rec0 = record(0);
    await IndexerInboxTable.receive({
      ...future, height: '0', blockHash: rec0.blockHash, digest: rec0.digest, payload: recoveryMessage(rec0).value!,
    }, msg.value!.length);
    expect((await IndexerInboxTable.state())!.pendingCount).toBe(2);
  });
  it('R08: wrong chain, invalid digest and oversized material cannot advance projection', async () => {
    const bad = record(0); bad.digest = 'ef'.repeat(32);
    await expect(acceptIndexerMessage(recoveryMessage(bad), chain)).rejects.toThrow(/identity/);
    await expect(acceptIndexerMessage(recoveryMessage(record(0)), 'another-chain')).rejects.toThrow(/identity/);
    const oversized = recoveryMessage(record(0));
    oversized.value = Buffer.alloc(IndexerInboxTable.MAX_INDEXER_BLOCK_BYTES + 1);
    await expect(acceptIndexerMessage(oversized, chain)).rejects.toThrow('payload limit');
    const ambiguous = recoveryMessage(record(0));
    ambiguous.headers!['Naxa-Chain-Id'] = [chain, 'different-chain'];
    await expect(acceptIndexerMessage(ambiguous, chain)).rejects.toThrow('Ambiguous');
    expect(await IndexerInboxTable.state()).toBeUndefined();
  });
});
