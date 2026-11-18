import Transaction from '../helpers/transaction';
import { rawQuery } from '../helpers/stores-helpers';
import { resolveSpotMarket } from './spot-market-catalog';
import { gapFill, RESOLUTIONS, timestamp, unsigned } from '../lib/spot-market-math';
import { SpotBook } from '../lib/spot-orderbook';
export class SpotMarketReadError extends Error {
    constructor(public code: string, public status = 503) { super(code); }
}
export type MarketQuery = Record<string, string | undefined>;
export function validateMarketQuery(resource: string, q: MarketQuery): void {
    const allowed = ['chainId', 'clobPairId', 'limit', 'targetHeight', ...(resource === 'trades' ? ['cursor'] : resource === 'candles' ? ['resolution', 'start', 'end'] : [])];
    if (!['orderbook', 'trades', 'candles'].includes(resource) || Object.keys(q).some(k => !allowed.includes(k)) || !q.chainId || !q.clobPairId || !/^[-a-zA-Z0-9_.]{1,128}$/.test(q.chainId))
        throw new SpotMarketReadError('INVALID_QUERY', 400);
    try {
        if (unsigned(q.clobPairId) > 4294967295n)
            throw Error();
        if (q.targetHeight)
            unsigned(q.targetHeight);
        if (q.limit && (unsigned(q.limit) < 1n || unsigned(q.limit) > 100n))
            throw Error();
    }
    catch {
        throw new SpotMarketReadError('INVALID_QUERY', 400);
    }
    if (q.cursor && !/^(?:[a-f0-9]{2}){1,96}$/.test(q.cursor))
        throw new SpotMarketReadError('INVALID_QUERY', 400);
    if (resource === 'candles' && (!q.resolution || !RESOLUTIONS[q.resolution]))
        throw new SpotMarketReadError('INVALID_QUERY', 400);
}
export async function readSpotMarket(resource: string, q: MarketQuery, loadBook?: (key: string) => Promise<string | null>): Promise<any> {
    validateMarketQuery(resource, q);
    const txId = await Transaction.start();
    try {
        await rawQuery('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY', { txId });
        await rawQuery("SET LOCAL statement_timeout='5s'", { txId });
        const sync = (await rawQuery('SELECT * FROM indexer_sync_state WHERE id=1', { txId })).rows[0];
        if (!sync || sync.chainId !== q.chainId)
            throw new SpotMarketReadError('UNVERIFIED_SOURCE');
        const market = await resolveSpotMarket(q.chainId!, q.clobPairId!, txId);
        if (!market)
            throw new SpotMarketReadError('MARKET_NOT_FOUND', 404);
        if (['gap', 'projection_failed', 'recovery_unavailable'].includes(sync.reason) || (q.targetHeight && BigInt(sync.projectedHeight) < BigInt(q.targetHeight)))
            throw new SpotMarketReadError('PROJECTION_SYNCING');
        const limit = Number(q.limit || '50');
        if (resource === 'orderbook') {
            const publisherId = process.env.NAXA_SPOT_PUBLISHER_ID;
            if (!publisherId || !loadBook)
                throw new SpotMarketReadError('UNVERIFIED_SOURCE');
            const key = 'naxa:spot:book:v1:' + q.chainId + ':' + publisherId + ':' + q.clobPairId;
            const value = await loadBook(key);
            if (!value)
                throw new SpotMarketReadError('BOOK_SYNCING');
            const state = JSON.parse(value);
            if (BigInt(state.committedHeight) > BigInt(sync.projectedHeight))
                throw new SpotMarketReadError('PROJECTION_SYNCING');
            const result = new SpotBook({ chainId: q.chainId!, publisherId, clobPairId: q.clobPairId! }, state).snapshot(Date.now(), limit);
            return { ...result, projectionHeight: sync.projectedHeight, unavailable:{bankBalance:true,bitcoinConfirmations:true}, priceUnit:'subticks', precisionSource: market.genesis.available ? 'verified_genesis' : 'raw_integers_only' };
        }
        const state = (await rawQuery('SELECT * FROM spot_market_projection_state WHERE id=1', { txId })).rows[0];
        if (!state || state.chainId !== q.chainId || !state.backfillComplete || state.status !== 'ready')
            throw new SpotMarketReadError('PROJECTION_REBUILDING');
        if (BigInt(state.projectedHeight) !== BigInt(sync.projectedHeight) || (q.targetHeight && BigInt(state.projectedHeight) < BigInt(q.targetHeight)))
            throw new SpotMarketReadError('PROJECTION_SYNCING');
        const latest = (await rawQuery('SELECT coalesce(max("changeId"),0)::text AS cursor FROM spot_market_changes WHERE "clobPairId"=?', { txId, bindings: [q.clobPairId!] })).rows[0].cursor;
        const changeCursor = (BigInt(latest) > BigInt(state.retention?.[q.clobPairId!] || '0') ? BigInt(latest) : BigInt(state.retention?.[q.clobPairId!] || '0')).toString();
        const asOf = { projectedHeight: String(sync.projectedHeight) }, base = { chainId: q.chainId, clobPairId: q.clobPairId, status: 'ready', asOf, changeCursor, priceUnit: 'raw_quote_quantums_per_base_quantum', unavailable: { bankBalance: true, bitcoinConfirmations: true }, feesAreNotAdditive: true };
        if (resource === 'trades') {
            const rows = (await rawQuery('SELECT payload FROM spot_public_trades WHERE "clobPairId"=? AND "blockHeight"<=? AND (?::bytea IS NULL OR "eventId"<?) ORDER BY "eventId" DESC LIMIT ?', { txId, bindings: [q.clobPairId!, sync.projectedHeight, q.cursor ? Buffer.from(q.cursor, 'hex') : null, q.cursor ? Buffer.from(q.cursor, 'hex') : null, limit + 1] })).rows;
            const data = rows.slice(0, limit).map((x: any) => x.payload);
            return { ...base, order:'desc', data, nextCursor: rows.length > limit ? data[data.length - 1].eventId : null };
        }
        const width = RESOLUTIONS[q.resolution!], block = (await rawQuery('SELECT time FROM blocks WHERE "blockHeight"=?', { txId, bindings: [sync.projectedHeight] })).rows[0];
        if (!block)
            throw new SpotMarketReadError('PROJECTION_UNAVAILABLE');
        let end: string, start: string;
        try {
            end = q.end || new Date(Math.floor(new Date(block.time).getTime() / width) * width + width).toISOString();
            start = q.start || new Date(timestamp(end) - limit * width).toISOString();
            if (timestamp(start) % width || timestamp(end) % width || timestamp(end) <= timestamp(start))
                throw Error();
        }
        catch {
            throw new SpotMarketReadError('INVALID_QUERY', 400);
        }
        if(timestamp(end)>Math.floor(new Date(block.time).getTime()/width)*width+width)throw new SpotMarketReadError('INVALID_QUERY',400);
        if ((timestamp(end) - timestamp(start)) / width > 100)
            throw new SpotMarketReadError('INVALID_QUERY', 400);
        const rows = (await rawQuery('SELECT body,revision::text FROM spot_candles WHERE "clobPairId"=? AND resolution=? AND "startedAt">=? AND "startedAt"<? ORDER BY "startedAt" LIMIT 100', { txId, bindings: [q.clobPairId!, q.resolution!, start, end] })).rows;
        const prior = (await rawQuery('SELECT body FROM spot_candles WHERE "clobPairId"=? AND resolution=? AND "startedAt"<? ORDER BY "startedAt" DESC LIMIT 1', { txId, bindings: [q.clobPairId!, q.resolution!, start] })).rows[0];
        const all = gapFill(rows.map((x: any) => ({ ...x.body, revision: x.revision })), q.resolution!, start, end, prior?.body), data = all.slice(0, limit);
        return { ...base, resolution: q.resolution, start, end, data, nextCursor: all.length > limit ? new Date(timestamp(data[data.length - 1].startedAt) + width).toISOString() : null };
    }
    catch (e) {
        if (e instanceof SpotMarketReadError)
            throw e;
        const known = ['UNVERIFIED_SOURCE', 'MARKET_IDENTITY_CONFLICT', 'BOOK_SYNCING', 'BOOK_STALE', 'RESOURCE_LIMIT'];
        throw new SpotMarketReadError(known.includes(e.message) ? e.message : 'PROJECTION_UNAVAILABLE');
    }
    finally {
        await Transaction.rollback(txId);
    }
}

