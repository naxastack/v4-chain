export type SpotTrade = {
    eventId: string;
    blockTime: string;
    baseQuantums: string;
    quoteQuantums: string;
};
export type Price = {
    numerator: string;
    denominator: string;
};
export type SpotCandle = {
    startedAt: string;
    open: Price;
    high: Price;
    low: Price;
    close: Price;
    baseQuantums: string;
    quoteQuantums: string;
    synthetic: boolean;
};
export const RESOLUTIONS: Record<string, number> = {
    '1MIN': 60000, '5MINS': 300000, '15MINS': 900000, '30MINS': 1800000,
    '1HOUR': 3600000, '4HOURS': 14400000, '1DAY': 86400000,
};
export function unsigned(value: string): bigint {
    if (typeof value !== 'string' || !/^(0|[1-9][0-9]*)$/.test(value) || value.length > 78)
        throw Error('INVALID_INTEGER');
    return BigInt(value);
}
export function comparePrice(a: Price, b: Price): number {
    const left = unsigned(a.numerator) * unsigned(b.denominator);
    const right = unsigned(b.numerator) * unsigned(a.denominator);
    if (unsigned(a.denominator) === 0n || unsigned(b.denominator) === 0n)
        throw Error('INVALID_DENOMINATOR');
    return left < right ? -1 : left > right ? 1 : 0;
}
function period(resolution: string): number {
    const width = RESOLUTIONS[resolution];
    if (!width)
        throw Error('INVALID_RESOLUTION');
    return width;
}
export function timestamp(value: string): number {
    if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,3})?Z$/.test(value))
        throw Error('INVALID_TIME');
    const n = Date.parse(value);
    if (!Number.isSafeInteger(n))
        throw Error('INVALID_TIME');
    return n;
}
export function buildCandles(trades: SpotTrade[], resolution: string): SpotCandle[] {
    const width = period(resolution), seen = new Map<string, string>(), unique: SpotTrade[] = [];
    for (const t of trades) {
        unsigned(t.baseQuantums);
        unsigned(t.quoteQuantums);
        timestamp(t.blockTime);
        if (!/^[a-fA-F0-9]+$/.test(t.eventId) || t.eventId.length % 2)
            throw Error('INVALID_EVENT');
        const id = t.eventId.toLowerCase(), body = JSON.stringify([t.blockTime, t.baseQuantums, t.quoteQuantums]);
        if (seen.has(id)) {
            if (seen.get(id) !== body)
                throw Error('EVENT_CONFLICT');
            continue;
        }
        seen.set(id, body);
        if (unsigned(t.baseQuantums) > 0n)
            unique.push({ ...t, eventId: id });
    }
    unique.sort((a, b) => timestamp(a.blockTime) - timestamp(b.blockTime) || (a.eventId < b.eventId ? -1 : a.eventId > b.eventId ? 1 : 0));
    const buckets = new Map<string, SpotCandle>();
    for (const t of unique) {
        const start = new Date(Math.floor(timestamp(t.blockTime) / width) * width).toISOString();
        const price = { numerator: t.quoteQuantums, denominator: t.baseQuantums };
        let b = buckets.get(start);
        if (!b) {
            b = { startedAt: start, open: price, high: price, low: price, close: price, baseQuantums: '0', quoteQuantums: '0', synthetic: false };
            buckets.set(start, b);
        }
        if (comparePrice(price, b.high) > 0)
            b.high = price;
        if (comparePrice(price, b.low) < 0)
            b.low = price;
        b.close = price;
        b.baseQuantums = (BigInt(b.baseQuantums) + BigInt(t.baseQuantums)).toString();
        b.quoteQuantums = (BigInt(b.quoteQuantums) + BigInt(t.quoteQuantums)).toString();
    }
    return [...buckets.values()];
}
export function gapFill(candles: SpotCandle[], resolution: string, start: string, end: string, previous?: SpotCandle): SpotCandle[] {
    const width = period(resolution), lo = timestamp(start), hi = timestamp(end);
    if (lo >= hi || lo % width || hi % width)
        throw Error('INVALID_TIME_RANGE');
    if ((hi - lo) / width > 100)
        throw Error('QUERY_LIMIT');
    const stored = new Map(candles.map(b => [b.startedAt, b]));
    let last: Price | undefined;
    if (previous && timestamp(previous.startedAt) < lo)
        last = previous.close;
    const result: SpotCandle[] = [];
    for (let t = lo; t < hi; t += width) {
        const key = new Date(t).toISOString(), b = stored.get(key);
        if (b) {
            last = b.close;
            result.push({ ...b, synthetic: false });
        }
        else if (last)
            result.push({ startedAt: key, open: last, high: last, low: last, close: last, baseQuantums: '0', quoteQuantums: '0', synthetic: true });
    }
    return result;
}
