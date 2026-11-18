import Transaction from '../helpers/transaction';
import { rawQuery } from '../helpers/stores-helpers';
export async function marketChanges(chainId: string, market: string, cursor: string, limit = 100): Promise<any> {
    if (!/^(0|[1-9][0-9]*)$/.test(cursor) || !/^(0|[1-9][0-9]*)$/.test(market) || limit < 1 || limit > 100)
        throw Error('INVALID_QUERY');
    const txId = await Transaction.start();
    try {
        await rawQuery('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY', { txId });
        const sync = (await rawQuery('SELECT * FROM indexer_sync_state WHERE id=1', { txId })).rows[0];
        const state = (await rawQuery('SELECT * FROM spot_market_projection_state WHERE id=1', { txId })).rows[0];
        if (!sync || sync.chainId !== chainId || !state?.backfillComplete || state.status !== 'ready' || BigInt(state.projectedHeight) !== BigInt(sync.projectedHeight))
            throw Error('PROJECTION_SYNCING');
        const rows = (await rawQuery('SELECT "changeId"::text,"clobPairId"::text,kind,object,"blockHeight"::text FROM spot_market_changes WHERE "clobPairId"=? AND "changeId">? AND "blockHeight"<=? ORDER BY "changeId" LIMIT ?', { txId, bindings: [market, cursor, sync.projectedHeight, limit + 1] })).rows;
        const floor = state.retention?.[market] || '0';
        return { rows: rows.slice(0, limit), overflow: rows.length > limit, expired: BigInt(cursor) < BigInt(floor), asOf: sync.projectedHeight };
    }
    finally {
        await Transaction.rollback(txId);
    }
}
export async function trimMarketChanges(txId: number): Promise<void> {
    const groups = (await rawQuery(`WITH gone AS (
 DELETE FROM spot_market_changes WHERE "createdAt"<now()-interval '24 hours'
 OR "changeId"<(SELECT coalesce(max("changeId"),0)-100000 FROM spot_market_changes)
 RETURNING "clobPairId","changeId")
 SELECT "clobPairId"::text AS market,max("changeId")::text AS floor FROM gone GROUP BY "clobPairId"`, { txId })).rows;
    for (const g of groups)
        await rawQuery(`UPDATE spot_market_projection_state SET retention=jsonb_set(retention,ARRAY[?::text],to_jsonb(greatest(coalesce((retention->>?)::numeric,0),?::numeric)::text),true) WHERE id=1`, { txId, bindings: [g.market, g.market, g.floor] });
}