export async function loadLongRecovery(chainId:string,market:string):Promise<any>{
 const txId=await Transaction.start();try{
  await rawQuery('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY',{txId});await rawQuery("SET LOCAL statement_timeout='5s'",{txId});
  const state=(await rawQuery('SELECT * FROM indexer_sync_state WHERE id=1',{txId})).rows[0];if(!state||state.chainId!==chainId)throw Error('UNVERIFIED_SOURCE');
  const rows=(await rawQuery(`SELECT * FROM spot_orders WHERE "clobPairId"=? AND "orderFlags"=64 AND "remainingQuantums">0 AND "snapshotAvailable"=true AND transition NOT IN ('removed','expired','canceled') ORDER BY owner,number,"clientId" LIMIT 4097`,{txId,bindings:[market]})).rows;
  if(rows.length>4096)return{height:state.projectedHeight,orders:{},limited:true};
  const orders:Record<string,any>={};for(const row of rows){const id=[row.owner,row.number,row.clientId,row.orderFlags,row.clobPairId].join('/');orders[id]={id,side:String(row.side),quantums:row.quantums,subticks:row.subticks,totalFilled:row.totalFilled,goodTilBlock:'0',goodTilBlockTime:row.goodTilBlockTime||'0'};}
  return{height:state.projectedHeight,orders,limited:false};
 }finally{await Transaction.rollback(txId);}
}
