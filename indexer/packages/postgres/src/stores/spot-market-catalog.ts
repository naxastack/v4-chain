import { createHash } from 'crypto';
import { readFileSync, statSync } from 'fs';
import { rawQuery } from '../helpers/stores-helpers';
function safe(v: any): any {
    if (Array.isArray(v))
        return v.map(safe);
    if (v && typeof v === 'object')
        return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, safe(x)]));
    if (typeof v === 'number') {
        if (!Number.isSafeInteger(v))
            throw Error('UNSAFE_INTEGER');
        return String(v);
    }
    return v;
}
export function genesisCatalog(chain: string, market: string): Record<string, unknown> {
    try {
        const file = process.env.NAXA_SPOT_GENESIS_FILE;
        const digest = process.env.NAXA_SPOT_GENESIS_SHA256;
        if (!file || !digest || statSync(file).size > 32 * 1024 * 1024)
            throw Error('missing');
        const bytes = readFileSync(file);
        if (createHash('sha256').update(bytes).digest('hex') !== digest)
            throw Error('digest');
        // Genesis JSON must not silently round a numeric literal before inspection.
        if (/(?:[:,[]\s*)-?\d{16,}(?=\s*[,}\]])/.test(bytes.toString()))
            throw Error('precision');
        const g = JSON.parse(bytes.toString());
        if (g.chain_id !== chain || !['0', '1'].includes(String(g.initial_height ?? '1')))
            throw Error('identity');
        const markets = (g.app_state?.clob?.clob_pairs || []).filter((m: Record<string, unknown>) => String(m.id) === market && m.spot_clob_metadata);
        const ids = new Set<string>();
        for (const m of markets) {
            ids.add(String(m.spot_clob_metadata.base_asset_id ?? '0'));
            ids.add(String(m.spot_clob_metadata.quote_asset_id ?? '0'));
        }
        const assets = (g.app_state?.assets?.assets || []).filter((a: Record<string, unknown>) => ids.has(String(a.id ?? '0')));
        const policies = (g.app_state?.assets?.asset_policies || []).filter((a: Record<string, unknown>) => ids.has(String(a.asset_id ?? '0')));
        return {
            available: true,
            chainId: chain,
            height: '0',
            sha256: digest,
            markets: safe(markets),
            assets: safe(assets),
            policies: safe(policies),
        };
    }
    catch {
        return { available: false, reason: 'UNVERIFIED_GENESIS', rawIntegersOnly: true };
    }
}
export const loadVerifiedGenesisCatalog = genesisCatalog;
export async function resolveSpotMarket(chainId: string, market: string, txId?: number): Promise<any> {
    if (!/^(0|[1-9][0-9]*)$/.test(market) || BigInt(market) > 4294967295n)
        throw Error('INVALID_QUERY');
    const state = (await rawQuery('SELECT "chainId" FROM indexer_sync_state WHERE id=1', { txId })).rows[0];
    if (!state || state.chainId !== chainId)
        throw Error('UNVERIFIED_SOURCE');
    const g: any = genesisCatalog(chainId, market), initial = g.available ? g.markets[0] : undefined;
    const current = (await rawQuery('SELECT * FROM spot_markets WHERE "clobPairId"=?', { txId, bindings: [market] })).rows[0];
    if (!initial && !current) {
        if (!g.available)
            throw Error('UNVERIFIED_SOURCE');
        return undefined;
    }
    if (initial && current && (String(initial.spot_clob_metadata.base_asset_id ?? '0') !== String(current.baseAssetId) || String(initial.spot_clob_metadata.quote_asset_id ?? '0') !== String(current.quoteAssetId)))
        throw Error('MARKET_IDENTITY_CONFLICT');
    return { chainId, clobPairId: market, source: current ? 'committed_event' : 'verified_genesis', genesis: g, market: current || initial };
}
