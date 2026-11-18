import {createHash} from 'crypto';
import {genesisCatalog} from './spot-market-catalog';
export {genesisCatalog} from './spot-market-catalog';

import { rawQuery } from '../helpers/stores-helpers';
import Transaction from '../helpers/transaction';
import { PUBLIC_PROJECTION_KEYS } from '../models/public-projection-model';

export class PublicReadError extends Error {
  constructor(public code: string, public status: number) { super(code); }
}
export type Query = Record<string, string | undefined>;
const tables: Record<string, string> = {
  accounts: 'spot_accounts',
  balances: 'spot_asset_positions',
  orders: 'spot_orders',
  fills: 'spot_fills',
  'operation-skips': 'spot_operation_skips',
  transfers: 'spot_transfers',
  'btc/addresses': 'btc_addresses',
  'btc/deposits': 'btc_deposits',
  'btc/withdrawals': 'btc_withdrawals',
};
const integer = (v: string | undefined): v is string => !!v && /^(0|[1-9][0-9]*)$/.test(v);
export function validateScope(resource: string, q: Query): void {
  if (Object.keys(q).some((k) => !['chainId', 'owner', 'number', 'clobPairId', 'requestId', 'genesisHash', 'txid', 'vout', 'limit', 'cursor', 'targetHeight', 'view'].includes(k))) throw new PublicReadError('INVALID_QUERY', 400);
  for (const key of ['number', 'clobPairId', 'vout']) {
    if (q[key] !== undefined && (!integer(q[key]) || BigInt(q[key]!) > 4294967295n)) throw new PublicReadError('INVALID_QUERY', 400);
  }
  if (q.view && (!['state', 'events'].includes(q.view) || !['btc/deposits', 'btc/withdrawals'].includes(resource))) throw new PublicReadError('INVALID_QUERY', 400);
  if (!q.chainId || q.chainId.length > 128) throw new PublicReadError('INVALID_QUERY', 400);
  if (q.limit && (!integer(q.limit) || BigInt(q.limit) < 1n || BigInt(q.limit) > 100n)) throw new PublicReadError('INVALID_QUERY', 400);
  for (const key of ['requestId', 'genesisHash', 'txid']) {
    if (q[key] !== undefined && !/^[a-f0-9]{64}$/i.test(q[key]!)) throw new PublicReadError('INVALID_QUERY', 400);
  }
  if (resource === 'sync') return;
  if (resource === 'catalog' || (resource === 'fills' && q.clobPairId)) {
    if (!integer(q.clobPairId)) throw new PublicReadError('INVALID_QUERY', 400);
    return;
  }
  if (resource === 'btc/withdrawals' && q.requestId && /^[a-f0-9]{64}$/i.test(q.requestId)) return;
  if (resource === 'btc/deposits' && /^[a-f0-9]{64}$/i.test(q.genesisHash || '') &&
    /^[a-f0-9]{64}$/i.test(q.txid || '') && integer(q.vout)) return;
  if (!tables[resource] || !q.owner || !/^[a-zA-Z0-9]{1,128}$/.test(q.owner) ||
    (!resource.startsWith('btc/') && !integer(q.number))) throw new PublicReadError('INVALID_QUERY', 400);
}
function safe(value: unknown): unknown {
  if (Buffer.isBuffer(value)) return value.toString('hex');
  if (value instanceof Date) return value.toISOString();
  if (Array.isArray(value)) return value.map(safe);
  if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, safe(v)]));
  if (typeof value === 'number') {
    if (!Number.isSafeInteger(value)) throw new PublicReadError('UNSAFE_INTEGER', 503);
    return String(value);
  }
  return value;
}
export async function readSnapshot(resource: string, q: Query): Promise<Record<string, unknown>> {
  validateScope(resource, q);
  const txId = await Transaction.start();
  try {
    await rawQuery('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY', { txId });
    await rawQuery("SET LOCAL statement_timeout='5s'", { txId });
    const state = (await rawQuery('SELECT * FROM indexer_sync_state WHERE id=1', { txId })).rows[0];
    if (!state || state.chainId !== q.chainId) throw new PublicReadError('PROJECTION_UNAVAILABLE', 503);
    const sync = safe(state);
    const result: Record<string, unknown> = {
      sync,
      unavailable: { bankBalance: true, bitcoinConfirmations: true },
      limitations: ['committed_facts_only', 'not_a_global_short_order_lock', 'fees_are_not_additive'],
      syncing: !q.targetHeight || !integer(q.targetHeight) ||
        BigInt(state.projectedHeight) < BigInt(q.targetHeight) ||
        ['gap', 'projection_failed', 'recovery_unavailable'].includes(state.reason),
    };
    if (q.targetHeight && !integer(q.targetHeight)) throw new PublicReadError('INVALID_QUERY', 400);
    if (resource === 'sync') return result;
    if (resource === 'catalog') {
      const catalog = genesisCatalog(q.chainId!, q.clobPairId!);
      const markets = (await rawQuery('SELECT * FROM spot_markets WHERE "clobPairId"=?', { txId, bindings: [q.clobPairId!] })).rows;
      // Genesis markets need no synthetic projection row. Scope later policy facts
      // by the projected market when present, otherwise by the verified genesis.
      const genesisMarkets = catalog.available && Array.isArray(catalog.markets)
        ? catalog.markets as {
          spot_clob_metadata: { base_asset_id?: string, quote_asset_id?: string },
        }[] : [];
      const ids = markets.length
        ? markets.flatMap((m: Record<string, unknown>) => [
          String(m.baseAssetId), String(m.quoteAssetId),
        ])
        : genesisMarkets.flatMap((m) => [
          String(m.spot_clob_metadata.base_asset_id ?? '0'),
          String(m.spot_clob_metadata.quote_asset_id ?? '0'),
        ]);
      const assetIds = [...new Set<string>(ids)].filter(
        (id) => integer(id) && BigInt(id) <= 4294967295n,
      );
      const assets = assetIds.length
        ? (await rawQuery(`SELECT * FROM spot_asset_policies WHERE "assetId" IN (${assetIds.map(() => '?').join(',')})`, { txId, bindings: assetIds })).rows
        : [];
      return {
        ...result,
        data: { genesis: catalog, eventMarkets: safe(markets), eventPolicies: safe(assets) },
      };
    }
    let table = tables[resource];
    if (q.view === 'events') {
      table = resource === 'btc/deposits' ? 'btc_deposit_events' : 'btc_withdrawal_events';
    }
    const keys = PUBLIC_PROJECTION_KEYS[table as keyof typeof PUBLIC_PROJECTION_KEYS];
    const bindings: (string | number)[] = [];
    let where: string;
    if (resource === 'fills') {
      if (q.clobPairId) { where = '("makerOrder"->>\'clobPairId\')=?'; bindings.push(q.clobPairId); } else { where = '(("makerOrder"->\'account\'->>\'owner\'=? AND "makerOrder"->\'account\'->>\'number\'=?) OR ("takerOrder"->\'account\'->>\'owner\'=? AND "takerOrder"->\'account\'->>\'number\'=?))'; bindings.push(q.owner!, q.number!, q.owner!, q.number!); }
    } else if (resource === 'transfers') {
      where = '((sender->>\'owner\'=? AND sender->>\'number\'=?) OR (recipient->>\'owner\'=? AND recipient->>\'number\'=?))'; bindings.push(q.owner!, q.number!, q.owner!, q.number!);
    } else if (resource === 'operation-skips') {
      where = '"order"->\'account\'->>\'owner\'=? AND "order"->\'account\'->>\'number\'=?'; bindings.push(q.owner!, q.number!);
    } else if (resource === 'btc/withdrawals' && q.requestId) {
      where = '"requestId"=?'; bindings.push(q.requestId);
    } else if (resource === 'btc/deposits' && q.txid) {
      where = '"genesisHash"=? AND txid=? AND vout=?'; bindings.push(q.genesisHash!, q.txid, q.vout!);
    } else {
      where = resource === 'btc/deposits' ? 'recipient=?' : 'owner=?'; bindings.push(q.owner!);
      if (!resource.startsWith('btc/')) { where += ' AND number=?'; bindings.push(q.number!); }
    }
    const identity = createHash('sha256').update(JSON.stringify({ resource, scope: Object.fromEntries(Object.entries(q).filter(([k]) => !['cursor', 'limit', 'targetHeight'].includes(k)).sort(([a], [b]) => a.localeCompare(b))) })).digest('hex');
    const keySQL = keys.map((k) => (k === 'eventId' ? "encode(t.\"eventId\",'hex')" : `t."${k}"::text`)).join(',');
    const tuple = `jsonb_build_array(${keySQL})::text`;
    let after = '';
    if (q.cursor) {
      try {
        if (q.cursor.length > 4096) throw Error('size');
        const c = JSON.parse(Buffer.from(q.cursor, 'base64url').toString());
        if (c.identity !== identity) throw Error('scope');
        if (c.height !== String(state.projectedHeight)) throw new PublicReadError('SNAPSHOT_CHANGED', 409);
        if (typeof c.key !== 'string') throw Error('key');
        after = ` AND ${tuple}>?`; bindings.push(c.key);
      } catch (e) { if (e instanceof PublicReadError) throw e; throw new PublicReadError('INVALID_CURSOR', 400); }
    }
    const limit = Number(q.limit || '50');
    const rows = (await rawQuery(`SELECT t.*, ${tuple} AS "__key" FROM "${table}" t WHERE ${where}${after} ORDER BY ${tuple} LIMIT ?`,
      { txId, bindings: [...bindings, limit + 1] })).rows;
    const more = rows.length > limit;
    const page = rows.slice(0, limit);
    const nextCursor = more ? Buffer.from(JSON.stringify({ identity, height: String(state.projectedHeight), key: page[page.length - 1].__key })).toString('base64url') : null;
    const data = page.map((row: Record<string, unknown>) => {
      const copy = { ...row }; delete copy.__key;
      if (resource === 'orders' && !copy.snapshotAvailable) {
        for (const field of ['quantums', 'subticks', 'totalFilled', 'remainingQuantums']) copy[field] = null;
      }
      return safe(copy);
    });
    return { ...result, data, nextCursor };
  } finally { await Transaction.rollback(txId); }
}
