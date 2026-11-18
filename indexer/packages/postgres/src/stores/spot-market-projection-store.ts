import { trimMarketChanges } from './spot-market-notification-store';
import { rawQuery } from '../helpers/stores-helpers';
import Transaction from '../helpers/transaction';
import { buildCandles, RESOLUTIONS, SpotTrade, unsigned, timestamp } from '../lib/spot-market-math';
type Row = Record<string, any>;
const iso = (v: Date | string): string => new Date(v).toISOString();
export async function lockSpotMarket(txId: number, market: string): Promise<void> {
    unsigned(market);
    await rawQuery("SELECT pg_advisory_xact_lock(hashtext('naxa:spot:market:v1'), ?::integer)", { txId, bindings: [(BigInt(market) % 2147483647n).toString()] });
}
export async function rebuildSpotCandle(txId: number, market: string, resolution: string, start: string): Promise<void> {
    const width = RESOLUTIONS[resolution];
    if (!width)
        throw Error('INVALID_RESOLUTION');
    const end = new Date(timestamp(start) + width).toISOString();
    const rows = (await rawQuery('SELECT encode("eventId",\'hex\') AS "eventId","blockTime","baseQuantums","quoteQuantums" FROM spot_public_trades WHERE "clobPairId"=? AND "blockTime">=? AND "blockTime"<? ORDER BY "blockTime","eventId" LIMIT 10001', { txId, bindings: [market, start, end] })).rows;
    if (rows.length > 10000)
        throw Error('SPOT_CANDLE_RESOURCE_LIMIT');
    const trades: SpotTrade[] = rows.map((x: Row) => ({ ...x, blockTime: iso(x.blockTime) }));
    const bar = buildCandles(trades, resolution)[0];
    if (!bar)
        return;
    const old = (await rawQuery('SELECT body FROM spot_candles WHERE "clobPairId"=? AND resolution=? AND "startedAt"=?', { txId, bindings: [market, resolution, start] })).rows[0];
    if (old && (await rawQuery('SELECT ?::jsonb = ?::jsonb AS same', { txId, bindings: [JSON.stringify(old.body), JSON.stringify(bar)] })).rows[0].same)
        return;
    const result = (await rawQuery('INSERT INTO spot_candles ("clobPairId",resolution,"startedAt",body) VALUES (?,?,?,?::jsonb) ON CONFLICT ("clobPairId",resolution,"startedAt") DO UPDATE SET body=excluded.body,revision=spot_candles.revision+1 RETURNING revision::text', { txId, bindings: [market, resolution, start, JSON.stringify(bar)] })).rows[0];
    await rawQuery('INSERT INTO spot_market_changes ("clobPairId",kind,object,"blockHeight") SELECT ?,\'candle\',?::jsonb,coalesce(max("blockHeight"),0) FROM spot_public_trades WHERE "clobPairId"=?', { txId, bindings: [market, JSON.stringify({ ...bar, resolution, revision: result.revision }), market] });
}
export async function projectSpotTrade(txId: number, fill: Row): Promise<void> {
    if(fill.blockTime==null || fill.blockHeight==null)throw Error('SPOT_EVENT_ASSOCIATION_MISSING');
    unsigned(String(fill.blockHeight));
    const market = String(fill.makerOrder?.clobPairId ?? '');
    if (market !== String(fill.takerOrder?.clobPairId ?? ''))
        throw Error('SPOT_MARKET_CONFLICT');
    unsigned(market);
    for (const key of ['baseQuantums', 'quoteQuantums', 'makerFeeQuoteQuantums', 'takerFeeQuoteQuantums'])
        unsigned(fill[key]);
    if (BigInt(fill.baseQuantums) === 0n)
        return;
    await lockSpotMarket(txId, market);
    const payload = { eventId: Buffer.isBuffer(fill.eventId) ? fill.eventId.toString('hex') : String(fill.eventId), clobPairId: market, blockHeight: String(fill.blockHeight), blockTime: iso(fill.blockTime), baseAssetId: String(fill.baseAssetId), quoteAssetId: String(fill.quoteAssetId), baseQuantums: fill.baseQuantums, quoteQuantums: fill.quoteQuantums, makerFeeQuoteQuantums: fill.makerFeeQuoteQuantums, takerFeeQuoteQuantums: fill.takerFeeQuoteQuantums };
    const existing = (await rawQuery('SELECT payload = ?::jsonb AS same FROM spot_public_trades WHERE "eventId"=?', { txId, bindings: [JSON.stringify(payload), fill.eventId] })).rows[0];
    if (existing && !existing.same)
        throw Error('EVENT_CONFLICT');
    if (!existing) {
        await rawQuery('INSERT INTO spot_public_trades ("eventId","clobPairId","blockHeight","blockTime","baseQuantums","quoteQuantums","makerFeeQuoteQuantums","takerFeeQuoteQuantums",payload) VALUES (?,?,?,?,?,?,?,?,?::jsonb)', { txId, bindings: [fill.eventId, market, payload.blockHeight, payload.blockTime, fill.baseQuantums, fill.quoteQuantums, fill.makerFeeQuoteQuantums, fill.takerFeeQuoteQuantums, JSON.stringify(payload)] });
        await rawQuery('INSERT INTO spot_market_changes ("clobPairId",kind,object,"blockHeight") VALUES (?,\'trade\',?::jsonb,?)', { txId, bindings: [market, JSON.stringify(payload), payload.blockHeight] });
    }
    for (const [res, width] of Object.entries(RESOLUTIONS))
        await rebuildSpotCandle(txId, market, res, new Date(Math.floor(timestamp(payload.blockTime) / width) * width).toISOString());
}
const joined = 'SELECT f.*,e."blockHeight",b.time AS "blockTime" FROM spot_fills f LEFT JOIN tendermint_events e ON e.id=f."eventId" LEFT JOIN blocks b ON b."blockHeight"=e."blockHeight"';
export async function projectSpotMarketBlock(txId: number, height: string): Promise<void> {
    unsigned(height);
    const fills = (await rawQuery(joined + ' WHERE e."blockHeight"=? ORDER BY f."makerOrder"->>\'clobPairId\',f."eventId" LIMIT 1001', { txId, bindings: [height] })).rows;
    const count = (await rawQuery('SELECT count(*)::text AS n FROM spot_fills f JOIN tendermint_events e ON e.id=f."eventId" WHERE e."blockHeight"=?', { txId, bindings: [height] })).rows[0].n;
    if (fills.length > 1000)
        throw Error('SPOT_BLOCK_RESOURCE_LIMIT');
    if (BigInt(count) !== BigInt(fills.length))
        throw Error('SPOT_EVENT_ASSOCIATION_MISSING');
    // A single writer lock fixes lock ordering between live blocks and backfill batches.
    await rawQuery("SELECT pg_advisory_xact_lock(hashtext('naxa:spot:projection:v1'))", { txId });
    for (const f of fills)
        await projectSpotTrade(txId, f);
    const sync = (await rawQuery('SELECT "chainId" FROM indexer_sync_state WHERE id=1', { txId })).rows[0];
    const chain = sync?.chainId || process.env.NAXA_SPOT_CHAIN_ID;
    if (!chain)
        throw Error('SPOT_CHAIN_ID_REQUIRED');
    const state = (await rawQuery('SELECT * FROM spot_market_projection_state WHERE id=1 FOR UPDATE', { txId })).rows[0];
    if (state && state.chainId !== chain)
        throw Error('SPOT_CHAIN_CONFLICT');
    await rawQuery('INSERT INTO spot_market_projection_state (id,"chainId","projectedHeight") VALUES (1,?,?) ON CONFLICT (id) DO UPDATE SET "projectedHeight"=greatest(spot_market_projection_state."projectedHeight",excluded."projectedHeight")', { txId, bindings: [chain, height] });
    await trimMarketChanges(txId);
}
export async function backfillSpotMarketProjection(chainId: string, apply: boolean, batchSize = 1000): Promise<Row> {
    if (!chainId || batchSize < 1 || batchSize > 1000)
        throw Error('INVALID_QUERY');
    const txId = await Transaction.start();
    try {
        await rawQuery("SELECT pg_advisory_xact_lock(hashtext('naxa:spot:projection:v1'))", { txId });
        const sync = (await rawQuery('SELECT * FROM indexer_sync_state WHERE id=1', { txId })).rows[0];
        if (!sync || sync.chainId !== chainId)
            throw Error('SPOT_CHAIN_CONFLICT');
        const current = (await rawQuery('SELECT * FROM spot_market_projection_state WHERE id=1 FOR UPDATE', { txId })).rows[0];
        if (current && current.chainId !== chainId)
            throw Error('SPOT_CHAIN_CONFLICT');
        const height = current?.backfillHeight || sync.projectedHeight;
        const rows = (await rawQuery(joined + ' WHERE (e."blockHeight"<=? OR e.id IS NULL) AND (?::bytea IS NULL OR f."eventId">?) ORDER BY f."eventId" LIMIT ?', { txId, bindings: [height, current?.backfillCursor || null, current?.backfillCursor || null, batchSize] })).rows;
        if (!apply) {
            await Transaction.rollback(txId);
            return { dryRun: true, chainId, height, rows: String(rows.length) };
        }
        for (const f of rows)
            await projectSpotTrade(txId, f);
        const cursor = rows.length ? rows[rows.length - 1].eventId : current?.backfillCursor || null;
        const complete=rows.length<batchSize && BigInt(height)===BigInt(sync.projectedHeight);
        const nextHeight=rows.length<batchSize?sync.projectedHeight:height;
        // A moving live tail is another bounded batch, never an unbounded catch-up query.
        await rawQuery('INSERT INTO spot_market_projection_state (id,"chainId","projectedHeight","backfillComplete","backfillCursor","backfillHeight",status) VALUES (1,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET "projectedHeight"=excluded."projectedHeight","backfillComplete"=excluded."backfillComplete","backfillCursor"=excluded."backfillCursor","backfillHeight"=excluded."backfillHeight",status=excluded.status', { txId, bindings: [chainId, complete ? sync.projectedHeight : height, complete, cursor, nextHeight, complete ? 'ready' : 'rebuilding'] });
        await trimMarketChanges(txId);
        await Transaction.commit(txId);
        return { chainId, height, rows: String(rows.length), complete };
    }
    catch (e) {
        await Transaction.rollback(txId);
        throw e;
    }
}
