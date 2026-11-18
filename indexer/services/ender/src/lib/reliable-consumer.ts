import { createHash } from 'crypto';
import { readFileSync, statSync } from 'fs';
import http from 'http';
import https from 'https';

import { logger } from '@dydxprotocol-indexer/base';
import { IndexerInboxTable } from '@dydxprotocol-indexer/postgres';
import { IndexerTendermintBlock } from '@dydxprotocol-indexer/v4-protos';
import { KafkaMessage } from 'kafkajs';

import { getCurrentBlockHeight, initializeAllCaches, updateBlockCache } from '../caches/block-cache';
import config from '../config';
import { onMessage } from './on-message';

export type RecoveryRecord = {
  chain: string, height: number, blockHash: string, digest: string, payload: string,
};
const activeRequests = new Set<http.ClientRequest>();
let draining: Promise<void> | undefined;
let timer: NodeJS.Timeout | undefined;
let stopping = false;
function header(message: KafkaMessage, key: string): string {
  const value = message.headers?.[key];
  if (Array.isArray(value)) throw new Error('Ambiguous Indexer header');
  return value?.toString() ?? '';
}
function envelope(message: KafkaMessage, chain: string): IndexerInboxTable.InboxBlock {
  if (!message.value || message.value.length > IndexerInboxTable.MAX_INDEXER_BLOCK_BYTES) throw new Error('Indexer payload limit');
  const block = IndexerTendermintBlock.decode(message.value);
  const digest = createHash('sha256').update(message.value).digest('hex');
  if (header(message, 'Naxa-Chain-Id') !== chain || header(message, 'Naxa-Payload-Sha256') !== digest) throw new Error('Indexer envelope identity mismatch');
  return {
    chainId: chain, height: String(block.height), blockHash: header(message, 'Naxa-Block-Hash').toLowerCase(), digest, payload: message.value, sourceOffset: message.offset,
  };
}
export function recoveryMessage(r: RecoveryRecord): KafkaMessage {
  if (!Number.isInteger(r.height) || r.height < 0 || r.height > 0xffffffff || typeof r.payload !== 'string') throw new Error('Invalid recovery height');
  const payload = Buffer.from(r.payload, 'base64');
  if (payload.toString('base64') !== r.payload || payload.length > IndexerInboxTable.MAX_INDEXER_BLOCK_BYTES) throw new Error('Invalid recovery payload');
  const decoded = IndexerTendermintBlock.decode(payload);
  if (decoded.height !== r.height) throw new Error('Recovery payload height conflict');
  return {
    key: null,
    value: payload,
    timestamp: String(Date.now()),
    attributes: 0,
    offset: '-1',
    headers: { 'Naxa-Chain-Id': r.chain, 'Naxa-Block-Hash': r.blockHash, 'Naxa-Payload-Sha256': r.digest },
  };
}
function savedMessage(row: IndexerInboxTable.InboxRow): KafkaMessage {
  if (!row.payload) throw new Error('Projected inbox payload cannot be reused');
  return {
    key: null,
    value: row.payload,
    timestamp: String(Date.now()),
    attributes: 0,
    offset: row.sourceOffset,
    headers: { 'Naxa-Chain-Id': row.chainId, 'Naxa-Block-Hash': row.blockHash, 'Naxa-Payload-Sha256': row.digest },
  };
}
export type RecoverBlock = (height: number) => Promise<RecoveryRecord | undefined>;
export async function acceptIndexerMessage(
  message: KafkaMessage, chain: string, recover?: RecoverBlock,
  source?: { topic: string, partition?: number },
): Promise<void> {
  await IndexerInboxTable.receive({
    ...envelope(message, chain),
    sourceTopic: source?.topic,
    sourcePartition: source?.partition,
  });
  // Receipt acknowledgment follows durable storage, not source API availability.
  // A failed projection remains in the inbox for the independent recovery loop.
  try {
    await drainInbox(chain, recover);
  } catch (error) {
    logger.error({
      at: 'reliable-consumer#receipt',
      message: 'Projection or recovery paused; incoming block durably retained',
      error,
    });
  }
}
export function drainInbox(chain: string, recover?: RecoverBlock): Promise<void> {
  if (draining) return draining;
  const work = async (): Promise<void> => {
    await IndexerInboxTable.initialize(chain);
    for (let i = 0; i < 128; i++) {
      if (stopping) return;
      const state = await IndexerInboxTable.state();
      if (!state || state.chainId !== chain) return;
      const height = (BigInt(state.projectedHeight) + BigInt(1)).toString();
      let row = await IndexerInboxTable.find(chain, height);
      if (!row && recover) {
        let record: RecoveryRecord | undefined;
        try {
          record = await recover(Number(height));
        } catch (error) {
          await IndexerInboxTable.markBlocked('recovery_unavailable');
          throw error;
        }
        if (record) {
          if (record.chain !== chain || String(record.height) !== height) throw new Error('Recovery range identity conflict');
          const message = recoveryMessage(record);
          await IndexerInboxTable.receive(envelope(message, chain));
          row = await IndexerInboxTable.find(chain, height);
        }
      }
      if (!row) {
        await IndexerInboxTable.markBlocked(
          BigInt(state.knownHeight) >= BigInt(height) ? 'gap' : 'awaiting_source',
        );
        return;
      }
      const pending = row;
      try {
        await onMessage(savedMessage(pending), {
          skipCacheCheck: true,
          beforeProcess: async (txId) => {
            const apply = await IndexerInboxTable.beginProjection(
              chain, height, pending.digest, txId,
            );
            const previous = (BigInt(height) - BigInt(1)).toString();
            if (apply && getCurrentBlockHeight() !== previous) {
              await initializeAllCaches(txId);
              updateBlockCache(previous);
            }
            return apply;
          },
          beforeCommit: (txId) => IndexerInboxTable.finishProjection(chain, height, txId),
        });
      } catch (e) { await IndexerInboxTable.markBlocked('projection_failed'); throw e; }
    }
  };
  draining = work().finally(() => { draining = undefined; });
  return draining;
}
export function recoverFromNode(height: number): Promise<RecoveryRecord | undefined> {
  const endpoint = new URL(config.INDEXER_RECOVERY_URL);
  if (!['http:', 'https:'].includes(endpoint.protocol) || endpoint.username || endpoint.password) throw new Error('Invalid recovery URL');
  endpoint.searchParams.set('height', String(height));
  const info = statSync(config.INDEXER_RECOVERY_TOKEN_FILE);
  // eslint-disable-next-line no-bitwise
  if (!info.isFile() || info.size > 128 || (info.mode & 0o077) !== 0) throw new Error('Insecure recovery token file');
  const token = readFileSync(config.INDEXER_RECOVERY_TOKEN_FILE, 'utf8').trim();
  if (!/^[0-9a-f]{64}$/.test(token)) throw new Error('Invalid recovery token');
  return new Promise((resolve, reject) => {
    const transport = endpoint.protocol === 'https:' ? https : http;
    const request = transport.get(endpoint, { headers: { Authorization: `Bearer ${token}` } }, (response) => {
      if (response.statusCode === 404) { response.resume(); resolve(undefined); return; }
      if (response.statusCode !== 200) { response.resume(); reject(new Error('Recovery source rejected request')); return; }
      let size = 0; const chunks: Buffer[] = [];
      response.on('data', (chunk: Buffer) => {
        size += chunk.length;
        if (size > 6 * 1024 * 1024) { request.destroy(new Error('Recovery response limit')); return; }
        chunks.push(chunk);
      });
      response.on('error', reject);
      response.on('end', () => {
        try { const r = JSON.parse(Buffer.concat(chunks).toString('utf8')); recoveryMessage(r); resolve(r); } catch (e) { reject(e); }
      });
    });
    activeRequests.add(request);
    request.setTimeout(5000, () => request.destroy(new Error('Recovery source timeout')));
    request.on('error', reject);
    request.on('close', () => activeRequests.delete(request));
  });
}
export function startRecoveryLoop(): void {
  if (!config.INDEXER_CHAIN_ID || !config.INDEXER_RECOVERY_URL || !config.INDEXER_RECOVERY_TOKEN_FILE) throw new Error('Indexer chain and recovery configuration required');
  if (timer) return;
  stopping = false;
  timer = setInterval(() => {
    drainInbox(config.INDEXER_CHAIN_ID, recoverFromNode).catch(() => logger.error({ at: 'reliable-consumer', message: 'Indexer recovery blocked; durable material retained' }));
  }, 1000);
}
export async function stopRecoveryLoop(): Promise<void> {
  stopping = true;
  if (timer) { clearInterval(timer); timer = undefined; }
  for (const request of activeRequests) request.destroy(new Error('Indexer stopping'));
  await draining?.catch(() => undefined);
}
