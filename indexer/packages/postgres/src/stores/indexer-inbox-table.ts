import { createHash } from 'crypto';

import { rawQuery } from '../helpers/stores-helpers';
import Transaction from '../helpers/transaction';

export const MAX_INDEXER_BLOCK_BYTES = 4 * 1024 * 1024 - 4096;
export const MAX_INBOX_BYTES = 1024 * 1024 * 1024;
export const MAX_PENDING_BLOCKS = 16384;
export type InboxBlock = {
  chainId: string,
  height: string,
  blockHash: string,
  digest: string,
  payload: Buffer,
  sourceOffset: string,
  sourceTopic?: string,
  sourcePartition?: number,
};
export type InboxRow = Omit<InboxBlock, 'payload'> & {
  payload: Buffer | null,
  byteLength: number,
  projected: boolean,
};
export type SyncState = {
  chainId: string,
  projectedHeight: string,
  knownHeight: string,
  pendingBytes: string,
  pendingCount: number,
  reason: string,
};
async function query<T = SyncState>(
  sql: string, bindings: (string | number | Buffer | null)[] = [], txId?: number,
): Promise<T[]> {
  return (await rawQuery(sql, { bindings, txId })).rows;
}
async function lock(txId: number): Promise<void> {
  await query("set local lock_timeout='5s'", [], txId);
  await query("set local statement_timeout='30s'", [], txId);
  await query('select pg_advisory_xact_lock(1920, 2)', [], txId);
}
export async function state(): Promise<SyncState | undefined> {
  return (await query('select * from indexer_sync_state where id=1'))[0];
}
export async function find(
  chain: string, height: string, txId?: number,
): Promise<InboxRow | undefined> {
  return (await query<InboxRow>('select * from indexer_block_inbox where "chainId"=? and height=?', [chain, height], txId))[0];
}
export async function receive(block: InboxBlock, maxBytes = MAX_INBOX_BYTES): Promise<void> {
  if (!block.chainId || block.chainId.length > 128 || !/^(0|[1-9][0-9]*)$/.test(block.height) ||
      block.payload.length === 0 || block.payload.length > MAX_INDEXER_BLOCK_BYTES ||
      !/^[0-9a-f]{64}$/.test(block.digest) || !/^[0-9a-f]{64}$/.test(block.blockHash)) throw new Error('Invalid inbox envelope');
  if (createHash('sha256').update(block.payload).digest('hex') !== block.digest) throw new Error('Inbox digest mismatch');
  if (block.sourcePartition !== undefined && (!Number.isInteger(block.sourcePartition) || block.sourcePartition < 0)) throw new Error('Invalid source partition');
  if (!Number.isSafeInteger(maxBytes) || maxBytes < 1) throw new Error('Invalid inbox budget');
  const txId = await Transaction.start();
  try {
    await lock(txId);
    await query('insert into indexer_sync_state(id,"chainId") values(1,?) on conflict(id) do nothing', [block.chainId], txId);
    const s = (await query('select * from indexer_sync_state where id=1 for update', [], txId))[0];
    if (s.chainId !== block.chainId) throw new Error('Indexer chain identity conflict');
    const existing = await find(block.chainId, block.height, txId);
    if (existing) {
      if (existing.digest !== block.digest || existing.blockHash !== block.blockHash) throw new Error('Same-height block conflict');
      await Transaction.commit(txId); return;
    }
    // One reserved next-height slot allows gap repair even when later blocks
    // have filled the normal budget. It cannot be used for another future block.
    const next = BigInt(s.projectedHeight) + BigInt(1);
    const repair = BigInt(block.height) === next;
    const pending = BigInt(s.pendingBytes) + BigInt(block.payload.length);
    if (pending > BigInt(maxBytes) + (repair ? BigInt(MAX_INDEXER_BLOCK_BYTES) : BigInt(0)) ||
        s.pendingCount >= MAX_PENDING_BLOCKS + (repair ? 1 : 0)) throw new Error('Indexer inbox capacity exceeded');
    if (BigInt(block.height) <= BigInt(s.projectedHeight)) throw new Error('Unverifiable historical height');
    await query('insert into indexer_block_inbox("chainId",height,"blockHash",digest,payload,"byteLength","sourceOffset","sourceTopic","sourcePartition") values(?,?,?,?,?,?,?,?,?)',
      [block.chainId, block.height, block.blockHash, block.digest, block.payload,
        block.payload.length, block.sourceOffset, block.sourceTopic ?? null,
        block.sourcePartition ?? null], txId);
    await query('update indexer_sync_state set "knownHeight"=greatest("knownHeight",?),"pendingBytes"=?,"pendingCount"="pendingCount"+1,reason=?, "observedAt"=now() where id=1',
      [block.height, pending.toString(), repair ? 'catching_up' : 'gap'], txId);
    await Transaction.commit(txId);
  } catch (e) { await Transaction.rollback(txId); throw e; }
}
export async function beginProjection(
  chain: string, height: string, digest: string, txId: number,
): Promise<boolean> {
  await lock(txId);
  const s = (await query('select * from indexer_sync_state where id=1 for update', [], txId))[0];
  if (!s || s.chainId !== chain) throw new Error('Indexer chain identity conflict');
  const row = await find(chain, height, txId);
  if (!row || row.digest !== digest) throw new Error('Missing inbox material');
  if (row.projected) return false;
  const latest = (await query<{ height: string }>('select coalesce(max("blockHeight")::bigint,-1)::text as height from blocks', [], txId))[0].height;
  if (latest !== s.projectedHeight || BigInt(height) !== BigInt(latest) + BigInt(1)) throw new Error('Indexer projection gap');
  return true;
}
export async function finishProjection(chain: string, height: string, txId: number): Promise<void> {
  const row = await find(chain, height, txId);
  if (!row || row.projected) throw new Error('Invalid inbox commit');
  await query('update indexer_block_inbox set projected=true,payload=null where "chainId"=? and height=?', [chain, height], txId);
  await query('update indexer_sync_state set "projectedHeight"=?,"pendingBytes"="pendingBytes"-?,"pendingCount"="pendingCount"-1,reason=case when "knownHeight">? then ? else ? end where id=1',
    [height, row.byteLength, height, 'catching_up', 'caught_up_to_received'], txId);
}
export async function markBlocked(reason: string): Promise<void> {
  if (reason === 'gap' || reason === 'awaiting_source') { await query("update indexer_sync_state set reason=case when \"knownHeight\">\"projectedHeight\" then 'gap' else 'awaiting_source' end where id=1"); } else await query('update indexer_sync_state set reason=? where id=1', [reason]);
}

export async function initialize(chain: string): Promise<void> {
  const txId = await Transaction.start();
  try {
    await lock(txId);
    await query('insert into indexer_sync_state(id,"chainId") values(1,?) on conflict(id) do nothing', [chain], txId);
    const s = (await query('select "chainId" from indexer_sync_state where id=1', [], txId))[0];
    if (s.chainId !== chain) throw new Error('Indexer chain identity conflict');
    await Transaction.commit(txId);
  } catch (e) { await Transaction.rollback(txId); throw e; }
}
